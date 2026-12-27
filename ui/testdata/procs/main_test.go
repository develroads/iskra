package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

func now(f func()) { f() }

func demo(t *testing.T, cols, rows int) (*App, *Demo, *testkit.Stage) {
	t.Helper()
	d := NewDemo(40)
	a := New(d, 2*time.Second, 99999)
	s := testkit.Full(a.Root(), cols, rows)
	s.Now = 1e9
	step(t, a, 1)
	return a, d, s
}

// step reads n times, and does what waits, as Work does.
func step(t *testing.T, a *App, n int) {
	t.Helper()
	for range n {
		if err := a.Refresh(now); err != nil {
			t.Fatal(err)
		}
		look(a)
	}
}

func look(a *App) {
	select {
	case p := <-a.look:
		a.command(now, p)
	default:
	}
}

// marked is the one marked, as a frame shows it.
func (a *App) marked(s *testkit.Stage) Proc { s.Text(); return a.rows[a.table.At()] }

func TestMarkFollows(t *testing.T) {
	a, d, s := demo(t, 100, 32)
	if top := a.marked(s); slices.ContainsFunc(a.rows, func(p Proc) bool { return p.CPU > top.CPU }) {
		t.Errorf("at first %s is marked, not the busiest", top.label())
	}
	s.Key(term.KeyDown)
	s.Key(term.KeyDown)
	p := a.marked(s)
	places := map[string]bool{}
	for range 60 {
		step(t, a, 1)
		if !slices.ContainsFunc(d.rows, func(q Proc) bool { return q.same(&p) }) {
			break
		}
		if q := a.marked(s); !q.same(&p) {
			t.Fatalf("the mark went from %s to %s", p.label(), q.label())
		}
		text := s.Text()
		i := strings.LastIndex(text, "\n▎") + 1
		line, _, _ := strings.Cut(text[max(i, 0):], "\n")
		if !strings.Contains(line, p.pid+" ") {
			t.Fatalf("the row marked is %q, want %s", line, p.label())
		}
		places[text[:max(i, 0)]] = true
	}
	if len(places) < 3 {
		t.Error("the rows never changed places: the test shows nothing")
	}
}

// TestMarkedEnds: where the one marked ends the mark keeps its place, not a number's.
func TestMarkedEnds(t *testing.T) {
	a, d, s := demo(t, 100, 32)
	for range 4 {
		s.Key(term.KeyDown)
	}
	was := a.marked(s)
	place := func() string {
		s.Text()
		t := s.Text()
		return t[:strings.LastIndex(t, "▎")]
	}
	at := strings.Count(place(), "\n")
	if err := d.Stop(&was); err != nil {
		t.Fatal(err)
	}
	step(t, a, 1)
	if now := a.marked(s); now.same(&was) || strings.Count(place(), "\n") != at || !a.details.p.same(&now) {
		t.Errorf("row %d, was %d:\n%s", strings.Count(place(), "\n"), at, s.Text())
	}
}

func TestFilterWhileRefreshing(t *testing.T) {
	a, _, s := demo(t, 100, 32)
	was := a.marked(s)
	s.Type("/post")
	step(t, a, 1)
	s.Type("gres")
	step(t, a, 3)
	text := s.Text()
	table, _, _ := strings.Cut(text, "Details")
	if !strings.Contains(text, "postgres") || strings.Contains(table, "nginx") || !strings.HasPrefix(a.marked(s).Name, "postgres") {
		t.Errorf("the filter was lost:\n%s", text)
	}
	s.Key(term.KeyEscape)
	if p := a.marked(s); !p.same(&was) {
		t.Errorf("esc went to %s, not back to %s", p.label(), was.label())
	}
	step(t, a, 1)
	if !strings.Contains(s.Text(), "/40") {
		t.Errorf("not all are back:\n%s", s.Text())
	}
}

