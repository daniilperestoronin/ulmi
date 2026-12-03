package cli

import (
	"fmt"
	"os"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger"
)

// Version is set at build time via -ldflags.
var Version = "dev"

func newVersionCmd() *cobra.Command {
	var verbose bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(_ *cobra.Command, _ []string) {
			_, _ = fmt.Fprintf(os.Stdout, "ulmi %s (%s/%s)\n", Version, runtime.GOOS, runtime.GOARCH)
			if !verbose {
				return
			}
			dir := logger.Dir("")
			level := "info"
			cfg, _, err := config.Load(config.LoadOptions{})
			if err == nil {
				dir = logger.Dir(cfg.Logging.Dir)
				if cfg.Logging.Level != "" {
					level = cfg.Logging.Level
				}
			}
			_, _ = fmt.Fprintf(os.Stdout, "log dir: %s\n", dir)
			_, _ = fmt.Fprintf(os.Stdout, "log level: %s\n", level)
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "print log directory and level")
	return cmd
}
