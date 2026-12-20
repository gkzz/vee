package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/gkzz/vee/internal/cli"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	ctx := context.Background()
	// Only diff needs to cancel Git subprocesses. Keep the default interrupt
	// behavior for blocking reads such as "vee show -" on an open pipe.
	if len(args) > 0 && args[0] == "diff" {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
	}
	return cli.Run(ctx, args, os.Stdout, os.Stderr)
}
