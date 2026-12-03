package session

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// ExportJSON serialises a session to indented JSON.
func ExportJSON(s *Session) ([]byte, error) {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("export json: %w", err)
	}
	return data, nil
}

// ExportMarkdown converts a session to a Markdown transcript suitable for
// sharing or archiving.
func ExportMarkdown(s *Session) []byte {
	var sb strings.Builder

	write := func(s string) { sb.WriteString(s) }
	writeln := func(s string) { sb.WriteString(s); sb.WriteByte('\n') }

	// ── Front matter ──────────────────────────────────────────────────────────
	writeln("# " + s.Title)
	writeln("")
	if !s.CreatedAt.IsZero() {
		writeln("**Date:** " + s.CreatedAt.Format("2006-01-02 15:04:05 UTC"))
	}
	if s.Model != "" {
		writeln("**Model:** " + s.Model)
	}
	if s.Agent != "" {
		writeln("**Agent:** " + s.Agent)
	}
	if s.InputTokens+s.OutputTokens > 0 {
		writeln(fmt.Sprintf("**Tokens:** %d in / %d out",
			s.InputTokens, s.OutputTokens))
	}
	writeln("")
	writeln("---")
	writeln("")

	// ── Messages ──────────────────────────────────────────────────────────────
	for _, m := range s.Messages {
		switch m.Role {
		case llm.RoleSystem:
			// Omit system messages from the human-readable export.
		case llm.RoleUser:
			if m.Content == "" {
				continue
			}
			writeln("**You:**")
			writeln("")
			write(m.Content)
			writeln("")
			writeln("")
		case llm.RoleAssistant:
			if m.Content == "" {
				continue
			}
			writeln("**Assistant:**")
			writeln("")
			write(m.Content)
			writeln("")
			writeln("")
		case llm.RoleTool:
			writeln("<details>")
			writeln("<summary>Tool result</summary>")
			writeln("")
			write(m.Content)
			writeln("")
			writeln("</details>")
			writeln("")
		}
	}

	return []byte(sb.String())
}

// ExportSubtaskMarkdown converts a sub-agent transcript to Markdown.
func ExportSubtaskMarkdown(st *Subtask) []byte {
	if st == nil {
		return []byte("# (empty subtask)\n")
	}
	var sb strings.Builder
	writeln := func(s string) { sb.WriteString(s); sb.WriteByte('\n') }

	title := st.Description
	if title == "" {
		title = st.Agent
	}
	if title == "" {
		title = st.ID
	}
	writeln("# " + title)
	writeln("")
	writeln("**Subtask ID:** " + st.ID)
	if st.Agent != "" {
		writeln("**Agent:** " + st.Agent)
	}
	if st.Model != "" {
		writeln("**Model:** " + st.Model)
	}
	if st.ParentID != "" {
		writeln("**Parent session:** " + st.ParentID)
	}
	if st.Status != "" {
		writeln("**Status:** " + st.Status)
	}
	if !st.StartedAt.IsZero() {
		writeln("**Started:** " + st.StartedAt.Format("2006-01-02 15:04:05"))
	}
	if st.Prompt != "" {
		writeln("")
		writeln("## Prompt")
		writeln("")
		writeln(st.Prompt)
	}
	writeln("")
	writeln("---")
	writeln("")

	if st.MessagesJSON != "" && st.MessagesJSON != "[]" {
		writeln("## Transcript")
		writeln("")
		writeln("```json")
		writeln(st.MessagesJSON)
		writeln("```")
		writeln("")
	}
	if st.Result != "" {
		writeln("## Result")
		writeln("")
		writeln(st.Result)
		writeln("")
	}
	if st.Error != "" {
		writeln("## Error")
		writeln("")
		writeln(st.Error)
		writeln("")
	}
	return []byte(sb.String())
}

// ExportSubtaskJSON serialises a subtask to indented JSON.
func ExportSubtaskJSON(st *Subtask) ([]byte, error) {
	if st == nil {
		return nil, fmt.Errorf("export subtask: nil")
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("export subtask json: %w", err)
	}
	return data, nil
}
