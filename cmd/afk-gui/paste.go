//go:build desktop

package main

import (
	"context"
	"encoding/base64"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ClipboardItem is what ClipboardPaste hands to the webview: either files/images
// read straight from the Wayland clipboard, or plain text.
type ClipboardItem struct {
	Kind  string          `json:"kind"`
	Text  string          `json:"text,omitempty"`
	Files []ClipboardFile `json:"files,omitempty"`
}

// ClipboardFile is one pasted image or local file, base64-encoded for upload().
type ClipboardFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Data string `json:"data"`
}

// ClipboardPaste reads the clipboard via wl-paste because WebKitGTK on Wayland
// does not populate clipboardData.files for pasted images.
func (a *App) ClipboardPaste() ClipboardItem {
	typesRaw, err := wlPaste(1*time.Second, "--list-types")
	if err != nil {
		return ClipboardItem{}
	}
	types := map[string]bool{}
	for _, line := range strings.Split(string(typesRaw), "\n") {
		if t := strings.TrimSpace(line); t != "" {
			types[t] = true
		}
	}

	if types["text/uri-list"] {
		if raw, err := wlPaste(2*time.Second, "--no-newline", "--type", "text/uri-list"); err == nil {
			var files []ClipboardFile
			for _, line := range strings.Split(string(raw), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				u, err := url.Parse(line)
				if err != nil || u.Scheme != "file" {
					continue
				}
				p, err := url.PathUnescape(u.Path)
				if err != nil {
					p = u.Path
				}
				st, err := os.Stat(p)
				if err != nil || st.IsDir() || st.Size() > 32<<20 {
					continue
				}
				data, err := os.ReadFile(p)
				if err != nil {
					continue
				}
				mt := mime.TypeByExtension(filepath.Ext(p))
				if mt == "" {
					mt = http.DetectContentType(data)
				}
				files = append(files, ClipboardFile{
					Name: filepath.Base(p),
					Type: mt,
					Data: base64.StdEncoding.EncodeToString(data),
				})
			}
			if len(files) > 0 {
				return ClipboardItem{Kind: "files", Files: files}
			}
		}
	}

	for _, img := range []struct{ mime, ext string }{
		{"image/png", "png"},
		{"image/jpeg", "jpg"},
		{"image/webp", "webp"},
		{"image/gif", "gif"},
		{"image/avif", "avif"},
	} {
		if !types[img.mime] {
			continue
		}
		data, err := wlPaste(3*time.Second, "--type", img.mime)
		if err != nil || len(data) == 0 {
			continue
		}
		return ClipboardItem{
			Kind: "files",
			Files: []ClipboardFile{{
				Name: "pasted." + img.ext,
				Type: img.mime,
				Data: base64.StdEncoding.EncodeToString(data),
			}},
		}
	}

	if data, err := wlPaste(2*time.Second, "--no-newline", "--type", "text"); err == nil && len(data) == 0 {
		return ClipboardItem{}
	} else if err == nil {
		return ClipboardItem{Kind: "text", Text: string(data)}
	}
	return ClipboardItem{}
}

func wlPaste(timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return exec.CommandContext(ctx, "wl-paste", args...).Output()
}
