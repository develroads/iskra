package ui

import (
	"math"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// The backgrounds that contrast is held on: the ends of dark and light, and the common themes' own.
var (
	darks  = []uint32{0x000000, 0x0d1117, 0x1e1e2e, 0x282c34, 0x2e3440}
	lights = []uint32{0xffffff, 0xfdf6e3, 0xeff1f5, 0xe0e0e0}
)

func rgbOf(t *testing.T, c draw.Color) uint32 {
	if c&rgb != 0 {
		return uint32(c) & 0xffffff
	}
	n := uint32(c & 255)
	if c&pal == 0 || n < 16 {
		t.Fatalf("%#x is not a colour every terminal shows alike", uint32(c))
	}
	if n >= 232 {
		return (8 + 10*(n-232)) * 0x010101
	}
	st := [6]uint32{0, 95, 135, 175, 215, 255}
	n -= 16
	return st[n/36]<<16 | st[n/6%6]<<8 | st[n%6]
}

func luminance(c uint32) float64 {
	ch := func(v uint32) float64 {
		f := float64(v&255) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c>>16) + 0.7152*ch(c>>8) + 0.0722*ch(c)
}

func contrast(a, b uint32) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// TestContrast: words at 4.5:1 or better, marks at 3:1, on every background of the list.
func TestContrast(t *testing.T) {
	for _, th := range []struct {
		name string
		t    *Theme
		on   []uint32
	}{{"dark", &Dark, append(darks, uint32(Dark.Panel.Bg)&0xffffff)}, {"light", &Light, append(lights[:3:3], // the darkest has one made for it (TestThemeOn)
		uint32(Light.Panel.Bg)&0xffffff)}, {"dark256", &Dark256, darks}, {"light256", &Light256, lights}} {
		words := 4.5
		if !th.t.Words {
			words = 3
		}
		for _, c := range []struct {
			name string
			st   draw.Style
			min  float64
		}{
			{"muted", th.t.Muted, words}, {"ok", th.t.OK, words}, {"warn", th.t.Warn, words}, {"fail", th.t.Fail, words},
			{"info", th.t.Info, words}, {"focus", th.t.Focus, words}, {"accent", th.t.Accent, 3},
		} {
			for _, bg := range th.on {
				if r := contrast(rgbOf(t, c.st.Fg), bg); r < c.min {
					t.Errorf("%s: %s on #%06x is %.2f:1, want %.1f", th.name, c.name, bg, r, c.min)
				}
			}
		}
		for name, st := range map[string]draw.Style{"surface": th.t.Surface, "selected": th.t.Selected, "button": th.t.Button, "danger": th.t.Danger, "quiet": th.t.Quiet} {
			if r := contrast(rgbOf(t, st.Fg), rgbOf(t, st.Bg)); r < 4.5 {
				t.Errorf("%s: %s is %.2f:1", th.name, name, r)
			}
		}
		for _, bg := range th.on { // the past of a sparkline is a mark; what is under a dialog steps back, and is not gone
			if r := contrast(rgbOf(t, th.t.Soft.Fg), bg); r < 3 {
				t.Errorf("%s: soft on #%06x is %.2f:1", th.name, bg, r)
			}
			if r := contrast(rgbOf(t, th.t.Veil.Fg), bg); r < 1.7 || r > 4 {
				t.Errorf("%s: under a dialog, on #%06x: %.2f:1", th.name, bg, r)
			}
		}
		for name, st := range map[string]draw.Style{"ok": th.t.OK, "fail": th.t.Fail, "muted": th.t.Muted, "accent": th.t.Accent} { // a pane's header
			min := words
			if name == "accent" {
				min = 3
			}
			if r := contrast(rgbOf(t, st.Fg), rgbOf(t, th.t.Surface.Bg)); r < min {
				t.Errorf("%s: %s in a header is %.2f:1", th.name, name, r)
			}
		}
		for name, st := range map[string]draw.Style{"ok": th.t.OK, "fail": th.t.Fail} { // the mark in the row chosen
			if r := contrast(rgbOf(t, st.Fg), rgbOf(t, th.t.Selected.Bg)); r < 3 {
				t.Errorf("%s: %s in the row chosen is %.2f:1", th.name, name, r)
			}
		}
	}
}

// TestMarksDiffer: the states a widget can be in are told apart by their marks alone.
func TestMarksDiffer(t *testing.T) {
	for name, g := range map[string]*Glyphs{"unicode": &Unicode, "ascii": &ASCII} {
		for _, set := range [][]string{
			{g.Active, g.Answered, g.Cancelled, g.Warn, g.Fail},
			append([]string{g.OK, g.Fail, g.Wait, g.Warn, g.Cancelled, g.Active, g.Rail, g.RailTop}, unique(g.Spin)...),
			{g.OK, g.Fail, g.Wait, g.Warn, g.Cancelled, g.Send, g.Check},
			{g.Radio, g.RadioOff}, {g.Check, g.CheckOff}, {g.Full, g.Empty},
		} {
			seen := map[string]bool{}
			for _, m := range set {
				if m == "" || seen[m] {
					t.Errorf("%s: %q is no mark, or two states' in %q", name, m, set)
				}
				seen[m] = true
			}
		}
		if draw.SafeWidth(g.Radio) != draw.SafeWidth(g.RadioOff) || draw.SafeWidth(g.Check) != draw.SafeWidth(g.CheckOff) {
			t.Errorf("%s: a choice moves its words", name)
		}
	}
}

func unique(s []string) []string { return slices.Compact(slices.Sorted(slices.Values(s))) }

// grounds are real backgrounds, and what a terminal has besides.
var grounds = []uint32{0x000000, 0x1d1f21, 0x002b36, 0x282828, 0x2e3440, 0x1e1e2e, 0x0d1117, 0x282a36, 0xffffff, 0xfdf6e3, 0xeff1f5, 0xfbf1c7}

// TestThemeOn: on any background the words are read on every surface they stand on, the surfaces are in order, and near.
func TestThemeOn(t *testing.T) {
	none := 0
	try := func(bg uint32) {
		th := themeOn(bg)
		if th == nil {
			if l := luminance(bg); l < 0.045 || l > 0.7 {
				t.Errorf("#%06x: no theme", bg)
			}
			c := term.Caps{TrueColor: true, HasBackground: true, Background: [3]uint16{uint16(bg >> 16 * 257), uint16(bg >> 8 & 255 * 257), uint16(bg & 255 * 257)}}
			if l := lookFor(c, true, func(string) string { return "" }); l.Theme != &Sixteen || l.Ground != 0 {
				t.Errorf("#%06x: not the terminal's own colours", bg)
			}
			none++
			return
		}
		on := []uint32{bg, rgbOf(t, th.Panel.Bg), rgbOf(t, th.Band.Bg), rgbOf(t, th.Surface.Bg), rgbOf(t, th.Selected.Bg)}
		for _, c := range th.Glow { // the row marked, as it cools
			on = append(on, rgbOf(t, c))
			if r := contrast(rgbOf(t, th.Text.Fg), rgbOf(t, c)); r < 4.5 {
				t.Errorf("#%06x: text on the row's %06x is %.2f:1", bg, rgbOf(t, c), r)
			}
		}
		for i, c := range th.Embers { // as marks on panes
			for _, b := range on[:4] {
				if r := contrast(rgbOf(t, c), b); r < 3 {
					t.Errorf("#%06x: ember %d is %.2f:1", bg, i, r)
				}
			}
		}
		for name, c := range map[string]struct {
			st  draw.Style
			min float64
		}{"text": {th.Text, 4.5}, "muted": {th.Muted, 4.5}, "faint": {th.Faint, 4.5}, "ok": {th.OK, 4.5}, "warn": {th.Warn, 4.5}, "fail": {th.Fail, 4.5},
			"info": {th.Info, 4.5}, "focus": {th.Focus, 4.5}, "accent": {th.Accent, 3}, "soft": {th.Soft, 3}} {
			for i, b := range on {
				if r := contrast(rgbOf(t, c.st.Fg), b); r < c.min {
					t.Errorf("#%06x: %s on surface %d is %.2f:1", bg, name, i, r)
				}
			}
		}
		for name, st := range map[string]draw.Style{"button": th.Button, "danger": th.Danger, "quiet": th.Quiet, "panel": th.Panel, "band": th.Band,
			"surface": th.Surface, "selected": th.Selected} {
			if r := contrast(rgbOf(t, st.Fg), rgbOf(t, st.Bg)); r < 4.5 {
				t.Errorf("#%06x: %s is %.2f:1", bg, name, r)
			}
		}
		last := 1.0
		for i, b := range []uint32{on[1], on[2], on[3], rgbOf(t, th.Quiet.Bg)} {
			r := contrast(b, bg)
			if r <= last || r > 2 {
				t.Errorf("#%06x: surface %d is %.3f:1 from the background, the one before %.3f", bg, i, r, last)
			}
			last = r
		}
	}
	if a, b := themeOn(0x1d1f21), themeOn(0xffffff); *a != Dark || *b != Light {
		t.Errorf("Dark and Light are not what is made for #1d1f21 and white:\n%+v\n%+v", *a, *b)
	}
	for _, bg := range grounds {
		try(bg)
	}
	for r := uint32(0); r < 0x48; r += 9 { // every dark one, and light one, coarsely
		for g := uint32(0); g < 0x48; g += 9 {
			for b := uint32(0); b < 0x48; b += 9 {
				c := r<<16 | g<<8 | b
				try(c)
				try(0xffffff - c)
			}
		}
	}
	none = 0
	for v := uint32(0); v < 256; v++ { // every grey
		try(v<<16 | v<<8 | v)
	}
	if none > 0x99-0x44 { // those from #444444 to #989898: light or dark, whichever reads better, serves all others
		t.Errorf("%d greys of 256 have no theme", none)
	}
	none = 0
	for r := uint32(0); r < 256; r += 17 { // and what is between, the saturated ones too
		for g := uint32(0); g < 256; g += 17 {
			for b := uint32(0); b < 256; b += 17 {
				try(r<<16 | g<<8 | b)
			}
		}
	}
	t.Logf("%d colours of 4096 have no theme", none)
}

// TestTheme256: words are read on every surface they stand on, the terminal's own and the theme's; a colour of a theme whose words have
// none is a mark's, but the accent for words is read wherever a title is.
func TestTheme256(t *testing.T) {
	for name, c := range map[string]struct {
		th      *Theme
		grounds []uint32
	}{"dark": {&Dark256, darks}, "light": {&Light256, lights[:3]}} {
		th := c.th
		on := append(c.grounds[:len(c.grounds):len(c.grounds)], rgbOf(t, th.Panel.Bg), rgbOf(t, th.Band.Bg), rgbOf(t, th.Surface.Bg))
		words := map[string]draw.Style{"muted": th.Muted, "faint": th.Faint}
		if th.Words {
			for n, st := range map[string]draw.Style{"ok": th.OK, "warn": th.Warn, "fail": th.Fail, "info": th.Info} {
				words[n] = st
			}
		}
		for n, st := range words {
			for _, b := range append(on[:len(on):len(on)], rgbOf(t, th.Selected.Bg)) {
				if r := contrast(rgbOf(t, st.Fg), b); r < 4.5 {
					t.Errorf("%s: %s on #%06x is %.2f:1", name, n, b, r)
				}
			}
		}
		for _, b := range on[len(c.grounds):] {
			if r := contrast(rgbOf(t, th.Focus.Fg), b); r < 4.5 {
				t.Errorf("%s: focus on #%06x is %.2f:1", name, b, r)
			}
		}
	}
}

func TestLookFor(t *testing.T) {
	white := [3]uint16{0xffff, 0xffff, 0xffff}
	bg := term.Caps{HasBackground: true, Background: white}
	dark, deep, mid := bg, bg, bg
	dark.Dark, dark.Background, deep.TrueColor = true, [3]uint16{}, true
	mid.Background = [3]uint16{0x7070, 0x7070, 0x7070}
	both := dark
	both.TrueColor = true
	for _, c := range []struct {
		name  string
		caps  term.Caps
		env   map[string]string
		theme *Theme
		g     *Glyphs
	}{
		{"nothing known", term.Caps{}, nil, &Sixteen, &Unicode},
		{"24 bits, the background unknown", term.Caps{TrueColor: true}, nil, &Sixteen, &Unicode},
		{"dark", both, map[string]string{"LANG": "en_US.UTF-8"}, &Dark, &Unicode},
		{"light", deep, map[string]string{"LC_ALL": "C.utf8", "LANG": "C"}, &Light, &Unicode},
		{"dark, 256", dark, map[string]string{"TERM": "xterm-256color"}, &Dark256, &Unicode},
		{"light, 256", bg, map[string]string{"TERM": "xterm-256color"}, &Light256, &Unicode},
		{"a grey between, 256", mid, map[string]string{"TERM": "xterm-256color"}, &Sixteen, &Unicode},
		{"dark, 16", dark, map[string]string{"TERM": "xterm"}, &Sixteen, &Unicode},
		{"not UTF-8", both, map[string]string{"LC_CTYPE": "C", "LANG": "en_US.UTF-8"}, &Dark, &ASCII},
		{"the Linux console", term.Caps{}, map[string]string{"TERM": "linux", "LANG": "C.UTF-8"}, &Sixteen, &ASCII},
	} {
		l := lookFor(c.caps, true, func(k string) string { return c.env[k] })
		on := l.Theme == c.theme
		if c.theme == &Dark || c.theme == &Light { // made for the background
			on = l.Theme.Button == c.theme.Button && l.Theme != &Light && l.Theme != &Dark && l.Theme.Glow[0] != 0
		}
		if !on || l.Glyphs != c.g {
			t.Errorf("%s: another look", c.name)
		}
		if l.Ground != 0 != (c.theme == &Dark || c.theme == &Light) || l.Motion {
			t.Errorf("%s: ground %x, motion %v", c.name, l.Ground, l.Motion)
		}
		if l := lookFor(c.caps, false, func(k string) string { return c.env[k] }); l.Theme != &Sixteen {
			t.Errorf("%s, without colour: a theme whose chosen row is a colour alone", c.name)
		}
	}
}

// TestSpinAfter: a step over at once never turns; one in reduced motion never does.
func TestSpinAfter(t *testing.T) {
	m := NewMulti()
	m.Spin("step", 0, 0)
	mark := func(now int64) string {
		s := draw.NewScreen(40, 1)
		m.Draw(s, 1, now)
		return string([]rune(string(s.AppendRow(nil, 0)))[:1])
	}
	if a, b := mark(149e6), mark(160e6); a != Unicode.Active || b != Unicode.Spin[2] {
		t.Errorf("before 150 ms %q, after %q", a, b)
	}
	m.SetLook(Look{Still: true})
	if g := mark(5e9); g != Unicode.Active {
		t.Errorf("in reduced motion %q", g)
	}
	m.SetLook(Look{Glyphs: &Glyphs{Active: "a"}})
	if g := mark(5e9); g != "a" {
		t.Errorf("with no turning glyph %q", g)
	}
	m.SetLook(Look{Glyphs: &ASCII})
	if g := mark(160e6); g != ASCII.Spin[2] {
		t.Errorf("in ASCII %q", g)
	}
}

// TestSetLookRace: the look set from another goroutine while the board is started and stopped (go test -race).
func TestSetLookRace(t *testing.T) {
	m := NewMulti()
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 1000 {
			m.SetLook(Look{Theme: &Dark})
		}
	})
	for range 1000 {
		m.lock()
		m.live = nil
		m.unlock()
	}
	wg.Wait()
}

