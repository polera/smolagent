package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/polera/smolagent/internal/agent"
	"github.com/polera/smolagent/internal/compose"
)

var validEnvNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type ExecFunc func(ctx context.Context, dir string, env []string, name string, args ...string) error

type Runner struct {
	RepoDir  string
	Detector *compose.Detector
	Exec     ExecFunc
	HostEnv  func() []string
}

type SetupOptions struct {
	Agent   agent.Spec
	Runtime compose.Runtime
}

type RunOptions struct {
	Agent      agent.Spec
	Runtime    compose.Runtime
	ProjectDir string
	ConfigPath string
	WaarnURL   string
	PassEnv    []string
	CPUs       int
	MemMB      int
	ExtraArgs  []string
}

func New(repoDir string) *Runner {
	return &Runner{
		RepoDir:  repoDir,
		Detector: compose.DefaultDetector(),
		Exec:     defaultExec,
		HostEnv:  os.Environ,
	}
}

func defaultExec(ctx context.Context, dir string, env []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func ResolveRepoDir(executablePath string, envLookup func(string) string) (string, error) {
	if envLookup != nil {
		if home := strings.TrimSpace(envLookup("SMOLAGENT_HOME")); home != "" {
			abs, err := filepath.Abs(home)
			if err != nil {
				return "", fmt.Errorf("invalid SMOLAGENT_HOME: %w", err)
			}
			if hasComposeFile(abs) {
				return abs, nil
			}
			return "", fmt.Errorf("SMOLAGENT_HOME does not contain compose.yml: %s", abs)
		}
	}

	if executablePath != "" {
		resolved := executablePath
		if real, err := filepath.EvalSymlinks(executablePath); err == nil {
			resolved = real
		}
		exeDir := filepath.Dir(resolved)
		for _, dir := range []string{exeDir, filepath.Dir(exeDir)} {
			if hasComposeFile(dir) {
				return dir, nil
			}
		}
	}

	return "", fmt.Errorf("could not locate smolagent repository (compose.yml); set SMOLAGENT_HOME")
}

func hasComposeFile(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "compose.yml"))
	return err == nil && !info.IsDir()
}

func ProjectID(projectDir string) string {
	sum := sha256.Sum256([]byte(projectDir))
	return hex.EncodeToString(sum[:6])
}

func (r *Runner) Setup(ctx context.Context, opts SetupOptions) error {
	switch opts.Agent.Kind {
	case agent.KindMicroVM:
		script := filepath.Join(r.RepoDir, "setup.sh")
		if _, err := os.Stat(script); err != nil {
			return fmt.Errorf("microVM setup script not found at %s: %w", script, err)
		}
		return r.Exec(ctx, r.RepoDir, r.filteredHostEnv(), "/bin/sh", script)
	case agent.KindContainer:
		cmd, err := r.Detector.Detect(ctx, opts.Runtime)
		if err != nil {
			return err
		}
		composeFile := filepath.Join(r.RepoDir, "compose.yml")
		if _, err := os.Stat(composeFile); err != nil {
			return fmt.Errorf("compose.yml not found at %s: %w", composeFile, err)
		}
		overrides := map[string]string{
			"SMOLAGENT_PROJECT_DIR":     r.RepoDir,
			"SMOLAGENT_PROJECT_ID":      "build",
			"SMOLAGENT_OPENCODE_CONFIG": filepath.Join(r.RepoDir, "containers", "config", "opencode.json"),
			"SMOLAGENT_CRUSH_CONFIG":    filepath.Join(r.RepoDir, "containers", "config", "crush.json"),
			"SMOLAGENT_MEM":             "1024",
			"SMOLAGENT_CPUS":            "2",
		}
		env := mergeEnv(r.filteredHostEnv(), overrides)
		args := cmd.BuildArgs(composeFile, opts.Agent.Service)
		return r.Exec(ctx, r.RepoDir, env, cmd.Program, args...)
	default:
		return fmt.Errorf("unsupported agent kind %q", opts.Agent.Kind)
	}
}

