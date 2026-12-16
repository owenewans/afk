//go:build desktop

// Command afk-gui is the native window of the afk graphical client.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/gui"
)

// App is bound into the page: it carries afkd's protocol over the unix socket,
// so the window needs no network port.
type App struct {
	ctx   context.Context
	paths config.Paths

	mu   sync.Mutex
	conn net.Conn
	gen  int
}

// Connect opens a connection to afkd and returns its number; the page gets an
// "rpc" event per message and a "closed" event with the number at the end.
func (a *App) Connect() (int, error) {
	c, err := gui.Dial(a.paths)
	if err != nil {
		return 0, err
	}
	a.mu.Lock()
	if a.conn != nil {
		a.conn.Close()
	}
	a.gen++
	gen := a.gen
	a.conn = c
	a.mu.Unlock()
	go func() {
		gui.Lines(c, func(b []byte) error {
			runtime.EventsEmit(a.ctx, "rpc", string(b))
			return nil
		})
		c.Close()
		runtime.EventsEmit(a.ctx, "closed", gen)
	}()
	return gen, nil
}

// Send writes one message to afkd.
func (a *App) Send(line string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn == nil {
		return errors.New("connection closed")
	}
	_, err := a.conn.Write([]byte(line + "\n"))
	return err
}

func main() {
	app := &App{paths: config.NewPaths()}
	err := wails.Run(&options.App{
		Title:     "afk",
		Width:     1200,
		Height:    800,
		MinWidth:  360,
		MinHeight: 420,
		// Wails on Linux caps the window at the monitor size when these are
		// zero, and a capped window cannot be maximised or made fullscreen.
		MaxWidth:         32767,
		MaxHeight:        32767,
		BackgroundColour: options.NewRGB(22, 22, 22),
		AssetServer:      &assetserver.Options{Assets: gui.Assets()},
		OnStartup:        func(ctx context.Context) { app.ctx = ctx },
		Bind:             []any{app},
		Linux:            &linux.Options{ProgramName: "afk"},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "afk-gui:", err)
		os.Exit(1)
	}
}
