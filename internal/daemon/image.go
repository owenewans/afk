package daemon

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/owenewans/afk/internal/proto"
)

const imageMax = 32 << 20

// image reads a picture an answer refers to. A relative path is taken from
// the session's working directory, like everything the agent runs.
func (d *Daemon) image(p proto.ImageParams) (proto.ImageResult, error) {
	l, err := d.get(p.ID)
	if err != nil {
		return proto.ImageResult{}, err
	}
	l.mu.Lock()
	dir := l.meta.Workdir
	l.mu.Unlock()

	path := strings.TrimPrefix(p.Path, "file://")
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	st, err := os.Stat(path)
	if err != nil {
		return proto.ImageResult{}, err
	}
	if !st.Mode().IsRegular() { // a fifo or a device would hang the read
		return proto.ImageResult{}, errors.New("not a file")
	}
	f, err := os.Open(path)
	if err != nil {
		return proto.ImageResult{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, imageMax+1))
	if err != nil {
		return proto.ImageResult{}, err
	}
	if len(b) > imageMax {
		return proto.ImageResult{}, fmt.Errorf("image is over %d MB", imageMax>>20)
	}
	mime := http.DetectContentType(b)
	switch {
	case mime == "image/png", mime == "image/jpeg", mime == "image/gif", mime == "image/webp":
	case strings.EqualFold(filepath.Ext(path), ".svg") && strings.HasPrefix(mime, "text/"):
		mime = "image/svg+xml"
	default:
		return proto.ImageResult{}, errors.New("not an image")
	}
	return proto.ImageResult{Mime: mime, Data: b}, nil
}
