package ui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/testkit"
	"github.com/develroads/iskra/ui"
)

// moving is a stage whose terminal has colours between, still one without motion.
func moving(s *testkit.Stage) *testkit.Stage {
	s = still(s)
	s.Look.Motion = true
	return s
}

func still(s *testkit.Stage) *testkit.Stage {
	s.Look.Ground, s.Now = draw.RGB(0x16, 0x18, 0x1d), 1
	return s
}

// scene is one widget and what is done with it, made twice: with motion and without.
type scene struct {
	name  string
	most  time.Duration // it has ended by then
	bound int           // bytes, all the frames of the change together
	slide bool          // the words move too, not their colours alone
	make  func() (*testkit.Stage, func())
}

func rows(n int) *ui.List {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprint("row ", i)
	}
	return &ui.List{Count: n, Item: func(i int) (string, string) { return names[i], "a note" }}
}

func scenes() []scene {
	key := func(s *testkit.Stage, k ...term.Key) func() {
		return func() {
			for _, k := range k {
				s.Key(k)
			}
		}
	}
	tabs := func() *ui.Tabs {
		return &ui.Tabs{Tabs: []ui.Tab{{Name: "one", W: rows(60)}, {Name: "two", W: rows(50)}}}
	}
	flow := func() *ui.Flow {
		return &ui.Flow{Title: "new", Steps: []ui.Step{
			{Ask: &ui.Text{Question: "Name", Default: "x"}},
			{Ask: &ui.Select{Question: "Which?", Options: []ui.Option{{Name: "a"}, {Name: "b", Note: "the other"}, {Name: "c"}}}},
			{Ask: &ui.MultiSelect{Question: "What?", Options: []ui.Option{{Name: "a"}, {Name: "b"}, {Name: "c"}}}},
		}}
	}
	return []scene{
		{"a row", ui.Soft, 2500, false, func() (*testkit.Stage, func()) { s := testkit.Full(rows(60), 120, 40); return s, key(s, term.KeyDown) }},
		{"rows, to the end", ui.Soft, 8000, false, func() (*testkit.Stage, func()) { s := testkit.Full(rows(60), 120, 40); return s, key(s, term.KeyEnd) }},
		{"a tab", ui.Soft, 32000, false, func() (*testkit.Stage, func()) { s := testkit.Full(tabs(), 120, 40); return s, key(s, '2') }},
		{"a pane", ui.Slow, 6000, false, func() (*testkit.Stage, func()) {
			s := testkit.Full(ui.NewSplit(ui.Pane{Panes: []ui.Pane{{Title: "a", W: rows(9)}, {Title: "b", W: rows(9)}}}), 120, 40)
			return s, key(s, term.KeyTab)
		}},
		{"a dialog", ui.Soft, 32000, false, func() (*testkit.Stage, func()) {
			st := &ui.Stack{Base: rows(60)}
			s := testkit.Full(st, 120, 40)
			return s, func() { st.Push(&ui.Dialog{Title: "Sure?", W: &ui.YesNo{Text: "All of it goes."}}, nil) }
		}},
		{"a dialog's other button", ui.Soft, 1500, false, func() (*testkit.Stage, func()) {
			s := testkit.Full(&ui.YesNo{Text: "All of it goes."}, 60, 10)
			return s, key(s, term.KeyTab)
		}},
		{"a question's other button", ui.Soft, 1500, false, func() (*testkit.Stage, func()) {
			s := testkit.InPlace(&ui.Confirm{Question: "Sure?"}, 80, 24)
			return s, key(s, term.KeyLeft)
		}},
		{"a question with buttons", ui.Slow, 6000, false, func() (*testkit.Stage, func()) {
			s := testkit.InPlace(&ui.Flow{Steps: []ui.Step{{Ask: &ui.Text{Question: "Name", Default: "x"}}, {Ask: &ui.Confirm{Question: "Sure?"}}}}, 80, 24)
			return s, key(s, term.KeyEnter)
		}},
		{"a tab with buttons", ui.Soft, 32000, false, func() (*testkit.Stage, func()) {
			s := testkit.Full(&ui.Tabs{Tabs: []ui.Tab{{Name: "one", W: rows(9)}, {Name: "two", W: &ui.YesNo{Text: "All of it goes."}}}}, 60, 12)
			return s, key(s, '2')
		}},
		{"a message", ui.Slow, 3000, true, func() (*testkit.Stage, func()) {
			to := &ui.Toast{W: rows(5)}
			s := testkit.Full(to, 120, 40)
			return s, func() { to.Show(ui.Done, "saved") }
		}},
		{"the first question", ui.Slow, 4000, false, func() (*testkit.Stage, func()) { return testkit.InPlace(flow(), 80, 24), nil }},
		{"the next question", ui.Slow, 6000, false, func() (*testkit.Stage, func()) { s := testkit.InPlace(flow(), 80, 24); return s, key(s, term.KeyEnter) }},
		{"a choice", ui.Soft, 2000, false, func() (*testkit.Stage, func()) {
			s := testkit.InPlace(&ui.Select{Question: "Which?", Options: []ui.Option{{Name: "a"}, {Name: "b"}, {Name: "c"}}}, 80, 24)
			return s, key(s, term.KeyDown)
		}},
		{"a check", ui.Slow, 2000, false, func() (*testkit.Stage, func()) {
			s := testkit.InPlace(&ui.MultiSelect{Question: "Which?", Options: []ui.Option{{Name: "a"}, {Name: "b"}, {Name: "c"}}}, 80, 24)
			return s, key(s, term.KeyDown, ' ')
		}},
	}
}

