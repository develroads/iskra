// The scenes of the comparison (tools/compare) in Bubble Tea v2, with lipgloss and bubbles.
package main

import (
	"os"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// iskra's dark theme, so that the screens are the same.
var (
	muted    = lipgloss.NewStyle().Foreground(lipgloss.Color("#a7abb1"))
	accent   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff9044"))
	good     = lipgloss.NewStyle().Foreground(lipgloss.Color("#63d18f"))
	border   = lipgloss.NewStyle().Foreground(lipgloss.Color("#6f737b"))
	surface  = lipgloss.NewStyle().Foreground(lipgloss.Color("#e6e6e8")).Background(lipgloss.Color("#26282d"))
	selected = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffe3d1")).Background(lipgloss.Color("#4a2c18"))
	bold     = lipgloss.NewStyle().Bold(true)
)

// hints is a line of keys and what they do.
func hints(kv ...string) string {
	s := ""
	for i := 0; i < len(kv); i += 2 {
		if i > 0 {
			s += border.Render(" · ")
		}
		s += kv[i] + " " + muted.Render(kv[i+1])
	}
	return s
}

func main() {
	meter()
	scene, n := "", 0
	if len(os.Args) > 1 {
		scene = os.Args[1]
	}
	if len(os.Args) > 2 {
		n, _ = strconv.Atoi(os.Args[2])
	}
	var m tea.Model
	switch scene {
	case "table":
		m = newTable(n)
	case "bars":
		m = newBars()
	case "prompts":
		m = newPrompts()
	default:
		os.Stderr.WriteString("usage: table ROWS | bars | prompts\n")
		return
	}
	if _, err := tea.NewProgram(m).Run(); err != nil {
		os.Exit(1)
	}
}