// TestBoardColumns: a board's words stand at the rail's column, and its bars at one place, of one length, that nothing
// but the window, the labels and the totals moves.
func TestBoardColumns(t *testing.T) {
	m := NewMulti()
	m.Spin("step", 0, 0)
	a, b := m.Bar("web", 180<<20, Bytes, 1, 0), m.Bar("a longer one", 20<<20, Bytes, 0, 0)
	var at, end int
	for i := range int64(40) {
		a.Cur.Store(i * 180 << 20 / 39)
		b.Cur.Store(min(i, 20) << 20)
		if i == 20 {
			m.Finish(b, Done, "", i*sec/4)
		}
		s := draw.NewScreen(90, 3)
		m.Draw(s, 3, i*sec/4)
		for y, words := range []string{"step", "web", "a longer one"} {
			row := []rune(string(s.AppendRow(nil, y)))
			if want := []int{3, 6, 3}[y]; string(row[want:want+len(words)]) != words {
				t.Fatalf("%d: %q does not begin at column %d", i, string(row), want)
			}
			if y == 0 {
				continue
			}
			if y == 2 && i >= 20 { // done: what, how much and how long
				if s := string(row); s != "✓  a longer one  5.0 s  20.0 MiB" {
					t.Fatalf("%d: %q", i, s)
				}
				continue
			}
			x := slices.IndexFunc(row, isBar)
			e := len(row) - 1
			for !isBar(row[e]) {
				e--
			}
			if at == 0 {
				at, end = x, e
			}
			if x != at || e != end || row[e+6] != '%' {
				t.Fatalf("%d: the bar from %d to %d, the first from %d to %d: %q", i, x, e, at, end, string(row))
			}
		}
	}
	if end-at < 9 {
		t.Errorf("a bar of %d", end-at+1)
	}
}