// play runs s until it asks for no frame that is near, and gives the frames there were.
func play(t *testing.T, s *testkit.Stage) (frames []string, took time.Duration) {
	t.Helper()
	start := s.Now
	for range 1000 {
		frames = append(frames, s.Styled())
		next, ok := s.Next()
		if !ok || next > s.Now+int64(time.Second) {
			return frames, time.Duration(s.Now - start)
		}
		if d := time.Duration(next - s.Now); d < time.Second/60 {
			t.Fatalf("the next frame is asked for after %v", d)
		}
		s.Now = next
	}
	t.Fatal("it does not end")
	return nil, 0
}

// same is whether got says what want does. The edge of a row that cools may stand where there is nothing.
func same(got, want string) bool {
	a, b := []rune(got), []rune(want)
	for i := range a {
		if a[i] == '▎' && i < len(b) && b[i] == ' ' {
			a[i] = ' '
		}
	}
	return string(a) == want
}

// TestMotion: each transition has frames in between, ends in its time in the very frame there is without motion and then asks for none, says
// the same words in all of them, and costs no more bytes than its bound.
func TestMotion(t *testing.T) {
	for _, c := range scenes() {
		t.Run(c.name, func(t *testing.T) {
			quiet, do := c.make()
			still(quiet)
			if do != nil {
				play(t, quiet)
				do()
			}
			want, wants := quiet.Styled(), quiet.Text()
			if frames, _ := play(t, quiet); len(frames) != 1 {
				t.Errorf("%d frames with reduced motion", len(frames))
			}

			s, do := c.make()
			moving(s)
			if do != nil {
				play(t, s)
			}
			scr := draw.NewScreen(s.Cols, max(s.Rows, 1))
			scr.Color = true
			var b []byte
			paint := func() {
				scr.Clear()
				f := ui.NewFrame(scr, &s.Look, s.Now)
				s.W.Draw(&f)
				b = scr.AppendRender(b)
			}
			paint()
			whole := len(b)
			b = b[:0]
			if do != nil {
				do()
			} else {
				whole = 0
			}
			start, n := s.Now, 0
			for {
				paint()
				if got := s.Text(); !same(got, wants) && !c.slide {
					t.Fatalf("after %v it says\n%s\nnot\n%s", time.Duration(s.Now-start), got, wants)
				}
				next, ok := s.Next()
				if !ok || next > s.Now+int64(time.Second) {
					break
				}
				if next-s.Now < int64(time.Second/60) {
					t.Fatalf("a frame after %d ns", next-s.Now)
				}
				n, s.Now = n+1, next
			}
			took := time.Duration(s.Now - start)
			t.Logf("%d frames, %v, %d bytes (the whole picture: %d)", n+1, took, len(b), whole)
			if n < 4 || took > c.most+time.Second/60 {
				t.Errorf("%d frames in %v", n, took)
			}
			if got := s.Styled(); got != want {
				t.Errorf("it ends as\n%s\nnot\n%s", got, want)
			}
			if len(b) > c.bound {
				t.Errorf("%d bytes, over %d", len(b), c.bound)
			}
			b = b[:0]
			if paint(); len(b) != 0 {
				t.Errorf("idle, it writes %q", b)
			}
		})
	}
}

