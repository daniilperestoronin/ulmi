package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// newSessionCmd registers the `ulmi session` sub-commands.
func newSessionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "session",
		Short: "Manage saved sessions",
	}
	cmd.AddCommand(newSessionListCmd())
	cmd.AddCommand(newSessionExportCmd())
	cmd.AddCommand(newSessionDeleteCmd())
	return cmd
}

// newSessionListCmd implements `ulmi session list`.
func newSessionListCmd() *cobra.Command {
	var (
		searchFlag string
		limitFlag  int
		jsonFlag   bool
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List saved sessions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, _, err := config.Load(config.LoadOptions{})
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			store, err := session.OpenContext(cmd.Context(), cfg.Sessions)
			if err != nil {
				return fmt.Errorf("open store: %w", err)
			}
			defer func() { _ = store.Close() }() // local sqlite; close error is not actionable after command I/O

			sessions, err := store.List(cmd.Context(), session.ListOptions{
				Limit:  limitFlag,
				Search: searchFlag,
			})
			if err != nil {
				return fmt.Errorf("list: %w", err)
			}

			if jsonFlag {
				if sessions == nil {
					sessions = []*session.Session{}
				}
				return json.NewEncoder(cmd.OutOrStdout()).Encode(sessions)
			}

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			_, _ = fmt.Fprintln(tw, "ID\tTITLE\tMODEL\tMSGS\tUPDATED")
			for _, s := range sessions {
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\n",
					s.ID, truncate(s.Title, 40),
					s.Model, s.MessageCount(),
					s.UpdatedAt.Format("2006-01-02 15:04"),
				)
			}
			return tw.Flush()
		},
	}

	cmd.Flags().StringVar(&searchFlag, "search", "", "filter by title substring")
	cmd.Flags().IntVar(&limitFlag, "limit", 50, "maximum number of sessions to display")
	cmd.Flags().BoolVar(&jsonFlag, "json", false, "output raw JSON")
	return cmd
}

// newSessionExportCmd implements `ulmi session export <id>`.
func newSessionExportCmd() *cobra.Command {
	var (
		formatFlag  string
		outFlag     string
		subtaskFlag string
	)

	cmd := &cobra.Command{
		Use:   "export [session-id]",
		Short: "Export a session (or --subtask) to JSON or Markdown",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(config.LoadOptions{})
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			store, err := session.OpenContext(cmd.Context(), cfg.Sessions)
			if err != nil {
				return fmt.Errorf("open store: %w", err)
			}
			defer func() { _ = store.Close() }() // local sqlite; close error is not actionable after command I/O

			var data []byte
			if subtaskFlag != "" {
				stStore := session.AsSubtaskStore(store)
				if stStore == nil {
					return fmt.Errorf("subtask export requires sqlite session store")
				}
				st, err := resolveSubtask(cmd.Context(), stStore, subtaskFlag)
				if err != nil {
					return err
				}
				switch formatFlag {
				case "json":
					data, err = session.ExportSubtaskJSON(st)
				default:
					data = session.ExportSubtaskMarkdown(st)
				}
				if err != nil {
					return err
				}
			} else {
				if len(args) == 0 {
					return fmt.Errorf("session id required (or pass --subtask)")
				}
				id := args[0]
				sess, err := store.Load(cmd.Context(), id)
				if err != nil {
					return fmt.Errorf("load session %q: %w", id, err)
				}
				switch formatFlag {
				case "json":
					data, err = session.ExportJSON(sess)
				default:
					data = session.ExportMarkdown(sess)
				}
				if err != nil {
					return err
				}
			}

			if outFlag == "" || outFlag == "-" {
				_, err = cmd.OutOrStdout().Write(data)
				return err
			}
			return os.WriteFile(outFlag, data, 0o644)
		},
	}

	cmd.Flags().StringVar(&formatFlag, "format", "markdown", "output format: markdown or json")
	cmd.Flags().StringVarP(&outFlag, "output", "o", "-", "output file path (- for stdout)")
	cmd.Flags().StringVar(&subtaskFlag, "subtask", "", "export a sub-agent job ID instead of the session")
	return cmd
}

// newSessionDeleteCmd implements `ulmi session delete <id>`.
func newSessionDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a saved session",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			cfg, _, err := config.Load(config.LoadOptions{})
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}
			store, err := session.OpenContext(cmd.Context(), cfg.Sessions)
			if err != nil {
				return fmt.Errorf("open store: %w", err)
			}
			defer func() { _ = store.Close() }() // local sqlite; close error is not actionable after command I/O

			if err := store.Delete(cmd.Context(), id); err != nil {
				return fmt.Errorf("delete %q: %w", id, err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted session %s\n", id)
			return nil
		},
	}
}

// truncate shortens s to at most maxLen runes, appending "…" if needed.
func truncate(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}