func isBar(r rune) bool { return r == '━' || r == '╸' || r == '─' }

// TestPanesLook: both panes and the help in ASCII are ASCII, a label too long for its room included; and what a pane says
// of itself differs with the colours taken away.
func TestPanesLook(t *testing.T) {
	long := strings.Repeat("long ", 40)
	ascii := Look{Theme: &Sixteen, Glyphs: &ASCII}
	d, v, m := new(Dash), NewLogView(10, 1<<12), NewMulti()
	fillDash(d, 2)
	d.Title = long
	v.SetTitle(long)
	v.Divide(long)
	m.SetLook(ascii)
	m.Spin(long, 0, 0)
	m.Bar(long, 9, Count, 0, 0)
	for _, w := range []Widget{d, v} {
		for range 2 {
			s := draw.NewScreen(70, 16)
			f := NewFrame(s, &ascii, 0)
			w.Draw(&f)
			if out := rows(s); strings.ContainsFunc(out, func(r rune) bool { return r > 126 }) || !strings.Contains(out, "~") && !strings.Contains(out, "up down") {
				t.Errorf("not ASCII, or a cut not said:\n%s", out)
			}
			w.Event(key('?'))
		}
		w.Event(key('x'))
	}
	s := draw.NewScreen(300, 2) // past the label's own room
	if m.Draw(s, 2, 0); strings.Contains(rows(s), "…") || strings.Count(rows(s), "~") != 2 {
		t.Errorf("%q", rows(s))
	}
	for _, k := range []Look{ascii, defaultLook} {
		seen := map[string]bool{}
		say := func() {
			s := draw.NewScreen(70, 6)
			s.Color = false
			f := NewFrame(s, &k, 0)
			v.Draw(&f)
			mark := string(s.AppendRow(nil, 5))
			if mark, _, _ = strings.Cut(mark, " "); seen[mark] {
				t.Errorf("%q says two states", mark)
			}
			seen[mark] = true
		}
		v = NewLogView(10, 1<<12)
		say()
		v.Event(key('p'))
		say()
		v.End(false, "ended")
		say()
		v.End(true, "failed")
		say()
	}
	for _, th := range []*Theme{&Sixteen, &Light256} { // a warning's head where words take no colour
		v := NewLogView(10, 1<<12)
		v.Add([]byte("head "), []byte("x"), false)
		v.Add([]byte("head "), []byte("x"), true)
		s := draw.NewScreen(30, 5)
		f := NewFrame(s, &Look{Theme: th, Glyphs: &Unicode}, 0)
		if v.Draw(&f); string(s.AppendStyled(nil, 2)) == string(s.AppendStyled(nil, 3)) {
			t.Error("a line of the error output looks as any other")
		}
	}
}

