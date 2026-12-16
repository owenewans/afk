package daemon

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/owenewans/afk/internal/proto"
)

func TestImage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	png := []byte("\x89PNG\r\n\x1a\nrest")
	os.WriteFile(filepath.Join(dir, "a b.png"), png, 0o600)
	os.WriteFile(filepath.Join(dir, "v.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o600)
	os.WriteFile(filepath.Join(dir, "secret.png"), []byte("not a picture"), 0o600)
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.png"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &Daemon{live: map[string]*live{"s": {meta: Meta{Workdir: dir}}}}
	for path, want := range map[string]string{
		"a b.png":                     "image/png",
		filepath.Join(dir, "a b.png"): "image/png",
		"file://" + dir + "/a b.png":  "image/png",
		"~/a b.png":                   "image/png",
		"v.svg":                       "image/svg+xml",
		"secret.png":                  "",
		"pipe.png":                    "",
		"missing.png":                 "",
		".":                           "",
	} {
		got, err := d.image(proto.ImageParams{ID: "s", Path: path})
		if got.Mime != want || (err == nil) != (want != "") {
			t.Errorf("%s: %q, %v; want %q", path, got.Mime, err, want)
		}
	}
}
