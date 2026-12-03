package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/agent"
)

// newAgentCmd returns the "ulmi agent" parent command.
func newAgentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Manage agents",
		Long:  "List built-in and user-defined agents, or interactively create a new one.",
	}
	cmd.AddCommand(newAgentListCmd())
	cmd.AddCommand(newAgentCreateCmd())
	return cmd
}

// ── ulmi agent list ─────────────────────────────────────────────────────────

func newAgentListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all available agents",
		RunE:  runAgentList,
	}
}

func runAgentList(cmd *cobra.Command, _ []string) error {
	reg := agent.NewRegistry()

	// Load user-defined agents from the standard directories.
	userDefs, warns := agent.LoadUserAgents()
	for _, w := range warns {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}
	reg.RegisterAll(userDefs)

	defs := reg.All()
	if len(defs) == 0 {
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No agents found.")
		return nil
	}

	w := cmd.OutOrStdout()
	_, _ = fmt.Fprintln(w, "Available agents:")
	_, _ = fmt.Fprintln(w)

	for _, d := range defs {
		source := fmt.Sprintf("[%s]", shortenPath(d.Source))
		if d.Source == "builtin" {
			source = "[builtin]"
		}
		_, _ = fmt.Fprintf(w, "  %-20s  %s\n", d.Name, source)
		if d.Description != "" {
			_, _ = fmt.Fprintf(w, "  %-20s  %s\n", "", d.Description)
		}
		if d.Model != "" {
			_, _ = fmt.Fprintf(w, "  %-20s  model: %s\n", "", d.Model)
		} else if d.ModelGroup != "" {
			_, _ = fmt.Fprintf(w, "  %-20s  model_group: %s\n", "", d.ModelGroup)
		}
		tools := "all"
		if len(d.AllowedTools) > 0 {
			tools = strings.Join(d.AllowedTools, ", ")
		}
		_, _ = fmt.Fprintf(w, "  %-20s  tools: %s\n", "", tools)
		_, _ = fmt.Fprintln(w)
	}
	return nil
}

// shortenPath replaces the home directory with "~" for readability.
func shortenPath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") {
		return "~/" + rel
	}
	return p
}

// ── ulmi agent create ───────────────────────────────────────────────────────

func newAgentCreateCmd() *cobra.Command {
	var (
		nameFlag        string
		descriptionFlag string
		dirFlag         string
		forceFlag       bool
	)

	cmd := &cobra.Command{
		Use:   "create [--name NAME] [--description DESC]",
		Short: "Create a new user-defined agent",
		Long: `Create a new agent markdown file in .ulmi/agents/.

If --name is not provided, you are prompted interactively.
The generated file can be edited to customise the system prompt and settings.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runAgentCreate(cmd, nameFlag, descriptionFlag, dirFlag, forceFlag)
		},
	}

	cmd.Flags().StringVar(&nameFlag, "name", "", "agent name (e.g. go-expert)")
	cmd.Flags().StringVar(&descriptionFlag, "description", "", "short description")
	cmd.Flags().StringVar(&dirFlag, "dir", ".ulmi/agents", "directory to write the agent file")
	cmd.Flags().BoolVar(&forceFlag, "force", false, "overwrite existing file")

	return cmd
}

func runAgentCreate(cmd *cobra.Command, name, description, dir string, force bool) error {
	out := cmd.OutOrStdout()
	scanner := bufio.NewScanner(cmd.InOrStdin())

	// Prompt for name if not provided.
	if name == "" {
		_, _ = fmt.Fprint(out, "Agent name (e.g. go-expert): ")
		if !scanner.Scan() {
			return fmt.Errorf("no input")
		}
		name = strings.TrimSpace(scanner.Text())
		if name == "" {
			return fmt.Errorf("name is required")
		}
	}

	// Prompt for description if not provided.
	if description == "" {
		_, _ = fmt.Fprint(out, "Description (optional): ")
		if scanner.Scan() {
			description = strings.TrimSpace(scanner.Text())
		}
	}

	// Ensure the target directory exists.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	filename := name + ".md"
	path := filepath.Join(dir, filename)

	if !force {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("file %s already exists (use --force to overwrite)", path)
		}
	}

	content := agent.AgentFileTemplate(name, description)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	_, _ = fmt.Fprintf(out, "Created %s\n", path)
	_, _ = fmt.Fprintf(out, "\nEdit the file to customise your agent, then use it with:\n")
	_, _ = fmt.Fprintf(out, "  ulmi --agent %s\n", name)

	return nil
}
