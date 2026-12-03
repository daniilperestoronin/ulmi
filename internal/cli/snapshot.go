package cli

import (
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
)

// newSnapshotCmd returns the "ulmi snapshot" subcommand tree.
func newSnapshotCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "snapshot",
		Short: "Manage file mutation snapshots (undo/redo history)",
	}
	cmd.AddCommand(newSnapshotListCmd())
	return cmd
}

func newSnapshotListCmd() *cobra.Command {
	var (
		sessionID string
		limit     int
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List snapshot history for a session",
		Long:  "Print the file-mutation snapshot journal for the given session in reverse-chronological order.",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runSnapshotList(sessionID, limit)
		},
	}
	cmd.Flags().StringVar(&sessionID, "session", "startup", "session ID to inspect")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of entries to display (0 = all)")
	return cmd
}

func runSnapshotList(sessionID string, limit int) error {
	cfg, warns, err := config.Load(config.LoadOptions{})
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	for _, w := range warns {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}

	cwd, _ := os.Getwd()
	mgr, err := snapshotOpener(cfg.Snapshots)(sessionID, cwd)
	if err != nil {
		return fmt.Errorf("open snapshot store: %w", err)
	}
	defer func() { _ = mgr.Close() }() // snapshot store; close error is not actionable after History

	entries, err := mgr.History(snapshot.ListOptions{Limit: limit})
	if err != nil {
		return fmt.Errorf("read history: %w", err)
	}

	if len(entries) == 0 {
		fmt.Println("No snapshot entries found for session", sessionID)
		return nil
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "SEQ\tTIME\tOP\tPATH")
	for _, e := range entries {
		_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n",
			e.Seq,
			e.Timestamp.Local().Format(time.DateTime),
			e.Op,
			e.Path,
		)
	}
	return tw.Flush()
}
