//go:build mage

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"

	"github.com/magefile/mage/sh"
)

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

const zxing = "https://repo1.maven.org/maven2/com/google/zxing/core/3.5.3/core-3.5.3.jar"
const zxingSum = "8d8064c1636fdaef7189dd9055c7d59950a8940a12f2293956446ec3c109fd82"

// Apk builds the android app into bin/afk.apk. It needs ANDROID_HOME (with
// build-tools and a platform) and a JDK 17 in PATH. It signs with
// $AFK_KEYSTORE, by default ~/.config/afk/android.keystore, made on first use.
func Apk() error {
	sdk := os.Getenv("ANDROID_HOME")
	if sdk == "" {
		return errors.New("set ANDROID_HOME")
	}
	tools, err := newest(filepath.Join(sdk, "build-tools", "*"))
	if err != nil {
		return err
	}
	platform, err := newest(filepath.Join(sdk, "platforms", "android-*"))
	if err != nil {
		return err
	}
	jar := filepath.Join(platform, "android.jar")
	out, err := filepath.Abs("../bin/apk")
	if err != nil {
		return err
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(out, "classes"), 0o755); err != nil {
		return err
	}
	lib := filepath.Join(out, "zxing.jar")
	if err := fetch(zxing, zxingSum, lib); err != nil {
		return err
	}
	key, pass, err := keystore()
	if err != nil {
		return err
	}
	sources, _ := filepath.Glob("../android/src/dev/owenewans/afk/*.java")
	res, raw, aligned := filepath.Join(out, "res.zip"), filepath.Join(out, "raw.apk"), filepath.Join(out, "aligned.apk")
	steps := [][]string{
		{filepath.Join(tools, "aapt2"), "compile", "--dir", "../android/res", "-o", res},
		{filepath.Join(tools, "aapt2"), "link", "-o", raw, "-I", jar, "--manifest", "../android/AndroidManifest.xml",
			"--min-sdk-version", "26", "--target-sdk-version", "35", "--version-code", "1", "--version-name", "0.1.0", res},
		append([]string{"javac", "-nowarn", "-encoding", "utf-8", "-source", "11", "-target", "11", "-classpath", jar + ":" + lib, "-d", filepath.Join(out, "classes")}, sources...),
		{"jar", "cf", filepath.Join(out, "app.jar"), "-C", filepath.Join(out, "classes"), "."},
		{filepath.Join(tools, "d8"), "--release", "--min-api", "26", "--lib", jar, "--output", out, filepath.Join(out, "app.jar"), lib},
		{"jar", "uf", raw, "-C", out, "classes.dex"},
		{filepath.Join(tools, "zipalign"), "-f", "4", raw, aligned},
		{filepath.Join(tools, "apksigner"), "sign", "--ks", key, "--ks-pass", "file:" + pass, "--out", "../bin/afk.apk", aligned},
	}
	for _, s := range steps {
		if err := sh.RunV(s[0], s[1:]...); err != nil {
			return err
		}
	}
	return nil
}

func newest(pattern string) (string, error) {
	m, _ := filepath.Glob(pattern)
	if len(m) == 0 {
		return "", fmt.Errorf("nothing matches %s", pattern)
	}
	sort.Strings(m)
	return m[len(m)-1], nil
}

func fetch(url, sum, to string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(b)); resp.StatusCode != 200 || got != sum {
		return fmt.Errorf("%s: %s, sha256 %s", url, resp.Status, got)
	}
	return os.WriteFile(to, b, 0o644)
}

func keystore() (key, pass string, err error) {
	key = os.Getenv("AFK_KEYSTORE")
	if key == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", "", err
		}
		key = filepath.Join(dir, "afk", "android.keystore")
	}
	pass = key + ".pass"
	if _, err := os.Stat(key); err == nil {
		return key, pass, nil
	}
	if err := os.MkdirAll(filepath.Dir(key), 0o700); err != nil {
		return "", "", err
	}
	raw := make([]byte, 24)
	rand.Read(raw)
	if err := os.WriteFile(pass, []byte(hex.EncodeToString(raw)), 0o600); err != nil {
		return "", "", err
	}
	return key, pass, sh.RunV("keytool", "-genkeypair", "-keystore", key, "-storepass:file", pass,
		"-alias", "afk", "-keyalg", "RSA", "-keysize", "3072", "-validity", "10000", "-dname", "CN=afk")
}
