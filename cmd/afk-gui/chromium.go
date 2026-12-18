//go:build desktop

package main

import (
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/gui"
)

// The window is Chromium in app mode: a window with nothing but the page,
// with a profile of its own. WebKitGTK on NVIDIA draws the whole page a
// fraction of a pixel off, which smears every letter; Chromium draws it
// sharp. afk-gui serves the interface on localhost (as afk web does), opens
// the window and stays while a window is connected.

// guiPort is fixed so that the page keeps its origin, and with it what it
// stores (scale, sidebar width), from one start to the next.
const guiPort = 7719

func chromiumPath() string {
	if os.Getenv("AFK_GUI_ENGINE") == "webkit" {
		return ""
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome-stable", "google-chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// runChromium shows the interface in a Chromium app window and returns the
// exit code.
func runChromium(bin, session string, selfTest bool) int {
	paths := config.NewPaths()
	token, err := gui.Token(paths)
	if err != nil {
		fmt.Fprintln(os.Stderr, "afk-gui:", err)
		return 1
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", guiPort))
	if err != nil {
		// another afk-gui serves already: its server takes the new window too
		if !selfTest && ping(guiPort) {
			return openWindow(bin, paths, guiPort, token, session, false)
		}
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			fmt.Fprintln(os.Stderr, "afk-gui:", err)
			return 1
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port

	var (
		mu      sync.Mutex
		windows int       // pages connected to afkd through us
		seen    bool      // whether any page has connected yet
		quiet   time.Time // since when no page is connected
	)
	quiet = time.Now()
	pages := gui.Handler(paths, token)
	mux := http.NewServeMux()
	mux.HandleFunc("/__afk/ping", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "afk-gui") })
	mux.HandleFunc("/__afk/open", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !tokenOK(r, token) {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		u := r.URL.Query().Get("url")
		if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
			exec.Command("xdg-open", u).Start()
		}
	})
	mux.HandleFunc("/__afk/theme", func(w http.ResponseWriter, r *http.Request) {
		if !tokenOK(r, token) {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		b, _ := os.ReadFile(filepath.Join(paths.Home, "theme.json"))
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		windows++
		seen = true
		mu.Unlock()
		defer func() {
			mu.Lock()
			if windows--; windows == 0 {
				quiet = time.Now()
			}
			mu.Unlock()
		}()
		pages.ServeHTTP(w, r)
	})
	mux.Handle("/", pages)
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)

	if selfTest {
		return checkSelf(bin, port)
	}
	if code := openWindow(bin, paths, port, token, session, true); code != 0 {
		return code
	}

	// Stay while a window is connected. A reload drops the connection for a
	// moment, and a window that never connects lets us go after a while.
	for {
		time.Sleep(500 * time.Millisecond)
		mu.Lock()
		idle := windows == 0 && time.Since(quiet) > map[bool]time.Duration{true: 8 * time.Second, false: 60 * time.Second}[seen]
		mu.Unlock()
		if idle {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			srv.Shutdown(ctx)
			cancel()
			return 0
		}
	}
}

func tokenOK(r *http.Request, token string) bool {
	return subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("token")), []byte(token)) == 1
}

func ping(port int) bool {
	c := http.Client{Timeout: time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/__afk/ping", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16))
	return string(b) == "afk-gui"
}

// openWindow starts Chromium on the interface. With wait it reaps Chromium
// in the background; otherwise Chromium is left to run on its own.
func openWindow(bin string, paths config.Paths, port int, token, session string, wait bool) int {
	frag := url.Values{"token": {token}}
	if session != "" {
		frag.Set("session", session)
	}
	page := fmt.Sprintf("http://127.0.0.1:%d/?app=1#%s", port, frag.Encode())
	profile := filepath.Join(paths.Home, "chromium")
	os.MkdirAll(profile, 0o700)
	args := []string{
		"--app=" + page,
		"--user-data-dir=" + profile,
		"--class=afk",
		"--ozone-platform-hint=auto",
		"--no-first-run",
		"--no-default-browser-check",
		"--password-store=basic",
		"--disable-features=Translate,MediaRouter,DialMediaRouteProvider",
		"--window-size=1280,840",
	}
	args = append(args, strings.Fields(os.Getenv("AFK_CHROMIUM_FLAGS"))...)
	cmd := exec.Command(bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// Without Google's API keys Chromium shows a bar saying so over the page;
	// "no" says there are none on purpose, and the bar stays away.
	cmd.Env = os.Environ()
	for _, k := range []string{"GOOGLE_API_KEY", "GOOGLE_DEFAULT_CLIENT_ID", "GOOGLE_DEFAULT_CLIENT_SECRET"} {
		if os.Getenv(k) == "" {
			cmd.Env = append(cmd.Env, k+"=no")
		}
	}
	if os.Getenv("AFK_GUI_DEBUG") == "" {
		cmd.Stdout, cmd.Stderr = nil, nil
	} else {
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "afk-gui:", err)
		return 1
	}
	if wait {
		go cmd.Wait()
	} else {
		cmd.Process.Release()
	}
	return 0
}

// checkSelf serves the interface and asks for it once, and checks that
// Chromium runs.
func checkSelf(bin string, port int) int {
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/index.html", port))
	if err != nil || resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "afk-gui self-test: the interface is not served:", err)
		return 2
	}
	resp.Body.Close()
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "afk-gui self-test: chromium does not run:", err)
		return 2
	}
	fmt.Printf("afk-gui chromium self-test: ok (%s)\n", strings.TrimSpace(string(out)))
	return 0
}
