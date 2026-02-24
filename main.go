package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/nano-claw/aisle9/cmd"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	root := cmd.NewRoot(version)

	if err := root.ExecuteContext(ctx); err != nil {
		if ctx.Err() != nil {
			fmt.Fprintln(os.Stderr, "aisle9: cancelled")
		} else {
			fmt.Fprintf(os.Stderr, "aisle9: failed: %s\n", err)
		}
		os.Exit(1)
	}

	fmt.Fprintln(os.Stderr, "aisle9: done")
}