func TestStop(t *testing.T) {
	a, d, s := demo(t, 100, 32)
	p := a.marked(s)
	has := func() bool { return slices.ContainsFunc(d.rows, func(q Proc) bool { return q.same(&p) }) }
	s.Key('x')
	s.Golden(t, "testdata/dialog.golden")
	s.Key(term.KeyEnter) // Keep is marked
	if len(a.stops) != 0 || strings.Contains(s.Text(), "Stop "+p.Name+"?") {
		t.Fatal("enter stops it, or the dialog stays")
	}
	s.Key('x')
	step(t, a, 1) // while it is asked the rows move
	if !has() {
		t.Fatal("the made-up data ended it: another seed")
	}
	s.Key('y')
	if len(a.stops) != 1 {
		t.Fatal("yes stops nothing")
	}
	q := <-a.stops
	if !q.same(&p) {
		t.Fatalf("%s was asked about, %s is stopped", p.label(), q.label())
	}
	a.stop(now, q)
	if !strings.Contains(s.Text(), p.label()+" was told to stop") || has() {
		t.Errorf("not told, or not stopped:\n%s", s.Text())
	}
	step(t, a, 1)
	if text := s.Text(); !strings.Contains(text, p.label()+" ended") || strings.Contains(text, "was told") || !strings.Contains(text, "ended    "+p.Name) {
		t.Errorf("the outcome is not told:\n%s", text)
	}
	look(a) // for the one that the frame has just marked
	s.Golden(t, "testdata/after.golden")
	if a.stop(now, p); !strings.Contains(s.Text(), "it ended before") {
		t.Errorf("a second time:\n%s", s.Text())
	}
}

// stubborn runs on after SIGTERM.
type stubborn struct{ *Demo }

func (stubborn) Stop(*Proc) error { return nil }

func (s stubborn) Read(dst []Proc) ([]Proc, error) {
	s.step++
	return append(dst, s.rows...), nil
}

func TestStopOutlived(t *testing.T) {
	d := NewDemo(8)
	a := New(stubborn{d}, time.Second, 99999)
	s := testkit.Full(a.Root(), 100, 32)
	step(t, a, 1)
	p := a.rows[2]
	a.stop(now, p)
	step(t, a, 4)
	if !strings.Contains(s.Text(), p.label()+" still runs") {
		t.Errorf("not told:\n%s", s.Text())
	}
}

func TestNeverStopped(t *testing.T) {
	a, d, s := demo(t, 100, 32)
	a.self = a.marked(s).PID
	for _, pid := range []int{1, a.self} {
		i, _ := a.find(pid)
		a.table.Mark(i)
		s.Key('x')
		if !strings.Contains(s.Text(), "is not stopped from here") {
			t.Errorf("%d is asked about:\n%s", pid, s.Text())
		}
		n := len(d.rows)
		if a.stop(now, a.rows[i]); len(d.rows) != n {
			t.Errorf("%d was stopped", pid)
		}
	}
}

func TestLooks(t *testing.T) {
	a, _, s := demo(t, 100, 32)
	step(t, a, 3)
	s.Golden(t, "testdata/dark.golden")
	s.Color = false
	s.Golden(t, "testdata/nocolor.golden")
	if strings.Contains(s.Styled(), "38;") {
		t.Error("colours with NO_COLOR")
	}
	s.Look = ui.Look{Theme: &ui.Sixteen, Glyphs: &ui.ASCII}
	s.Golden(t, "testdata/ascii.golden")
	for _, r := range strings.ReplaceAll(s.Text(), "バックアップ", "") { // (a program's name is its own)
		if r > 126 {
			t.Fatalf("%q in ASCII", r)
		}
	}
	s.Key('?')
	s.Golden(t, "testdata/help.golden")
}

func TestResize(t *testing.T) {
	a, _, s := demo(t, 100, 32)
	for _, dialog := range []bool{false, true} {
		if dialog {
			s.Key('x')
		}
		for _, w := range []int{100, 60, 33, 20, 9, 4, 2, 1} {
			for _, h := range []int{32, 14, 7, 4, 2, 1} {
				s.Cols, s.Rows = w, h
				s.Text()
				s.Event(term.Event{Kind: term.KindMouse, X: w - 1, Y: h - 1})
				step(t, a, 1)
			}
		}
	}
	s.Cols, s.Rows = 100, 32
	if s.Key(term.KeyEscape); !strings.Contains(s.Text(), "Details") {
		t.Errorf("large again:\n%s", s.Text())
	}
}

func TestKeysInEachPane(t *testing.T) {
	for _, tabs := range []int{0, 1, 2} {
		_, _, s := demo(t, 100, 32)
		for range tabs {
			s.Key(term.KeyTab)
		}
		if text := s.Text(); !strings.Contains(text, "q quit") || strings.Contains(text, "stop it") != (tabs == 0) {
			t.Errorf("pane %d has other hints:\n%s", tabs, text)
		}
		if tabs > 0 && s.Key('x') != ui.Ignored {
			t.Errorf("pane %d has the table's x", tabs)
		}
		if s.Key('q') != ui.Quit {
			t.Errorf("q in pane %d does not quit", tabs)
		}
	}
}

