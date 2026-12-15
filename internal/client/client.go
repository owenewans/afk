// Package client connects to afkd, starting it when the config says so.
package client

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/rpc"
)

var ErrNotRunning = errors.New("afkd is not running")

// Dial connects to a running afkd.
func Dial(p config.Paths) (*rpc.Client, error) {
	c, err := rpc.Dial(p.Socket())
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrNotRunning, err)
	}
	return c, nil
}

// Connect dials afkd and, when autostart is set and it is not running,
// launches it first.
func Connect(p config.Paths, autostart bool) (*rpc.Client, error) {
	c, err := Dial(p)
	if err == nil || !autostart {
		return c, err
	}
	if err := Start(p); err != nil {
		return nil, err
	}
	return Dial(p)
}

func findDaemon() (string, error) {
	if exe, err := os.Executable(); err == nil {
		sib := filepath.Join(filepath.Dir(exe), "afkd")
		if _, err := os.Stat(sib); err == nil {
			return sib, nil
		}
	}
	return exec.LookPath("afkd")
}

// Start launches afkd detached and waits until its socket answers.
func Start(p config.Paths) error {
	bin, err := findDaemon()
	if err != nil {
		return fmt.Errorf("cannot find afkd: %w", err)
	}
	if err := os.MkdirAll(p.Home, 0o700); err != nil {
		return err
	}
	logf, err := os.OpenFile(p.Log(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(bin)
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // outlive this client
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := rpc.Dial(p.Socket()); err == nil {
			c.Close()
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("afkd did not come up; see %s", p.Log())
}
