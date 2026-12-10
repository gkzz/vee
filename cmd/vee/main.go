package main

import (
	"context"
	"os"
	"os/signal"
	"time"

	"github.com/gkzz/vee/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, time.Now().UTC())
	stop()
	os.Exit(code)
}
