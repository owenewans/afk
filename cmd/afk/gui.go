package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/gui"
)

// window opens the native window and returns; the window outlives the shell.
func window(args []string) error {
	fs := flag.NewFlagSet("gui", flag.ExitOnError)
	session := fs.String("session", "", "open this session")
	fs.Parse(args)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bin := filepath.Join(filepath.Dir(exe), "afk-gui")
	if _, err := os.Stat(bin); err != nil {
		if bin, err = exec.LookPath("afk-gui"); err != nil {
			return errors.New("afk-gui is not built: go tool mage -d build")
		}
	}
	cmd := exec.Command(bin, *session)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

// web serves the same interface on localhost, for a browser or a phone that
// reaches this machine through adb reverse or an ssh tunnel.
func web(args []string) error {
	fs := flag.NewFlagSet("web", flag.ExitOnError)
	port := fs.Int("port", 7717, "port on 127.0.0.1")
	fs.Parse(args)
	paths := config.NewPaths()
	token, err := gui.Token(paths)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	p := ln.Addr().(*net.TCPAddr).Port
	fmt.Printf("http://localhost:%d/#token=%s\n", p, token)
	return http.Serve(ln, gui.Handler(paths, token))
}
