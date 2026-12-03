package patch

import (
	"os"
	"path/filepath"
)

// osReadFile reads a file from the real filesystem.
func osReadFile(path string) ([]byte, error) {
	return os.ReadFile(path) //nolint:wrapcheck // thin os wrapper; callers add context
}

// osWriteFile writes content to path, creating parent directories as needed.
func osWriteFile(path, content string) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(content), 0o644) //nolint:wrapcheck // thin os wrapper; callers add context
}

// osRemoveFile removes the file at path.
func osRemoveFile(path string) error {
	return os.Remove(path) //nolint:wrapcheck // thin os wrapper; callers add context
}
