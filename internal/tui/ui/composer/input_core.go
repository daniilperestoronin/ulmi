package composer

// inputCore is the shared textarea component embedded by both InputModel and
// EditorOverlayModel.  It owns the raw textarea, confirmed-mention tracking,
// and all @-mention logic so neither outer model duplicates that code.

import (
	"strings"
	"unicode"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/skill"
)

type inputCore struct {
	ta                     textarea.Model
	confirmedMentions      map[string]bool
	confirmedSkillMentions map[string]bool
}

// mentionChipStyle is the style for highlighted @-mention tokens.
func mentionChipStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Background(lipgloss.Color(t.StatusBarBg)).
		Foreground(lipgloss.Color(t.Accent)).
		Bold(true)
}

// newInputCore creates a textarea with the common style applied.
//
//   - placeholder is shown when the textarea is empty.
//   - enterIsNewline: if true plain Enter inserts a newline (editor-overlay
//     behaviour); if false plain Enter is not bound (caller decides — the
//     main input uses it as "send").
func newInputCore(placeholder string, enterIsNewline bool) inputCore {
	ta := textarea.New()
	ta.Placeholder = placeholder
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.CharLimit = 0

	s := ta.Styles()
	empty := lipgloss.NewStyle()
	ph := lipgloss.NewStyle().Foreground(lipgloss.Color(theme.CatppuccinMocha.Muted))
	s.Focused.Base = empty
	s.Focused.Text = empty
	s.Focused.Prompt = empty
	s.Focused.Placeholder = ph
	s.Focused.CursorLine = empty
	s.Focused.EndOfBuffer = empty
	s.Blurred.Base = empty
	s.Blurred.Text = empty
	s.Blurred.Prompt = empty
	s.Blurred.Placeholder = ph
	s.Blurred.CursorLine = empty
	s.Blurred.EndOfBuffer = empty
	ta.SetStyles(s)

	km := ta.KeyMap
	if enterIsNewline {
		// Editor overlay: Enter inserts a newline like any text editor.
		km.InsertNewline.SetKeys("enter", "ctrl+j", "ctrl+enter", "alt+enter", "shift+enter")
	} else {
		// Main input: plain Enter is reserved for "send"; only modifiers give newline.
		km.InsertNewline.SetKeys("ctrl+j", "ctrl+enter", "alt+enter", "shift+enter")
	}
	ta.KeyMap = km

	ta.Focus()

	return inputCore{
		ta:                     ta,
		confirmedMentions:      make(map[string]bool),
		confirmedSkillMentions: make(map[string]bool),
	}
}

// Value returns the current textarea content.
func (c inputCore) Value() string { return c.ta.Value() }

// Reset clears the textarea and all confirmed mention chips.
func (c *inputCore) Reset() {
	c.ta.Reset()
	c.confirmedMentions = make(map[string]bool)
	c.confirmedSkillMentions = make(map[string]bool)
}

// Reset clears the input and restores the default placeholder.
func (m *InputModel) Reset() {
	m.inputCore.Reset()
	m.SyncShellChrome()
}

// Focus gives the textarea focus.
func (c *inputCore) Focus() tea.Cmd { return c.ta.Focus() }

// Focused reports whether the textarea has focus.
func (c inputCore) Focused() bool { return c.ta.Focused() }

// Blur removes focus from the textarea (hides the cursor).
func (c *inputCore) Blur() { c.ta.Blur() }

// update advances the textarea state for one message and prunes stale
// mentions.  The caller must re-assign the returned inputCore.
func (c inputCore) update(msg tea.Msg) (inputCore, tea.Cmd) {
	var cmd tea.Cmd
	c.ta, cmd = c.ta.Update(msg)
	c.pruneConfirmedMentions()
	return c, cmd
}

// viewContent returns the textarea view with @- and $-mention chips applied.
func (c *inputCore) applyPaint(th theme.Theme) {
	s := c.ta.Styles()
	ph := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
	s.Focused.Placeholder = ph
	s.Blurred.Placeholder = ph
	c.ta.SetStyles(s)
}

func (c inputCore) viewContent(th theme.Theme) string {
	view := c.ta.View()
	view = c.applyMentionHighlights(th, view)
	return c.applySkillHighlights(th, view)
}
func (c inputCore) applyMentionHighlights(th theme.Theme, taView string) string {
	if len(c.confirmedMentions) == 0 {
		return taView
	}
	result := taView
	for path := range c.confirmedMentions {
		token := "@" + path
		result = strings.ReplaceAll(result, token, mentionChipStyle(th).Render(token))
	}
	return result
}
func (c *inputCore) pruneConfirmedMentions() {
	if len(c.confirmedMentions) == 0 && len(c.confirmedSkillMentions) == 0 {
		return
	}
	val := c.ta.Value()
	for path := range c.confirmedMentions {
		if !strings.Contains(val, "@"+path) {
			delete(c.confirmedMentions, path)
		}
	}
	for name := range c.confirmedSkillMentions {
		if !strings.Contains(val, "$"+name) {
			delete(c.confirmedSkillMentions, name)
		}
	}
}
func (c inputCore) applySkillHighlights(th theme.Theme, taView string) string {
	if len(c.confirmedSkillMentions) == 0 {
		return taView
	}
	result := taView
	for name := range c.confirmedSkillMentions {
		token := "$" + name
		result = strings.ReplaceAll(result, token, mentionChipStyle(th).Render(token))
	}
	return result
}