// barsAt is where each row's bar begins and ends (-1: none).
func barsAt(s *draw.Screen, rows int) (at [][2]int) {
	for y := range rows {
		row := string(s.AppendRow(nil, y))
		i, j := strings.IndexFunc(row, isBar), strings.LastIndexFunc(row, isBar)
		if i < 0 {
			at = append(at, [2]int{-1, -1})
			continue
		}
		at = append(at, [2]int{draw.Width(row[:i]), draw.Width(row[:j])}) // in cells: a label may be wide
	}
	return at
}

// TestBarsStay: a label that is long, wide or nested takes no bar away that there is room for; the bars of a board are
// alike, and stay as they are while the amounts move.
func TestBarsStay(t *testing.T) {
	for _, c := range []struct {
		cols   int
		labels []string
		indent int
		bar    bool
		say    string // on every row while it runs
	}{
		{80, []string{"web"}, 0, true, "MiB/s  ETA"},
		{80, []string{"web", "layer 10/12"}, 1, true, "ETA"},
		{80, []string{"a label of 15 c"}, 0, true, "ETA"},
		{80, []string{"web", "search-indexer-and-more-of-it"}, 1, true, " of "},
		{80, []string{"中文中文中文中文"}, 1, true, "ETA"},
		{60, []string{"web", "layer 10/12"}, 1, true, " of "},
		{60, []string{"a label that is cut anyway"}, 0, true, " of "},
		{100, []string{"web", "layer 10/12", "中文中文中文"}, 1, true, "MiB/s  ETA"},
		{40, []string{"web", "layer 10/12"}, 1, false, "%"},
	} {
		m := NewMulti()
		var bars []*Progress
		for i, l := range c.labels {
			bars = append(bars, m.Bar(l, 180<<20, Bytes, min(i, 1)*c.indent, 0))
		}
		var first [][2]int
		for i := range int64(100) {
			for _, b := range bars {
				b.Cur.Store(i * 180 << 20 / 100)
			}
			s := draw.NewScreen(c.cols, len(bars))
			m.Draw(s, len(bars), i*sec/4)
			at := barsAt(s, len(bars))
			if i == 0 {
				first = at
			}
			for y := range at {
				if at[y] != first[0] {
					t.Fatalf("%d, %q, frame %d: a bar at %v, the first at %v", c.cols, c.labels, i, at[y], first[0])
				}
				if row := string(s.AppendRow(nil, y)); i > 8 && !strings.Contains(row, c.say) {
					t.Fatalf("%d, %q, frame %d: no %q in %q", c.cols, c.labels, i, c.say, row)
				}
			}
		}
		if n := first[0][1] - first[0][0] + 1; c.bar != (first[0][0] >= 0) || c.bar && n < barMin {
			t.Errorf("%d, %q: a bar of %d", c.cols, c.labels, n)
		}
	}
}

