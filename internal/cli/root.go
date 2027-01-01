package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/polera/smolagent/internal/agent"
	"github.com/polera/smolagent/internal/compose"
	"github.com/polera/smolagent/internal/runner"
	"github.com/spf13/cobra"
)

type Orchestrator interface {
	Setup(ctx context.Context, opts runner.SetupOptions) error
	Run(ctx context.Context, opts runner.RunOptions) error
}

type Deps struct {
	NewRunner func() (Orchestrator, error)
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	IsTTY     func() bool
	Getenv    func(string) string
}

func DefaultDeps() Deps {
	return Deps{
		NewRunner: func() (Orchestrator, error) {
			exe, _ := os.Executable()
			repoDir, err := runner.ResolveRepoDir(exe, os.Getenv)
			if err != nil {
				return nil, err
			}
			return runner.New(repoDir), nil
		},
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		IsTTY: func() bool {
			info, err := os.Stdin.Stat()
			if err != nil {
				return false
			}
			return (info.Mode() & os.ModeCharDevice) != 0
		},
		Getenv: os.Getenv,
	}
}

func Execute() error {
	return NewRootCmd(DefaultDeps()).Execute()
}

func NewRootCmd(deps Deps) *cobra.Command {
	root := &cobra.Command{
		Use:           "smolagent",
		Short:         "Setup and run isolated coding agents",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(deps.Stdout)
	root.SetErr(deps.Stderr)

	root.AddCommand(
		newSetupCmd(deps),
		newRunCmd(deps),
		newListCmd(deps),
	)
	return root
}

func newSetupCmd(deps Deps) *cobra.Command {
	var agentFlag string
	var runtimeFlag string

	cmd := &cobra.Command{
		Use:   "setup [agent]",
		Short: "Build or prepare an agent environment",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rawAgent := agentFlag
			if rawAgent == "" && len(args) == 1 {
				rawAgent = args[0]
			}
			if rawAgent == "" {
				rawAgent = deps.Getenv("SMOLAGENT_AGENT")
			}

			spec, err := resolveAgent(deps, rawAgent, "Select agent to setup")
			if err != nil {
				return err
			}

			rawRuntime := runtimeFlag
			if rawRuntime == "" {
				rawRuntime = deps.Getenv("SMOLAGENT_RUNTIME")
			}
			rt, err := compose.ParseRuntime(rawRuntime)
			if err != nil {
				return err
			}

			orch, err := deps.NewRunner()
			if err != nil {
				return err
			}
			return orch.Setup(cmd.Context(), runner.SetupOptions{
				Agent:   spec,
				Runtime: rt,
			})
		},
	}

	cmd.Flags().StringVarP(&agentFlag, "agent", "a", "", "Agent to setup ("+strings.Join(agent.ValidNames(), ", ")+")")
	cmd.Flags().StringVarP(&runtimeFlag, "runtime", "r", "", "Container runtime (auto, docker, podman)")
	return cmd
}

