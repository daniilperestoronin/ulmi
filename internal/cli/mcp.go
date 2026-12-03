package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/daniilperestoronin/ulmi/internal/config"
	mcppkg "github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// newMCPCmd returns the "ulmi mcp" parent command.
func newMCPCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Manage MCP (Model Context Protocol) servers",
		Long:  "List connected MCP servers and their tools, or add a new server to the configuration.",
	}
	cmd.AddCommand(newMCPListCmd())
	cmd.AddCommand(newMCPAddCmd())
	cmd.AddCommand(newMCPRemoveCmd())
	cmd.AddCommand(newMCPGetCmd())
	return cmd
}

// ── ulmi mcp list ───────────────────────────────────────────────────────────

func newMCPListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured MCP servers and their tools",
		RunE:  runMCPList,
	}
}

func runMCPList(cmd *cobra.Command, _ []string) error {
	cfg, warns, err := config.Load(config.LoadOptions{})
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	for _, w := range warns {
		_, _ = fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}

	if len(cfg.MCP) == 0 {
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No MCP servers configured.")
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "\nAdd a server with:  ulmi mcp add")
		return nil
	}

	w := cmd.OutOrStdout()
	// cobra.Context is set by ExecuteContext; nil only if RunE is invoked
	// without Execute. Do not use Background on the happy path.
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	reg := tool.NewRegistry()
	mgr := mcppkg.NewManager(reg)
	mgr.Connect(ctx, cfg.MCP)
	defer mgr.Close(ctx)

	_, _ = fmt.Fprintln(w, "MCP Servers:")
	_, _ = fmt.Fprintln(w)

	for _, state := range mgr.States() {
		var indicator string
		switch state.Status {
		case mcppkg.StatusConnected:
			indicator = "✓"
		case mcppkg.StatusError:
			indicator = "✗"
		case mcppkg.StatusDisabled:
			indicator = "○"
		default:
			indicator = "—"
		}

		sc := cfg.MCP[state.Name]
		transport := sc.Type
		if transport == "" {
			transport = "local"
		}

		toolCount := "—"
		if len(state.Tools) > 0 {
			toolCount = fmt.Sprintf("%d tools", len(state.Tools))
		}

		_, _ = fmt.Fprintf(w, "  %s %-20s %-14s %-10s %s\n",
			indicator, state.Name, transport, toolCount, state.Status)

		if sc.URL != "" {
			_, _ = fmt.Fprintf(w, "    %s\n", sc.URL)
		}
		if len(sc.Command) > 0 {
			_, _ = fmt.Fprintf(w, "    %s\n", strings.Join(sc.Command, " "))
		}
		if state.Error != nil {
			_, _ = fmt.Fprintf(w, "    error: %v\n", state.Error)
		}
		_, _ = fmt.Fprintln(w)
	}

	return nil
}

// ── ulmi mcp add ────────────────────────────────────────────────────────────

func newMCPAddCmd() *cobra.Command {
	var (
		nameFlag       string
		typeFlag       string
		commandFlag    []string
		urlFlag        string
		enabledFlag    bool
		allowToolsFlag []string
		blockToolsFlag []string
	)

	cmd := &cobra.Command{
		Use:   "add [--name NAME] [--type TYPE] [--command CMD...] [--url URL]",
		Short: "Add an MCP server to the project configuration",
		Long: `Add a new MCP server entry to ulmi.yaml (project config).

For a local (stdio) server:
  ulmi mcp add --name github --command npx -y @modelcontextprotocol/server-github

For a remote (HTTP) server:
  ulmi mcp add --name myserver --type remote --url https://mcp.example.com

Tool filtering:
  ulmi mcp add --name github --command ... --allow-tools read_file,write_file
  ulmi mcp add --name github --command ... --block-tools dangerous_tool`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runMCPAdd(cmd, mcpAddOpts{
				Name:       nameFlag,
				ServerType: typeFlag,
				Command:    commandFlag,
				URL:        urlFlag,
				Enabled:    enabledFlag,
				AllowTools: allowToolsFlag,
				BlockTools: blockToolsFlag,
			})
		},
	}

	cmd.Flags().StringVar(&nameFlag, "name", "", "server name (required)")
	cmd.Flags().StringVar(&typeFlag, "type", "local", "transport type: local (stdio) or remote (http)")
	cmd.Flags().StringArrayVar(&commandFlag, "command", nil, "command to launch the server (for local type)")
	cmd.Flags().StringVar(&urlFlag, "url", "", "server URL (for remote type)")
	cmd.Flags().BoolVar(&enabledFlag, "enabled", true, "enable the server immediately")
	cmd.Flags().StringSliceVar(&allowToolsFlag, "allow-tools", nil, "only enable these tools (comma-separated)")
	cmd.Flags().StringSliceVar(&blockToolsFlag, "block-tools", nil, "disable these tools (comma-separated)")

	return cmd
}

// ── ulmi mcp remove ─────────────────────────────────────────────────────────

func newMCPRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove an MCP server from the project configuration",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMCPRemove(cmd, args[0])
		},
	}
}

func runMCPRemove(cmd *cobra.Command, name string) error {
	cfgPath := "ulmi.yaml"
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", cfgPath, err)
	}

	var cfg config.Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("parse %s: %w", cfgPath, err)
	}

	if cfg.MCP == nil {
		return fmt.Errorf("no mcp servers configured in %q", cfgPath)
	}
	if _, exists := cfg.MCP[name]; !exists {
		return fmt.Errorf("mcp server %q not found in %q", name, cfgPath)
	}

	delete(cfg.MCP, name)

	out, err := yaml.Marshal(&cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(cfgPath, out, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", cfgPath, err)
	}

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Removed MCP server %q from %s\n", name, cfgPath)
	return nil
}