// TestMotionKey: a key in the middle of a transition finds the widget as it is without motion, and ends the transition or starts its own.
func TestMotionKey(t *testing.T) {
	for _, c := range scenes() {
		for _, k := range []term.Key{term.KeyDown, term.KeyUp, term.KeyTab, term.KeyEnter, term.KeyEscape, '1'} {
			quiet, do := c.make()
			still(quiet)
			quiet.Text()
			s, do2 := c.make()
			moving(s)
			play(t, s)
			if do != nil {
				do()
				do2()
			}
			quiet.Text()
			s.Text()
			s.Now += int64(50 * time.Millisecond)
			s.Text()
			if a, b := quiet.Key(k), s.Key(k); a != b {
				t.Errorf("%s, %d: %v, without motion %v", c.name, k, b, a)
			}
			if !same(s.Text(), quiet.Text()) {
				t.Errorf("%s, %d: at once it says\n%s\nnot\n%s", c.name, k, s.Text(), quiet.Text())
			}
			play(t, s)
			if quiet.Styled() != s.Styled() {
				t.Errorf("%s, %d: in the end\n%s\nnot\n%s", c.name, k, s.Styled(), quiet.Styled())
			}
		}
	}
}

// TestMotionPlain: without 24-bit colours nothing glows: one frame, and none asked for. What slides still does.
func TestMotionPlain(t *testing.T) {
	for _, c := range scenes() {
		s, do := c.make()
		s.Now, s.Look.Motion, s.Look.Theme = 1, true, &ui.Dark256
		if do != nil {
			play(t, s)
			do()
		}
		if frames, _ := play(t, s); (len(frames) > 1) != c.slide {
			t.Errorf("%s: %d frames", c.name, len(frames))
		}
	}
}

// TestMotionZeroAlloc: no frame of a transition allocates, nor does the key that starts it.
func TestMotionZeroAlloc(t *testing.T) {
	s := moving(testkit.Full(&ui.Stack{Base: &ui.Tabs{Tabs: []ui.Tab{
		{Name: "a", W: ui.NewSplit(ui.Pane{Panes: []ui.Pane{{Title: "a", W: rows(60)}, {Title: "b", W: rows(9)}}})}, {Name: "b", W: rows(50)}}}}, 120, 40))
	frame := s.Frames()
	keys := [...]term.Key{term.KeyDown, term.KeyEnd, term.KeyTab, term.KeyDown, '2', term.KeyDown, '1'}
	i := 0
	if n := allocs.In(allocs.Frames/6, func() {
		s.W.Event(term.Event{Kind: term.KindKey, Key: keys[i%len(keys)]})
		i++
		for range 6 {
			frame()
			s.Now += int64(time.Second / 60)
		}
	}); n != 0 {
		t.Errorf("%v allocs", n)
	}
}

