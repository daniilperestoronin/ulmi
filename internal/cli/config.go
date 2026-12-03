package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage ulmi configuration",
	}

	cmd.AddCommand(newConfigInitCmd())
	cmd.AddCommand(newConfigValidateCmd())

	return cmd
}

func newConfigInitCmd() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a starter ulmi.yaml in the current directory",
		RunE: func(_ *cobra.Command, _ []string) error {
			if output == "" {
				output = "ulmi.yaml"
			}

			if _, err := os.Stat(output); err == nil {
				return fmt.Errorf("%s already exists; remove it first or use --output to specify another path", output)
			}

			if err := config.WriteDefaultConfig(output); err != nil {
				return fmt.Errorf("write %s: %w", output, err)
			}

			_, _ = fmt.Fprintf(os.Stdout, "Created %s\n", output)
			return nil
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "", "output path (default: ulmi.yaml)")
	return cmd
}

func newConfigValidateCmd() *cobra.Command {
	var cfgPath string

	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate an existing config file",
		RunE: func(_ *cobra.Command, _ []string) error {
			opts := config.LoadOptions{
				Validate:         true,
				GlobalConfigPath: "-", // skip global config; validate only the specified file
			}
			if cfgPath != "" {
				opts.ProjectConfigPath = cfgPath
			}

			_, warns, err := config.Load(opts)

			for _, w := range warns {
				fmt.Fprintf(os.Stderr, "warning: %s\n", w)
			}

			if err != nil {
				return fmt.Errorf("validation failed:\n%w", err)
			}

			_, _ = fmt.Fprintln(os.Stdout, "Config is valid.")
			return nil
		},
	}

	cmd.Flags().StringVarP(&cfgPath, "file", "f", "", "path to config file (default: ulmi.yaml)")
	return cmd
}
