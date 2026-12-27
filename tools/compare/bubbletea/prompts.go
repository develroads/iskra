package main

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// promptsModel asks for one of some, then for a line of text.
type promptsModel struct {
	options []string
	at      int
	chosen  bool
	name    textinput.Model
	done    bool
}

func newPrompts() promptsModel {
	name := textinput.New()
	name.Prompt = ""
	name.SetVirtualCursor(false)
	return promptsModel{options: []string{"development", "staging", "preview", "production", "backup"}, name: name}
}

func (m promptsModel) Init() tea.Cmd { return nil }

func (m promptsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if msg, ok := msg.(tea.KeyPressMsg); ok {
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Interrupt
		case "enter":
			if m.chosen {
				m.done = true
				return m, tea.Quit
			}
			m.chosen = true
			return m, m.name.Focus()
		case "up":
			if !m.chosen {
				m.at = max(m.at-1, 0)
			}
		case "down":
			if !m.chosen {
				m.at = min(m.at+1, len(m.options)-1)
			}
		}
	}
	var cmd tea.Cmd
	m.name, cmd = m.name.Update(msg)
	return m, cmd
}

func (m promptsModel) View() tea.View {
	var b strings.Builder
	bar := accent.Render("│") + "  "
	if !m.chosen {
		b.WriteString(accent.Render("◆") + "  " + bold.Render("Where to?") + "\n")
		for i, o := range m.options {
			if i == m.at {
				b.WriteString(bar + accent.Render("●") + " " + bold.Render(o) + "\n")
			} else {
				b.WriteString(bar + muted.Render("○") + " " + o + "\n")
			}
		}
		b.WriteString(accent.Render("└") + "  " + hints("↑↓", "move", "enter", "select", "/", "filter", "esc", "cancel"))
		return tea.NewView(b.String())
	}
	answered := func(q, a string) string {
		return good.Render("◇") + "  " + muted.Render(q) + "\n" + border.Render("│") + "  " + a + "\n"
	}
	b.WriteString(answered("Where to?", m.options[m.at]))
	if m.done {
		b.WriteString(answered("Release name", m.name.Value()))
		return tea.NewView(b.String())
	}
	b.WriteString(accent.Render("◆") + "  " + bold.Render("Release name") + "\n" + bar + m.name.View() + "\n")
	b.WriteString(accent.Render("└") + "  " + hints("enter", "confirm", "esc", "cancel"))
	v := tea.NewView(b.String())
	if c := m.name.Cursor(); c != nil {
		c.X, c.Y = c.X+3, 3
		v.Cursor = c
	}
	return v
}
