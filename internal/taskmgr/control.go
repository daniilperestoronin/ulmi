package taskmgr

import (
	"context"
	"fmt"
	"strings"
)

// CancelFramePrefix marks a graceful-cancel user message injected into Engine.Send.
const CancelFramePrefix = "<cancel>"

// DefaultCancelGrace is how long a graceful cancel may wait before hard Abort.
const DefaultCancelGrace = 45 // seconds — used by Manager timer

type graceCancelKey struct{}

// WithGraceCancel attaches a per-job graceful-cancel channel to ctx.
func WithGraceCancel(ctx context.Context, ch <-chan string) context.Context {
	if ch == nil {
		return ctx
	}
	return context.WithValue(ctx, graceCancelKey{}, ch)
}

// TryGraceCancel non-blockingly reads one pending graceful-cancel reason.
func TryGraceCancel(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	ch, _ := ctx.Value(graceCancelKey{}).(<-chan string)
	if ch == nil {
		return "", false
	}
	select {
	case reason, ok := <-ch:
		if !ok {
			return "", false
		}
		return reason, true
	default:
		return "", false
	}
}

// FormatCancelFrame builds the user message injected on graceful cancel.
func FormatCancelFrame(reason string) string {
	reason = strings.TrimSpace(reason)
	var b strings.Builder
	b.WriteString(CancelFramePrefix)
	b.WriteByte('\n')
	b.WriteString("The user requested that you stop.")
	if reason != "" {
		b.WriteString(" Reason: ")
		b.WriteString(reason)
	}
	b.WriteString("\nProvide a brief wrap-up summary of what you accomplished and any ")
	b.WriteString("remaining work, then stop. Do not call more tools.\n</cancel>")
	return b.String()
}

// IsCancelFrame reports whether text is a graceful-cancel injection.
func IsCancelFrame(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), CancelFramePrefix)
}

// CanControlJob reports whether callerJobID may steer/cancel/abort target.
// An empty caller (human / root session) may control any job. A sub-agent may
// only control itself or its descendants (matched via ParentJobID chain).
func CanControlJob(jobs []Job, callerJobID, targetID string) bool {
	if targetID == "" {
		return false
	}
	if callerJobID == "" || callerJobID == targetID {
		return true
	}
	byID := make(map[string]Job, len(jobs))
	for _, j := range jobs {
		byID[j.ID] = j
	}
	seen := map[string]bool{}
	for cur := targetID; cur != ""; {
		if seen[cur] {
			break
		}
		seen[cur] = true
		if cur == callerJobID {
			return true
		}
		j, ok := byID[cur]
		if !ok {
			break
		}
		cur = j.ParentJobID
	}
	return false
}

// ParentageError is returned when a job tries to control a non-descendant.
func ParentageError(caller, target string) error {
	return fmt.Errorf("taskmgr: job %s cannot control %s (not a descendant)", shortJob(caller), shortJob(target))
}

func shortJob(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
