package notes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func w(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProjectOverridesGlobalAndWalksUp(t *testing.T) {
	root := t.TempDir()
	g := filepath.Join(root, "home", ".afk")
	w(t, filepath.Join(g, "a.md"), "---\nuse: global a\n---\nbody")
	w(t, filepath.Join(g, "go", "t.md"), "no frontmatter")
	w(t, filepath.Join(g, "sessions", "x.md"), "skip")
	w(t, filepath.Join(g, "config.toml"), "x")
	proj := filepath.Join(root, "proj")
	w(t, filepath.Join(proj, ".afk", "a.md"), "---\nuse: \"project a\"\n---\n")
	deep := filepath.Join(proj, "src", "pkg")
	os.MkdirAll(deep, 0o755)

	ns := Find(g, deep)
	if len(ns) != 2 || ns[0].Rel != "a.md" || ns[0].Use != "project a" || !strings.HasPrefix(ns[0].Path, proj) || ns[1].Rel != "go/t.md" {
		t.Fatalf("notes = %+v", ns)
	}
	idx := Index(ns)
	if !strings.Contains(idx, "a.md - project a") || strings.Contains(idx, "sessions") {
		t.Fatalf("index = %q", idx)
	}
}

func TestGlobalDirIsNotTreatedAsProjectAndEmptyIndex(t *testing.T) {
	home := t.TempDir()
	g := filepath.Join(home, ".afk")
	os.MkdirAll(g, 0o755)
	if ns := Find(g, home); len(ns) != 0 || Index(ns) != "" {
		t.Fatal("no notes expected")
	}
}

func TestIndexCap(t *testing.T) {
	var ns []Note
	for i := 0; i < maxNotes+5; i++ {
		ns = append(ns, Note{Path: "/n/" + string(rune('a'+i%26)) + ".md"})
	}
	if !strings.Contains(Index(ns), "5 more") {
		t.Fatal("cap line missing")
	}
}
