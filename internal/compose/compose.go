package compose

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

type Runtime string

const (
	RuntimeAuto   Runtime = "auto"
	RuntimeDocker Runtime = "docker"
	RuntimePodman Runtime = "podman"
)

func ParseRuntime(raw string) (Runtime, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return RuntimeAuto, nil
	}
	switch Runtime(normalized) {
	case RuntimeAuto, RuntimeDocker, RuntimePodman:
		return Runtime(normalized), nil
	default:
		return "", fmt.Errorf("unknown container runtime %q (supported: auto, docker, podman)", raw)
	}
}

type Command struct {
	Program    string
	PrefixArgs []string
	Runtime    Runtime
}

func (c Command) BuildArgs(composeFile, service string) []string {
	args := make([]string, 0, len(c.PrefixArgs)+4)
	args = append(args, c.PrefixArgs...)
	args = append(args, "-f", composeFile, "build", service)
	return args
}

func (c Command) RunArgs(composeFiles []string, service string, extraArgs []string) []string {
	args := make([]string, 0, len(c.PrefixArgs)+len(composeFiles)*2+6+len(extraArgs))
	args = append(args, c.PrefixArgs...)
	if c.Runtime == RuntimePodman && len(c.PrefixArgs) == 0 {
		args = append(args, "--in-pod", "false")
	}
	for _, f := range composeFiles {
		args = append(args, "-f", f)
	}
	args = append(args, "run", "--rm", service)
	args = append(args, extraArgs...)
	return args
}

type Detector struct {
	LookPath func(file string) (string, error)
	Check    func(ctx context.Context, name string, args ...string) error
}

func DefaultDetector() *Detector {
	return &Detector{
		LookPath: exec.LookPath,
		Check: func(ctx context.Context, name string, args ...string) error {
			return exec.CommandContext(ctx, name, args...).Run()
		},
	}
}

func (d *Detector) Detect(ctx context.Context, preferred Runtime) (Command, error) {
	if preferred == "" {
		preferred = RuntimeAuto
	}
	switch preferred {
	case RuntimeDocker:
		if cmd, ok := d.detectDocker(ctx); ok {
			return cmd, nil
		}
		return Command{}, fmt.Errorf("docker compose or docker-compose not found on PATH")
	case RuntimePodman:
		if cmd, ok := d.detectPodman(ctx); ok {
			return cmd, nil
		}
		return Command{}, fmt.Errorf("podman-compose or podman compose not found on PATH")
	case RuntimeAuto:
		if cmd, ok := d.detectDocker(ctx); ok {
			return cmd, nil
		}
		if cmd, ok := d.detectPodman(ctx); ok {
			return cmd, nil
		}
		return Command{}, fmt.Errorf("no container compose runtime found (install docker compose or podman-compose)")
	default:
		return Command{}, fmt.Errorf("unsupported runtime %q", preferred)
	}
}

func (d *Detector) detectDocker(ctx context.Context) (Command, bool) {
	if path, err := d.LookPath("docker"); err == nil {
		if err := d.Check(ctx, path, "compose", "version"); err == nil {
			return Command{
				Program:    path,
				PrefixArgs: []string{"compose"},
				Runtime:    RuntimeDocker,
			}, true
		}
	}
	if path, err := d.LookPath("docker-compose"); err == nil {
		return Command{
			Program: path,
			Runtime: RuntimeDocker,
		}, true
	}
	return Command{}, false
}

func (d *Detector) detectPodman(ctx context.Context) (Command, bool) {
	if path, err := d.LookPath("podman-compose"); err == nil {
		return Command{
			Program: path,
			Runtime: RuntimePodman,
		}, true
	}
	if path, err := d.LookPath("podman"); err == nil {
		if err := d.Check(ctx, path, "compose", "version"); err == nil {
			return Command{
				Program:    path,
				PrefixArgs: []string{"compose"},
				Runtime:    RuntimePodman,
			}, true
		}
	}
	return Command{}, false
}