// AtQuery returns the @-mention query string at the current cursor position
// and true, or ("", false) when the cursor is not inside an active token.
//
// Rules: "@" must be at the start of a line or preceded by whitespace; any
// whitespace after "@" and before the cursor closes the mention.
func (c inputCore) AtQuery() (string, bool) {
	val := c.ta.Value()
	row := c.ta.Line()
	col := c.ta.Column()

	lines := strings.Split(val, "\n")
	if row >= len(lines) {
		return "", false
	}

	lineRunes := []rune(lines[row])
	if col > len(lineRunes) {
		col = len(lineRunes)
	}
	before := lineRunes[:col]

	for i := len(before) - 1; i >= 0; i-- {
		r := before[i]
		if r == '@' {
			if i > 0 && !unicode.IsSpace(before[i-1]) {
				return "", false
			}
			query := string(before[i+1:])
			if strings.ContainsAny(query, " \t") {
				return "", false
			}
			return query, true
		}
		if unicode.IsSpace(r) {
			return "", false
		}
	}
	return "", false
}

// ReplaceAtQuery replaces the active @<query> token at the cursor with
// @<path> followed by a space and marks the path as a confirmed mention.
// No-op when no active @-mention is found.
func (c *inputCore) ReplaceAtQuery(path string) {
	val := c.ta.Value()
	row := c.ta.Line()
	col := c.ta.Column()

	lines := strings.Split(val, "\n")
	if row >= len(lines) {
		return
	}

	lineRunes := []rune(lines[row])
	if col > len(lineRunes) {
		col = len(lineRunes)
	}
	before := lineRunes[:col]
	after := lineRunes[col:]

	atIdx := -1
	for i := len(before) - 1; i >= 0; i-- {
		r := before[i]
		if r == '@' {
			if i == 0 || unicode.IsSpace(before[i-1]) {
				atIdx = i
			}
			break
		}
		if unicode.IsSpace(r) {
			break
		}
	}
	if atIdx == -1 {
		return
	}

	pathRunes := []rune(path)
	newLine := make([]rune, 0, atIdx+1+len(pathRunes)+1+len(after))
	newLine = append(newLine, before[:atIdx]...)
	newLine = append(newLine, '@')
	newLine = append(newLine, pathRunes...)
	newLine = append(newLine, ' ')
	newLine = append(newLine, after...)

	lines[row] = string(newLine)
	newVal := strings.Join(lines, "\n")
	newCursorCol := atIdx + 1 + len(pathRunes) + 1

	c.ta.SetValue(newVal)

	totalRows := len(lines)
	for range totalRows - 1 - row {
		c.ta.CursorUp()
	}
	c.ta.SetCursorColumn(newCursorCol)

	if c.confirmedMentions == nil {
		c.confirmedMentions = make(map[string]bool)
	}
	c.confirmedMentions[path] = true
}

// DollarQuery returns the $-skill query at the cursor and true when active.
func (c inputCore) DollarQuery() (string, bool) {
	return skill.DollarQuery(c.ta.Value(), c.ta.Line(), c.ta.Column())
}

// ReplaceDollarQuery replaces the active $query token with $name and a space.
func (c *inputCore) ReplaceDollarQuery(name string) {
	val := c.ta.Value()
	row := c.ta.Line()
	col := c.ta.Column()

	lines := strings.Split(val, "\n")
	if row >= len(lines) {
		return
	}

	lineRunes := []rune(lines[row])
	if col > len(lineRunes) {
		col = len(lineRunes)
	}
	before := lineRunes[:col]
	after := lineRunes[col:]

	dollarIdx := -1
	for i := len(before) - 1; i >= 0; i-- {
		r := before[i]
		if r == '$' {
			if i == 0 || unicode.IsSpace(before[i-1]) {
				dollarIdx = i
			}
			break
		}
		if unicode.IsSpace(r) {
			break
		}
	}
	if dollarIdx == -1 {
		return
	}

	nameRunes := []rune(name)
	newLine := make([]rune, 0, dollarIdx+1+len(nameRunes)+1+len(after))
	newLine = append(newLine, before[:dollarIdx]...)
	newLine = append(newLine, '$')
	newLine = append(newLine, nameRunes...)
	newLine = append(newLine, ' ')
	newLine = append(newLine, after...)

	lines[row] = string(newLine)
	newVal := strings.Join(lines, "\n")
	newCursorCol := dollarIdx + 1 + len(nameRunes) + 1

	c.ta.SetValue(newVal)
	totalRows := len(lines)
	for range totalRows - 1 - row {
		c.ta.CursorUp()
	}
	c.ta.SetCursorColumn(newCursorCol)

	if c.confirmedSkillMentions == nil {
		c.confirmedSkillMentions = make(map[string]bool)
	}
	c.confirmedSkillMentions[name] = true
}

// InsertDollarSkill inserts $name at the cursor or replaces an active $query.
func (c *inputCore) InsertDollarSkill(name string) {
	if _, ok := c.DollarQuery(); ok {
		c.ReplaceDollarQuery(name)
		return
	}

	val := c.ta.Value()
	row := c.ta.Line()
	col := c.ta.Column()
	insert := "$" + name + " "

	lines := strings.Split(val, "\n")
	if row >= len(lines) {
		if val != "" && !strings.HasSuffix(val, " ") && !strings.HasSuffix(val, "\n") {
			c.ta.SetValue(val + " ")
		}
		c.ta.SetValue(c.ta.Value() + insert)
	} else {
		line := lines[row]
		runes := []rune(line)
		if col > len(runes) {
			col = len(runes)
		}
		newLine := string(runes[:col]) + insert + string(runes[col:])
		lines[row] = newLine
		c.ta.SetValue(strings.Join(lines, "\n"))
		newCol := col + len([]rune(insert))
		for range row {
			c.ta.CursorDown()
		}
		c.ta.SetCursorColumn(newCol)
	}

	if c.confirmedSkillMentions == nil {
		c.confirmedSkillMentions = make(map[string]bool)
	}
	c.confirmedSkillMentions[name] = true
}