// TestBarEnded: of a finished count its words and its time are shown, no more; bars of no known total have their rates in
// one column with the others'.
func TestBarEnded(t *testing.T) {
	m := NewMulti()
	p := m.Bar("files", 12345, Count, 0, 0)
	p.Cur.Store(12345)
	m.Finish(p, Done, "", 10e6)
	s := draw.NewScreen(80, 1)
	if m.Draw(s, 1, sec); !strings.HasSuffix(string(s.AppendRow(nil, 0)), "files  10 ms") {
		t.Errorf("%q", s.AppendRow(nil, 0))
	}
	m = NewMulti()
	bars := []*Progress{m.Bar("a", 0, Count, 0, 0), m.Bar("b", 100, Count, 0, 0)}
	for i := range int64(9) {
		bars[0].Cur.Store(i * 12345)
		bars[1].Cur.Store(i)
		m.Draw(draw.NewScreen(110, 2), 2, i*sec/4)
	}
	s = draw.NewScreen(110, 2)
	m.Draw(s, 2, 2*sec)
	at := map[int]bool{}
	for y := range 2 {
		row := string(s.AppendRow(nil, y))
		i := strings.Index(row, "/s")
		if i < 0 {
			t.Fatalf("no rate: %q", row)
		}
		j := strings.LastIndex(row[:i], "  ")
		at[draw.Width(row[:j])] = true
	}
	if len(at) != 1 {
		t.Errorf("the rates begin at %v:\n%s", at, rows(s))
	}
}

