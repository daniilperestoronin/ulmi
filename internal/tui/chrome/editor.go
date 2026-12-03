package chrome

import (
	"fmt"
	"os"
	"strings"
)

// WriteTempEditorFile writes content and closes f so $EDITOR sees a full
// snapshot. On write failure the handle is closed for the caller to Remove.
func WriteTempEditorFile(f *os.File, content string) error {
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close() // leftover tmp; caller removes the path
		return fmt.Errorf("write editor temp: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close editor temp: %w", err)
	}
	return nil
}

// PrepareTempEditor writes composer content to a scratch file for $EDITOR.
func PrepareTempEditor(content string) (path string, err error) {
	tmp, err := os.CreateTemp("", "ulmi-*.md")
	if err != nil {
		return "", err
	}
	path = tmp.Name()
	if err := WriteTempEditorFile(tmp, content); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

// ReadTempEditor returns the edited file with trailing newlines trimmed.
func ReadTempEditor(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(content), "\n"), nil
}
