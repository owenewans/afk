// Package gui is the graphical client: one web interface, shown either in a
// native window (cmd/afk-gui) or over HTTP on localhost (afk web). Like the
// TUI it holds no agent logic and only talks to afkd.
package gui

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/owenewans/afk/internal/client"
	"github.com/owenewans/afk/internal/config"
)

//go:embed web
var files embed.FS

// Assets is the web interface.
func Assets() fs.FS {
	sub, err := fs.Sub(files, "web")
	if err != nil {
		panic(err)
	}
	return sub
}

// Dial opens a raw connection to afkd, starting it first when the config says so.
func Dial(p config.Paths) (net.Conn, error) {
	cfg, err := config.Load(p)
	if err != nil {
		return nil, err
	}
	c, err := client.Connect(p, cfg.AutoAttach)
	if err != nil {
		return nil, err
	}
	c.Close()
	return net.Dial("unix", p.Socket())
}

// Lines calls fn for every message afkd sends, until the connection ends.
func Lines(c net.Conn, fn func([]byte) error) error {
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 1<<20), 256<<20)
	for sc.Scan() {
		if err := fn(sc.Bytes()); err != nil {
			return err
		}
	}
	return sc.Err()
}

// Token returns the secret a browser must present, creating it on first use.
func Token(p config.Paths) (string, error) {
	path := filepath.Join(p.Home, "web-token")
	b, err := os.ReadFile(path)
	if err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b)), nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	raw := make([]byte, 24)
	rand.Read(raw)
	t := hex.EncodeToString(raw)
	if err := os.MkdirAll(p.Home, 0o700); err != nil {
		return "", err
	}
	return t, os.WriteFile(path, []byte(t+"\n"), 0o600)
}

// Handler serves the interface and bridges /ws to afkd. afkd runs shell
// commands, so the bridge wants the token, a localhost Host (no DNS
// rebinding) and a same-origin page (websocket.Accept checks that).
func Handler(p config.Paths, token string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(Assets()))
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("token")), []byte(token)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer ws.CloseNow()
		ws.SetReadLimit(32 << 20)
		c, err := Dial(p)
		if err != nil {
			ws.Close(websocket.StatusTryAgainLater, "afkd is not running")
			return
		}
		defer c.Close()

		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		// Keep mobile Wi-Fi/NAT tunnels alive and detect half-open dead sockets quickly.
		go func() {
			t := time.NewTicker(20 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					pctx, pcancel := context.WithTimeout(ctx, 10*time.Second)
					err := ws.Ping(pctx)
					pcancel()
					if err != nil {
						cancel()
						return
					}
				}
			}
		}()
		go func() {
			defer cancel()
			Lines(c, func(b []byte) error {
				wctx, wcancel := context.WithTimeout(ctx, 30*time.Second)
				err := ws.Write(wctx, websocket.MessageText, b)
				wcancel()
				return err
			})
		}()
		go func() {
			defer cancel()
			for {
				_, b, err := ws.Read(ctx)
				if err != nil {
					return
				}
				if _, err := c.Write(append(b, '\n')); err != nil {
					return
				}
			}
		}()
		<-ctx.Done()
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "localhost" && host != "127.0.0.1" {
			http.Error(w, "localhost only", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self' ws://localhost:* ws://127.0.0.1:*; img-src 'self' data: blob:; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-cache")
		mux.ServeHTTP(w, r)
	})
}