// TestWholeValues: a time, a count of lines and a percentage are shown whole or not at all, at every width.
func TestWholeValues(t *testing.T) {
	m := NewMulti()
	m.Spin("fourteen cells", 0, 0)
	m.Bar("web", 180<<20, Bytes, 0, 0).Cur.Store(180 << 20)
	for w := 8; w < 60; w++ {
		s := draw.NewScreen(w, 2)
		m.Draw(s, 2, 12*sec)
		row := strings.TrimRight(string(s.AppendRow(nil, 0)), " ")
		if tail := strings.TrimPrefix(row, Unicode.Spin[0]+"  fourteen cells"); tail != row && tail != "" && tail != "  12 s" {
			t.Errorf("%d: %q", w, row)
		}
		if row := string(s.AppendRow(nil, 1)); strings.Contains(row, " 1") && !strings.Contains(row, "100%") {
			t.Errorf("%d: %q", w, row)
		}
	}
	d := new(Dash)
	fillDash(d, 6)
	v := NewLogView(300, 1<<16)
	for range 200 {
		v.Add(nil, []byte("x"), false)
	}
	drawLogs(v, 60, 6)
	v.key(key('p'))
	for range 150 {
		v.Add(nil, []byte("x"), false)
	}
	for w := 8; w < 60; w++ {
		s := draw.NewScreen(w, 6)
		d.draw(s, nil, w, 6)
		if row := string(s.AppendRow(nil, 5)); strings.HasPrefix(row, "l") && !strings.HasPrefix(row, "lines 1-4 of 29") {
			t.Errorf("%d: %q", w, row)
		}
		s.Clear()
		v.draw(s, nil, w, 6)
		if row := string(s.AppendRow(nil, 5)); strings.Contains(row, ",") && !strings.Contains(row, ", 150 below") {
			t.Errorf("%d: %q", w, row)
		}
	}
}

