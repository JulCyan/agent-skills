package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"custom-data-sync/internal/syncer"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := syncer.RunCLI(ctx, os.Args[1:], os.Stdout, os.Stderr, nil)
	stop()
	os.Exit(code)
}
