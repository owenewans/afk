//go:build mage

package main

import "github.com/magefile/mage/sh"

var Default = Build

// Build builds afk and afkd into bin/.
func Build() error {
	return sh.RunV("go", "build", "-C", "..", "-trimpath", "-o", "bin/", "./cmd/afk", "./cmd/afkd")
}

// Catalog refreshes the embedded models.dev snapshot.
func Catalog() error {
	return sh.RunV("go", "run", "-C", "..", "./cmd/catgen")
}