// TestBarEases: a bar goes up to what is done and is never past it; a line that is done is full at once.
func TestBarEases(t *testing.T) {
	m := ui.NewMulti()
	look := ui.Look{Theme: &ui.Dark, Glyphs: &ui.Unicode, Motion: true, Ground: draw.RGB(0x16, 0x18, 0x1d)}
	m.SetLook(look)
	now := int64(1)
	id := m.Bar("get", 100, ui.Count, 0, now)
	s := draw.NewScreen(80, 1)
	s.Color = true
	full := func() int {
		s.Clear()
		m.Draw(s, 1, now)
		n := 0
		for _, r := range string(s.AppendRow(nil, 0)) {
			if r == '━' {
				n++
			}
		}
		return n
	}
	first := full()
	id.Cur.Store(80)
	last, mid := first, 0
	for range 20 {
		n := full()
		if n < last {
			t.Fatalf("it went back, from %d to %d", last, n)
		}
		if n > first && n < 14 {
			mid++
		}
		last = n
		now += int64(20 * time.Millisecond)
	}
	look.Motion = false
	m.SetLook(look)
	if end := full(); last != end || mid == 0 {
		t.Errorf("%d at the end, %d without motion, %d between", last, end, mid)
	}
}

// TestToastLeaves: a message whose time is over slides out, is gone, and leaves an idle screen; a key while it comes has it there.
func TestToastLeaves(t *testing.T) {
	to := &ui.Toast{W: rows(3)}
	s := moving(testkit.Full(to, 60, 12))
	empty := s.Text()
	to.Show(ui.Done, "saved")
	if s.Text(); strings.Contains(s.Text(), "saved") {
		t.Error("it is there at once")
	}
	s.Key(term.KeyDown)
	if s.Key(term.KeyUp); !strings.Contains(s.Text(), "saved") {
		t.Errorf("after a key it still comes:\n%s", s.Text())
	}
	over, ok := s.Next()
	if !ok {
		t.Fatal("it stays for ever")
	}
	for over < s.Now+int64(time.Second) { // the light behind the mark, then nothing until the time is over
		s.Now = over
		over, _ = s.Next()
	}
	if s.Now = over; !strings.Contains(s.Text(), "saved") {
		t.Error("it is gone at once")
	}
	s.Now += int64(ui.Soft / 4)
	if got := s.Text(); strings.Contains(got, "saved") || got == empty {
		t.Errorf("a quarter of the time later:\n%s", got)
	}
	s.Now += int64(ui.Soft)
	if s.Text(); s.Text() != empty {
		t.Errorf("it left\n%s", s.Text())
	}
	if _, ok := s.Next(); ok {
		t.Error("a frame is asked for, of nothing")
	}
}

// ember is a widget of a program's own that moves.
type ember struct {
	at int
	x  ui.Ease
}

func (e *ember) Height(int) (int, int) { return 1, 1 }

func (e *ember) Draw(f *ui.Frame) {
	x := int(f.Ease(&e.x, float64(e.at), ui.Soft) + 0.5)
	f.S.Text(x, 0, "*", f.Look.Theme.Accent)
	f.Tint(layout.Rect{X: x, W: 1, H: 1}, f.Look.Theme.OK, 0.5)
}

func (e *ember) Event(term.Event) ui.Result { e.at = 20; return ui.Used }

// TestEase: a program's own widget moves by the test's clock, fast first, and turns from where it is.
func TestEase(t *testing.T) {
	w := &ember{}
	s := moving(testkit.InPlace(w, 40, 5))
	at := func() int {
		x := 0
		for s.Text()[x] == ' ' {
			x++
		}
		return x
	}
	if at() != 0 {
		t.Error("it does not begin where it is")
	}
	s.Key('x')
	if at() != 0 {
		t.Error("it jumped")
	}
	s.Now += int64(ui.Soft / 4)
	half := at()
	if half < 8 || half > 15 {
		t.Errorf("after a quarter of the time it is at %d", half)
	}
	w.at = 0
	if at() != half {
		t.Error("it does not turn from where it is")
	}
	w.x.End()
	if at() != 0 {
		t.Error("End is not the end")
	}
	s.Look.Motion = false
	if s.Key('x'); at() != 20 {
		t.Error("it moves with reduced motion")
	}
}

