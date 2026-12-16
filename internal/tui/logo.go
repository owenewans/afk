package tui

// The logo is a braille spinner: it turns while something is going on and
// stands still otherwise.
var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// logoLines renders the logo; with alive it turns at tick frame.
func (m Model) logoLines(frame int, alive bool) []string {
	f := 0
	if alive {
		f = frame / 2 % len(spinner) // a step every other tick, ~80ms
	}
	return []string{m.st.accent.Render(spinner[f])}
}
