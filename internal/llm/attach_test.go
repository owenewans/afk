package llm

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachments(t *testing.T) {
	dir := t.TempDir()
	var small bytes.Buffer
	png.Encode(&small, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	pic, txt := filepath.Join(dir, "shot.png"), filepath.Join(dir, "notes.txt")
	os.WriteFile(pic, small.Bytes(), 0o600)
	os.WriteFile(txt, []byte("hello"), 0o600)
	b64 := base64.StdEncoding.EncodeToString(small.Bytes())

	msg := UserText("look")
	msg.Parts = append(msg.Parts, Part{Kind: File, Text: pic}, Part{Kind: File, Text: txt})
	r := Request{Messages: []Message{msg}}

	bodies := map[string]func(Model) any{
		"anthropic": func(m Model) any { return (&AnthropicMessages{}).body(m, r) },
		"claude": func(m Model) any {
			b, _, _, _ := (&AnthropicMessages{}).oauthBody(m, r, Auth{Bearer: "t"})
			return b
		},
		"openai":    func(m Model) any { return (&OpenAICompletions{}).body(m, r) },
		"responses": func(m Model) any { return (&OpenAIResponses{}).body(m, r) },
		"google":    func(m Model) any { return (&GoogleGenerateContent{}).body(m, r) },
	}
	for name, body := range bodies {
		for _, vision := range []bool{true, false} {
			raw, _ := json.Marshal(body(Model{ID: "x", Image: vision}))
			s := string(raw)
			if !strings.Contains(s, "look") || !strings.Contains(s, pic) || !strings.Contains(s, txt) {
				t.Errorf("%s vision=%v: text or paths missing: %s", name, vision, s)
			}
			if strings.Contains(s, b64) != vision {
				t.Errorf("%s vision=%v: picture sent = %v", name, vision, !vision)
			}
		}
	}
	if len(msg.Parts) != 3 || msg.Text() != "look" {
		t.Fatalf("the stored message must not change: %+v", msg)
	}
}

func TestLargeImageIsScaledDown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wide.png")
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4000, 100)))
	os.WriteFile(path, b.Bytes(), 0o600)
	p, ok := loadImage(path)
	if !ok || p.Mime != "image/jpeg" {
		t.Fatalf("%v %v", ok, p.Mime)
	}
	raw, _ := base64.StdEncoding.DecodeString(p.Data)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 2000 || cfg.Height != 50 {
		t.Fatalf("%+v %v", cfg, err)
	}
}
