package ui_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

type app struct {
	*ui.Flow
	name, pass *ui.Text
	db, region *ui.Select
	with       *ui.MultiSelect
	yes        *ui.Confirm
}

func newApp() *app {
	a := &app{name: &ui.Text{Question: "Name", Flag: "--name"}, pass: &ui.Text{Question: "Password", Secret: true},
		db:     &ui.Select{Question: "Database", Flag: "--db", Options: []ui.Option{{Name: "Postgres"}, {Name: "SQLite"}}},
		region: &ui.Select{Question: "Region", Options: zones(20)},
		with:   &ui.MultiSelect{Question: "Add", Options: zones(3)}, yes: &ui.Confirm{Question: "Sure?"}}
	a.Flow = &ui.Flow{Title: "new app", Steps: []ui.Step{{Ask: a.name}, {Ask: a.db},
		{Ask: a.pass, If: func() bool { return a.db.Chosen() == 0 }}, {Ask: a.region}, {Ask: a.with}, {Ask: a.yes}}}
	return a
}

const enter, down = term.KeyEnter, term.KeyDown

func back(s *testkit.Stage) ui.Result { return s.Key(term.KeyTab, term.ModShift) }

// open is the question that has the keys.
func open(s *testkit.Stage) string {
	for l := range strings.Lines(s.Text()) {
		if q, ok := strings.CutPrefix(l, "◆  "); ok {
			return strings.TrimSpace(q)
		}
	}
	return ""
}

func TestFlow(t *testing.T) {
	a := newApp()
	s := testkit.InPlace(a.Flow, 80, 60)
	if back(s); open(s) != "Name" || strings.Contains(s.Text(), "back") {
		t.Errorf("back from the first:\n%s", s.Text())
	}
	s.Type("x")
	s.Key(enter)
	has(t, s, "╭  new app\n│\n◇  Name   x\n│\n◆  Database\n", "shift+tab back")
	s.Key(enter)
	if open(s) != "Password" {
		t.Fatalf("%s", s.Text())
	}
	has(t, s, "enter confirm · shift+tab back · esc cancel")
	s.Type("hunter2")
	s.Key(enter)
	s.Key(enter)
	s.Type(" ")
	s.Key(enter)
	if a.Answered(a.yes) || !a.Answered(a.with) {
		t.Error("the open one is no answer, the one before is")
	}
	if s.Type("y") != ui.Finished || string(a.pass.Bytes()) != "hunter2" || a.with.Chosen()[0] != 0 || !a.yes.Yes() || !a.Answered(a.yes) {
		t.Errorf("%v\n%s", s.Result, s.Text())
	}
	if got := s.Text(); strings.Contains(got, "hunter") || !strings.HasSuffix(got, "\n◇  Sure?      Yes\n") {
		t.Errorf("%s", got)
	}
}

// TestFlowBack: back, with the answer marked; over a step that was skipped; and an answer changed there changes what is
// asked after it, while the rest keeps what it had.
func TestFlowBack(t *testing.T) {
	a := newApp()
	s := testkit.InPlace(a.Flow, 80, 60)
	s.Type("x")
	s.Key(enter)
	s.Key(down) // SQLite: no password
	s.Key(enter)
	for range 3 {
		s.Key(down)
	}
	s.Key(enter)
	if open(s) != "Add" {
		t.Fatalf("%s", s.Text())
	}
	back(s)
	if has(t, s, "● Zone 3"); open(s) != "Region" || a.region.Chosen() != -1 {
		t.Errorf("not back with its mark, or answered still: %d", a.region.Chosen())
	}
	s.Key(enter)
	back(s)
	back(s) // over the password, which was not asked
	if a.region.Chosen() != -1 || a.Answered(a.region) {
		t.Error("a step after the open one counts as answered")
	}
	has(t, s, "◆  Database", "● SQLite")
	if got := s.Text(); strings.Contains(got, "Region") || strings.Count(got, "Database") != 1 {
		t.Errorf("a step after it is there, or it is twice:\n%s", got)
	}
	s.Key(term.KeyUp)
	s.Key(enter)
	if open(s) != "Password" {
		t.Fatalf("the condition is not asked again:\n%s", s.Text())
	}
	s.Type("half")
	if back(s); len(a.pass.Bytes()) != 0 {
		t.Errorf("half a secret is kept: %q", a.pass.Bytes())
	}
	s.Key(enter)
	s.Type("secret")
	s.Key(enter)
	has(t, s, "● Zone 3")
	s.Key(enter) // and now SQLite after all
	for open(s) != "Database" {
		back(s)
	}
	s.Key(down)
	s.Key(enter)
	if open(s) != "Region" || a.Answered(a.pass) || len(a.pass.Bytes()) != 0 {
		t.Errorf("a skipped step answers still: %q", a.pass.Bytes())
	}
	back(s)
	back(s)
	s.Type("y")
	s.Key(enter)
	if a.name.Value() != "xy" {
		t.Errorf("the text is not kept: %q", a.name.Value())
	}
}

