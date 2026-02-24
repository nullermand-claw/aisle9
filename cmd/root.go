package cmd

import (
	"log/slog"

	"github.com/nano-claw/aisle9/internal/config"
	"github.com/nano-claw/aisle9/internal/logging"
	"github.com/spf13/cobra"
)

func NewRoot(version string) *cobra.Command {
	var cleanup func()

	root := &cobra.Command{
		Use:   "aisle9",
		Short: "Track movie showtime data over time",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Skip logger setup for version subcommand
			if cmd.Name() == "version" {
				return nil
			}

			cfgPath, _ := cmd.Root().PersistentFlags().GetString("config")
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}

			logger, cl, err := logging.Setup(logging.Config{
				Level:  cfg.LogLevel,
				LogDir: cfg.LogDir,
			})
			if err != nil {
				return err
			}
			cleanup = cl

			slog.SetDefault(logger)
			cmd.SetContext(logging.WithLogger(cmd.Context(), logger))
			return nil
		},
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			if cleanup != nil {
				cleanup()
			}
		},
	}

	root.PersistentFlags().StringP("config", "c", "config.yaml", "config file path")

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run:   func(cmd *cobra.Command, args []string) { cmd.Println(version) },
	})

	root.AddCommand(ShowtimesCmd())
	root.AddCommand(ReservationsCmd())

	return root
}