func TestClick(t *testing.T) {
	a, _, s := demo(t, 100, 32)
	for y, line := range strings.Split(s.Text(), "\n") {
		if strings.Contains(line, "postgres") {
			s.Click(20, y)
			if p := a.marked(s); p.Name != "postgres" || !strings.Contains(line, p.pid+" ") {
				t.Fatalf("a click on %q marked %s", line, p.label())
			}
			return
		}
	}
	t.Fatal("no postgres in view")
}

// TestGoneUnseen: the one marked on the screen ended, and no frame came yet: x is about no other, and the y after it neither.
func TestGoneUnseen(t *testing.T) {
	a, d, s := demo(t, 100, 32)
	p := a.marked(s)
	if err := d.Stop(&p); err != nil {
		t.Fatal(err)
	}
	step(t, a, 1)
	press := func(k rune) { a.Root().Event(term.Event{Kind: term.KindKey, Key: term.Key(k)}) }
	press('x')
	press('y')
	if len(a.stops) != 0 || a.stack.Len() != 0 {
		t.Fatalf("%d stopped, %d asked about", len(a.stops), a.stack.Len())
	}
	if text := s.Text(); !strings.Contains(text, p.label()+" ended before") {
		t.Errorf("not told:\n%s", text)
	}
	q := a.marked(s)
	s.Key('x')
	if text := s.Text(); q.same(&p) || !strings.Contains(text, "Stop "+q.Name+"?") {
		t.Errorf("%s is seen, and not asked about:\n%s", q.label(), text)
	}
}

// slow stops only when it is let.
type slow struct {
	*Demo
	let chan struct{}
}

func (s slow) Stop(p *Proc) error { <-s.let; return s.Demo.Stop(p) }

// TestQuitStops: a stop that was confirmed is done though the program ends at once, and where there is no time for it that is told.
func TestQuitStops(t *testing.T) {
	for _, let := range []bool{true, false} {
		src := slow{NewDemo(20), make(chan struct{})}
		a := New(src, time.Hour, 99999)
		s := testkit.Full(a.Root(), 100, 32)
		step(t, a, 1)
		p := a.marked(s)
		s.Type("xy")
		s.Key(term.KeyDown)
		q := a.marked(s)
		s.Type("xyq")
		if s.Result != ui.Quit {
			t.Fatal("q does not end it")
		}
		var mu sync.Mutex
		go a.Work(func(f func()) { mu.Lock(); defer mu.Unlock(); f() })
		limit := 50 * time.Millisecond
		if let {
			limit = 5 * time.Second
			time.AfterFunc(20*time.Millisecond, func() { close(src.let) })
		}
		why := strings.Join(a.Close(limit), "\n")
		if let {
			has := func(p Proc) bool { return slices.ContainsFunc(src.rows, func(q Proc) bool { return q.same(&p) }) }
			if why != "" || has(p) || has(q) {
				t.Errorf("not stopped: %q", why)
			}
			continue
		}
		if !strings.Contains(why, p.label()) || !strings.Contains(why, q.label()) {
			t.Errorf("not told of both: %q", why)
		}
		close(src.let)
		<-a.done
		if !slices.ContainsFunc(src.rows, func(r Proc) bool { return r.same(&q) }) {
			t.Error("stopped after it was said that there was no time")
		}
	}
}

// TestReadSoon: with an hour between two readings what became of a stop is told within a moment.
func TestReadSoon(t *testing.T) {
	a := New(NewDemo(20), time.Hour, 99999)
	s := testkit.Full(a.Root(), 100, 32)
	step(t, a, 1)
	p := a.marked(s)
	s.Type("xy")
	var mu sync.Mutex
	go a.Work(func(f func()) { mu.Lock(); defer mu.Unlock(); f() })
	defer a.Close(time.Second)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		mu.Lock()
		text := s.Text()
		mu.Unlock()
		if strings.Contains(text, p.label()+" ended") {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("not told:\n%s", text)
		}
	}
}

func TestZombie(t *testing.T) {
	d := NewDemo(8)
	a := New(stubborn{d}, time.Second, 99999)
	s := testkit.Full(a.Root(), 120, 32)
	step(t, a, 1)
	a.stop(now, a.rows[2])
	d.rows[2].State = "zombie"
	step(t, a, 1)
	if text := s.Text(); !strings.Contains(text, "ended, and waits for its parent") || strings.Contains(text, "still runs") {
		t.Errorf("%s", text)
	}
}

