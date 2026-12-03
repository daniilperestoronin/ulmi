package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func loadRunSession(ctx context.Context, store session.Store, opts runOptions) (*session.Session, error) {
	if opts.sessionID != "" {
		return store.Load(ctx, opts.sessionID)
	}
	if !opts.continueSession {
		return &session.Session{ID: session.NewID()}, nil
	}
	sessions, err := store.List(ctx, session.ListOptions{Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(sessions) == 0 {
		return nil, fmt.Errorf("no saved session to continue")
	}
	return store.Load(ctx, sessions[0].ID)
}

func runStoredAgent(cmd *cobra.Command, cfg *config.Config, store session.Store, prompt string, opts runOptions) error {
	ctx := cmd.Context()
	sess, err := loadRunSession(ctx, store, opts)
	if err != nil {
		return fmt.Errorf("load session: %w", err)
	}
	run, err := prepareRun(ctx, cfg, sess, opts)
	if err != nil {
		return err
	}
	ctx = tool.WithWorkspace(ctx, run.workspace)
	content, runErr := run.execute(ctx, cmd.OutOrStdout(), prompt, opts.format)
	run.updateSession()
	// Tool side effects cannot be undone by cancellation. Give saving their
	// history a short, independent deadline even after the caller was canceled.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	saveErr := store.Save(saveCtx, sess)
	if saveErr != nil {
		saveErr = fmt.Errorf("save session: %w", saveErr)
	}
	if err := errors.Join(runErr, saveErr); err != nil {
		return err
	}
	return run.writeResult(cmd, content, opts.format)
}

func (r *headlessRun) execute(ctx context.Context, out io.Writer, prompt, format string) (string, error) {
	if format == "json" {
		return r.engine.Send(ctx, prompt)
	}
	return r.engine.Stream(ctx, prompt, func(text string) error {
		_, err := io.WriteString(out, text)
		return err
	})
}

func (r *headlessRun) updateSession() {
	sess := r.session
	usage := r.engine.Usage()
	cost := tokencounter.CalculateUsageCost(r.modelInfo, usage)
	sess.Messages = r.engine.History()
	if sess.Title == "" {
		sess.Title = sess.GenerateTitle()
	}
	sess.InputTokens += usage.InputTokens
	sess.OutputTokens += usage.OutputTokens
	sess.CacheReadTokens += usage.CacheReadTokens
	sess.CacheWriteTokens += usage.CacheWriteTokens
	sess.ToolCalls += int(r.toolCalls.Load())
	sess.Cost += cost
	sess.Turns = append(sess.Turns, session.TurnRecord{
		Model: sess.Model, InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
		CacheReadTokens: usage.CacheReadTokens, CacheWriteTokens: usage.CacheWriteTokens,
		ReasoningTokens: usage.ReasoningTokens, Cost: cost,
	})
}

type runResult struct {
	SessionID        string `json:"session_id"`
	Model            string `json:"model"`
	Content          string `json:"content"`
	InputTokens      int    `json:"input_tokens"`
	OutputTokens     int    `json:"output_tokens"`
	CacheReadTokens  int    `json:"cache_read_tokens"`
	CacheWriteTokens int    `json:"cache_write_tokens"`
	ReasoningTokens  int    `json:"reasoning_tokens"`
}

func (r *headlessRun) writeResult(cmd *cobra.Command, content, format string) error {
	usage := r.engine.Usage()
	if format == "json" {
		err := json.NewEncoder(cmd.OutOrStdout()).Encode(runResult{
			SessionID: r.session.ID, Model: r.session.Model, Content: content,
			InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
			CacheReadTokens: usage.CacheReadTokens, CacheWriteTokens: usage.CacheWriteTokens,
			ReasoningTokens: usage.ReasoningTokens,
		})
		if err != nil {
			return fmt.Errorf("write response: %w", err)
		}
		return nil
	}
	if _, err := fmt.Fprintln(cmd.OutOrStdout()); err != nil {
		return err
	}
	_, err := fmt.Fprintf(cmd.ErrOrStderr(), "tokens: %d↑ %d↓\nsession: %s\n", usage.InputTokens, usage.OutputTokens, r.session.ID)
	return err
}
