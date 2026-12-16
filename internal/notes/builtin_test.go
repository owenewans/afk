package notes

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallRollsOutOnceAndRespectsTheUser(t *testing.T) {
	g := t.TempDir()
	if err := Install(g); err != nil {
		t.Fatal(err)
	}
	ns := Find(g, t.TempDir())
	want, _ := fs.Glob(builtin, "builtin/*.md")
	if len(ns) != len(want) || len(want) == 0 {
		t.Fatalf("builtin notes not installed: %d", len(ns))
	}
	for _, n := range ns {
		if n.Use == "" {
			t.Errorf("%s has no use line", n.Rel)
		}
	}

	// the user edits one and deletes another
	os.WriteFile(filepath.Join(g, "commit.md"), []byte("mine"), 0o644)
	os.Remove(filepath.Join(g, "init.md"))
	if err := Install(g); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(g, "commit.md")); string(b) != "mine" {
		t.Error("an edited note was overwritten")
	}
	if _, err := os.Stat(filepath.Join(g, "init.md")); err == nil {
		t.Error("a deleted note came back")
	}
	if idx := Index(Find(g, t.TempDir())); !strings.Contains(idx, "readme.md - writing or restyling") {
		t.Errorf("index:\n%s", idx)
	}
}
