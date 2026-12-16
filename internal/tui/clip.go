package tui

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/owenewans/afk/internal/proto"
	"github.com/owenewans/afk/internal/rpc"
)

// localTool lets tests keep the real clipboard untouched.
var localTool = true

// copyCmd puts s on the clipboard. The terminal is asked through OSC 52, which
// also works over ssh; a local clipboard tool is tried as well, because not
// every terminal honours OSC 52.
func copyCmd(s string) tea.Cmd {
	local := func() tea.Msg {
		if !localTool {
			return nil
		}
		for _, c := range [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "-ib"}, {"pbcopy"}} {
			if path, err := exec.LookPath(c[0]); err == nil {
				cmd := exec.Command(path, c[1:]...)
				cmd.Stdin = strings.NewReader(s)
				if cmd.Run() == nil {
					break
				}
			}
		}
		return nil
	}
	return tea.Batch(tea.SetClipboard(s), local)
}

type pastedMsg struct{ path string }

// pasteCmd answers ctrl+v. A terminal only ever pastes text, so a picture is
// read from the clipboard here and uploaded; anything else is the text field's.
func pasteCmd(cl *rpc.Client) tea.Cmd {
	return func() tea.Msg {
		if !localTool {
			return nil
		}
		out, _ := exec.Command("wl-paste", "--list-types").Output()
		mime := pictureType(strings.Fields(string(out)))
		if mime == "" {
			return textarea.Paste()
		}
		data, err := exec.Command("wl-paste", "--type", mime).Output()
		if err != nil {
			return noteMsg{"clipboard: " + err.Error(), true}
		}
		path, err := putFile(cl, "image."+strings.TrimPrefix(mime, "image/"), data)
		if err != nil {
			return noteMsg{err.Error(), true}
		}
		return pastedMsg{path}
	}
}

func pictureType(offered []string) string {
	for _, t := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
		if slices.Contains(offered, t) {
			return t
		}
	}
	return ""
}

func putFile(cl *rpc.Client, name string, data []byte) (string, error) {
	const step = 2 << 20
	var res proto.FilePutResult
	for at := 0; at == 0 || at < len(data); at += step {
		p := proto.FilePutParams{Path: res.Path, Data: data[at:min(at+step, len(data))]}
		if at == 0 {
			p.Name = name
		}
		if err := cl.Call(context.Background(), proto.MFilePut, p, &res); err != nil {
			return "", err
		}
	}
	return res.Path, nil
}

// imageTag is how a pasted picture stands in the text. Deleting it from the
// message takes the picture out.
func imageTag(n int) string { return fmt.Sprintf("[image %d]", n) }
