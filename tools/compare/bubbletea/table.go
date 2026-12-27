package main

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const keep = 1000 // the log's lines

var regions = [4]string{"fra", "iad", "sin", "syd"}

type lineMsg string
type linesMsg []string

type tableModel struct {
	table         table.Model
	log           viewport.Model
	lines         []string
	total         int
	width, height int
	feed          chan string
}

func newTable(n int) tableModel {
	rows := make([]table.Row, n)
	for i := range rows {
		rows[i] = table.Row{"", fmt.Sprintf("%06d", i+1), fmt.Sprintf("service-%d", i+1), regions[i%4],
			fmt.Sprintf("%5d  ", i*7919%10000), "up"}
	}
	rows[0][0] = " ›"
	m := tableModel{feed: make(chan string, 256), log: viewport.New()}
	for i := range 100 {
		m.lines = append(m.lines, logLine(i))
	}
	m.total = 100
	m.table = table.New(table.WithFocused(true), table.WithRows(rows), table.WithColumns(columns(60)),
		table.WithStyles(table.Styles{Header: muted, Cell: lipgloss.NewStyle(), Selected: selected}))
	return m
}

func columns(w int) []table.Column {
	return []table.Column{{Title: "", Width: 3}, {Title: "ID", Width: 8}, {Title: "NAME", Width: 14},
		{Title: "REGION", Width: 8}, {Title: "REQ/S", Width: 7}, {Title: "STATE", Width: max(w-40, 5)}}
}

func logLine(i int) string {
	return fmt.Sprintf("%06d GET /v1/items/%d 200 %dms", i, i*31%9973, i%97)
}

func (m tableModel) Init() tea.Cmd { return nil }

// stream sends 10,000 lines, in a burst or 5,000 a second.
func (m tableModel) stream(paced bool) {
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for i := range 10000 {
		if paced && i%5 == 0 {
			<-tick.C
		}
		m.feed <- logLine(100 + i)
	}
}

// next waits for a line, as Bubble Tea's realtime example does; all waits for one and takes what else is there.
func (m tableModel) next() tea.Msg { return lineMsg(<-m.feed) }

func (m tableModel) all() tea.Msg {
	lines := linesMsg{<-m.feed}
	for len(lines) < cap(m.feed) {
		select {
		case l := <-m.feed:
			lines = append(lines, l)
		default:
			return lines
		}
	}
	return lines
}

func (m *tableModel) add(lines ...string) {
	m.lines = append(m.lines, lines...)
	m.lines = m.lines[max(len(m.lines)-keep, 0):]
	m.total += len(lines)
	m.log.SetContentLines(m.lines)
	m.log.GotoBottom()
}

// move moves the selection and the mark in its first column, drawn once.
func (m *tableModel) move(d int) {
	rows, at := m.table.Rows(), m.table.Cursor()
	rows[at][0] = ""
	rows[min(max(at+d, 0), len(rows)-1)][0] = " ›"
	if d > 0 {
		m.table.MoveDown(d)
	} else {
		m.table.MoveUp(-d)
	}
}

func (m tableModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.table.SetColumns(columns(m.width / 2))
		m.table.SetWidth(m.width / 2)
		m.table.SetHeight(m.height - 3)
		m.log.SetWidth(m.width - m.width/2 - 1)
		m.log.SetHeight(m.height - 4)
		m.log.SetContentLines(m.lines)
		m.log.GotoBottom()
	case lineMsg:
		m.add(string(msg))
		return m, m.next
	case linesMsg:
		m.add(msg...)
		return m, m.all
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "down":
			m.move(1)
		case "up":
			m.move(-1)
		case "x": // the state of the row marked
			row := m.table.SelectedRow()
			if row[5] == "up" {
				row[5] = "uP"
			} else {
				row[5] = "up"
			}
			m.table.UpdateViewport()
		case "b", "p":
			go m.stream(msg.String() == "p")
			return m, m.next
		case "B", "P":
			go m.stream(msg.String() == "P")
			return m, m.all
		}
	}
	return m, nil
}

func (m tableModel) View() tea.View {
	if m.width == 0 {
		return tea.NewView("")
	}
	left, right := m.width/2, m.width-m.width/2-1
	foot := " " + muted.Render(fmt.Sprintf("%d/%s", m.table.Cursor()+1, count(len(m.table.Rows())))) + border.Render(" · ") +
		hints("↑↓", "move", "/", "filter")
	total := count(len(m.lines)) + " lines "
	if dropped := m.total - len(m.lines); dropped > 0 {
		total = count(len(m.lines)) + " lines, " + count(dropped) + " dropped "
	}
	head := surface.Bold(true).Render(" log") +
		surface.Foreground(lipgloss.Color("#a7abb1")).Width(right-4).Align(lipgloss.Right).Render(total)
	state := accent.Render("◆") + " following   " + hints("q", "quit", "/", "search", "p", "pause", "w", "wrap", "?", "keys")
	body := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(left).Render(m.table.View()+"\n"+foot),
		lipgloss.NewStyle().Border(lipgloss.NormalBorder(), false, false, false, true).BorderForeground(border.GetForeground()).
			Render(lipgloss.JoinVertical(lipgloss.Left, head, m.log.View(), state)))
	top := accent.Render("─") + accent.Bold(true).Render("› Services ") + accent.Render(strings.Repeat("─", left-12)) +
		border.Render("┬─") + muted.Render("─ Log ") + border.Render(strings.Repeat("─", right-7))
	bottom := border.Render(strings.Repeat("─", left) + "┴" + strings.Repeat("─", right))
	v := tea.NewView(lipgloss.JoinVertical(lipgloss.Left, top, body, bottom))
	v.AltScreen = true
	return v
}

// count is a number with its thousands apart.
func count(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}
