//go:build mage

package main

import "github.com/magefile/mage/sh"

var Default = Build

// Build builds afk, afkd and the afk-gui window into bin/.
func Build() error {
	if err := sh.RunV("go", "build", "-C", "..", "-trimpath", "-o", "bin/", "./cmd/afk", "./cmd/afkd"); err != nil {
		return err
	}
	return sh.RunWithV(map[string]string{"CGO_ENABLED": "1"},
		"go", "build", "-C", "..", "-trimpath", "-tags", "desktop,production,webkit2_41", "-o", "bin/", "./cmd/afk-gui")
}

// Catalog refreshes the embedded models.dev snapshot.
func Catalog() error {
	return sh.RunV("go", "run", "-C", "..", "./cmd/catgen")
}
