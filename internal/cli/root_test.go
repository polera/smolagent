package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/polera/smolagent/internal/cli"
	"github.com/polera/smolagent/internal/compose"
	"github.com/polera/smolagent/internal/runner"
)

type fakeOrchestrator struct {
	setupOpts *runner.SetupOptions
	runOpts   *runner.RunOptions
}

func (f *fakeOrchestrator) Setup(_ context.Context, opts runner.SetupOptions) error {
	f.setupOpts = &opts
	return nil
}

func (f *fakeOrchestrator) Run(_ context.Context, opts runner.RunOptions) error {
	f.runOpts = &opts
	return nil
}

func TestSetupCommand(t *testing.T) {
	orch := &fakeOrchestrator{}
	var out bytes.Buffer
	cmd := cli.NewRootCmd(cli.Deps{
		NewRunner: func() (cli.Orchestrator, error) { return orch, nil },
		Stdin:     strings.NewReader(""),
		Stdout:    &out,
		Stderr:    &out,
		IsTTY:     func() bool { return false },
		Getenv:    func(string) string { return "" },
	})

	cmd.SetArgs([]string{"setup", "opencode", "--runtime", "podman"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if orch.setupOpts == nil || orch.setupOpts.Agent.Name != "opencode" || orch.setupOpts.Runtime != compose.RuntimePodman {
		t.Fatalf("unexpected setup opts: %+v", orch.setupOpts)
	}
}

func TestRunCommandInteractivePrompt(t *testing.T) {
	orch := &fakeOrchestrator{}
	var out bytes.Buffer
	cmd := cli.NewRootCmd(cli.Deps{
		NewRunner: func() (cli.Orchestrator, error) { return orch, nil },
		Stdin:     strings.NewReader("3\n"),
		Stdout:    &out,
		Stderr:    &out,
		IsTTY:     func() bool { return true },
		Getenv:    func(string) string { return "" },
	})

	cmd.SetArgs([]string{"run", "/tmp/project", "--", "--version"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if orch.runOpts == nil {
		t.Fatal("expected Run to be called")
	}
	if orch.runOpts.Agent.Name != "pi" {
		t.Fatalf("agent = %q, want pi", orch.runOpts.Agent.Name)
	}
	if orch.runOpts.ProjectDir != "/tmp/project" {
		t.Fatalf("projectDir = %q, want /tmp/project", orch.runOpts.ProjectDir)
	}
	if len(orch.runOpts.ExtraArgs) != 1 || orch.runOpts.ExtraArgs[0] != "--version" {
		t.Fatalf("extraArgs = %v, want [--version]", orch.runOpts.ExtraArgs)
	}
}

func TestRunCommandNonTTYRequiresAgent(t *testing.T) {
	orch := &fakeOrchestrator{}
	var out bytes.Buffer
	cmd := cli.NewRootCmd(cli.Deps{
		NewRunner: func() (cli.Orchestrator, error) { return orch, nil },
		Stdin:     strings.NewReader(""),
		Stdout:    &out,
		Stderr:    &out,
		IsTTY:     func() bool { return false },
		Getenv:    func(string) string { return "" },
	})

	cmd.SetArgs([]string{"run"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when --agent is omitted in non-TTY mode")
	}
}

func TestListCommand(t *testing.T) {
	var out bytes.Buffer
	cmd := cli.NewRootCmd(cli.Deps{
		Stdout: &out,
		Stderr: &out,
	})

	cmd.SetArgs([]string{"list"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	output := out.String()
	for _, name := range []string{"crush", "opencode", "pi", "crush-linux"} {
		if !strings.Contains(output, name) {
			t.Fatalf("list output missing %q: %s", name, output)
		}
	}
}
