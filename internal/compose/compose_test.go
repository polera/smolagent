package compose_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/polera/smolagent/internal/compose"
)

func TestDetect(t *testing.T) {
	ctx := context.Background()

	t.Run("prefers docker compose plugin in auto mode", func(t *testing.T) {
		d := &compose.Detector{
			LookPath: func(file string) (string, error) {
				if file == "docker" || file == "podman-compose" {
					return "/usr/bin/" + file, nil
				}
				return "", errors.New("not found")
			},
			Check: func(_ context.Context, _ string, _ ...string) error {
				return nil
			},
		}

		cmd, err := d.Detect(ctx, compose.RuntimeAuto)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd.Program != "/usr/bin/docker" || !reflect.DeepEqual(cmd.PrefixArgs, []string{"compose"}) || cmd.Runtime != compose.RuntimeDocker {
			t.Fatalf("unexpected command: %+v", cmd)
		}
	})

	t.Run("falls back to podman-compose when docker is absent", func(t *testing.T) {
		d := &compose.Detector{
			LookPath: func(file string) (string, error) {
				if file == "podman-compose" {
					return "/opt/homebrew/bin/podman-compose", nil
				}
				return "", errors.New("not found")
			},
			Check: func(_ context.Context, _ string, _ ...string) error {
				return errors.New("not found")
			},
		}

		cmd, err := d.Detect(ctx, compose.RuntimeAuto)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd.Program != "/opt/homebrew/bin/podman-compose" || len(cmd.PrefixArgs) != 0 || cmd.Runtime != compose.RuntimePodman {
			t.Fatalf("unexpected command: %+v", cmd)
		}
	})

	t.Run("falls back to docker-compose binary when docker compose plugin fails", func(t *testing.T) {
		d := &compose.Detector{
			LookPath: func(file string) (string, error) {
				if file == "docker" || file == "docker-compose" {
					return "/usr/bin/" + file, nil
				}
				return "", errors.New("not found")
			},
			Check: func(_ context.Context, _ string, _ ...string) error {
				return errors.New("no compose plugin")
			},
		}

		cmd, err := d.Detect(ctx, compose.RuntimeDocker)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd.Program != "/usr/bin/docker-compose" || len(cmd.PrefixArgs) != 0 {
			t.Fatalf("unexpected command: %+v", cmd)
		}
	})

	t.Run("returns error when no runtime is available", func(t *testing.T) {
		d := &compose.Detector{
			LookPath: func(string) (string, error) { return "", errors.New("not found") },
			Check:    func(context.Context, string, ...string) error { return errors.New("not found") },
		}

		if _, err := d.Detect(ctx, compose.RuntimeAuto); err == nil {
			t.Fatal("expected error when no runtime exists")
		}
	})
}

func TestCommandArgs(t *testing.T) {
	cmd := compose.Command{
		Program:    "/usr/bin/docker",
		PrefixArgs: []string{"compose"},
		Runtime:    compose.RuntimeDocker,
	}

	gotBuild := cmd.BuildArgs("/repo/compose.yml", "opencode")
	wantBuild := []string{"compose", "-f", "/repo/compose.yml", "build", "opencode"}
	if !reflect.DeepEqual(gotBuild, wantBuild) {
		t.Fatalf("BuildArgs = %v, want %v", gotBuild, wantBuild)
	}

	gotRun := cmd.RunArgs([]string{"/repo/compose.yml"}, "pi", []string{"--version"})
	wantRun := []string{"compose", "-f", "/repo/compose.yml", "run", "--rm", "pi", "--version"}
	if !reflect.DeepEqual(gotRun, wantRun) {
		t.Fatalf("RunArgs = %v, want %v", gotRun, wantRun)
	}

	podmanCmd := compose.Command{
		Program: "/opt/homebrew/bin/podman-compose",
		Runtime: compose.RuntimePodman,
	}
	gotPodmanRun := podmanCmd.RunArgs([]string{"/repo/compose.yml", "/tmp/override.yml"}, "opencode", nil)
	wantPodmanRun := []string{"--in-pod", "false", "-f", "/repo/compose.yml", "-f", "/tmp/override.yml", "run", "--rm", "opencode"}
	if !reflect.DeepEqual(gotPodmanRun, wantPodmanRun) {
		t.Fatalf("podman RunArgs = %v, want %v", gotPodmanRun, wantPodmanRun)
	}
}
