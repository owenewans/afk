package tui

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	_ "golang.org/x/image/webp"

	"github.com/charmbracelet/x/ansi"

	"github.com/owenewans/afk/internal/proto"
)

// Pictures an answer shows with ![alt](path). afkd reads the file, bubbletea
// draws it (kitty, sixel or half blocks, whatever the terminal can do).

type picture struct {
	img    image.Image // nil while loading, and for good when it failed
	failed bool
}

type pictureMsg struct {
	key string
	img image.Image
}

var reImage = regexp.MustCompile(`!\[([^\]]*)\]\((<[^>\n]+>|[^)\s]+)\)`)

// imagePaths lists the local files a line of markdown shows.
func imagePaths(line string) []string {
	var out []string
	for _, mm := range reImage.FindAllStringSubmatch(line, -1) {
		p := strings.TrimSuffix(strings.TrimPrefix(mm[2], "<"), ">")
		if u, err := url.PathUnescape(p); err == nil {
			p = u
		}
		low := strings.ToLower(p)
		if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "data:") {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (m Model) picKey(path string) string { return m.sid + "\x01" + path }

// loadPictures asks afkd for the pictures on screen that nobody asked for yet.
func (m Model) loadPictures(fullScan bool) (Model, tea.Cmd) {
	if m.cl == nil || m.sid == "" || len(m.items) == 0 {
		return m, nil
	}
	start := 0
	if !fullScan {
		start = len(m.items) - 1
	}
	var cmds []tea.Cmd
	for _, it := range m.items[start:] {
		if it.kind != kAssistant || !strings.Contains(it.text, "![") {
			continue
		}
		for _, line := range strings.Split(it.text, "\n") {
			for _, path := range imagePaths(line) {
				key := m.picKey(path)
				if _, ok := m.pics[key]; ok {
					continue
				}
				m.pics[key] = picture{}
				cl, p := m.cl, proto.ImageParams{ID: m.sid, Path: path}
				cmds = append(cmds, func() tea.Msg {
					var res proto.ImageResult
					if cl.Call(context.Background(), proto.MImage, p, &res) != nil {
						return pictureMsg{key: key}
					}
					img, _ := decodePicture(res.Data)
					return pictureMsg{key, img}
				})
			}
		}
	}
	return m, tea.Batch(cmds...)
}

func decodePicture(b []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.Width*cfg.Height > 64<<20 {
		return nil, errors.New("too many pixels")
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	return img, err
}

// retryPictures forgets the failed ones: the file may exist by now.
func (m Model) retryPictures() {
	for k, p := range m.pics {
		if p.failed {
			delete(m.pics, k)
		}
	}
}

// pictureBox is the size of a picture on screen, in cells: its natural size,
// made smaller to fit the chat.
func (m Model) pictureBox(img image.Image) (cols, rows int) {
	cw, ch := float64(m.cellW), float64(m.cellH)
	if cw <= 0 || ch <= 0 {
		cw, ch = 10, 20
	}
	w, h := float64(img.Bounds().Dx()), float64(img.Bounds().Dy())
	scale := min(1, float64(min(100, m.w-3))*cw/w, float64(max(4, min(24, m.h*3/5)))*ch/h)
	return max(1, int(math.Round(w*scale/cw))), max(1, int(math.Round(h*scale/ch)))
}

// pictureLines reserves the rows a loaded picture takes. Each row is a marker
// that placePictures turns into an empty line with the picture over it.
func (m Model) pictureLines(path string) []mdLine {
	key := m.picKey(path)
	p := m.pics[key]
	if p.img == nil {
		return nil
	}
	_, rows := m.pictureBox(p.img)
	out := make([]mdLine, rows)
	for i := range out {
		out[i] = mdLine{{t: "\x00" + strconv.Itoa(i) + "\x00" + key}}
	}
	return out
}

func isPictureLine(l mdLine) bool {
	return len(l) == 1 && strings.HasPrefix(l[0].t, "\x00")
}

// placePictures blanks the marker rows among the chat's visible rows and says
// where their pictures go.
func (m Model) placePictures(rows []string) []tea.Image {
	var out []tea.Image
	last, lastY := "", 0
	for y, l := range rows {
		if !strings.HasPrefix(l, "\x00") {
			continue
		}
		rows[y] = ""
		num, key, _ := strings.Cut(l[1:], "\x00")
		i, _ := strconv.Atoi(num)
		if len(out) > 0 && key == last && y-i == lastY {
			out[len(out)-1].Clip.Max.Y = y + 1
			continue
		}
		p := m.pics[key]
		if p.img == nil {
			continue
		}
		cols, h := m.pictureBox(p.img)
		clip := image.Rect(0, max(y, len(m.toasts)), m.w, y+1) // notifications stay on top
		out = append(out, tea.Image{Image: p.img, Key: key, X: 1, Y: y - i, Width: cols, Height: h, Clip: &clip})
		last, lastY = key, y-i
	}
	return out
}

// spaces that all look the same and all differ to the renderer
var blanks = []rune{' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' ', ' '}

// pinRows makes every row unlike any other, at its end where nothing shows.
// Bubble Tea scrolls rows that moved with a hardware scroll, which drags sixel
// pixels along to places it then never clears; rows that never match are
// redrawn instead.
func pinRows(rows []string, width int) {
	for y, l := range rows {
		pad := width - 2 - ansi.StringWidth(l)
		if pad < 0 {
			continue
		}
		rows[y] = l + strings.Repeat(" ", pad) + string([]rune{blanks[y%len(blanks)], blanks[y/len(blanks)%len(blanks)]})
	}
}
