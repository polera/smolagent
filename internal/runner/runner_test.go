package runner_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/polera/smolagent/internal/agent"
	"github.com/polera/smolagent/internal/compose"
	"github.com/polera/smolagent/internal/runner"
)

type recordedCall struct {
	dir          string
	env          []string
	name         string
	args         []string
	overrideBody string
}

func setupTestRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	for _, rel := range []string{
		"compose.yml",
		"setup.sh",
		"run.sh",
		"containers/config/opencode.json",
		"containers/config/crush.json",
	} {
		full := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func TestResolveRepoDir(t *testing.T) {
	repo := setupTestRepo(t)
	exePath := filepath.Join(repo, "bin", "smolagent")
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exePath, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	wantRepo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	got, err := runner.ResolveRepoDir(exePath, func(string) string { return "" })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != wantRepo {
		t.Fatalf("ResolveRepoDir = %q, want %q", got, wantRepo)
	}

	gotEnv, err := runner.ResolveRepoDir("/usr/local/bin/smolagent", func(k string) string {
		if k == "SMOLAGENT_HOME" {
			return repo
		}
		return ""
	})
	if err != nil {
		t.Fatalf("unexpected error with SMOLAGENT_HOME: %v", err)
	}
	if gotEnv != repo {
		t.Fatalf("ResolveRepoDir with SMOLAGENT_HOME = %q, want %q", gotEnv, repo)
	}

	untrustedCwd := setupTestRepo(t)
	t.Chdir(untrustedCwd)
	if _, err := runner.ResolveRepoDir("/usr/local/bin/smolagent", func(string) string { return "" }); err == nil {
		t.Fatal("expected error when executable is outside repo even if cwd contains compose.yml")
	}
}

func TestRunContainerFiltersSecretsMountsProjectAndPassesOptInEnv(t *testing.T) {
	repo := setupTestRepo(t)
	project := t.TempDir()

	var call recordedCall
	r := &runner.Runner{
		RepoDir: repo,
		Detector: &compose.Detector{
			LookPath: func(file string) (string, error) {
				if file == "podman-compose" {
					return "/usr/local/bin/podman-compose", nil
				}
				return "", os.ErrNotExist
			},
			Check: func(context.Context, string, ...string) error { return os.ErrNotExist },
		},
		HostEnv: func() []string {
			return []string{
				"PATH=/usr/bin",
				"WAARN_API_KEY=secret",
				"ANTHROPIC_API_KEY=anth-secret",
				"OSC7577_TOKEN=must-not-leak",
			}
		},
		Exec: func(_ context.Context, dir string, env []string, name string, args ...string) error {
			call = recordedCall{dir: dir, env: env, name: name, args: args}
			for i := 0; i < len(args)-1; i++ {
				if args[i] == "-f" && args[i+1] != filepath.Join(repo, "compose.yml") {
					data, err := os.ReadFile(args[i+1])
					if err == nil {
						call.overrideBody = string(data)
					}
				}
			}
			return nil
		},
	}

	spec, err := agent.Parse("opencode")
	if err != nil {
		t.Fatal(err)
	}

	err = r.Run(context.Background(), runner.RunOptions{
		Agent:      spec,
		Runtime:    compose.RuntimeAuto,
		ProjectDir: project,
		WaarnURL:   "https://waarn.example.com/v1",
		PassEnv:    []string{"ANTHROPIC_API_KEY"},
		CPUs:       4,
		MemMB:      2048,
		ExtraArgs:  []string{"--version"},
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}

	if call.name != "/usr/local/bin/podman-compose" {
		t.Fatalf("program = %q, want podman-compose", call.name)
	}
	if !strings.Contains(call.overrideBody, "ANTHROPIC_API_KEY=${ANTHROPIC_API_KEY:-}") {
		t.Fatalf("override file missing ANTHROPIC_API_KEY reference: %q", call.overrideBody)
	}
	if strings.Contains(call.overrideBody, "anth-secret") {
		t.Fatal("override file must not contain plaintext secret values")
	}

	envMap := envSliceToMap(call.env)
	if _, leaked := envMap["OSC7577_TOKEN"]; leaked {
		t.Fatal("OSC7577_TOKEN must not be forwarded to container")
	}
	if envMap["SMOLAGENT_PROJECT_DIR"] != project {
		t.Fatalf("SMOLAGENT_PROJECT_DIR = %q, want %q", envMap["SMOLAGENT_PROJECT_DIR"], project)
	}
	if envMap["SMOLAGENT_PROJECT_ID"] != runner.ProjectID(project) {
		t.Fatalf("SMOLAGENT_PROJECT_ID = %q, want %q", envMap["SMOLAGENT_PROJECT_ID"], runner.ProjectID(project))
	}
	if envMap["SMOLAGENT_CPUS"] != "4" {
		t.Fatalf("SMOLAGENT_CPUS = %q, want 4", envMap["SMOLAGENT_CPUS"])
	}
	if envMap["SMOLAGENT_MEM"] != "2048" {
		t.Fatalf("SMOLAGENT_MEM = %q, want 2048", envMap["SMOLAGENT_MEM"])
	}
	if envMap["WAARN_API_KEY"] != "secret" {
		t.Fatal("WAARN_API_KEY was not preserved")
	}
	if envMap["WAARN_BASE_URL"] != "https://waarn.example.com/v1" {
		t.Fatalf("WAARN_BASE_URL = %q, want https://waarn.example.com/v1", envMap["WAARN_BASE_URL"])
	}
}

func TestSetupAndRunCrushLinuxContainer(t *testing.T) {
	repo := setupTestRepo(t)
	project := t.TempDir()
	customConfig := filepath.Join(t.TempDir(), "custom-crush.json")
	if err := os.WriteFile(customConfig, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	var calls []recordedCall
	r := &runner.Runner{
		RepoDir: repo,
		Detector: &compose.Detector{
			LookPath: func(file string) (string, error) {
				if file == "podman-compose" {
					return "/usr/local/bin/podman-compose", nil
				}
				return "", os.ErrNotExist
			},
			Check: func(context.Context, string, ...string) error { return os.ErrNotExist },
		},
		HostEnv: func() []string {
			return []string{
				"PATH=/usr/bin",
				"WAARN_API_KEY=secret",
				"OSC7577_TOKEN=must-not-leak",
			}
		},
		Exec: func(_ context.Context, dir string, env []string, name string, args ...string) error {
			calls = append(calls, recordedCall{dir: dir, env: env, name: name, args: args})
			return nil
		},
	}

	spec, err := agent.Parse("crush-linux")
	if err != nil {
		t.Fatal(err)
	}

	if err := r.Setup(context.Background(), runner.SetupOptions{
		Agent:   spec,
		Runtime: compose.RuntimeAuto,
	}); err != nil {
		t.Fatalf("Setup crush-linux returned error: %v", err)
	}

	if len(calls) != 1 {
		t.Fatalf("expected 1 setup call, got %d", len(calls))
	}
	wantBuildArgs := []string{"-f", filepath.Join(repo, "compose.yml"), "build", "crush"}
	if !reflect.DeepEqual(calls[0].args, wantBuildArgs) {
		t.Fatalf("setup args = %v, want %v", calls[0].args, wantBuildArgs)
	}
	setupEnv := envSliceToMap(calls[0].env)
	wantDefaultCrushCfg := filepath.Join(repo, "containers", "config", "crush.json")
	if setupEnv["SMOLAGENT_CRUSH_CONFIG"] != wantDefaultCrushCfg {
		t.Fatalf("setup SMOLAGENT_CRUSH_CONFIG = %q, want %q", setupEnv["SMOLAGENT_CRUSH_CONFIG"], wantDefaultCrushCfg)
	}

	if err := r.Run(context.Background(), runner.RunOptions{
		Agent:      spec,
		Runtime:    compose.RuntimeAuto,
		ProjectDir: project,
		ConfigPath: customConfig,
		ExtraArgs:  []string{"--version"},
	}); err != nil {
		t.Fatalf("Run crush-linux returned error: %v", err)
	}

	if len(calls) != 2 {
		t.Fatalf("expected 2 calls total, got %d", len(calls))
	}
	runCall := calls[1]
	wantRunArgs := []string{"--in-pod", "false", "-f", filepath.Join(repo, "compose.yml"), "run", "--rm", "crush", "--version"}
	if !reflect.DeepEqual(runCall.args, wantRunArgs) {
		t.Fatalf("run args = %v, want %v", runCall.args, wantRunArgs)
	}
	runEnv := envSliceToMap(runCall.env)
	if _, leaked := runEnv["OSC7577_TOKEN"]; leaked {
		t.Fatal("OSC7577_TOKEN must not be forwarded to container")
	}
	if runEnv["SMOLAGENT_CRUSH_CONFIG"] != customConfig {
		t.Fatalf("SMOLAGENT_CRUSH_CONFIG = %q, want %q", runEnv["SMOLAGENT_CRUSH_CONFIG"], customConfig)
	}
	if runEnv["SMOLAGENT_OPENCODE_CONFIG"] != filepath.Join(repo, "containers", "config", "opencode.json") {
		t.Fatalf("unexpected SMOLAGENT_OPENCODE_CONFIG = %q", runEnv["SMOLAGENT_OPENCODE_CONFIG"])
	}
	if runEnv["SMOLAGENT_PROJECT_DIR"] != project {
		t.Fatalf("SMOLAGENT_PROJECT_DIR = %q, want %q", runEnv["SMOLAGENT_PROJECT_DIR"], project)
	}
	if runEnv["WAARN_API_KEY"] != "secret" {
		t.Fatal("WAARN_API_KEY was not preserved")
	}
}

func TestRunRejectsInvalidOptions(t *testing.T) {
	repo := setupTestRepo(t)
	project := t.TempDir()
	r := &runner.Runner{
		RepoDir: repo,
		Detector: &compose.Detector{
			LookPath: func(file string) (string, error) {
				if file == "podman-compose" {
					return "/usr/local/bin/podman-compose", nil
				}
				return "", os.ErrNotExist
			},
			Check: func(context.Context, string, ...string) error { return os.ErrNotExist },
		},
		HostEnv: func() []string { return nil },
		Exec:    func(context.Context, string, []string, string, ...string) error { return nil },
	}

	piSpec, _ := agent.Parse("pi")
	crushSpec, _ := agent.Parse("crush")
	opencodeSpec, _ := agent.Parse("opencode")

	cases := []struct {
		name string
		opts runner.RunOptions
	}{
		{
			name: "missing project directory",
			opts: runner.RunOptions{Agent: piSpec, ProjectDir: filepath.Join(repo, "does-not-exist")},
		},
		{
			name: "config rejected for pi",
			opts: runner.RunOptions{Agent: piSpec, ProjectDir: project, ConfigPath: filepath.Join(repo, "containers/config/opencode.json")},
		},
		{
			name: "config rejected for crush",
			opts: runner.RunOptions{Agent: crushSpec, ProjectDir: project, ConfigPath: filepath.Join(repo, "containers/config/opencode.json")},
		},
		{
			name: "waarn-url rejected for crush",
			opts: runner.RunOptions{Agent: crushSpec, ProjectDir: project, WaarnURL: "http://example.com/v1"},
		},
		{
			name: "pass-env rejected for crush",
			opts: runner.RunOptions{Agent: crushSpec, ProjectDir: project, PassEnv: []string{"OPENAI_API_KEY"}},
		},
		{
			name: "pass-env rejects OSC7577_TOKEN",
			opts: runner.RunOptions{Agent: opencodeSpec, ProjectDir: project, PassEnv: []string{"OSC7577_TOKEN"}},
		},
		{
			name: "pass-env rejects invalid identifier",
			opts: runner.RunOptions{Agent: opencodeSpec, ProjectDir: project, PassEnv: []string{"BAD-KEY"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := r.Run(context.Background(), tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestRunMicroVMOverridesHostLimits(t *testing.T) {
	repo := setupTestRepo(t)
	project := t.TempDir()

	var call recordedCall
	r := &runner.Runner{
		RepoDir: repo,
		HostEnv: func() []string {
			return []string{
				"PATH=/usr/bin",
				"SMOLAGENT_CPUS=invalid",
				"SMOLAGENT_MEM=bad",
			}
		},
		Exec: func(_ context.Context, dir string, env []string, name string, args ...string) error {
			call = recordedCall{dir: dir, env: env, name: name, args: args}
			return nil
		},
	}

	spec, _ := agent.Parse("crush")
	err := r.Run(context.Background(), runner.RunOptions{
		Agent:      spec,
		ProjectDir: project,
		CPUs:       2,
		MemMB:      1024,
	})
	if err != nil {
		t.Fatalf("Run crush returned error: %v", err)
	}

	wantArgs := []string{filepath.Join(repo, "run.sh"), project, "-c", "2", "-m", "1024"}
	if call.name != "/bin/sh" || !reflect.DeepEqual(call.args, wantArgs) {
		t.Fatalf("got (%s, %v), want (/bin/sh, %v)", call.name, call.args, wantArgs)
	}
	envMap := envSliceToMap(call.env)
	if envMap["SMOLAGENT_CPUS"] != "2" || envMap["SMOLAGENT_MEM"] != "1024" {
		t.Fatalf("expected SMOLAGENT_CPUS=2 and SMOLAGENT_MEM=1024, got %q and %q", envMap["SMOLAGENT_CPUS"], envMap["SMOLAGENT_MEM"])
	}
}

func envSliceToMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}