func newRunCmd(deps Deps) *cobra.Command {
	var agentFlag string
	var runtimeFlag string
	var configFlag string
	var waarnURLFlag string
	var passEnvFlag []string
	var cpusFlag int
	var memFlag int

	cmd := &cobra.Command{
		Use:   "run [project-dir] [-- extra-args...]",
		Short: "Launch an isolated coding agent against a project directory",
		RunE: func(cmd *cobra.Command, args []string) error {
			rawAgent := agentFlag
			if rawAgent == "" {
				rawAgent = deps.Getenv("SMOLAGENT_AGENT")
			}

			spec, err := resolveAgent(deps, rawAgent, "Select agent to run")
			if err != nil {
				return err
			}

			rawRuntime := runtimeFlag
			if rawRuntime == "" {
				rawRuntime = deps.Getenv("SMOLAGENT_RUNTIME")
			}
			rt, err := compose.ParseRuntime(rawRuntime)
			if err != nil {
				return err
			}

			cpus := cpusFlag
			if !cmd.Flags().Changed("cpus") {
				if envCPUs := strings.TrimSpace(deps.Getenv("SMOLAGENT_CPUS")); envCPUs != "" {
					parsed, err := strconv.Atoi(envCPUs)
					if err != nil || parsed <= 0 {
						return fmt.Errorf("SMOLAGENT_CPUS must be a positive integer: %s", envCPUs)
					}
					cpus = parsed
				}
			} else if cpus <= 0 {
				return fmt.Errorf("cpus must be a positive integer: %d", cpus)
			}

			mem := memFlag
			if !cmd.Flags().Changed("mem") {
				if envMem := strings.TrimSpace(deps.Getenv("SMOLAGENT_MEM")); envMem != "" {
					parsed, err := strconv.Atoi(envMem)
					if err != nil || parsed <= 0 {
						return fmt.Errorf("SMOLAGENT_MEM must be a positive integer: %s", envMem)
					}
					mem = parsed
				}
			} else if mem <= 0 {
				return fmt.Errorf("mem must be a positive integer: %d", mem)
			}

			var projectDir string
			var extraArgs []string
			dashIdx := cmd.ArgsLenAtDash()
			if dashIdx >= 0 {
				beforeDash := args[:dashIdx]
				extraArgs = args[dashIdx:]
				if len(beforeDash) > 1 {
					return fmt.Errorf("expected at most one project directory, got %d arguments", len(beforeDash))
				}
				if len(beforeDash) == 1 {
					projectDir = beforeDash[0]
				}
			} else {
				if len(args) > 0 {
					projectDir = args[0]
					extraArgs = args[1:]
				}
			}

			orch, err := deps.NewRunner()
			if err != nil {
				return err
			}
			return orch.Run(cmd.Context(), runner.RunOptions{
				Agent:      spec,
				Runtime:    rt,
				ProjectDir: projectDir,
				ConfigPath: configFlag,
				WaarnURL:   waarnURLFlag,
				PassEnv:    passEnvFlag,
				CPUs:       cpus,
				MemMB:      mem,
				ExtraArgs:  extraArgs,
			})
		},
	}

	cmd.Flags().StringVarP(&agentFlag, "agent", "a", "", "Agent to run ("+strings.Join(agent.ValidNames(), ", ")+")")
	cmd.Flags().StringVarP(&runtimeFlag, "runtime", "r", "", "Container runtime (auto, docker, podman)")
	cmd.Flags().StringVar(&configFlag, "config", "", "Custom config path (opencode.json or crush.json)")
	cmd.Flags().StringVar(&waarnURLFlag, "waarn-url", "", "Override waarn proxy base URL for containers")
	cmd.Flags().StringSliceVar(&passEnvFlag, "pass-env", nil, "Additional host environment variable names to forward into containers")
	cmd.Flags().IntVarP(&cpusFlag, "cpus", "c", 0, "CPU limit")
	cmd.Flags().IntVarP(&memFlag, "mem", "m", 0, "Memory limit in MB")
	return cmd
}

func newListCmd(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List supported agents and isolation backends",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			for _, spec := range agent.All() {
				if _, err := fmt.Fprintf(deps.Stdout, "%-10s %-16s %s\n", spec.Name, spec.Kind, spec.Description); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func resolveAgent(deps Deps, raw, prompt string) (agent.Spec, error) {
	if strings.TrimSpace(raw) != "" {
		return agent.Parse(raw)
	}
	if deps.IsTTY == nil || !deps.IsTTY() {
		return agent.Spec{}, fmt.Errorf("agent is required (pass --agent with one of: %s)", strings.Join(agent.ValidNames(), ", "))
	}

	specs := agent.All()
	if _, err := fmt.Fprintf(deps.Stdout, "%s:\n", prompt); err != nil {
		return agent.Spec{}, err
	}
	for i, spec := range specs {
		if _, err := fmt.Fprintf(deps.Stdout, "  %d) %-10s (%s) %s\n", i+1, spec.Name, spec.Kind, spec.Description); err != nil {
			return agent.Spec{}, err
		}
	}
	if _, err := fmt.Fprintf(deps.Stdout, "Choice [1-%d]: ", len(specs)); err != nil {
		return agent.Spec{}, err
	}

	reader := bufio.NewReader(deps.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return agent.Spec{}, fmt.Errorf("failed to read agent choice: %w", err)
	}
	choice := strings.TrimSpace(line)
	if idx, err := strconv.Atoi(choice); err == nil && idx >= 1 && idx <= len(specs) {
		return specs[idx-1], nil
	}
	return agent.Parse(choice)
}