// TestExec: a process that became another program has another command line.
func TestExec(t *testing.T) {
	d := NewDemo(8)
	a := New(stubborn{d}, time.Second, 99999)
	s := testkit.Full(a.Root(), 120, 32)
	step(t, a, 1)
	s.Text()
	step(t, a, 1)
	if len(a.look) != 0 {
		t.Error("it is read at each reading")
	}
	p := a.marked(s)
	for i := range d.rows {
		if d.rows[i].same(&p) {
			d.rows[i].Name = "cron"
		}
	}
	step(t, a, 1)
	if text := s.Text(); !strings.Contains(text, "/usr/sbin/cron -f") {
		t.Errorf("the old command line:\n%s", text)
	}
}

func TestOldRows(t *testing.T) {
	a, _, s := demo(t, 100, 32)
	s.Text()
	s.Now += 3e9
	if strings.Contains(s.Text(), "as of") {
		t.Errorf("one reading late, and told:\n%s", s.Text())
	}
	if at, ok := s.Next(); !ok || at > 1e9+4e9+1 {
		t.Errorf("the next frame: %d %v", at, ok)
	}
	s.Now += 4e9
	if !strings.Contains(s.Text(), "as of 7.0 s ago") {
		t.Errorf("not told:\n%s", s.Text())
	}
	if n := allocs.In(allocs.Frames, s.Frames()); n != 0 {
		t.Errorf("%v allocations", n)
	}
	if step(t, a, 1); strings.Contains(s.Text(), "as of") {
		t.Error("told of new rows")
	}
}

func TestPsHangs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no sh")
	}
	path := t.TempDir() + "/ps"
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 20\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := (psSource{path, 100 * time.Millisecond}).Read(nil); err == nil || err.Error() != "ps gave no answer in 100ms" {
		t.Errorf("%v", err)
	}
}

// TestShortLives: one that is gone by the reading after the one it was first seen in has one line, others two.
func TestShortLives(t *testing.T) {
	d := NewDemo(8)
	a := New(stubborn{d}, time.Second, 99999)
	s := testkit.Full(a.Root(), 120, 32)
	step(t, a, 2)
	d.add(d.Now())
	d.add(d.Now())
	short, long := d.rows[len(d.rows)-2], d.rows[len(d.rows)-1]
	step(t, a, 1)
	d.rows = append(d.rows[:len(d.rows)-2], long)
	step(t, a, 1)
	text := s.Text()
	if !strings.Contains(text, "ran      "+short.label()) || strings.Contains(text, "started  "+short.label()) || strings.Contains(text, "ended    "+short.label()) ||
		!strings.Contains(text, "started  "+long.label()) {
		t.Errorf("\n%s", text)
	}
}

// failing reads nothing any more.
type failing struct{ Demo }

func (*failing) Read(dst []Proc) ([]Proc, error) { return dst, errors.New("ps is gone") }

func TestReadFails(t *testing.T) {
	a, d, s := demo(t, 100, 32)
	a.src = &failing{Demo: *d}
	if a.Refresh(now) == nil || !strings.Contains(s.Text(), "ps is gone") || len(a.rows) != 40 {
		t.Errorf("not told, or the rows are gone:\n%s", s.Text())
	}
	a.src = d
	if step(t, a, 1); strings.Contains(s.Text(), "ps is gone") {
		t.Error("told for ever")
	}
}

func TestZeroAlloc(t *testing.T) {
	a, _, s := demo(t, 120, 40)
	step(t, a, 3)
	if n := allocs.In(allocs.Frames, s.Frames()); n != 0 {
		t.Errorf("%v allocations a frame when nothing changed", n)
	}
}

func TestDemoRepeats(t *testing.T) {
	a, _, s := demo(t, 100, 32)
	b, _, r := demo(t, 100, 32)
	step(t, a, 9)
	step(t, b, 9)
	if s.Styled() != r.Styled() {
		t.Error("two runs differ")
	}
}

func TestParsePs(t *testing.T) {
	p, ok := parsePs("  412     1 Ss     12.4  49808 Fri Nov  6 01:30:20 2026     root             /Library/My App/a b (c)\n")
	if !ok || p.PID != 412 || p.PPID != 1 || p.CPU != 124 || p.Mem != 49808<<10 || p.User != "root" || p.Name != "a b (c)" ||
		p.State != "sleeping" || p.Start.Format(time.DateTime) != "2026-11-06 01:30:20" {
		t.Errorf("%+v %v", p, ok)
	}
	for _, s := range []string{"", "1 2", "x 1 S 0 0 Fri Nov 6 01:30:20 2026 root a", "4 1 S 0 0 Fri Nov 6 01:30:20 2026 root"} {
		if _, ok := parsePs(s); ok {
			t.Errorf("%q is taken", s)
		}
	}
}

