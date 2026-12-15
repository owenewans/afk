package client

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/owenewans/afk/internal/proto"
	"github.com/owenewans/afk/internal/rpc"
)

// serve answers ping with res on a fresh socket.
func serve(t *testing.T, res any) *rpc.Client {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go rpc.Serve(l, func(_ *rpc.Peer, method string, _ json.RawMessage) (any, error) {
		return res, nil
	}, nil)
	c, err := rpc.Dial(sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestStaleDaemonIsDetected(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "afkd"), []byte("new build"), 0o755)
	t.Setenv("PATH", bin)
	cur := BuildID(filepath.Join(bin, "afkd"))

	for name, tc := range map[string]struct {
		res   any
		stale bool
	}{
		"same build":         {proto.PingResult{Build: cur}, false},
		"other build, idle":  {proto.PingResult{Build: "old"}, true},
		"other build, busy":  {proto.PingResult{Build: "old", Busy: true}, false},
		"before PingResult":  {"pong", true},
		"build id not known": {proto.PingResult{}, false},
	} {
		if got := stale(serve(t, tc.res)); got != tc.stale {
			t.Errorf("%s: stale = %v, want %v", name, got, tc.stale)
		}
	}
}

func TestPeerPIDFindsTheListener(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if pid, err := peerPID(sock); err != nil || pid != os.Getpid() {
		t.Fatalf("pid = %d, %v; want %d", pid, err, os.Getpid())
	}
}
