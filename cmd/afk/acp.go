package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/owenewans/afk/internal/acp"
	"github.com/owenewans/afk/internal/config"
)

// runACP serves the Agent Client Protocol (ACP v1) over stdio so editors such
// as Zed can run afk as an external agent.
func runACP(args []string) error {
	fs := flag.NewFlagSet("acp", flag.ExitOnError)
	fs.Parse(args)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := acp.New(acp.Options{Paths: config.NewPaths()})
	return srv.Serve(ctx, os.Stdin, os.Stdout)
}