func TestParseStat(t *testing.T) {
	const line = "412 (a) (b c) R 7 412 412 0 -1 4194304 100 0 0 0 250 50 0 0 20 0 1 0 9000 1000000 321 18446744073709551615 0"
	p, tk, ok := parseStat(line)
	if !ok || p.PID != 412 || p.Name != "a) (b c" || p.PPID != 7 || p.State != "running" || p.Mem != 321 || tk != (ticks{9000, 300}) {
		t.Errorf("%+v %+v %v", p, tk, ok)
	}
}

func FuzzParse(f *testing.F) {
	f.Add("412 (a) (b c) R 7 412 412 0 -1 4194304 100 0 0 0 250 50 0 0 20 0 1 0 9000 1000000 321 0")
	f.Add("  412     1 Ss     12.4  49808 Fri Nov  6 01:30:20 2026     root             /Library/My App/a b (c)\n")
	f.Fuzz(func(t *testing.T, s string) {
		if p, _, ok := parseStat(s); ok && (p.PID <= 0 || p.Mem < 0) {
			t.Errorf("%+v", p)
		}
		if p, ok := parsePs(s); ok && (p.PID < 0 || p.CPU < 0 || p.Mem < 0 || p.Name == "") {
			t.Errorf("%+v", p)
		}
	})
}

// TestSystem reads this system's processes, and stops one of its own making.
func TestSystem(t *testing.T) {
	src, err := Open()
	if err != nil {
		if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	c := exec.Command("sleep", "300")
	if err := c.Start(); err != nil {
		t.Skip(err)
	}
	ended := make(chan struct{})
	go func() { c.Wait(); close(ended) }()
	defer func() { c.Process.Kill(); <-ended }()

	rows, err := src.Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	pick := func(pid int) *Proc {
		i := slices.IndexFunc(rows, func(p Proc) bool { return p.PID == pid })
		if i < 0 {
			t.Fatalf("process %d is not among %d", pid, len(rows))
		}
		return &rows[i]
	}
	me, p := pick(os.Getpid()), pick(c.Process.Pid)
	if p.Name != "sleep" || p.PPID != me.PID || p.User != me.User || p.User == "" || time.Since(p.Start) > time.Minute || me.Mem < 1<<20 {
		t.Errorf("%+v", *p)
	}
	if got := src.Command(p); got != "sleep 300" {
		t.Errorf("its command line: %q", got)
	}
	other := *p
	other.Start = p.Start.Add(-time.Hour)
	if err := src.Stop(&other); !errors.Is(err, ErrGone) {
		t.Errorf("one that had the number before: %v", err)
	}
	if err := src.Stop(me); err == nil {
		t.Error("it stops itself")
	}
	for _, pid := range []int{-1, 0, 1} { // refused by number, before any signal: Start is none's
		if err := src.Stop(&Proc{PID: pid}); !errors.Is(err, os.ErrPermission) {
			t.Errorf("%d: %v", pid, err)
		}
	}
	select {
	case <-ended:
		t.Fatal("it was stopped for another")
	case <-time.After(50 * time.Millisecond):
	}
	if err := src.Stop(p); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("it was not stopped")
	}
	if err := src.Stop(p); !errors.Is(err, ErrGone) {
		t.Errorf("after its end: %v", err)
	}
}

func bench(b *testing.B, n int) (*App, *testkit.Stage) {
	a := New(NewDemo(n), time.Second, 99999)
	if err := a.Refresh(now); err != nil {
		b.Fatal(err)
	}
	return a, testkit.Full(a.Root(), 120, 40)
}

func BenchmarkFrame(b *testing.B) {
	_, s := bench(b, 1000)
	f := s.Frames()
	b.ReportAllocs()
	for b.Loop() {
		f()
	}
}

// BenchmarkRefresh1000 is a reading of made-up processes shown, without its frame.
func BenchmarkRefresh1000(b *testing.B) {
	a, _ := bench(b, 1000)
	b.ReportAllocs()
	for b.Loop() {
		a.Refresh(now)
		a.table.At()
	}
}

func BenchmarkReadSystem(b *testing.B) {
	src, err := Open()
	if err != nil {
		b.Skip(err)
	}
	var rows []Proc
	b.ReportAllocs()
	for b.Loop() {
		rows, _ = src.Read(rows[:0])
	}
	b.ReportMetric(float64(len(rows)), "processes")
}