func (r *Runner) Run(ctx context.Context, opts RunOptions) error {
	if opts.CPUs < 0 {
		return fmt.Errorf("cpus must be a positive integer: %d", opts.CPUs)
	}
	if opts.MemMB < 0 {
		return fmt.Errorf("mem must be a positive integer: %d", opts.MemMB)
	}
	if opts.ConfigPath != "" && opts.Agent.Name != "opencode" && opts.Agent.Name != "crush-linux" {
		return fmt.Errorf("--config is only supported for opencode and crush-linux agents")
	}
	if strings.TrimSpace(opts.WaarnURL) != "" && opts.Agent.Kind != agent.KindContainer {
		return fmt.Errorf("--waarn-url is only supported for container agents")
	}
	if len(opts.PassEnv) > 0 && opts.Agent.Kind != agent.KindContainer {
		return fmt.Errorf("--pass-env is only supported for container agents")
	}

	projectDir, err := resolveProjectDir(opts.ProjectDir)
	if err != nil {
		return err
	}

	switch opts.Agent.Kind {
	case agent.KindMicroVM:
		script := filepath.Join(r.RepoDir, "run.sh")
		if _, err := os.Stat(script); err != nil {
			return fmt.Errorf("microVM launcher not found at %s: %w", script, err)
		}
		args := []string{script, projectDir}
		overrides := map[string]string{}
		if opts.CPUs > 0 {
			cpusStr := strconv.Itoa(opts.CPUs)
			args = append(args, "-c", cpusStr)
			overrides["SMOLAGENT_CPUS"] = cpusStr
		}
		if opts.MemMB > 0 {
			memStr := strconv.Itoa(opts.MemMB)
			args = append(args, "-m", memStr)
			overrides["SMOLAGENT_MEM"] = memStr
		}
		args = append(args, opts.ExtraArgs...)
		return r.Exec(ctx, projectDir, mergeEnv(r.filteredHostEnv(), overrides), "/bin/sh", args...)
	case agent.KindContainer:
		cmd, err := r.Detector.Detect(ctx, opts.Runtime)
		if err != nil {
			return err
		}
		composeFile := filepath.Join(r.RepoDir, "compose.yml")
		if _, err := os.Stat(composeFile); err != nil {
			return fmt.Errorf("compose.yml not found at %s: %w", composeFile, err)
		}

		passEnvKeys, err := validatePassEnv(opts.PassEnv)
		if err != nil {
			return err
		}

		overrides := map[string]string{
			"SMOLAGENT_PROJECT_DIR": projectDir,
			"SMOLAGENT_PROJECT_ID":  ProjectID(projectDir),
		}
		if opts.CPUs > 0 {
			overrides["SMOLAGENT_CPUS"] = strconv.Itoa(opts.CPUs)
		}
		if opts.MemMB > 0 {
			overrides["SMOLAGENT_MEM"] = strconv.Itoa(opts.MemMB)
		}
		if strings.TrimSpace(opts.WaarnURL) != "" {
			overrides["WAARN_BASE_URL"] = strings.TrimSpace(opts.WaarnURL)
		}

		overrides["SMOLAGENT_OPENCODE_CONFIG"] = filepath.Join(r.RepoDir, "containers", "config", "opencode.json")
		overrides["SMOLAGENT_CRUSH_CONFIG"] = filepath.Join(r.RepoDir, "containers", "config", "crush.json")
		if opts.ConfigPath != "" {
			absCfg, err := filepath.Abs(opts.ConfigPath)
			if err != nil {
				return fmt.Errorf("invalid config path: %w", err)
			}
			info, err := os.Stat(absCfg)
			if err != nil {
				return fmt.Errorf("config file not found: %w", err)
			}
			if info.IsDir() {
				return fmt.Errorf("config path is a directory: %s", absCfg)
			}
			switch opts.Agent.Name {
			case "opencode":
				overrides["SMOLAGENT_OPENCODE_CONFIG"] = absCfg
			case "crush-linux":
				overrides["SMOLAGENT_CRUSH_CONFIG"] = absCfg
			}
		}

		composeFiles := []string{composeFile}
		if len(passEnvKeys) > 0 {
			overrideFile, err := writePassEnvOverride(opts.Agent.Service, passEnvKeys)
			if err != nil {
				return err
			}
			defer func() { _ = os.Remove(overrideFile) }()
			composeFiles = append(composeFiles, overrideFile)
		}

		env := mergeEnv(r.filteredHostEnv(), overrides)
		args := cmd.RunArgs(composeFiles, opts.Agent.Service, opts.ExtraArgs)
		return r.Exec(ctx, r.RepoDir, env, cmd.Program, args...)
	default:
		return fmt.Errorf("unsupported agent kind %q", opts.Agent.Kind)
	}
}

func validatePassEnv(keys []string) ([]string, error) {
	seen := make(map[string]struct{}, len(keys))
	out := make([]string, 0, len(keys))
	for _, raw := range keys {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if key == "OSC7577_TOKEN" {
			return nil, fmt.Errorf("refusing to forward OSC7577_TOKEN into container")
		}
		if !validEnvNamePattern.MatchString(key) {
			return nil, fmt.Errorf("invalid environment variable name: %q", key)
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out, nil
}

func writePassEnvOverride(service string, keys []string) (string, error) {
	f, err := os.CreateTemp("", "smolagent-env-*.yml")
	if err != nil {
		return "", fmt.Errorf("failed to create temporary compose override: %w", err)
	}
	path := f.Name()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("failed to secure temporary compose override: %w", err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "services:\n  %s:\n    environment:\n", service)
	for _, k := range keys {
		fmt.Fprintf(&b, "      - %s=${%s:-}\n", k, k)
	}
	if _, err := f.WriteString(b.String()); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("failed to write temporary compose override: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("failed to close temporary compose override: %w", err)
	}
	return path, nil
}

func resolveProjectDir(raw string) (string, error) {
	target := strings.TrimSpace(raw)
	if target == "" {
		var err error
		target, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("failed to determine working directory: %w", err)
		}
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("invalid project directory %q: %w", target, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("project directory not found: %s", abs)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("project path is not a directory: %s", abs)
	}
	return abs, nil
}

func (r *Runner) filteredHostEnv() []string {
	var base []string
	if r.HostEnv != nil {
		base = r.HostEnv()
	}
	out := make([]string, 0, len(base))
	for _, entry := range base {
		if strings.HasPrefix(entry, "OSC7577_TOKEN=") {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func mergeEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		key, _, found := strings.Cut(entry, "=")
		if found {
			if _, overridden := overrides[key]; overridden {
				continue
			}
		}
		out = append(out, entry)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}
