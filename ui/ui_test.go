package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/allocs"
)

const sec = int64(1e9)

func TestFormat(t *testing.T) {
	for _, v := range []struct {
		n    int64
		want string
	}{{0, "0 B"}, {1023, "1023 B"}, {1024, "1.0 KiB"}, {1536, "1.5 KiB"}, {100 << 20, "100 MiB"}, {(99 << 20) + 900<<10, "99.8 MiB"},
		{5 << 30, "5.0 GiB"}} {
		if got := string(AppendBytes(nil, v.n)); got != v.want {
			t.Errorf("AppendBytes(%d) = %q, want %q", v.n, got, v.want)
		}
	}
	for _, v := range []struct {
		ns   int64
		want string
	}{{41e6, "41 ms"}, {1234e6, "1.2 s"}, {12 * sec, "12 s"}, {185 * sec, "3m05s"}, {3720 * sec, "1h02m"}, {24*3600*sec - 1, "23h59m"}, {24 * 3600 * sec, "1d00h"}, {(9*24+4)*3600*sec + 59*60*sec, "9d04h"}} {
		if got := string(AppendDuration(nil, v.ns)); got != v.want {
			t.Errorf("AppendDuration(%d) = %q, want %q", v.ns, got, v.want)
		}
	}
	if got := string(AppendCount(nil, 1234567)); got != "1 234 567" {
		t.Error(got)
	}
	// rounded down throughout (never "1024 KiB"), MinInt64, a negative duration
	for _, v := range []struct {
		n    int64
		want string
	}{{1048064, "1023 KiB"}, {1048575, "1023 KiB"}, {1048576, "1.0 MiB"}, {(100 << 20) + 1023<<10, "100 MiB"}, {(199 << 20) + 1000<<10, "199 MiB"}} {
		if got := string(AppendBytes(nil, v.n)); got != v.want {
			t.Errorf("AppendBytes(%d) = %q, want %q", v.n, got, v.want)
		}
	}
	if got := string(AppendCount(nil, math.MinInt64)); got != "-9 223 372 036 854 775 808" {
		t.Error(got)
	}
	if got := string(AppendDuration(nil, -5e9)); got != "0 ms" {
		t.Error(got)
	}
	// a label cut at a cluster's end: a flag (two runes) is never halved; a cut says so ("…")
	var l label
	l.set(strings.Repeat("x", 113) + "🇷🇸")
	if l.str() != strings.Repeat("x", 113)+"…" {
		t.Errorf("%q", l.str()[110:])
	}
	l.set(strings.Repeat("x", 120))
	if l.str() != strings.Repeat("x", 120) {
		t.Errorf("a label of the room's length cut: %q", l.str()[110:])
	}
}

// TestRate: the rate is the last 5 s's (not the run's average), unknown before 1 s of samples, "stalled" when
// nothing moved in the window; the ETA is what is left over that rate, rounded up.
func TestRate(t *testing.T) {
	var p Progress
	p.Total.Store(100 << 20)
	t0 := int64(1000) * sec
	for i := int64(0); i <= 4; i++ { // 1 MiB/s for 1 s
		p.sample(t0+i*sec/4, i<<18)
	}
	if r, ok := p.rate(t0+sec, 1<<20); !ok || r != 1<<20 {
		t.Fatalf("rate %d %v", r, ok)
	}
	if _, ok := p.rate(t0+sec/2, 1<<19); ok {
		t.Fatal("a rate from half a second")
	}
	// then 10 MiB/s for 10 s: the window holds only the last 5 s
	cur := int64(1 << 20)
	now := t0 + sec
	for i := 0; i < 40; i++ {
		now += sec / 4
		cur += 10 << 20 / 4
		p.sample(now, cur)
	}
	if r, _ := p.rate(now, cur); r != 10<<20 {
		t.Fatalf("rate %d, want the window's 10 MiB/s", r)
	}
	// stalled: 6 s with nothing
	for i := 0; i < 24; i++ {
		now += sec / 4
		p.sample(now, cur)
	}
	if r, ok := p.rate(now, cur); !ok || r != 0 {
		t.Fatalf("stalled: %d %v", r, ok)
	}
}