// TestFlowSkipped: a Select, a MultiSelect and a Confirm that the way no longer leads past are unanswered.
func TestFlowSkipped(t *testing.T) {
	on := &ui.Confirm{Question: "More?", Default: true}
	sel, many, sure := &ui.Select{Options: zones(2)}, &ui.MultiSelect{Options: zones(2)}, &ui.Confirm{Default: true}
	if1 := func() bool { return on.Yes() }
	line := &ui.Text{Question: "Line"}
	f := &ui.Flow{Steps: []ui.Step{{Ask: on}, {Ask: sel, If: if1}, {Ask: line, If: if1}, {Ask: many, If: if1}, {Ask: sure, If: if1}, {Ask: &ui.Confirm{Question: "End?"}}}}
	s := testkit.InPlace(f, 80, 60)
	s.Key(enter)
	s.Key(enter)
	s.Type("typed")
	s.Key(enter)
	s.Type("a")
	s.Key(enter)
	s.Key(enter)
	if sel.Chosen() != 0 || len(many.Chosen()) != 2 || !sure.Yes() {
		t.Fatal("not answered")
	}
	for range 5 {
		back(s)
	}
	s.Type("ny")
	if s.Result != ui.Finished || sel.Chosen() != -1 || many.Chosen() != nil || sure.Yes() || line.Value() != "" || f.Answered(sel) || !f.Answered(on) {
		t.Errorf("%v: %d %v %v", s.Result, sel.Chosen(), many.Chosen(), sure.Yes())
	}
}

// TestFlowEnds: Esc and Ctrl-C give all of it up, and wipe the secret; nothing to ask is no question; a step that
// cannot be answered ends it and says why; asked again it begins again, with what it held.
func TestFlowEnds(t *testing.T) {
	for _, k := range []struct {
		k term.Key
		m term.Mod
	}{{term.KeyEscape, 0}, {'c', term.ModCtrl}} {
		a := newApp()
		s := testkit.InPlace(a.Flow, 80, 60)
		s.Type("x")
		s.Key(enter)
		s.Key(enter)
		s.Type("hunter2")
		s.Key(enter)
		if s.Key(k.k, k.m) != ui.GaveUp || len(a.pass.Bytes()) != 0 || a.Answered(a.region) {
			t.Errorf("%v, the secret %q", s.Result, a.pass.Bytes())
		}
		has(t, s, "◇  Password   ********\n│\n", "–  Region\n│  cancelled\n")
		if s = testkit.InPlace(a.Flow, 80, 60); open(s) != "Name" || a.name.Value() != "x" {
			t.Errorf("asked again:\n%s", s.Text())
		}
	}
	never := func() bool { return false }
	f := &ui.Flow{Title: "x", Steps: []ui.Step{{Ask: &ui.Confirm{}, If: never}, {Ask: &ui.MultiSelect{}}}}
	if done, err := f.Open(); !done || err != nil {
		t.Errorf("%v %v", done, err)
	}
	if done, err := (&ui.Flow{Steps: []ui.Step{{Ask: &ui.Select{}}}}).Open(); !done || err != term.ErrNoAnswer {
		t.Errorf("%v %v", done, err)
	}
	f = &ui.Flow{Steps: []ui.Step{{Ask: &ui.Confirm{Question: "a"}}, {Ask: &ui.MultiSelect{Question: "b"}}, {Ask: &ui.Confirm{Question: "c"}}, {Ask: &ui.Select{Question: "d"}}}}
	s := testkit.InPlace(f, 80, 60)
	s.Type("y")
	if has(t, s, "◇  b   none"); open(s) != "c" {
		t.Errorf("%s", s.Text())
	}
	if back(s); open(s) != "a" { // b was never asked
		t.Errorf("%s", s.Text())
	}
	if s.Type("yy"); s.Result != ui.GaveUp || f.Err() != term.ErrNoAnswer {
		t.Errorf("%v %v", s.Result, f.Err())
	}
	has(t, s, "–  d\n│  no answer it could take\n")
}

func eight() (*ui.Flow, []string) {
	f := &ui.Flow{Title: "eight"}
	var all []string
	for i := range 8 {
		o := zones(9)
		for k := range o {
			o[k].Name = fmt.Sprintf("answer %d.%d", i, k)
		}
		all = append(all, o[i].Name)
		f.Steps = append(f.Steps, ui.Step{Ask: &ui.Select{Question: fmt.Sprintf("Question %d", i), Options: o, Default: i}})
	}
	return f, all
}