// inks are the runes of styled rows, and what they are read by: how far their colour stands from its ground.
type ink struct {
	r rune
	c float64
}

func inks(styled string, th *ui.Theme, ground uint32) (out [][]ink) {
	plain := uint32(th.Text.Fg) & 0xffffff
	for _, row := range strings.Split(styled, "\n") {
		fg, bg := plain, ground
		var cells []ink
		for row != "" {
			if rest, ok := strings.CutPrefix(row, "\x1b["); ok {
				sgr, after, _ := strings.Cut(rest, "m")
				n := strings.Split(sgr, ";")
				for i := 0; i < len(n); i++ {
					switch n[i] {
					case "", "0":
						fg, bg = plain, ground
					case "39":
						fg = plain
					case "49":
						bg = ground
					case "38", "48":
						var c [3]uint32
						for j := range c {
							fmt.Sscan(n[i+2+j], &c[j])
						}
						if v := c[0]<<16 | c[1]<<8 | c[2]; n[i] == "38" {
							fg = v
						} else {
							bg = v
						}
						i += 4
					}
				}
				row = after
				continue
			}
			r, n := utf8.DecodeRuneInString(row)
			for range max(draw.Width(string(r)), 1) {
				cells = append(cells, ink{r, ui.Contrast(fg, bg)})
			}
			row = row[n:]
		}
		out = append(out, cells)
	}
	return out
}

// TestMotionRead: on any background, in every frame of a transition, what is there is as easily read as at rest, or at 4.5:1 (words) and
// 3:1 (marks).
func TestMotionRead(t *testing.T) {
	for _, bg := range ui.Grounds() {
		th := ui.ThemeOn(bg)
		for _, c := range scenes() {
			s, do := c.make()
			moving(s)
			s.Look.Theme, s.Look.Ground = th, draw.RGB(uint8(bg>>16), uint8(bg>>8), uint8(bg))
			var was [][]ink
			if do != nil {
				frames, _ := play(t, s)
				was = inks(frames[len(frames)-1], th, bg)
				do()
			}
			frames, _ := play(t, s)
			is := inks(frames[len(frames)-1], th, bg)
			at := func(m [][]ink, y, x int, r rune) float64 {
				if y < len(m) && x < len(m[y]) && m[y][x].r == r {
					return m[y][x].c
				}
				return 21
			}
		all:
			for i, f := range frames {
				for y, row := range inks(f, th, bg) {
					for x, k := range row {
						least := 3.0
						if unicode.IsLetter(k.r) || unicode.IsDigit(k.r) {
							least = 4.5
						}
						if least = min(least, at(was, y, x, k.r), at(is, y, x, k.r)); k.r != ' ' && k.c < 0.99*least {
							t.Errorf("#%06x, %s: frame %d, row %d, column %d: %q is %.2f:1, under %.2f", bg, c.name, i, y, x, k.r, k.c, least)
							break all
						}
					}
				}
			}
		}
	}
}

// TestSparkComes: a value that came is hot in the first frame, and cools to the newest one's tone; without one nothing moves.
func TestSparkComes(t *testing.T) {
	var p ui.Spark
	w := &sparkLine{&p}
	s := moving(testkit.Full(w, 40, 1))
	s.Look.Theme = ui.ThemeOn(0x16181d)
	for i := range 5 {
		p.Add(int64(i))
	}
	s.Styled() // what was there before it was first seen came long ago
	if frames, _ := play(t, s); len(frames) != 1 {
		t.Errorf("%d frames before a value came", len(frames))
	}
	before := s.Styled()
	p.Add(2)
	frames, took := play(t, s)
	if len(frames) < 4 || took > ui.Slow || frames[0] == frames[len(frames)-1] {
		t.Errorf("%d frames in %v", len(frames), took)
	}
	hot := uint32(s.Look.Spark().Fg) & 0xffffff
	if want := fmt.Sprintf("38;2;%d;%d;%dm", hot>>16, hot>>8&255, hot&255); !strings.Contains(frames[0], want) {
		t.Errorf("%q has not %s", frames[0], want)
	}
	if again, _ := play(t, s); len(again) != 1 {
		t.Errorf("idle, %d frames", len(again))
	}
	s.Look.Motion = false
	p.Add(4)
	if frames, _ := play(t, s); len(frames) != 1 || frames[0] == before {
		t.Errorf("without motion %d frames", len(frames))
	}
}

