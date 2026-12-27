package ui_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

func sizes() *ui.Select {
	return &ui.Select{Question: "Which size?", Flag: "--size", Options: []ui.Option{
		{Name: "small", Note: "2 GB"}, {Name: "medium", Note: "8 GB"}, {Name: "large", Note: "none left", Off: true},
	}}
}

// TestReadmePicture: the question in the README is drawn as it says.
func TestReadmePicture(t *testing.T) {
	b, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	if s := testkit.InPlace(sizes(), 80, 24).Text(); !strings.Contains(string(b), "```\n"+strings.TrimRight(s, "\n")+"\n```\n") {
		t.Errorf("the README has not this picture:\n%s", s)
	}
}

// A question as a person sees it, here without a terminal (testkit): a program calls ui.Ask(t, size).
func ExampleSelect() {
	size := sizes()
	s := testkit.InPlace(size, 80, 24)
	fmt.Println(s.Text())

	s.Key(term.KeyDown)
	s.Key(term.KeyEnter)
	fmt.Println(size.Options[size.Chosen()].Name)
	// Output:
	// ◆  Which size?
	// │  ● small   2 GB
	// │  ○ medium  8 GB
	// │  – large   none left
	// │
	// ╰  ↑↓ move · enter select · / filter · esc cancel
	//
	// medium
}

// A step that is asked only after some answers, and the way back.
func ExampleFlow() {
	db := &ui.Select{Question: "Database", Options: []ui.Option{{Name: "Postgres"}, {Name: "SQLite"}}}
	password := &ui.Text{Question: "Password", Secret: true}
	sure := &ui.Confirm{Question: "Create it?"}
	flow := &ui.Flow{Title: "new project", Steps: []ui.Step{
		{Ask: db},
		{Ask: password, If: func() bool { return db.Chosen() == 0 }},
		{Ask: sure},
	}}
	s := testkit.InPlace(flow, 80, 24)
	s.Key(term.KeyEnter)              // Postgres
	s.Key(term.KeyTab, term.ModShift) // back
	s.Key(term.KeyDown)
	s.Key(term.KeyEnter) // SQLite, which has no password
	fmt.Println(s.Text())

	s.Type("y")
	fmt.Println(flow.Answered(password), sure.Yes())
	// Output:
	// ╭  new project
	// │
	// ◇  Database   SQLite
	// │
	// ◆  Create it?
	// │
	// │     Yes      › No
	// │
	// ╰  y/n answer · enter select · shift+tab back · esc cancel
	//
	// false true
}

// Rows with an ID: the mark follows its row when the rows change.
func ExampleTableView() {
	type service struct {
		id    uint64
		name  string
		state string
	}
	rows := []service{{1, "api", "up"}, {2, "mail", "down"}, {3, "web", "up"}}
	table := &ui.TableView{
		Cols:  []ui.Col{{Head: "NAME"}, {Head: "STATE"}},
		Count: len(rows),
		Cell: func(row, col int) (string, draw.Style) {
			if col == 0 {
				return rows[row].name, draw.Style{}
			}
			return rows[row].state, draw.Style{}
		},
		ID: func(row int) uint64 { return rows[row].id },
	}
	s := testkit.Full(table, 40, 6)
	s.Key(term.KeyDown) // mail

	rows = append([]service{{4, "auth", "up"}}, rows...) // a new first row
	table.Count = len(rows)
	table.Refresh()
	fmt.Println(s.Text())
	fmt.Println(rows[table.At()].name)
	// Output:
	// NAME      STATE
	//  auth      up
	//  api       up
	// ▎mail      down
	//  web       up
	//  3/4 · ↑↓ move · / filter
	//
	// mail
}

// status is a widget: a mark and a word, never a colour alone.
type status struct{ ok bool }

func (w *status) Height(width int) (least, want int) { return 1, 1 }

func (w *status) Draw(f *ui.Frame) {
	mark, st, word := f.Look.Glyphs.OK, f.Look.Theme.OK, "healthy"
	if !w.ok {
		mark, st, word = f.Look.Glyphs.Fail, f.Look.Theme.Fail, "down"
	}
	x := f.S.Text(0, 0, mark, st)
	f.S.Text(x+1, 0, word, f.Look.Theme.Text)
}

func (w *status) Event(ev term.Event) ui.Result {
	if ev.Kind != term.KindKey || ev.Key != ' ' {
		return ui.Ignored
	}
	w.ok = !w.ok
	return ui.Used
}

// A widget of a program's own.
func ExampleWidget() {
	s := testkit.Full(&status{}, 20, 1)
	fmt.Println(s.Text())
	s.Type(" ")
	fmt.Println(s.Text())
	// Output:
	// ✗ down
	//
	// ✓ healthy
}

// Widgets that a program places itself, with one that has the keys.
func ExampleGroup() {
	left, right := &status{}, &status{}
	p := &pair{g: ui.NewGroup(left, right)}
	s := testkit.Full(p, 30, 1)
	s.Key(term.KeyTab)
	s.Type(" ")
	fmt.Println(s.Text())
	// Output:
	// ✗ down          ✓ healthy
}

type pair struct {
	g     *ui.Group
	rects [2]layout.Rect
}

func (p *pair) Height(width int) (least, want int) { return 1, 1 }
func (p *pair) Event(ev term.Event) ui.Result      { return p.g.Event(ev) }
func (p *pair) Keys(dst []ui.Binding) []ui.Binding { return p.g.Keys(dst) }
func (p *pair) Draw(f *ui.Frame) {
	for i, r := range layout.Row(p.rects[:0], layout.Rect{W: f.W, H: f.H}, 2, []layout.Track{layout.Fr(1), layout.Fr(1)}) {
		p.g.Draw(f, i, r)
	}
}