// TestMultiDraw: a board's lines, their marks and words (a state never by colour alone), the rate and the ETA.
func TestMultiDraw(t *testing.T) {
	m := NewMulti()
	t0 := int64(1000) * sec
	a := m.Spin("lock-check", 0, t0)
	m.End(a, Done, "", t0+41e6)
	m.Spin("plan", 0, t0)
	p := m.Bar("web", 100<<20, Bytes, 0, t0)
	q := m.Bar("layer 1/3 1a2b3c4d", 30<<20, Bytes, 1, t0)
	for i := int64(0); i <= 8; i++ {
		p.Cur.Store(i << 20)
		s := draw.NewScreen(100, 8)
		s.Resize(100, m.Lines())
		m.Draw(s, 8, t0+i*sec/4)
	}
	m.Finish(q, Failed, "the link", t0+2*sec)
	s := draw.NewScreen(100, 8)
	s.Resize(100, m.Lines())
	m.Draw(s, 8, t0+2*sec)
	out := string(s.AppendRender(nil))
	for _, w := range []string{"✓", "lock-check", "41 ms", "plan", "2.0 s", "web", "8%", "8.0 MiB of 100 MiB",
		"4.0 MiB/s", "ETA 23 s", "✗", "layer 1/3 1a2b3c4d", "the link"} {
		if !strings.Contains(out, w) {
			t.Errorf("%q missing from %q", w, out)
		}
	}
	// narrow: the bar gives way first, then the rate and ETA, whole (never "4.0 MiB/")
	for w := 30; w <= 60; w++ {
		s := draw.NewScreen(w, 8)
		s.Resize(w, m.Lines())
		m.Draw(s, 8, t0+2*sec)
		out := string(s.AppendRender(nil))
		if strings.Contains(out, "MiB/") && !strings.Contains(out, "MiB/s  ETA 23 s") {
			t.Errorf("width %d: a rate cut: %q", w, out)
		}
	}
	// clipped: a running line, and how many more
	s2 := draw.NewScreen(100, 8)
	s2.Resize(100, 2)
	m.Draw(s2, 2, t0)
	if out := string(s2.AppendRender(nil)); !strings.Contains(out, "3 more") || !strings.Contains(out, "plan") {
		t.Errorf("%q", out)
	}
	s2.Resize(100, 4) // then the failed, then the newest of the others, in the board's order
	m.End(m.Spin("later", 0, t0), Done, "", t0)
	m.Draw(s2, 4, t0)
	var got string
	for y := range 4 {
		got += string(s2.AppendRow(nil, y)) + "|"
	}
	if !strings.Contains(got, "plan") || !strings.Contains(got, "web") || !strings.Contains(got, "✗") || !strings.Contains(string(s2.AppendRow(nil, 3)), "2 more") {
		t.Errorf("%q", got)
	}
}

// TestFrameZeroAlloc: a board's frame (drawn, diffed, rendered) allocates nothing in steady state.
func TestFrameZeroAlloc(t *testing.T) {
	m := NewMulti()
	t0 := int64(1000) * sec
	m.End(m.Spin("plan", 0, t0), Done, "", t0+sec)
	m.Spin("images", 0, t0)
	var bars [6]*Progress
	for i := range bars {
		bars[i] = m.Bar("web 中文 😀", 1<<30, Bytes, i%2, t0)
	}
	s := draw.NewScreen(120, 16)
	s.Resize(119, m.Lines())
	out := make([]byte, 0, 64<<10)
	now := t0
	if n := allocs.In(allocs.Frames, func() {
		now += 3e7
		for _, b := range bars {
			b.Cur.Add(1 << 20)
		}
		s.Clear()
		m.Draw(s, 16, now)
		out = s.AppendRender(out[:0])
	}); n != 0 {
		t.Fatalf("%v allocs a frame", n)
	}
}

func BenchmarkBoardFrame(b *testing.B) {
	m := NewMulti()
	t0 := int64(1000) * sec
	m.End(m.Spin("plan", 0, t0), Done, "", t0+sec)
	m.Spin("images", 0, t0)
	var bars [6]*Progress
	for i := range bars {
		bars[i] = m.Bar("service", 1<<30, Bytes, i%2, t0)
	}
	s := draw.NewScreen(120, 16)
	s.Resize(119, m.Lines())
	out := make([]byte, 0, 64<<10)
	now := t0
	bytes := 0
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		now += 16e6
		for _, p := range bars {
			p.Cur.Add(1 << 18)
		}
		s.Clear()
		m.Draw(s, 16, now)
		out = s.AppendRender(out[:0])
		bytes += len(out)
	}
	b.ReportMetric(float64(bytes)/float64(b.N), "wire-B/frame")
}

