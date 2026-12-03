package sess

import (
	"fmt"
	"os"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

const starterConfigPath = "ulmi.yaml"

// WriteStarterConfig writes ulmi.yaml in the working directory, or an
// error when the file already exists.
func WriteStarterConfig() (path string, err error) {
	if _, err := os.Stat(starterConfigPath); err == nil {
		return "", fmt.Errorf("%s already exists; remove it first", starterConfigPath)
	}
	if err := config.WriteDefaultConfig(starterConfigPath); err != nil {
		return "", err
	}
	return starterConfigPath, nil
}

// InitDone is emitted after /init writes the starter config.
type InitDone struct {
	Path string
	Err  error
}

// InitDoneNotice is the chat line after /init finishes.
func InitDoneNotice(path string, err error) string {
	if err != nil {
		return fmt.Sprintf("⚠  config init: %v", err)
	}
	return fmt.Sprintf("✓ Created %s", path)
}