// TestFlowRoom: in every window the open step has the row it is answered in, no question is there twice, the frame is
// full where something is left out; and at the end, from 10 rows on, every one of eight answers is there.
func TestFlowRoom(t *testing.T) {
	for n := 2 * 2; n <= 2*60; n++ {
		rows, cols := n/2, 60-n%2*36 // in 24 columns an answer has no room beside its question
		f, all := eight()
		s := testkit.InPlace(f, cols, rows)
		for i := range 8 {
			got := s.Text()
			n := strings.Count(got, "\n")
			if rows >= 4 && (open(s) != fmt.Sprintf("Question %d", i) || !strings.Contains(got, "● "+all[i])) {
				t.Fatalf("%d rows, step %d: no room to answer:\n%s", rows, i, got)
			}
			seen := 0
			for k := range 8 {
				c := strings.Count(got, fmt.Sprintf("Question %d", k))
				if seen += c; c > 1 {
					t.Fatalf("%d rows: twice:\n%s", rows, got)
				}
			}
			if strings.Contains(got, "\n\n") || n >= rows || seen <= i && n != rows-1 {
				t.Fatalf("%d rows, step %d: a hole, or too high:\n%s", rows, i, got)
			}
			if hid := i + 1 - seen; hid > 0 && rows > 8 && !strings.Contains(got, fmt.Sprintf("… %d answered before", hid)) {
				t.Fatalf("%d rows, step %d: %d left out and not counted:\n%s", rows, i, hid, got)
			}
			if i > 2 && rows > 5 { // and there and back
				back(s)
				if open(s) != fmt.Sprintf("Question %d", i-1) {
					t.Fatalf("%d rows: back:\n%s", rows, s.Text())
				}
				s.Key(enter)
			}
			s.Key(enter)
		}
		got := s.Text()
		for _, a := range all {
			if rows >= 10 && cols == 60 && strings.Count(got, a) != 1 {
				t.Fatalf("%d rows: %q is not there once at the end:\n%s", rows, a, got)
			}
		}
		if strings.Contains(got, "\n\n") || rows > 27 && strings.Count(got, "\n") != 2+8+(60-cols)/36*(8*2-1) {
			t.Fatalf("%d rows, the end:\n%s", rows, got)
		}
	}
}

// TestFlowResize: any size at any time, and the way back to a large one shows all again.
func TestFlowResize(t *testing.T) {
	a := newApp()
	s := testkit.InPlace(a.Flow, 80, 60)
	s.Type("x")
	s.Key(enter)
	s.Key(enter)
	s.Type("pw")
	s.Key(enter)
	s.Type("/zone 1")
	was := s.Text()
	for cols := 1; cols < 90; cols += 3 {
		for rows := 1; rows < 40; rows += 2 {
			s.Cols, s.Rows = cols, rows
			if got := s.Text(); cols > 20 && rows > 5 && !strings.Contains(got, "/ zone 1") {
				t.Fatalf("%d by %d:\n%s", cols, rows, got)
			}
		}
	}
	if s.Cols, s.Rows = 80, 60; s.Text() != was {
		t.Errorf("%s\nwas\n%s", s.Text(), was)
	}
}

// TestFlowPane: in a pane, never opened by a host, it is drawn within its part and its mouse is the open step's.
func TestFlowPane(t *testing.T) {
	m := &mouse{}
	f := &ui.Flow{Title: "t", Steps: []ui.Step{{Ask: &ui.Confirm{Question: "a"}}, {Ask: m}}}
	c := draw.NewScreen(60, 20)
	fr := ui.NewFrame(c, nil, 0)
	f.Event(term.Event{Kind: term.KindKey, Key: 'y'})
	fr.Draw(f, layout.Rect{X: 5, Y: 3, W: 40, H: 9}, true)
	if got := string(c.AppendRow(nil, 7)); got != "     here" {
		t.Errorf("%q", got)
	}
	if f.Event(term.Event{Kind: term.KindMouse, X: 2, Y: 4}) != ui.Used || m.y != 0 || f.Event(term.Event{Kind: term.KindMouse, Y: 1}) != ui.Ignored {
		t.Errorf("the mouse at %d", m.y)
	}
	if f.Event(term.Event{Kind: term.KindKey, Key: 'c', Mod: term.ModCtrl}) != ui.GaveUp {
		t.Error("Ctrl-C is left to a step that does not know it")
	}
}

type mouse struct{ y int }

func (m *mouse) Height(int) (int, int) { return 1, 1 }
func (m *mouse) Draw(f *ui.Frame)      { f.S.Text(0, 0, "here", draw.Style{}) }
func (m *mouse) Line(*term.Term) error { return errors.New("no") }
func (m *mouse) Event(ev term.Event) ui.Result {
	m.y = ev.Y
	return ui.Used
}

