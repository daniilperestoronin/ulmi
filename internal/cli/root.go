package cli

import (
	"github.com/spf13/cobra"
)

// NewRootCmd creates the root cobra command for ulmi.
func NewRootCmd() *cobra.Command {
	var (
		modelFlag    string
		agentFlag    string
		sessionFlag  string
		continueFlag bool
		trustProject bool
	)

	cmd := &cobra.Command{
		Use:   "ulmi",
		Short: "Ulmi — terminal AI agent for coding",
		Long: `Ulmi (Universal Language Model Interface) is a terminal AI agent for development.
It provides an interactive TUI for working with LLM models,
capable of reading, analyzing, editing code, and executing commands.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
			return checkProjectTrust(trustProject)
		},
		// Running bare `ulmi` launches the interactive TUI.
		RunE: func(cmd *cobra.Command, _ []string) error {
			return launchTUI(cmd.Context(), launchOpts{
				model:        modelFlag,
				agent:        agentFlag,
				sessionID:    sessionFlag,
				continueFlag: continueFlag,
			})
		},
	}

	cmd.Flags().StringVarP(&modelFlag, "model", "m", "", "model to use (e.g. ollama/qwen3)")
	cmd.Flags().StringVar(&agentFlag, "agent", "build", "agent (build|plan|ask)")
	cmd.Flags().StringVar(&sessionFlag, "session", "", "session ID to resume")
	cmd.Flags().BoolVar(&continueFlag, "continue", false, "continue the most recent session")
	cmd.PersistentFlags().BoolVar(&trustProject, "trust-project", false,
		"trust project config, agents, and shell-capable custom commands for this invocation")

	cmd.AddCommand(newVersionCmd())
	cmd.AddCommand(newConfigCmd())
	cmd.AddCommand(newRunCmd())
	cmd.AddCommand(newTUICmd())
	cmd.AddCommand(newSessionCmd())
	cmd.AddCommand(newTasksCmd())
	cmd.AddCommand(newSnapshotCmd())
	cmd.AddCommand(newAgentCmd())
	cmd.AddCommand(newMCPCmd())

	return cmd
}
