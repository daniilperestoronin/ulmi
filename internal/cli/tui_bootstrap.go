package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/customcmd"
	"github.com/daniilperestoronin/ulmi/internal/lsp"
	"github.com/daniilperestoronin/ulmi/internal/mention"
	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui"
)

// writeExitDump writes the optional chat transcript and always writes a resume
// hint after the TUI has left the alternate screen.
func writeExitDump(w io.Writer, tuiCfg config.TUIConfig, finalModel tea.Model) {
	app, ok := finalModel.(tui.App)
	if !ok {
		return
	}
	dump := tui.CollectExitDump(app)
	if tuiCfg.IsPrintHistoryOnExit() && dump.Transcript != "" {
		_, _ = fmt.Fprint(w, dump.Transcript)
		if !strings.HasSuffix(dump.Transcript, "\n") {
			_, _ = fmt.Fprintln(w)
		}
	}
	printResumeHint(w, dump.SessionID)
}

// FormatResumeHint returns the shell command users can run to resume.
func FormatResumeHint(sessionID string) string {
	if sessionID != "" {
		return "ulmi --session " + sessionID
	}
	return "ulmi --continue"
}

func printResumeHint(w io.Writer, sessionID string) {
	_, _ = fmt.Fprintf(w, "\n# To resume this session, run:\n%s\n", FormatResumeHint(sessionID))
}

// buildAgentRegistry creates an agent.Registry populated from the standard
// search directories.  When the user has defined their own agents the built-in
// agents are omitted; otherwise the registry falls back to built-ins only.
// Warnings are printed to stderr; errors loading individual files are non-fatal.
func buildAgentRegistry(ctx context.Context) *agent.Registry {
	userDefs, warns := agent.LoadUserAgents()
	for _, w := range warns {
		slog.WarnContext(ctx, w)
	}
	var reg *agent.Registry
	if len(userDefs) > 0 {
		reg = agent.NewEmptyRegistry()
	} else {
		reg = agent.NewRegistry()
	}
	reg.RegisterAll(userDefs)
	return reg
}

// maybeStartLSP checks ULMI_EXPERIMENTAL_LSP and, when set, auto-detects
// the LSP server for the workspace and registers LSP tools in reg.
// Returns the Manager (to be closed on exit) or nil when LSP is disabled.
func maybeStartLSP(ctx context.Context, rootDir string, reg *tool.Registry) *lsp.Manager {
	if os.Getenv("ULMI_EXPERIMENTAL_LSP") != "1" && os.Getenv("ULMI_EXPERIMENTAL_LSP") != "true" {
		return nil
	}

	files, err := lsp.ScanFiles(rootDir, 3)
	if err != nil {
		slog.WarnContext(ctx, "lsp: scan workspace failed", "err", err)
		return nil
	}

	mgr, ok := lsp.AutoManager(rootDir, files)
	if !ok {
		slog.WarnContext(ctx, "lsp: no LSP server found for workspace; skipping")
		return nil
	}

	lspTools := lsp.Tools(mgr)
	for _, t := range lspTools {
		reg.Register(t)
	}
	slog.InfoContext(ctx, "lsp: tools registered", "count", len(lspTools))
	return mgr
}

// buildMentionSupport constructs the file index and mention resolver used for
// @-mention autocomplete.  The index is populated in a background goroutine so
// startup is not blocked.  ctx should be the TUI lifetime context so Build
// stops on quit.  Both return values are nil on error (feature degrades
// gracefully).
func buildMentionSupport(ctx context.Context, root string, cfg config.MentionsConfig) (*index.Index, *mention.Resolver) {
	idx := index.New(root)
	go func() {
		if err := idx.Build(ctx); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return
			}
			slog.WarnContext(ctx, "@mention file index build failed", "err", err)
		}
	}()

	var opts []mention.ResolverOption
	if cfg.MaxFileSize > 0 {
		opts = append(opts, mention.WithMaxFileSize(cfg.MaxFileSize))
	}
	resolver := mention.NewResolver(root, opts...)

	return idx, resolver
}

// loadSkills loads all user skills and returns names of glob-matched skills.
func loadSkills(ctx context.Context, root string) (all []skill.Skill, globMatched []string) {
	all, warns := skill.LoadUserSkills(root)
	for _, w := range warns {
		slog.WarnContext(ctx, w)
	}
	if len(all) == 0 {
		return nil, nil
	}

	files, err := skill.ScanWorkspace(root, 5)
	if err != nil {
		slog.WarnContext(ctx, "skill workspace scan failed", "err", err)
	}

	matched := skill.Match(all, files)
	names := make([]string, len(matched))
	for i, s := range matched {
		names[i] = s.Name
	}
	return all, names
}

// loadCustomCommands discovers user-defined slash commands and returns a
// registry. It does not mutate the process-wide slash global.
func loadCustomCommands(ctx context.Context, cwd string) *slash.Registry {
	cmds, warns := customcmd.LoadUserCommands(cwd)
	reg := slash.NewRegistry(cmds)
	reg.SetLoadWarnings(warns)
	for _, w := range warns {
		slog.WarnContext(ctx, w)
	}
	for _, name := range reg.Conflicts() {
		slog.WarnContext(ctx, "custom slash command skipped: name conflicts with built-in", "command", name)
	}
	if len(cmds) > 0 {
		slog.InfoContext(ctx, "custom slash commands loaded", "count", len(cmds))
	}
	return reg
}
