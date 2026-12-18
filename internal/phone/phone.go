// Package phone lets the Android app reach the web client over the local
// network. It is off until turned on. The pairing code carries a token and
// the fingerprint of a self-signed certificate, which the app pins.
package phone

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/gui"
)

const DefaultPort = 7718

type State struct {
	On    bool   `json:"on"`
	QR    string `json:"qr,omitempty"` // the pairing link as a PNG data URI
	Error string `json:"error,omitempty"`
}

type Server struct {
	Paths config.Paths
	Port  int

	mu     sync.Mutex
	link   string
	stop   func()
	failed error
}

func New(p config.Paths) *Server { return &Server{Paths: p, Port: DefaultPort} }

func (s *Server) tokenPath() string { return filepath.Join(s.Paths.Home, "phone-token") }
func (s *Server) certPath() string  { return filepath.Join(s.Paths.Home, "phone.pem") }

// Resume starts listening again if pairing was left on.
func (s *Server) Resume() error {
	if _, err := os.Stat(s.tokenPath()); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startLocked()
}

func (s *Server) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stateLocked()
}

func (s *Server) stateLocked() State {
	if s.stop == nil {
		if s.failed != nil {
			return State{Error: s.failed.Error()}
		}
		return State{}
	}
	code, err := qr.Encode(s.link, qr.M)
	if err != nil {
		return State{On: true, Error: err.Error()}
	}
	code.Scale = 6
	return State{On: true, QR: "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())}
}

// Set turns pairing on or off. Turning it off forgets the token, so every
// phone that scanned the old code is locked out.
func (s *Server) Set(on bool) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !on {
		if s.stop != nil {
			s.stop()
			s.stop = nil
		}
		s.link, s.failed = "", nil
		if err := os.Remove(s.tokenPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return State{}, err
		}
		return State{}, nil
	}
	if s.stop == nil {
		if err := s.startLocked(); err != nil {
			return State{}, err
		}
	}
	return s.stateLocked(), nil
}

func (s *Server) token() (string, error) {
	b, err := os.ReadFile(s.tokenPath())
	if t := strings.TrimSpace(string(b)); err == nil && len(t) >= 32 {
		return t, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	raw := make([]byte, 24)
	rand.Read(raw)
	t := hex.EncodeToString(raw)
	return t, os.WriteFile(s.tokenPath(), []byte(t+"\n"), 0o600)
}

func (s *Server) cert() (tls.Certificate, error) {
	if b, err := os.ReadFile(s.certPath()); err == nil {
		if c, err := tls.X509KeyPair(b, b); err == nil {
			return c, nil
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "afk"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(20, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	kb, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	b := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kb})...)
	if err := os.WriteFile(s.certPath(), b, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(b, b)
}

func (s *Server) startLocked() (err error) {
	defer func() { s.failed = err }()
	token, err := s.token()
	if err != nil {
		return err
	}
	cert, err := s.cert()
	if err != nil {
		return err
	}
	lc := net.ListenConfig{KeepAlive: 15 * time.Second}
	rawLn, err := lc.Listen(context.Background(), "tcp", ":"+strconv.Itoa(s.Port))
	if err != nil {
		return fmt.Errorf("port %d: %w", s.Port, err)
	}
	ln := tls.NewListener(rawLn, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	// websockets are hijacked and outlive Close, so they hang off this context
	ctx, cancel := context.WithCancel(context.Background())
	srv := &http.Server{
		Handler:           gui.Handler(s.Paths, token),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go srv.Serve(ln)
	s.stop = func() {
		cancel()
		srv.Close()
	}
	sum := sha256.Sum256(cert.Certificate[0])
	s.link = link(addresses(), ln.Addr().(*net.TCPAddr).Port, token, hex.EncodeToString(sum[:]))
	return nil
}

func link(hosts []string, port int, token, fingerprint string) string {
	q := url.Values{"h": {strings.Join(hosts, ",")}, "p": {strconv.Itoa(port)}, "t": {token}, "f": {fingerprint}}
	return "afk://pair?" + q.Encode()
}

// addresses are the IPv4 addresses a phone could reach this machine at, home
// networks first.
func addresses() []string {
	var lan, other []string
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || virtual(i.Name) {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || n.IP.IsLinkLocalUnicast() {
				continue
			}
			if n.IP.IsPrivate() {
				lan = append(lan, n.IP.String())
			} else {
				other = append(other, n.IP.String())
			}
		}
	}
	return append(lan, other...)
}

func virtual(name string) bool {
	for _, p := range []string{"docker", "br-", "veth", "virbr"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}
