package cmd

import "github.com/spf13/cobra"

func NewRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "aisle9",
		Short: "Track movie showtime data over time",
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
