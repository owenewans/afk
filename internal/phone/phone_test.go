package phone

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/owenewans/afk/internal/config"
)

func TestPairingServesOverPinnedTLSAndStopsWhenTurnedOff(t *testing.T) {
	s := New(config.Paths{Home: t.TempDir()})
	s.Port = 0
	if s.State().On {
		t.Fatal("pairing must be off until asked for")
	}
	if err := s.Resume(); err != nil || s.State().On {
		t.Fatalf("resume without a token must do nothing: %v", err)
	}
	st, err := s.Set(true)
	if err != nil || !st.On || !strings.HasPrefix(st.QR, "data:image/png;base64,") {
		t.Fatalf("%+v %v", st.On, err)
	}
	u, err := url.Parse(s.link)
	if err != nil || u.Scheme != "afk" || u.Host != "pair" {
		t.Fatalf("link %q: %v", s.link, err)
	}
	q := u.Query()
	addr := net.JoinHostPort("127.0.0.1", q.Get("p"))
	c := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialTLSContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(conn.ConnectionState().PeerCertificates[0].Raw)
		if hex.EncodeToString(sum[:]) != q.Get("f") {
			t.Error("certificate does not match the fingerprint in the code")
		}
		return conn, nil
	}}}
	get := func(path, host string) (int, error) {
		req, _ := http.NewRequest("GET", "https://"+addr+path, nil)
		req.Host = host
		resp, err := c.Do(req)
		if err != nil {
			return 0, err
		}
		resp.Body.Close()
		return resp.StatusCode, nil
	}
	if code, err := get("/", "127.0.0.1:47717"); err != nil || code != 200 {
		t.Fatalf("page through the app's proxy: %d %v", code, err)
	}
	if code, err := get("/", "192.168.1.5:7718"); err != nil || code != 403 {
		t.Fatalf("a browser on the network must be refused: %d %v", code, err)
	}
	if code, err := get("/ws?token=wrong", "127.0.0.1:47717"); err != nil || code != 401 {
		t.Fatalf("wrong token: %d %v", code, err)
	}

	token := q.Get("t")
	if _, err := s.Set(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.tokenPath()); !os.IsNotExist(err) {
		t.Fatal("turning off must forget the token")
	}
	if _, err := get("/", "127.0.0.1:47717"); err == nil {
		t.Fatal("the port must be closed")
	}
	if _, err := s.Set(true); err != nil {
		t.Fatal(err)
	}
	defer s.Set(false)
	if u2, _ := url.Parse(s.link); u2.Query().Get("t") == token {
		t.Fatal("a new code must carry a new token")
	}
}
