package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// newTasksCmd registers `ulmi tasks`.
func newTasksCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tasks",
		Short: "List and export sub-agent jobs",
	}
	cmd.AddCommand(newTasksListCmd())
	cmd.AddCommand(newTasksExportCmd())
	return cmd
}

func newTasksListCmd() *cobra.Command { //nolint:funlen // cobra flags and table/json output
	var (
		jsonFlag    bool
		sessionFlag string
		limitFlag   int
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List persisted sub-agent jobs",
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

			stStore := session.AsSubtaskStore(store)
			if stStore == nil {
				return fmt.Errorf("subtask listing requires sqlite session store")
			}

			var items []*session.Subtask
			if sessionFlag != "" {
				items, err = stStore.ListSubtasks(cmd.Context(), sessionFlag)
			} else {
				items, err = stStore.ListAllSubtasks(cmd.Context())
			}
			if err != nil {
				return fmt.Errorf("list subtasks: %w", err)
			}
			if limitFlag > 0 && len(items) > limitFlag {
				items = items[:limitFlag]
			}

			type row struct {
				ID          string    `json:"id"`
				Agent       string    `json:"agent"`
				Status      string    `json:"status"`
				ParentID    string    `json:"parent_id"`
				Description string    `json:"description"`
				StartedAt   time.Time `json:"started_at"`
				FinishedAt  time.Time `json:"finished_at,omitempty"`
			}
			out := make([]row, 0, len(items))
			for _, st := range items {
				if st == nil {
					continue
				}
				out = append(out, row{
					ID: st.ID, Agent: st.Agent, Status: st.Status,
					ParentID: st.ParentID, Description: st.Description,
					StartedAt: st.StartedAt, FinishedAt: st.FinishedAt,
				})
			}

			if jsonFlag {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(out)
			}

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			_, _ = fmt.Fprintln(tw, "ID\tAGENT\tSTATUS\tPARENT\tDESCRIPTION")
			for _, r := range out {
				id := r.ID
				if len(id) > 8 {
					id = id[:8]
				}
				parent := r.ParentID
				if len(parent) > 8 {
					parent = parent[:8]
				}
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
					id, r.Agent, r.Status, parent, truncate(r.Description, 40))
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVar(&jsonFlag, "json", false, "output JSON")
	cmd.Flags().StringVar(&sessionFlag, "session", "", "filter by parent session ID")
	cmd.Flags().IntVar(&limitFlag, "limit", 100, "maximum rows to display")
	return cmd
}

func newTasksExportCmd() *cobra.Command {
	var (
		formatFlag string
		outFlag    string
	)
	cmd := &cobra.Command{
		Use:   "export <id>",
		Short: "Export a sub-agent transcript",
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

			stStore := session.AsSubtaskStore(store)
			if stStore == nil {
				return fmt.Errorf("subtask export requires sqlite session store")
			}

			st, err := resolveSubtask(cmd.Context(), stStore, id)
			if err != nil {
				return err
			}

			var data []byte
			switch formatFlag {
			case "json":
				data, err = session.ExportSubtaskJSON(st)
				if err != nil {
					return err
				}
			default:
				data = session.ExportSubtaskMarkdown(st)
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
	return cmd
}

func resolveSubtask(ctx context.Context, store session.SubtaskStore, prefix string) (*session.Subtask, error) {
	prefix = strings.TrimSpace(prefix)
	st, err := store.LoadSubtask(ctx, prefix)
	if err == nil {
		return st, nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, err
	}
	all, err := store.ListAllSubtasks(ctx)
	if err != nil {
		return nil, fmt.Errorf("list subtasks: %w", err)
	}
	lower := strings.ToLower(prefix)
	var matches []*session.Subtask
	for _, st := range all {
		if st == nil {
			continue
		}
		id := strings.ToLower(st.ID)
		if id == lower || (len(prefix) >= 4 && strings.HasPrefix(id, lower)) {
			matches = append(matches, st)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("subtask %q not found", prefix)
	}
	if len(matches) > 1 {
		return nil, fmt.Errorf("ambiguous subtask id %q (%d matches)", prefix, len(matches))
	}
	return matches[0], nil
}
