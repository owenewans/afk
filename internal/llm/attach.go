package llm

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"strings"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// What providers accept without complaint; anything above is scaled down.
const (
	imageBytes = 3_500_000
	imageSide  = 2000
)

// withFiles turns the attachments of a user message into what a model gets:
// their paths as text, and for a model with vision the pictures themselves.
func withFiles(m Message, vision bool) Message {
	var parts, pics []Part
	var paths []string
	for _, p := range m.Parts {
		if p.Kind != File {
			parts = append(parts, p)
			continue
		}
		paths = append(paths, p.Text)
		if vision {
			if pic, ok := loadImage(p.Text); ok {
				pics = append(pics, pic)
			}
		}
	}
	if len(paths) == 0 {
		return m
	}
	note := "Attached files:\n" + strings.Join(paths, "\n")
	if strings.TrimSpace(m.Text()) != "" {
		note = "\n\n" + note
	}
	m.Parts = append(append(parts, Part{Kind: Text, Text: note}), pics...)
	return m
}

func loadImage(path string) (Part, bool) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<20 {
		return Part{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Part{}, false
	}
	mime := http.DetectContentType(b)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		return Part{}, false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width*cfg.Height > 100<<20 {
		return Part{}, false
	}
	if len(b) > imageBytes || max(cfg.Width, cfg.Height) > imageSide {
		src, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return Part{}, false
		}
		scale := min(1, float64(imageSide)/float64(max(cfg.Width, cfg.Height)))
		dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(cfg.Width)*scale)), max(1, int(float64(cfg.Height)*scale))))
		draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src) // jpeg has no transparency
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
		var out bytes.Buffer
		if jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85}) != nil {
			return Part{}, false
		}
		b, mime = out.Bytes(), "image/jpeg"
	}
	return Part{Kind: Image, Mime: mime, Data: base64.StdEncoding.EncodeToString(b)}, true
}

// Images are the pictures of a transformed message.
func (m Message) Images() []Part {
	var out []Part
	for _, p := range m.Parts {
		if p.Kind == Image {
			out = append(out, p)
		}
	}
	return out
}

func (p Part) dataURL() string { return "data:" + p.Mime + ";base64," + p.Data }
