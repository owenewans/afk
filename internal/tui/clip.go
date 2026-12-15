package tui

import (
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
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
