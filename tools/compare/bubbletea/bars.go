package main

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	cyan  = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
	green = lipgloss.NewStyle().Foreground(lipgloss.Green)
	faint = lipgloss.NewStyle().Faint(true)
)

type stepMsg struct{}

// barsModel turns a spinner over two bars for five seconds, a step of the work every 50 ms.
type barsModel struct {
	spin      spinner.Model
	run, done progress.Model
	begun     time.Time
	took      time.Duration
	step      int
}

func newBars() barsModel {
	bar := func(c lipgloss.Style) progress.Model {
		p := progress.New(progress.WithWidth(30), progress.WithoutPercentage(), progress.WithFillCharacters('━', '─'),
			progress.WithColors(c.GetForeground()))
		p.EmptyColor = lipgloss.BrightBlack
		return p
	}
	dots := spinner.Spinner{Frames: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}, FPS: 80 * time.Millisecond}
	return barsModel{spin: spinner.New(spinner.WithSpinner(dots), spinner.WithStyle(cyan)), run: bar(cyan), done: bar(green), begun: time.Now()}
}

func work() tea.Cmd {
	return tea.Every(50*time.Millisecond, func(time.Time) tea.Msg { return stepMsg{} })
}

func (m barsModel) Init() tea.Cmd { return tea.Batch(m.spin.Tick, work()) }

func (m barsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case stepMsg:
		m.step++
		if m.step == 100 {
			m.took = time.Since(m.begun)
			return m, tea.Quit
		}
		return m, work()
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Interrupt
		}
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m barsModel) View() tea.View {
	took, mark := m.took, green.Render("✓")
	if took == 0 {
		took, mark = time.Since(m.begun), m.spin.View()
	}
	var b strings.Builder
	b.WriteString(mark + "  deploy  " + faint.Render(duration(took)) + "\n")
	b.WriteString(m.bar("api", 100, took) + "\n" + m.bar("web", 200, took) + "\n")
	return tea.NewView(b.String())
}

func (m barsModel) bar(name string, total int, took time.Duration) string {
	cur := total * m.step / 100
	rate := float64(cur) / took.Seconds()
	bar, mark, tail := m.run, cyan.Render("↑"), ""
	if m.took > 0 {
		bar, mark, tail = m.done, green.Render("✓"), fmt.Sprintf("  %d/s avg  %s", int(rate), duration(took))
	} else if m.step >= 10 {
		tail = fmt.Sprintf("  %d/s  ETA %s", int(rate), duration(time.Duration(float64(total-cur)/rate*1e9)))
	}
	return "   " + mark + "  " + name + "  " + bar.ViewAs(float64(m.step)/100) + fmt.Sprintf("  %3d%%  ", m.step) +
		fmt.Sprintf("%-10s", fmt.Sprintf("%d of %d", cur, total)) + faint.Render(tail)
}

func duration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f s", d.Truncate(100*time.Millisecond).Seconds())
}