// TestFlowZeroAlloc: no frame of a flow of eight steps allocates, on its way, tight, folded, ended; nor of work.
func TestFlowZeroAlloc(t *testing.T) {
	f, _ := eight()
	s := testkit.InPlace(f, 80, 60)
	for i := range 9 {
		for _, rows := range []int{60, 20, 9} {
			s.Rows = rows
			if a := allocs.In(allocs.Frames, s.Frames()); a != 0 {
				t.Errorf("%v allocs a frame, %d answered, %d rows", a, i, rows)
			}
		}
		s.Rows = 60
		s.Key(enter)
	}
	a := newApp()
	s = testkit.InPlace(a.Flow, 80, 60)
	s.Type("x")
	s.Key(enter)
	s.Key(enter)
	for range 2 { // a Text with the way back, then folded
		if n := allocs.In(allocs.Frames, s.Frames()); n != 0 {
			t.Errorf("%v allocs a frame with a Text", n)
		}
		s.Type("pw")
		s.Key(enter)
		s.Rows = 12
	}
	w := work()
	w.End(ui.Done, "all of it", "more")
	if n := allocs.In(allocs.Frames, testkit.Full(w, 80, 20).Frames()); n != 0 {
		t.Errorf("%v allocs a frame of work", n)
	}
}

func work() *ui.Work {
	w := &ui.Work{Board: ui.NewMulti()}
	w.Board.End(w.Board.Spin("first", 0, 0), ui.Done, "", 1e9)
	w.Board.Spin("second", 0, 1e9)
	w.Board.Bar("part", 100, ui.Count, 1, 1e9)
	return w
}

func TestWork(t *testing.T) {
	w := &ui.Work{Board: ui.NewMulti()}
	if _, ok := testkit.InPlace(w, 60, 60).Next(); !ok {
		t.Error("a line that begins later would not be seen")
	}
	w.End(ui.Done, "x")
	if _, ok := testkit.InPlace(w, 60, 60).Next(); ok {
		t.Error("it moves after its end")
	}
	w = work()
	s := testkit.InPlace(w, 60, 60)
	s.Now = 1e9
	has(t, s, "│\n✓  first", "\n◆  second", "\n│  ↑  part")
	if at, ok := s.Next(); !ok || at <= s.Now {
		t.Error("it does not move")
	}
	if s.Key(term.KeyEscape) != ui.Ignored || strings.Contains(s.Text(), "cancelled") {
		t.Error("Esc ends work")
	}
	s.Key('c', term.ModCtrl)
	has(t, s, "│\n–  cancelled\n")
	still := &ui.Work{Board: ui.NewMulti()}
	q := testkit.InPlace(still, 60, 60)
	q.Key('c', term.ModCtrl)
	if _, ok := q.Next(); !ok {
		t.Error("a line that begins while it is put in order would not be seen")
	}
	if still.End(ui.Done); !strings.Contains(q.Text(), "–  cancelled") {
		t.Errorf("cancelled, with a mark of success:\n%s", q.Text())
	}
	w.End(ui.Failed, "Nothing was made", "why")
	has(t, s, "│\n✗  Nothing was made\n   why\n")
	w.End(ui.Done, "Made")
	for rows := 2; rows < 9; rows++ { // the closing line goes before the board
		if s.Rows = rows; !strings.Contains(s.Text(), "╰  Made") {
			t.Errorf("%d rows:\n%s", rows, s.Text())
		}
	}
}

// TestFlowStates: without colour the states of a flow and of work still differ.
func TestFlowStates(t *testing.T) {
	was := map[string]int{}
	see := func(s *testkit.Stage) {
		s.Look = ui.Look{Theme: &ui.Sixteen, Glyphs: &ui.ASCII}
		if o, ok := was[s.Text()]; ok {
			t.Errorf("%d and %d look alike:\n%s", o, len(was), s.Text())
		}
		was[s.Text()] = len(was)
	}
	a := newApp()
	s := testkit.InPlace(a.Flow, 80, 60)
	see(s)
	for _, k := range []term.Key{'x', enter, enter, 'p', enter, enter, enter, 'n'} {
		s.Key(k)
		see(s)
	}
	s = testkit.InPlace(newApp().Flow, 80, 60)
	s.Key(term.KeyEscape)
	see(s)
	for _, st := range []ui.State{ui.Running, ui.Done, ui.Failed} {
		w := work()
		if st != ui.Running {
			w.End(st, "same")
		}
		see(testkit.InPlace(w, 60, 60))
	}
}

func BenchmarkFlow(b *testing.B) {
	f, _ := eight()
	s := testkit.InPlace(f, 80, 24)
	for range 7 {
		s.Key(enter)
	}
	draw := s.Frames()
	b.ReportAllocs()
	for b.Loop() {
		draw()
	}
}
