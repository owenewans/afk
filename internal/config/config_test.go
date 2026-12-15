package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetKeepsTheRestOfTheFile(t *testing.T) {
	p := Paths{Home: filepath.Join(t.TempDir(), "h")}

	if err := Set(p, "theme", "gray"); err != nil { // creates the file
		t.Fatal(err)
	}
	if c, _ := Load(p); c.Theme != "gray" {
		t.Fatalf("theme = %q", c.Theme)
	}

	src := "# mine\nmodel = \"a/b\"\n\n[context]\nnudge_pct = 70\n"
	os.WriteFile(p.Config(), []byte(src), 0o644)
	Set(p, "theme", "mono") // new key goes above the first table
	Set(p, "model", "c/d")  // existing key is replaced in place
	Set(p, "theme", "gray") // and replaced again, not duplicated

	b, _ := os.ReadFile(p.Config())
	want := "# mine\nmodel = \"c/d\"\ntheme = \"gray\"\n\n[context]\nnudge_pct = 70\n"
	if string(b) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", b, want)
	}
	c, err := Load(p)
	if err != nil || c.Context.NudgePct != 70 || c.Model != "c/d" || c.Theme != "gray" {
		t.Fatalf("%+v %v", c, err)
	}
}
