package notes

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed builtin
var builtin embed.FS

// installed lists the builtin files ever written to the global dir, one per
// line, so a note the user deleted is not brought back.
const installed = ".installed"

// Install rolls the builtin notes out into the global dir: a file that was
// never installed and is missing is written. Existing files, including the
// user's edits, are never overwritten.
func Install(global string) error {
	if err := os.MkdirAll(global, 0o700); err != nil {
		return err
	}
	mark := filepath.Join(global, installed)
	b, _ := os.ReadFile(mark)
	done := strings.Fields(string(b))
	added := false
	err := fs.WalkDir(builtin, "builtin", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, "builtin/")
		if slices.Contains(done, rel) {
			return nil
		}
		done, added = append(done, rel), true
		dst := filepath.Join(global, filepath.FromSlash(rel))
		if _, err := os.Stat(dst); err == nil {
			return nil // the user already has a file there
		}
		data, err := builtin.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil || !added {
		return err
	}
	return os.WriteFile(mark, []byte(strings.Join(done, "\n")+"\n"), 0o644)
}
