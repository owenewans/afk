// Package notes finds markdown notes in ~/.afk (global) and .afk (project) and
// renders a light index for the system prompt. The model reads a note with cat.
package notes

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxNotes = 50
	maxUse   = 160
)

type Note struct {
	Rel  string // slash path relative to its notes dir, e.g. go/testing.md
	Path string // absolute path
	Use  string // when to use it
}

// Find returns the project .afk found by walking up from workdir (never the
// global dir itself), and the global dir. Project overrides global by Rel.
func Find(global, workdir string) []Note {
	byRel := map[string]Note{}
	for _, n := range scan(global, true) {
		byRel[n.Rel] = n
	}
	if pd := projectDir(global, workdir); pd != "" {
		for _, n := range scan(pd, false) {
			byRel[n.Rel] = n
		}
	}
	out := make([]Note, 0, len(byRel))
	for _, n := range byRel {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out
}

func projectDir(global, workdir string) string {
	g, _ := filepath.Abs(global)
	for d, _ := filepath.Abs(workdir); ; {
		c := filepath.Join(d, ".afk")
		if st, err := os.Stat(c); err == nil && st.IsDir() && c != g {
			return c
		}
		p := filepath.Dir(d)
		if p == d {
			return ""
		}
		d = p
	}
}

func scan(root string, isGlobal bool) []Note {
	var out []Note
	filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if e.IsDir() {
			// the global dir also holds sessions and state
			if isGlobal && rel == "sessions" || strings.HasPrefix(e.Name(), ".") && rel != "." {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(e.Name(), ".md") || strings.HasPrefix(e.Name(), ".") {
			return nil
		}
		out = append(out, Note{Rel: filepath.ToSlash(rel), Path: p, Use: use(p)})
		return nil
	})
	return out
}

// use reads `use: ...` from optional --- frontmatter; `description:` (the
// skill format of other agents) is taken when there is no use line.
func use(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return ""
	}
	desc := ""
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "---" {
			break
		}
		if v, ok := strings.CutPrefix(l, "use:"); ok {
			return clip(v)
		}
		if v, ok := strings.CutPrefix(l, "description:"); ok && desc == "" {
			desc = clip(v)
		}
	}
	return desc
}

// Index renders one line per note, capped. Empty when there are no notes.
func Index(ns []Note) string {
	if len(ns) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Notes (read one with cat when its condition applies):")
	for i, n := range ns {
		if i == maxNotes {
			fmt.Fprintf(&b, "\n... %d more in the same folders", len(ns)-i)
			break
		}
		b.WriteString("\n" + n.Path)
		if n.Use != "" {
			b.WriteString(" - " + n.Use)
		}
	}
	return b.String()
}

func clip(v string) string {
	v = strings.Trim(strings.TrimSpace(v), `"'`)
	if len([]rune(v)) > maxUse {
		v = string([]rune(v)[:maxUse])
	}
	return v
}
