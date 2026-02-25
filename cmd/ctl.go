package cmd

import (
	"bufio"
	"fmt"
	"net"
	"strings"

	"github.com/spf13/cobra"
)

const ctlSocketPath = "db/ctl.sock"

func CtlCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ctl <command> [args]",
		Short: "Send runtime commands to a running reservations process",
		Long: `Send runtime commands to a running long-running command via Unix domain socket.

Commands:
  stop                    — clean drain (finish in-flight, stop taking new work)
  stop-now                — immediate cancellation
  set-workers N           — change worker count at runtime
  set-timeout N           — change HTTP timeout (seconds)
  set-delay MIN MAX       — change scrape delay range (milliseconds)
  set-same-movie-delay MS — change same-movie showtime delay (milliseconds)
  status                  — show live status as JSON`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			conn, err := net.Dial("unix", ctlSocketPath)
			if err != nil {
				fmt.Fprintln(cmd.OutOrStdout(), "no running command found")
				return nil
			}
			defer conn.Close()

			line := strings.Join(args, " ")
			fmt.Fprintln(conn, line)

			scanner := bufio.NewScanner(conn)
			for scanner.Scan() {
				fmt.Fprintln(cmd.OutOrStdout(), scanner.Text())
			}
			return nil
		},
	}

	return cmd
}
