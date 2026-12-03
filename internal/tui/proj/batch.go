package proj

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

// BatchArgs is the parsed /batch command line.
type BatchArgs struct {
	Agent      string
	Prompt     string
	Glob       string
	CSV        string
	Parallel   int
	Background bool
	Worktree   bool
	Grade      bool
}

// ParseBatchArgs parses `/batch <agent> [flags] <prompt>`.
func ParseBatchArgs(text string) BatchArgs {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "/")
	text = strings.TrimPrefix(strings.ToLower(text), "batch")
	text = strings.TrimSpace(text)
	if text == "" {
		return BatchArgs{}
	}

	parts := SplitBatchTokens(text)
	if len(parts) == 0 {
		return BatchArgs{}
	}

	var ba BatchArgs
	ba.Agent = parts[0]
	i := 1
	for i < len(parts) {
		switch parts[i] {
		case "--glob":
			if i+1 < len(parts) {
				ba.Glob = parts[i+1]
				i += 2
				continue
			}
		case "--csv":
			if i+1 < len(parts) {
				ba.CSV = parts[i+1]
				i += 2
				continue
			}
		case "--parallel":
			if i+1 < len(parts) {
				if _, err := fmt.Sscanf(parts[i+1], "%d", &ba.Parallel); err != nil {
					ba.Parallel = 4
				}
				i += 2
				continue
			}
		case "--background", "--bg":
			ba.Background = true
			i++
			continue
		case "--worktree":
			ba.Worktree = true
			i++
			continue
		case "--grade":
			ba.Grade = true
			i++
			continue
		}
		break
	}
	if i < len(parts) {
		ba.Prompt = strings.Join(parts[i:], " ")
	}
	return ba
}

// SplitBatchTokens splits a /batch argument string, honoring double quotes.
func SplitBatchTokens(s string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case (r == ' ' || r == '\t') && !inQuote:
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// TruncateBatch shortens s to limit runes and appends an ellipsis.
func TruncateBatch(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

// BatchSlashRows expands --csv / --glob into placeholder rows for ExpandBatch.
func BatchSlashRows(args BatchArgs) ([]map[string]string, error) {
	if args.CSV != "" {
		raw, err := os.ReadFile(args.CSV)
		if err != nil {
			return nil, fmt.Errorf("read csv: %w", err)
		}
		rows, err := task.ParseBatchCSV(string(raw))
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("csv %q has no data rows", args.CSV)
		}
		return rows, nil
	}
	if args.Glob != "" {
		matches, err := filepath.Glob(args.Glob)
		if err != nil {
			return nil, fmt.Errorf("invalid glob: %w", err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("no files matched %q", args.Glob)
		}
		rows := make([]map[string]string, 0, len(matches))
		for i, m := range matches {
			rows = append(rows, map[string]string{
				"file":  m,
				"path":  m,
				"index": strconv.Itoa(i + 1),
			})
		}
		return rows, nil
	}
	return []map[string]string{{"index": "1"}}, nil
}

// PlanBatch expands /batch args into child task requests.
func PlanBatch(args BatchArgs) ([]task.Request, error) {
	if args.Agent == "" || args.Prompt == "" {
		return nil, fmt.Errorf("usage")
	}
	rows, err := BatchSlashRows(args)
	if err != nil {
		return nil, err
	}
	base := task.Request{
		Prompt:      args.Prompt,
		Description: args.Agent,
		Agent:       args.Agent,
		Worktree:    args.Worktree,
		Grade:       args.Grade,
	}
	return task.ExpandBatch(base, task.BatchSpec{
		Template: args.Prompt,
		Items:    rows,
	})
}

// BatchUsageError is the /batch usage line.
const BatchUsageError = "Usage: /batch <agent> [--glob PATTERN|--csv FILE] [--parallel N] [--background] <prompt>"

const defaultBatchParallel = 4

// EnqueueBatch creates a parent shell job and enqueues one child per request.
func EnqueueBatch(ctx context.Context, mgr *taskmgr.Manager, sessID string, args BatchArgs, children []task.Request) (parentID string, childIDs []string, prevThreads int, err error) {
	parallel := args.Parallel
	if parallel <= 0 {
		parallel = mgr.MaxThreads()
	}
	if parallel <= 0 {
		parallel = defaultBatchParallel
	}
	parent, err := mgr.CreateShellParent(ctx, taskmgr.RunRequest{
		Description: fmt.Sprintf("batch/%s (%d)", args.Agent, len(children)),
		Agent:       args.Agent,
		Prompt:      args.Prompt,
		ParentID:    sessID,
	})
	if err != nil {
		return "", nil, 0, fmt.Errorf("batch parent: %w", err)
	}
	prevThreads = mgr.MaxThreads()
	mgr.SetMaxThreads(parallel)
	for _, c := range children {
		job, enqErr := mgr.Enqueue(taskmgr.WithJobID(ctx, parent.ID), taskmgr.RunRequest{
			Description: c.Description,
			Agent:       c.Agent,
			Prompt:      c.Prompt,
			Background:  true,
			Worktree:    c.Worktree,
			Grade:       c.Grade,
			ParentID:    sessID,
			ParentJobID: parent.ID,
			Depth:       1,
		})
		if enqErr != nil {
			mgr.SetMaxThreads(prevThreads)
			return "", nil, prevThreads, fmt.Errorf("batch child: %w", enqErr)
		}
		childIDs = append(childIDs, job.ID)
	}
	return parent.ID, childIDs, prevThreads, nil
}

// StartBatch plans, enqueues, and optionally waits for a /batch run.
func StartBatch(ctx context.Context, mgr *taskmgr.Manager, sessID string, args BatchArgs) (notice string, cmd tea.Cmd, err error) {
	children, err := PlanBatch(args)
	if err != nil {
		return "", nil, err
	}
	parentID, childIDs, prevThreads, err := EnqueueBatch(ctx, mgr, sessID, args, children)
	if err != nil {
		return "", nil, err
	}
	notice = BatchStartedNotice(args.Agent, parentID, len(childIDs))
	if args.Background {
		mgr.SetMaxThreads(prevThreads)
		return notice, nil, nil
	}
	n := len(childIDs)
	return notice, func() tea.Msg {
		waitErr := mgr.WaitAll(ctx, childIDs)
		mgr.SetMaxThreads(prevThreads)
		return BatchDoneMsg{Summary: BatchWaitSummary(mgr, parentID, n, waitErr)}
	}, nil
}

// BatchStartedNotice is the chat line after /batch enqueue.
func BatchStartedNotice(agent, parentID string, n int) string {
	return fmt.Sprintf("▶ Batch %s · %d workers under %s · /tasks", agent, n, ShortID(parentID))
}

// BatchWaitSummary is the /batch foreground wait result.
func BatchWaitSummary(mgr *taskmgr.Manager, parentID string, n int, waitErr error) string {
	if waitErr != nil {
		return fmt.Sprintf("batch wait: %v", waitErr)
	}
	summary := taskmgr.FormatChildrenSummary(mgr.List(), parentID)
	if summary == "" {
		return fmt.Sprintf("batch %s finished (%d workers)", ShortID(parentID), n)
	}
	return summary
}
