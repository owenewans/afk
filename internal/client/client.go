// Package client connects to afkd, starting it when the config says so.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/proto"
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
// launches it first. With autostart an idle afkd from an older build than the
// afkd binary on disk is replaced, so a rebuild takes effect without killing
// anything by hand; a busy one is left alone until its turns finish.
func Connect(p config.Paths, autostart bool) (*rpc.Client, error) {
	c, err := Dial(p)
	if err == nil && autostart && stale(c) {
		c.Close()
		if err := Stop(p); err != nil {
			return nil, err
		}
		c, err = nil, ErrNotRunning
	}
	if err == nil || !autostart {
		return c, err
	}
	if err := Start(p); err != nil {
		return nil, err
	}
	return Dial(p)
}

// BuildID identifies an afkd binary by its size and modification time.
func BuildID(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", st.Size(), st.ModTime().UnixNano())
}

// stale reports whether the running afkd is idle and not the binary on disk.
// A daemon that predates PingResult answers a bare string and is stale too.
func stale(c *rpc.Client) bool {
	bin, err := findDaemon()
	if err != nil {
		return false
	}
	var raw json.RawMessage
	if c.Call(context.Background(), proto.MPing, nil, &raw) != nil {
		return false
	}
	var res proto.PingResult
	if json.Unmarshal(raw, &res) != nil {
		return true
	}
	return !res.Busy && res.Build != "" && res.Build != BuildID(bin)
}

// Stop terminates the afkd serving p's socket and waits for the socket to go.
func Stop(p config.Paths) error {
	pid, err := peerPID(p.Socket())
	if err != nil {
		return fmt.Errorf("stop afkd: %w", err)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return fmt.Errorf("stop afkd (pid %d): %w", pid, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := rpc.Dial(p.Socket()); err != nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("afkd (pid %d) did not stop", pid)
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
