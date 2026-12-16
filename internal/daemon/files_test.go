package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/proto"
)

func TestFilePut(t *testing.T) {
	d := &Daemon{Paths: config.Paths{Home: t.TempDir()}}
	res, err := d.filePut(proto.FilePutParams{Name: "../../отчёт 1.txt", Data: []byte("one ")})
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(d.Paths.Home, "files")
	if filepath.Base(res.Path) != "отчёт 1.txt" || filepath.Dir(filepath.Dir(res.Path)) != root {
		t.Fatalf("stored at %s", res.Path)
	}
	if _, err := d.filePut(proto.FilePutParams{Path: res.Path, Data: []byte("two")}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(res.Path); string(b) != "one two" {
		t.Fatalf("content %q", b)
	}
	outside := filepath.Join(d.Paths.Home, "auth.json")
	os.WriteFile(outside, []byte("{}"), 0o600)
	for _, p := range []string{outside, root + "/x/../../auth.json", "/etc/passwd"} {
		if _, err := d.filePut(proto.FilePutParams{Path: p, Data: []byte("x")}); err == nil {
			t.Errorf("wrote to %s", p)
		}
	}
}