// TestTable: widths by display width, the header dim, the ellipsis only in a Cut column, a Keep column whole even
// when the line is too wide, a host's control bytes never written, no trailing spaces.
func TestTable(t *testing.T) {
	tb := Table{Cols: []Col{{Head: "RELEASE"}, {Head: "HOST", Cut: true}, {Head: "SIZE", Right: true}}}
	tb.Row()
	tb.Set(0, "web@412")
	tb.Set(1, "数据库-主机-very-long-name\x1b]0;x\x07")
	tb.Set(2, "12 MiB")
	tb.Row()
	tb.Set(0, "web@9")
	tb.Set(1, "😀 h")
	tb.Set(2, "1 B")
	out := string(tb.Append(nil, 200, false))
	if !strings.HasPrefix(out, "\x1b[2m") || strings.Contains(out, "\x07") || strings.Contains(out, "\x1b]") {
		t.Fatalf("%q", out)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	for _, l := range lines {
		if strings.HasSuffix(l, " ") {
			t.Errorf("trailing spaces: %q", l)
		}
	}
	plain := func(s string) string { // the SGR sequences out
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			if s[i] == 0x1b {
				for i < len(s) && s[i] != 'm' {
					i++
				}
				continue
			}
			b.WriteByte(s[i])
		}
		return b.String()
	}
	if w0, w1 := draw.SafeWidth(plain(lines[1])), draw.SafeWidth(plain(lines[2])); w0 != w1 {
		t.Errorf("the rows' widths %d and %d differ:\n%s", w0, w1, plain(out))
	}
	// 30 cells: the HOST column gives way with an ellipsis; RELEASE and SIZE stay whole
	cut := plain(string(tb.Append(nil, 30, true)))
	for _, l := range strings.Split(strings.TrimSuffix(cut, "\n"), "\n")[1:] {
		if draw.SafeWidth(l) > 30 {
			t.Errorf("%q: %d cells", l, draw.SafeWidth(l))
		}
	}
	if !strings.Contains(cut, "web@412  数据库-主机-…") || !strings.Contains(cut, "12 MiB") {
		t.Errorf("%q", cut)
	}
	// too narrow for even the kept columns: the line is left whole, never cut where the rule forbids
	narrow := plain(string(tb.Append(nil, 10, true)))
	if !strings.Contains(narrow, "web@412") || !strings.Contains(narrow, "12 MiB") {
		t.Errorf("%q", narrow)
	}
}

// TestRateLarge: a rate over more than 9.2 GB (n·1e9 past int64) and an ETA past a day stay honest.
func TestRateLarge(t *testing.T) {
	if r := perSecond(20<<30, 10*sec); r != 2<<30 {
		t.Errorf("20 GiB in 10 s: %d a second", r)
	}
	if r := perSecond(math.MaxInt64, 1); r != math.MaxInt64 {
		t.Errorf("clamped: %d", r)
	}
	if r := perSecond(-5, sec); r != 0 {
		t.Errorf("negative: %d", r)
	}
	if e := eta(math.MaxInt64, 1); e != 86400*sec {
		t.Errorf("a day at most: %d", e)
	}
	if e := eta(10, 3); e != 4*sec {
		t.Errorf("rounded up: %d", e)
	}
	m := NewMulti()
	t0 := int64(1000) * sec
	p := m.Bar("big", 40<<30, Bytes, 0, t0)
	p.Cur.Store(40 << 30)
	m.Finish(p, Done, "", t0+20*sec)
	s := draw.NewScreen(120, 2)
	s.Resize(120, 1)
	m.Draw(s, 1, t0+20*sec)
	if out := string(s.AppendRender(nil)); !strings.Contains(out, "20 s  40.0 GiB") {
		t.Errorf("%q", out)
	}
}

// TestBarCut: a label past its column is cut with "…" (never pushing the numbers off the line);
// the numbers are shown whole or as the percentage alone, never cut mid-value; a bar with nothing sent after a
// second says "waiting", one that stopped moving "stalled".
func TestBarCut(t *testing.T) {
	m := NewMulti()
	t0 := int64(1000) * sec
	long := "api, worker, scheduler, mailer, search-indexer, thumbnails, billing"
	p := m.Bar(long, 45<<20, Bytes, 0, t0)
	q := m.Bar("queued", 10<<20, Bytes, 0, t0)
	for i := int64(0); i <= 8; i++ {
		p.Cur.Store(i << 20)
		s := draw.NewScreen(80, 4)
		s.Resize(80, m.Lines())
		m.Draw(s, 4, t0+i*sec/4)
	}
	for w := 20; w <= 80; w++ {
		s := draw.NewScreen(w, 4)
		s.Resize(w, m.Lines())
		m.Draw(s, 4, t0+2*sec)
		out := string(s.AppendRender(nil))
		if w == 80 && (!strings.Contains(out, "…") || !strings.Contains(out, "8.0 MiB of 45.0 MiB")) {
			t.Errorf("80 columns: %q", out)
		}
		if strings.Contains(out, " of 4") && !strings.Contains(out, " of 45.0 MiB") {
			t.Errorf("width %d: the numbers cut: %q", w, out)
		}
		if w == 80 && !strings.Contains(out, "waiting") {
			t.Errorf("a queued bar: %q", out)
		}
	}
	m.Note(q, "a long note that cannot fit in the line that is left to it at all")
	s := draw.NewScreen(80, 4)
	s.Resize(80, m.Lines())
	m.Draw(s, 4, t0+2*sec)
	if out := string(s.AppendRender(nil)); !strings.Contains(out, "…") || strings.Contains(out, "at all") {
		t.Errorf("a note past the line: %q", out)
	}
}
