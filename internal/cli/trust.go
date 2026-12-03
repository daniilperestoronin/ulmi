package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/customcmd"
)

// ErrUntrustedProject indicates that project configuration needs explicit consent.
var ErrUntrustedProject = errors.New("project is not trusted")

// checkProjectTrust runs before command handlers can merge project configuration
// or load agents and shell-capable command templates. Consent is never read from
// project-controlled files and lasts only for this invocation.
func checkProjectTrust(trusted bool) error {
	if trusted {
		return nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("working directory: %w", err)
	}
	paths := []string{config.ProjectConfigPath(), filepath.Join(cwd, ".ulmi", "agents")}
	paths = append(paths, customcmd.ProjectCommandDirs(cwd)...)
	for _, path := range paths {
		// A dangling symlink is still project configuration, not consent to
		// load a target that might appear later during startup.
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return fmt.Errorf("inspect project configuration %q: %w", path, err)
		}
		return fmt.Errorf("%w: %q can change permissions, send data, or execute commands; inspect project configuration and rerun with --trust-project only if you trust it", ErrUntrustedProject, path)
	}
	return nil
}