type sparkLine struct{ p *ui.Spark }

func (w *sparkLine) Height(int) (int, int)      { return 1, 1 }
func (w *sparkLine) Draw(f *ui.Frame)           { w.p.Draw(f, 0, 0, f.W, f.Look.Theme.Soft) }
func (w *sparkLine) Event(term.Event) ui.Result { return ui.Ignored }

// TestSparkPulse: values that come fast do not make it flash: it comes in hot three times a second at most.
func TestSparkPulse(t *testing.T) {
	var p ui.Spark
	s := moving(testkit.Full(&sparkLine{&p}, 40, 1))
	s.Look.Theme = ui.ThemeOn(0x16181d)
	p.Add(1)
	s.Styled()
	c := uint32(s.Look.Spark().Fg) & 0xffffff
	hot, n, start := fmt.Sprintf("38;2;%d;%d;%dm", c>>16, c>>8&255, c&255), 0, s.Now
	for i := range 120 { // two seconds
		if s.Now = start + int64(i)*int64(time.Second/60); i%10 == 0 {
			p.Add(int64(i))
		}
		if strings.Contains(s.Styled(), hot) {
			n++
		}
	}
	if n < 4 || n > 6 {
		t.Errorf("hot %d times in two seconds", n)
	}
}

// TestToastOver: a message whose time is over while there is no room for it does not come again, in place of leaving.
func TestToastOver(t *testing.T) {
	st := &ui.Stack{Base: rows(3)}
	to := &ui.Toast{W: st}
	s := moving(testkit.Full(to, 40, 8))
	to.Show(ui.Done, "saved")
	s.Text()
	s.Now += int64(4*time.Second + 50*time.Millisecond)
	st.Push(&ui.Dialog{Title: "Sure?", W: &ui.YesNo{Text: strings.Repeat("All of it goes. ", 12)}}, nil)
	if got := s.Text(); strings.Contains(got, "saved") {
		t.Fatalf("the dialog leaves room:\n%s", got)
	}
	s.Now += int64(3 * time.Second)
	s.Key('n')
	for range 40 {
		if got := s.Text(); strings.Contains(got, "✓") {
			t.Fatalf("it is back:\n%s", got)
		}
		s.Now += int64(100 * time.Millisecond)
	}
}

// TestPlainTheme: a 24-bit theme that has no panes, or no tones for heat, gets no edge from motion, and the words are the same in every frame.
func TestPlainTheme(t *testing.T) {
	for name, leave := range map[string]func(*ui.Theme){
		"no panes": func(th *ui.Theme) { th.Panel = draw.Style{} },
		"no heat":  func(th *ui.Theme) { th.Embers, th.Glow = [6]draw.Color{}, [6]draw.Color{} },
	} {
		for _, c := range scenes() {
			th := ui.Dark
			leave(&th)
			s, do := c.make()
			moving(s)
			s.Look.Theme = &th
			if do != nil {
				play(t, s)
				do()
			}
			var texts []string
			for range 60 {
				texts = append(texts, s.Text())
				s.Now += int64(time.Second / 60)
			}
			for i, got := range texts {
				if last := texts[len(texts)-1]; !c.slide && got != last {
					t.Errorf("%s, %s, frame %d:\n%s\nnot\n%s", name, c.name, i, got, last)
					break
				}
			}
		}
	}
}