// TestNoColour: in every theme, on a screen without colour, a line of the error output, a match and the chosen row are
// still told.
func TestNoColour(t *testing.T) {
	for i, th := range []*Theme{&Dark, &Light, &Dark256, &Light256, &Sixteen} {
		v := NewLogView(16, 1<<12)
		v.Add([]byte("head "), []byte("x"), false)
		v.Add([]byte("head "), []byte("x"), true)
		v.Add([]byte("head "), []byte("needle"), false)
		v.key(key('/'))
		for _, c := range "needle" {
			v.key(key(term.Key(c)))
		}
		v.key(key(term.KeyEnter))
		s := draw.NewScreen(40, 6)
		s.Color = false
		k := Look{Theme: th, Glyphs: &Unicode}
		v.draw(s, &k, 40, 6)
		if a, b := string(s.AppendStyled(nil, 2)), string(s.AppendStyled(nil, 3)); a == b {
			t.Errorf("theme %d: the error output's head as any other: %q", i, a)
		}
		if out := string(s.AppendStyled(nil, 4)); reversed(out+"\x1b[m") != "needle" {
			t.Errorf("theme %d: the match is not seen: %q", i, out)
		}
		if l := lookOn(s, &k); l.Theme.Selected.NoColor() == (draw.Style{}) {
			t.Errorf("theme %d: the chosen row is not seen", i)
		}
		tb := Table{Cols: []Col{{Head: "H"}}, Look: k}
		if out := string(tb.Append(nil, 20, false)); !strings.Contains(out, "\x1b[2m") {
			t.Errorf("theme %d: a table's header as its rows: %q", i, out)
		}
	}
}

// TestNoLook: a frame made with no look, or half of one, is drawn in the default's.
func TestNoLook(t *testing.T) {
	d, v := new(Dash), NewLogView(16, 1<<12)
	fillDash(d, 2)
	v.Add(nil, []byte("x"), true)
	v.Divide(strings.Repeat("long ", 30))
	var sp Spark
	sp.Add(1)
	draws := func(k *Look) string {
		s := draw.NewScreen(60, 8)
		var out string
		f := NewFrame(s, k, 0)
		for _, w := range []Widget{d, v} {
			s.Clear()
			w.Draw(&f)
			out += rows(s)
		}
		s.Clear()
		DrawHints(s, k, 0, 2, 30, dashHints)
		sp.draw(s, k, 0, 3, 9, draw.Style{})
		f.Text(0, 4, 5, "longer than five", draw.Style{})
		return out + rows(s)
	}
	want := draws(&Look{Theme: &Sixteen, Glyphs: &Unicode})
	for _, k := range []*Look{nil, {}, {Theme: &Dark}, {Glyphs: &Unicode}} {
		if got := draws(k); got != want {
			t.Errorf("%+v:\n%s\nwant\n%s", k, got, want)
		}
	}
}
