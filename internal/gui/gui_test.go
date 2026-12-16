package gui_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/daemon"
	"github.com/owenewans/afk/internal/gui"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/rpc"
)

func serve(t *testing.T) (config.Paths, *httptest.Server) {
	t.Helper()
	dir, err := os.MkdirTemp("", "afkg")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	p := config.Paths{Home: dir}
	os.WriteFile(p.Config(), []byte("auto_attach = false\n"), 0o600)
	cat, err := catalog.LoadWith("", "")
	if err != nil {
		t.Fatal(err)
	}
	d := daemon.New(p, config.Default(), cat, auth.NewStore(p.Auth()), map[string]llm.Driver{})
	ln, err := net.Listen("unix", p.Socket())
	if err != nil {
		t.Fatal(err)
	}
	go rpc.Serve(ln, d.Handle, d.OnClose)
	t.Cleanup(func() { ln.Close() })
	s := httptest.NewServer(gui.Handler(p, "secret"))
	t.Cleanup(s.Close)
	return p, s
}

func dial(url string, h http.Header) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http"), &websocket.DialOptions{HTTPHeader: h})
	return c, err
}

func TestBridgeReachesAfkd(t *testing.T) {
	p, s := serve(t)
	c, err := dial(s.URL+"/ws?token=secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ask := func(msg string) string {
		t.Helper()
		if err := c.Write(ctx, websocket.MessageText, []byte(msg)); err != nil {
			t.Fatal(err)
		}
		_, b, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	ask(`{"id":1,"method":"config.set","params":{"key":"theme","value":"gray"}}`)
	if got := ask(`{"id":2,"method":"config.get"}`); !strings.Contains(got, `"Theme":"gray"`) {
		t.Fatalf("config.get = %s", got)
	}
	if got := ask(`{"id":3,"method":"config.set","params":{"key":"auto_attach","value":"x"}}`); !strings.Contains(got, "cannot set") {
		t.Fatalf("only theme, model and thinking may be set: %s", got)
	}
	if cfg, _ := config.Load(p); cfg.Theme != "gray" {
		t.Fatalf("theme on disk = %q", cfg.Theme)
	}
}

func TestBridgeRefusesStrangers(t *testing.T) {
	_, s := serve(t)
	for name, tc := range map[string]struct {
		query  string
		header http.Header
	}{
		"no token":       {"", nil},
		"wrong token":    {"?token=nope", nil},
		"foreign origin": {"?token=secret", http.Header{"Origin": {"https://evil.example"}}},
	} {
		if c, err := dial(s.URL+"/ws"+tc.query, tc.header); err == nil {
			c.CloseNow()
			t.Errorf("%s: connected", name)
		}
	}
	req, _ := http.NewRequest("GET", s.URL+"/", nil)
	req.Host = "evil.example"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("rebound host got %d", resp.StatusCode)
	}
}

func TestToken(t *testing.T) {
	p := config.Paths{Home: t.TempDir()}
	a, err := gui.Token(p)
	if err != nil || len(a) != 48 {
		t.Fatalf("%q %v", a, err)
	}
	if b, _ := gui.Token(p); b != a {
		t.Fatal("the token must survive a restart")
	}
}
