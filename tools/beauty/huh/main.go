// The questions of a new app on one page, as huh's own example has them, and the work after them as Bubble Tea's
// package manager example does. It makes nothing.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

func main() {
	name, template, features, sure := "", "Web app", []string{"Tests", "Linter"}, true
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Project name").Placeholder("my-app").Value(&name).Validate(func(s string) error {
			if s == "" {
				return errors.New("it needs a name")
			}
			return nil
		}),
		huh.NewSelect[string]().Title("Template").Options(
			huh.NewOption("Web app, server and pages", "Web app"),
			huh.NewOption("API, JSON over HTTP", "API"),
			huh.NewOption("Worker, jobs from a queue", "Worker"),
			huh.NewOption("Static site, no server", "Static site")).Value(&template),
		huh.NewMultiSelect[string]().Title("Features").Options(
			huh.NewOption("Tests, on every push", "Tests"),
			huh.NewOption("Linter, with fixes", "Linter"),
			huh.NewOption("Docker image, 42 MB", "Docker image"),
			huh.NewOption("Preview deploys, one a branch", "Preview deploys")).Value(&features).
			Height(5), // the title and all four: without it huh 2.0.3 hides the last one,
		huh.NewConfirm().Title("Create it?").Value(&sure),
	).Title("zest new\n")).WithTheme(charm(lipgloss.HasDarkBackground(os.Stdin, os.Stdout)))
	if err := form.Run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if !sure {
		fmt.Println("Nothing was created.")
		return
	}
	if _, err := tea.NewProgram(newWork()).Run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	word := lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Render
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%s with %s.\n\nNext: %s, then %s", lipgloss.NewStyle().Bold(true).Render("Created "+name),
		word(template), word(strings.Join(features, ", ")), word("cd "+name), word("zest dev"))
	lipgloss.Println(lipgloss.NewStyle().Width(50).BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("63")).Padding(1, 2).Render(b.String()))
}

// charm is huh's default theme for the terminal's background, which its upgrade guide leaves the program to ask for. In 2.0.3 it has the
// light and the dark value of the options' text and of the button not chosen the wrong way round: put right here, as in huh 1.
func charm(dark bool) huh.Theme {
	return huh.ThemeFunc(func(bool) *huh.Styles {
		pick := lipgloss.LightDark(dark)
		text, button := pick(lipgloss.Color("235"), lipgloss.Color("252")), pick(lipgloss.Color("252"), lipgloss.Color("237"))
		t := huh.ThemeCharm(dark)
		for _, f := range []*huh.FieldStyles{&t.Focused, &t.Blurred} {
			f.Option, f.UnselectedOption = f.Option.Foreground(text), f.UnselectedOption.Foreground(text)
			f.BlurredButton = f.BlurredButton.Foreground(text).Background(button)
		}
		return t
	})
}

var steps = []struct {
	name string
	n    int // ticks of 100 ms
}{{"Write the files", 6}, {"Install packages", 40}, {"Set up Git", 6}}

type work struct {
	at, done int
	spin     spinner.Model
	bar      progress.Model
}

type tick struct{}

func next() tea.Cmd { return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return tick{} }) }

func newWork() work {
	s := spinner.New()
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("63"))
	return work{spin: s, bar: progress.New(progress.WithDefaultBlend(), progress.WithWidth(32), progress.WithoutPercentage())}
}

func (m work) Init() tea.Cmd { return tea.Batch(next(), m.spin.Tick) }

func (m work) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	case tick:
		if m.done++; m.done < steps[m.at].n {
			return m, next()
		}
		line := tea.Printf("%s %s", lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Render("✓"), steps[m.at].name)
		if m.at, m.done = m.at+1, 0; m.at == len(steps) {
			return m, tea.Sequence(line, tea.Quit)
		}
		return m, tea.Batch(line, next())
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m work) View() tea.View {
	if m.at == len(steps) {
		return tea.NewView("")
	}
	s := steps[m.at]
	line := m.spin.View() + " " + lipgloss.NewStyle().Foreground(lipgloss.Color("211")).Render(s.name)
	if s.n == 40 {
		line += "  " + m.bar.ViewAs(float64(m.done)/40) + fmt.Sprintf(" %2d/40", m.done)
	}
	return tea.NewView(line)
}
