package draw

import (
	"os"
	"strconv"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
	"github.com/develroads/iskra/term"
)

// The frame that iskra's renderer was first compared with tcell's and Bubble Tea's by: a 120x40 screen, a
// title with the frame's number, 30 service rows (name, state, two numbers, a 20-cell bar), a 100-cell progress bar;
// truecolor. The application draws all of it every frame. Here through the product's renderer, every cluster's
// width from the tables.
const (
	sceneW, sceneH = 120, 40
	sceneRows      = 30
)

var sceneNames = func() (n [sceneRows]string) {
	for i := range n {
		n[i] = "service-" + strconv.Itoa(100+i)
	}
	return n
}()

var (
	scTitle = Style{Attr: Bold}
	scOK    = Style{Fg: RGB(80, 200, 120)}
	scBad   = Style{Fg: RGB(230, 80, 80), Attr: Bold}
	scDim   = Style{Attr: Dim}
	scBar   = Style{Fg: RGB(90, 160, 250)}
)

func drawScene(s *Screen, f int) {
	var nb [20]byte
	s.Clear()
	x := s.Text(0, 0, "ferry status  web1  frame ", scTitle)
	s.TextBytes(x, 0, strconv.AppendInt(nb[:0], int64(f), 10), scTitle)
	s.Text(0, 2, "SERVICE          STATE      CPU%   MEM MB  LOAD", scDim)
	for r := 0; r < sceneRows; r++ {
		y := 3 + r
		s.Text(0, y, sceneNames[r], Style{})
		if r%7 != 3 {
			s.Text(17, y, "healthy", scOK)
		} else {
			s.Text(17, y, "failing", scBad)
		}
		c := (f*7 + r*13) % 100
		s.TextBytes(28, y, strconv.AppendInt(nb[:0], int64(c), 10), Style{})
		s.TextBytes(35, y, strconv.AppendInt(nb[:0], int64(200+(f/4+r*37)%800), 10), Style{})
		n := c / 5
		x := s.Fill(43, y, n, "█", scBar)
		s.Fill(x, y, 20-n, "░", scDim)
	}
	p := f % 101
	x = s.Fill(0, 35, p, "█", scOK)
	x = s.Fill(x, 35, 100-p, "░", scDim)
	x = s.TextBytes(x+1, 35, strconv.AppendInt(nb[:0], int64(p), 10), Style{})
	s.Text(x, 35, "%", Style{})
}

func benchScene(b *testing.B, mode string) {
	s := NewScreen(sceneW, sceneH)
	s.Sync = os.Getenv("ISKRA_BENCH_SYNC") != ""
	s.Rows = mode == "rows"
	out := make([]byte, 0, 256<<10)
	drawScene(s, 0)
	out = s.AppendRender(out[:0])
	bytes := 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := 1; i <= b.N; i++ {
		f := i
		if mode == "idle" {
			f = 0
		}
		drawScene(s, f)
		if mode == "full" {
			s.Invalidate()
		}
		out = s.AppendRender(out[:0])
		bytes += len(out)
	}
	b.ReportMetric(float64(bytes)/float64(b.N), "wire-B/frame")
}

// BenchmarkFrame: the changing frame. It is to stay at 20 µs or less on an Apple M5 Pro, and at no more bytes than tcell v3's
// 1,098 for the same scene.
func BenchmarkFrame(b *testing.B) { benchScene(b, "diff") }

// BenchmarkFrameFull: every row repainted (a resize; ≤ 40 µs).
func BenchmarkFrameFull(b *testing.B) { benchScene(b, "full") }

// BenchmarkFrameIdle: a frame equal to the one before: 0 bytes.
func BenchmarkFrameIdle(b *testing.B) { benchScene(b, "idle") }

// BenchmarkFrameRows: the changing frame under Rows (ConPTY's fallback): each changed row repainted whole.
func BenchmarkFrameRows(b *testing.B) { benchScene(b, "rows") }

