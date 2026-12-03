// Package syntax highlights source code for the TUI using Chroma.
package syntax

import (
	"bytes"
	"fmt"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

const formatterName = "terminal16m"

var (
	mu              sync.Mutex
	registeredName  string
	registeredStyle *chroma.Style
)

// Highlight returns ANSI-colored source for filename's language using pal.
// On failure it returns the original source unchanged.
func Highlight(filename, source string, pal theme.Theme) string {
	if strings.TrimSpace(source) == "" {
		return source
	}

	style, err := ensureStyle(pal)
	if err != nil {
		return source
	}

	lexer := lexers.Match(filename)
	if lexer == nil {
		lexer = lexers.Analyse(source)
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)

	formatter := formatters.Get(formatterName)
	if formatter == nil {
		formatter = formatters.Fallback
	}
	if style == nil {
		style = styles.Fallback
	}

	it, err := lexer.Tokenise(nil, source)
	if err != nil {
		return source
	}

	var buf bytes.Buffer
	if err := formatter.Format(&buf, style, it); err != nil {
		return source
	}
	return buf.String()
}

// HighlightLines highlights multiple lines and returns one highlighted string per
// input line. On failure the original lines are returned unchanged.
func HighlightLines(filename string, lines []string, pal theme.Theme) []string {
	if len(lines) == 0 {
		return nil
	}

	const chunkSize = 64
	out := make([]string, len(lines))
	for start := 0; start < len(lines); start += chunkSize {
		end := start + chunkSize
		if end > len(lines) {
			end = len(lines)
		}
		chunk := lines[start:end]
		highlighted := highlightLineChunk(filename, chunk, pal)
		copy(out[start:end], highlighted)
	}
	return out
}

func highlightLineChunk(filename string, lines []string, pal theme.Theme) []string {
	joined := strings.Join(lines, "\n")
	highlighted := Highlight(filename, joined, pal)
	parts := strings.Split(strings.TrimRight(highlighted, "\n"), "\n")
	if len(parts) != len(lines) {
		return append([]string(nil), lines...)
	}
	return parts
}

func ensureStyle(t theme.Theme) (*chroma.Style, error) {
	name := "ulmi-" + strings.ToLower(t.Name)

	mu.Lock()
	defer mu.Unlock()

	if registeredName == name && registeredStyle != nil {
		return registeredStyle, nil
	}

	entries := chromaStyleEntries(t)
	registeredStyle = styles.Register(chroma.MustNewStyle(name, entries))
	registeredName = name
	return registeredStyle, nil
}

func chromaStyleEntries(t theme.Theme) chroma.StyleEntries {
	normal := t.Normal
	muted := styleRule(t.Muted, false, true)
	accent := styleRule(t.Accent, true, false)
	primary := styleRule(t.Primary, false, false)
	success := styleRule(t.Success, false, false)
	warning := styleRule(t.Warning, false, false)
	info := styleRule(t.Info, false, false)
	errColor := styleRule(t.Error, true, false)

	return chroma.StyleEntries{
		chroma.Background:          normal,
		chroma.Text:                normal,
		chroma.Error:               errColor,
		chroma.Comment:             muted,
		chroma.CommentPreproc:      warning,
		chroma.Keyword:             accent,
		chroma.KeywordReserved:     accent,
		chroma.KeywordNamespace:    accent,
		chroma.KeywordType:         primary,
		chroma.Operator:            normal,
		chroma.Punctuation:         normal,
		chroma.Name:                normal,
		chroma.NameBuiltin:         info,
		chroma.NameTag:             primary,
		chroma.NameAttribute:       info,
		chroma.NameClass:           primary,
		chroma.NameConstant:        warning,
		chroma.NameDecorator:       accent,
		chroma.NameException:       errColor,
		chroma.NameFunction:        primary,
		chroma.NameOther:           normal,
		chroma.Literal:             success,
		chroma.LiteralNumber:       warning,
		chroma.LiteralDate:         warning,
		chroma.LiteralString:       success,
		chroma.LiteralStringEscape: accent,
		chroma.GenericDeleted:      errColor,
		chroma.GenericInserted:     success,
		chroma.GenericSubheading:   accent,
	}
}

func styleRule(color string, bold, italic bool) string {
	if color == "" {
		return ""
	}
	var parts []string
	parts = append(parts, color)
	if bold {
		parts = append(parts, "bold")
	}
	if italic {
		parts = append(parts, "italic")
	}
	return strings.Join(parts, " ")
}

// ResetStyleCache clears the cached style name. Intended for tests.
func ResetStyleCache() {
	mu.Lock()
	defer mu.Unlock()
	registeredName = ""
	registeredStyle = nil
}

// StyleName returns the Chroma style name for the active theme.
func StyleName(t theme.Theme) (string, error) {
	style, err := ensureStyle(t)
	if err != nil {
		return "", err
	}
	return style.Name, nil
}

// LexerName returns the Chroma lexer name matched for filename.
func LexerName(filename string) string {
	lexer := lexers.Match(filename)
	if lexer == nil {
		return ""
	}
	return lexer.Config().Name
}

// ValidateThemeStyle checks that a theme can be registered as a Chroma style.
func ValidateThemeStyle(t theme.Theme) error {
	name := "ulmi-test-" + strings.ToLower(t.Name)
	entries := chromaStyleEntries(t)

	mu.Lock()
	defer mu.Unlock()

	styles.Register(chroma.MustNewStyle(name, entries))
	if styles.Get(name) == nil {
		return fmt.Errorf("register chroma style %q", name)
	}
	return nil
}
