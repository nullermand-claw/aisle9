package cmd

import (
	"log/slog"

	"github.com/nano-claw/aisle9/internal/config"
	"github.com/nano-claw/aisle9/internal/logging"
	"github.com/spf13/cobra"
)

func NewRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:           "aisle9",
		Short:         "Track movie showtime data over time",
		SilenceErrors: true,
		SilenceUsage:  true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Skip logger setup for commands that don't need config
			if cmd.Name() == "version" || cmd.Name() == "ctl" {
				return nil
			}

			cfgPath, _ := cmd.Root().PersistentFlags().GetString("config")
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}

			logLevel := cfg.LogLevel
			if verbose, _ := cmd.Root().PersistentFlags().GetBool("verbose"); verbose {
				logLevel = "debug"
			}

			logger, tw := logging.Setup(logging.Config{
				Level: logLevel,
			})

			slog.SetDefault(logger)
			ctx := logging.WithLogger(cmd.Context(), logger)
			ctx = logging.WithTeeWriter(ctx, tw)
			cmd.SetContext(ctx)
			return nil
		},
	}

	root.PersistentFlags().StringP("config", "c", "config.yaml", "config file path")
	root.PersistentFlags().BoolP("verbose", "v", false, "enable DEBUG logging")

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run:   func(cmd *cobra.Command, args []string) { cmd.Println(version) },
	})

	root.AddCommand(ShowtimesCmd())
	root.AddCommand(ReservationsCmd())
	root.AddCommand(ZipcodesCmd())
	root.AddCommand(CtlCmd())

	return root
}