// BenchmarkText: a row of words past ASCII.
func BenchmarkText(b *testing.B) {
	for _, v := range [][2]string{
		{"latin", "Über den Wolken müßte die Freiheit wohl grenzenlos sein, été"},
		{"han", "天地玄黃宇宙洪荒日月盈昃辰宿列張寒來暑往秋收冬藏閏餘成歲"},
		{"hangul", "키스의고유조건은입술끼리만나야하고특별한기술은필요치않다"},
		{"emoji", "👩\u200d🚀 ❤\ufe0f\u200d🔥 😀🚀🔥🎉📦🧪🐛"},
	} {
		b.Run(v[0], func(b *testing.B) {
			s := NewScreen(80, 1)
			b.ReportAllocs()
			for b.Loop() {
				s.Text(0, 0, v[1], Style{})
			}
		})
	}
}

// TestZeroAlloc: a frame drawn and rendered allocates nothing, changing, repainted whole, unchanged, inline
// (growing and shrinking), and written through a Term; an unchanged frame writes 0 bytes.
func TestZeroAlloc(t *testing.T) {
	s := NewScreen(sceneW, sceneH)
	out := make([]byte, 0, 256<<10)
	f := 0
	if n := allocs.In(allocs.Frames, func() { f++; drawScene(s, f); out = s.AppendRender(out[:0]) }); n != 0 {
		t.Errorf("a changing frame: %v allocs", n)
	}
	if n := allocs.In(allocs.Frames, func() { f++; drawScene(s, f); s.Invalidate(); out = s.AppendRender(out[:0]) }); n != 0 {
		t.Errorf("a full repaint: %v allocs", n)
	}
	drawScene(s, 7)
	s.AppendRender(nil)
	if n := allocs.In(allocs.Frames, func() { drawScene(s, 7); out = s.AppendRender(out[:0]) }); n != 0 || len(out) != 0 {
		t.Errorf("an unchanged frame: %v allocs, %d bytes", n, len(out))
	}
	r := NewScreen(sceneW, sceneH) // Rows: changing, then unchanged
	r.Rows = true
	if n := allocs.In(allocs.Frames, func() { f++; drawScene(r, f); out = r.AppendRender(out[:0]) }); n != 0 {
		t.Errorf("a changing frame under Rows: %v allocs", n)
	}
	drawScene(r, 7)
	r.AppendRender(nil)
	if n := allocs.In(allocs.Frames, func() { drawScene(r, 7); out = r.AppendRender(out[:0]) }); n != 0 || len(out) != 0 {
		t.Errorf("an unchanged frame under Rows: %v allocs, %d bytes", n, len(out))
	}
	dn, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer dn.Close()
	tm := term.Open(nil, dn, term.Mode{Rung: term.Rich, Terminal: true})
	if n := allocs.In(allocs.Frames, func() { f++; drawScene(s, f); s.Render(tm) }); n != 0 {
		t.Errorf("a frame through a Term: %v allocs", n)
	}
	in := NewScreen(100, 12)
	in.inline = true
	in.rows, in.shown, in.cy = 0, 0, 0
	k := 0
	if n := allocs.In(allocs.Frames, func() {
		k++
		in.Resize(100, 1+k%12)
		in.Clear()
		for y := 0; y < 1+k%12; y++ {
			in.Text(0, y, "web 中文 😀 👍🏽", scOK)
			in.Fill(20, y, k%30, "█", scBar)
		}
		out = in.AppendRender(out[:0])
	}); n != 0 {
		t.Errorf("an inline frame: %v allocs", n)
	}
}

// TestSceneBytes records the scene's bytes a frame (no more than tcell v3's 1,098) and that the
// terminal shows the frame.
func TestSceneBytes(t *testing.T) {
	s := NewScreen(sceneW, sceneH)
	v := newVT(sceneW+1, sceneH)
	total := 0
	for f := 0; f <= 200; f++ {
		drawScene(s, f)
		b := s.AppendRender(nil)
		v.Write(b)
		if f > 0 {
			total += len(b)
		}
	}
	if v.err != nil {
		t.Fatal(v.err)
	}
	for y := 0; y < sceneH; y++ {
		if err := v.matches(s, y, y); err != nil {
			t.Fatal(err)
		}
	}
	avg := total / 200
	t.Logf("%d B a changing frame (tcell v3: 1,098)", avg)
	if avg > 1098 {
		t.Errorf("%d B a frame: more than tcell v3's 1,098", avg)
	}
}
