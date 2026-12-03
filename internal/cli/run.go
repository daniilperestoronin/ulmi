package cli

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

type runOptions struct {
	model           string
	format          string
	sessionID       string
	continueSession bool
	agent           string
}

func newRunCmd() *cobra.Command {
	var opts runOptions
	cmd := &cobra.Command{
		Use:   "run <prompt>",
		Short: "Run an agent with tools without an interactive terminal",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.format != "" && opts.format != "text" && opts.format != "json" {
				return fmt.Errorf("unknown output format %q: use text or json", opts.format)
			}
			return runAgentCommand(cmd, strings.Join(args, " "), opts)
		},
	}
	cmd.Flags().StringVarP(&opts.model, "model", "m", "", "model to use (e.g. ollama/qwen3)")
	cmd.Flags().StringVar(&opts.format, "format", "text", "output format: text or json")
	cmd.Flags().StringVar(&opts.sessionID, "session", "", "session ID to continue")
	cmd.Flags().BoolVar(&opts.continueSession, "continue", false, "continue the last session")
	cmd.Flags().StringVar(&opts.agent, "agent", "", "agent to use (new sessions default to build)")
	cmd.MarkFlagsMutuallyExclusive("session", "continue")
	return cmd
}

func runAgentCommand(cmd *cobra.Command, prompt string, opts runOptions) error {
	ctx := cmd.Context()
	created, path, err := config.EnsureGlobalConfig()
	if err != nil {
		return fmt.Errorf("ensure global config: %w", err)
	}
	if created {
		slog.InfoContext(ctx, "created default global config", "path", path)
	}
	cfg, warns, err := config.Load(config.LoadOptions{})
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	logCloser, err := logger.Setup(cfg.Logging)
	if err != nil {
		slog.WarnContext(ctx, "logger setup", "err", err)
	}
	defer logger.Close(logCloser)
	for _, w := range warns {
		slog.WarnContext(ctx, w)
	}
	store, err := session.OpenContext(ctx, cfg.Sessions)
	if err != nil {
		return fmt.Errorf("open sessions: %w", err)
	}
	runErr := runStoredAgent(cmd, cfg, store, prompt, opts)
	closeErr := store.Close()
	if closeErr != nil {
		closeErr = fmt.Errorf("close sessions: %w", closeErr)
	}
	return errors.Join(runErr, closeErr)
}
