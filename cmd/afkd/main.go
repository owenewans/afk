// afkd is the afk daemon: it owns the sessions and serves clients on a unix
// socket in ~/.afk.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/client"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/daemon"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/notes"
	"github.com/owenewans/afk/internal/rpc"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "afkd:", err)
		os.Exit(1)
	}
}

func run() error {
	paths := config.NewPaths()
	if err := os.MkdirAll(paths.Sessions(), 0o700); err != nil {
		return err
	}
	if err := notes.Install(paths.Home); err != nil {
		log.Printf("notes: %v", err)
	}
	cfg, err := config.Load(paths)
	if err != nil {
		return fmt.Errorf("%s: %w", paths.Config(), err)
	}
	cat, err := catalog.LoadWith(paths.Models(), paths.CatalogCache())
	if err != nil {
		return err
	}
	d := daemon.New(paths, cfg, cat, auth.NewStore(paths.Auth()), llm.Drivers(nil))
	if exe, err := os.Executable(); err == nil {
		d.Build = client.BuildID(exe)
	}

	// a stale socket from a crash is removed; a live one means we are a duplicate
	if c, err := rpc.Dial(paths.Socket()); err == nil {
		c.Close()
		return fmt.Errorf("already running (%s)", paths.Socket())
	}
	os.Remove(paths.Socket())
	l, err := net.Listen("unix", paths.Socket())
	if err != nil {
		return err
	}
	os.Chmod(paths.Socket(), 0o600)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		l.Close()
		os.Remove(paths.Socket())
		os.Exit(0)
	}()

	if cfg.Catalog.Refresh {
		go catalog.RefreshLoop(context.Background(), catalog.DefaultURL, paths.CatalogCache(), func() {
			if err := cat.Reload(paths.Models(), paths.CatalogCache()); err != nil {
				log.Printf("catalog reload: %v", err)
			}
		}, log.Printf)
	}

	if err := d.Phone.Resume(); err != nil {
		log.Printf("phone: %v", err)
	}

	log.Printf("afkd listening on %s", paths.Socket())
	return rpc.Serve(l, d.Handle, d.OnClose)
}