// ── ulmi mcp get ────────────────────────────────────────────────────────────

func newMCPGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Show details of a configured MCP server",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMCPGet(cmd, args[0])
		},
	}
}

func runMCPGet(cmd *cobra.Command, name string) error { //nolint:cyclop // CLI output branches per MCP server state
	cfg, warns, err := config.Load(config.LoadOptions{})
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	for _, w := range warns {
		_, _ = fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}

	sc, exists := cfg.MCP[name]
	if !exists {
		return fmt.Errorf("mcp server %q not found", name)
	}

	w := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(w, "Name:      %s\n", name)
	_, _ = fmt.Fprintf(w, "Type:      %s\n", sc.Type)
	_, _ = fmt.Fprintf(w, "Enabled:   %v\n", sc.Enabled)
	if sc.URL != "" {
		_, _ = fmt.Fprintf(w, "URL:       %s\n", sc.URL)
	}
	if len(sc.Command) > 0 {
		_, _ = fmt.Fprintf(w, "Command:   %s\n", strings.Join(sc.Command, " "))
	}
	if len(sc.Headers) > 0 {
		_, _ = fmt.Fprintf(w, "Headers:\n")
		for k, v := range sc.Headers {
			_, _ = fmt.Fprintf(w, "  %s: %s\n", k, v)
		}
	}
	if len(sc.Environment) > 0 {
		_, _ = fmt.Fprintf(w, "Environment:\n")
		for k, v := range sc.Environment {
			_, _ = fmt.Fprintf(w, "  %s=%s\n", k, v)
		}
	}

	// Connect to show tools if enabled.
	if sc.Enabled {
		// cobra.Context is set by ExecuteContext; nil only if RunE is invoked
		// without Execute. Do not use Background on the happy path.
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		reg := tool.NewRegistry()
		mgr := mcppkg.NewManager(reg)
		mgr.Connect(ctx, map[string]config.MCPServerConfig{name: sc})
		defer mgr.Close(ctx)

		state := mgr.State(name)
		if state != nil {
			_, _ = fmt.Fprintf(w, "Status:    %s\n", state.Status)
			if state.Error != nil {
				_, _ = fmt.Fprintf(w, "Error:     %v\n", state.Error)
			}
			if len(state.Tools) > 0 {
				_, _ = fmt.Fprintf(w, "Tools (%d):\n", len(state.Tools))
				for _, t := range state.Tools {
					desc := t.Description
					if len(desc) > 60 {
						desc = desc[:57] + "..."
					}
					_, _ = fmt.Fprintf(w, "  - %-24s %s\n", t.Name, desc)
				}
			}
			if len(state.Resources) > 0 {
				_, _ = fmt.Fprintf(w, "Resources (%d):\n", len(state.Resources))
				for _, r := range state.Resources {
					_, _ = fmt.Fprintf(w, "  - %-24s %s\n", r.Name, r.URI)
				}
			}
			if len(state.Prompts) > 0 {
				_, _ = fmt.Fprintf(w, "Prompts (%d):\n", len(state.Prompts))
				for _, p := range state.Prompts {
					_, _ = fmt.Fprintf(w, "  - %-24s %s\n", p.Name, p.Description)
				}
			}
		}
	}

	return nil
}

type mcpAddOpts struct {
	Name       string
	ServerType string
	Command    []string
	URL        string
	Enabled    bool
	AllowTools []string
	BlockTools []string
}

func runMCPAdd(cmd *cobra.Command, opts mcpAddOpts) error {
	out := cmd.OutOrStdout()
	scanner := bufio.NewScanner(cmd.InOrStdin())

	name := opts.Name
	// Prompt for name if not provided.
	if name == "" {
		_, _ = fmt.Fprint(out, "Server name (e.g. github): ")
		if scanner.Scan() {
			name = strings.TrimSpace(scanner.Text())
		}
		if name == "" {
			return fmt.Errorf("name is required")
		}
	}

	// Validate inputs.
	if opts.ServerType == "remote" && opts.URL == "" {
		return fmt.Errorf("--url is required for remote (HTTP) servers")
	}
	if opts.ServerType == "local" && len(opts.Command) == 0 {
		return fmt.Errorf("--command is required for local (stdio) servers")
	}
	if len(opts.AllowTools) > 0 && len(opts.BlockTools) > 0 {
		return fmt.Errorf("--allow-tools and --block-tools are mutually exclusive")
	}

	// Load current project config (ulmi.yaml in cwd) or start fresh.
	cfgPath := "ulmi.yaml"
	data, err := os.ReadFile(cfgPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read %s: %w", cfgPath, err)
	}

	var cfg config.Config
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("parse %s: %w", cfgPath, err)
		}
	}

	if cfg.MCP == nil {
		cfg.MCP = make(map[string]config.MCPServerConfig)
	}

	cfg.MCP[name] = config.MCPServerConfig{
		Type:       opts.ServerType,
		Command:    opts.Command,
		URL:        opts.URL,
		Enabled:    opts.Enabled,
		AllowTools: opts.AllowTools,
		BlockTools: opts.BlockTools,
	}

	out2, err := yaml.Marshal(&cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(cfgPath, out2, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", cfgPath, err)
	}

	_, _ = fmt.Fprintf(out, "Added MCP server %q to %s\n", name, cfgPath)
	if len(opts.AllowTools) > 0 {
		_, _ = fmt.Fprintf(out, "  allow_tools: %v\n", opts.AllowTools)
	}
	if len(opts.BlockTools) > 0 {
		_, _ = fmt.Fprintf(out, "  block_tools: %v\n", opts.BlockTools)
	}
	_, _ = fmt.Fprintf(out, "\nTo verify the connection:  ulmi mcp list\n")
	return nil
}
