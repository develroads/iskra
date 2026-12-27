package term

import (
	"strings"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
)

// steadyInput is a terminal's input of a working session: typing, editing keys with modifiers, the kitty
// protocol's keys, a paste, mouse reports, focus, a resize and the probe's replies.
var steadyInput = []byte("deploy web1\r\x1b[A\x1b[1;5D\x7f\x1b[3~\x1b[97;5u\x1b[27u\x1b[57399u\x1bOP\x1b[15;2~" +
	"é€😀\x1b[200~pasted \x1b[A text\r\n\x1b[201~\x1b[<0;10;5M\x1b[<0;10;5m\x1b[<64;3;4M\x1b[I\x1b[O" +
	"\x1b[48;50;120;1000;2400t\x1b[?2026;2$y\x1b[?1u\x1bP1+r524742=382F382F38\x1b\\" +
	"\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\\x1b[?62;22c\x1ba\x1b[Z")

// steadyLog is untrusted output: a container's log lines with colour, a title change, C1 and bidi controls.
var steadyLog = []byte(strings.Repeat("2026-12-15T01:02:03Z web-1 GET /api/v1/items 200 12ms \x1b[32mok\x1b[0m "+
	"\x1b]0;owned\a ünïcödé 日本 ‮\u009b\r\n", 8))

func decodeAll(d *Decoder, b []byte) int {
	events := 0
	for len(b) > 0 {
		_, n := d.Decode(b, true)
		b = b[n:]
		events++
	}
	return events
}

// TestZeroAlloc: the decoder makes no allocation an event, the sanitizer none a line (into a buffer with room).
func TestZeroAlloc(t *testing.T) {
	var d Decoder
	if n := decodeAll(&d, steadyInput); n < 30 {
		t.Fatalf("%d events", n)
	}
	if a := allocs.In(1000, func() { decodeAll(&d, steadyInput) }); a != 0 {
		t.Errorf("decode: %v allocs a run", a)
	}
	buf := make([]byte, 0, 4096)
	for _, k := range []Keep{0, Strip | Newline} {
		if a := allocs.In(1000, func() { buf = AppendSafe(buf[:0], steadyLog, k) }); a != 0 {
			t.Errorf("sanitize %d: %v allocs a run", k, a)
		}
	}
	s := string(steadyLog) + "👩\u200d🚀 ❤\ufe0f\u200d🔥 pay\u200bpal \U000e0068"
	if a := allocs.In(1000, func() { buf = AppendSafeString(buf[:0], s, 0) }); a != 0 {
		t.Errorf("sanitize a string: %v allocs a run", a)
	}
}

func BenchmarkDecode(b *testing.B) {
	var d Decoder
	n := decodeAll(&d, steadyInput)
	b.ReportAllocs()
	b.SetBytes(int64(len(steadyInput)))
	for b.Loop() {
		decodeAll(&d, steadyInput)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*n), "ns/event")
}

// BenchmarkDecodeText: typed or pasted ASCII text, a key an event (the commonest input).
func BenchmarkDecodeText(b *testing.B) {
	text := []byte(strings.Repeat("the quick brown fox ", 16))
	var d Decoder
	b.ReportAllocs()
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		decodeAll(&d, text)
	}
}

func BenchmarkSanitize(b *testing.B) {
	buf := make([]byte, 0, 4096)
	b.ReportAllocs()
	b.SetBytes(int64(len(steadyLog)))
	for b.Loop() {
		buf = AppendSafe(buf[:0], steadyLog, 0)
	}
}

func BenchmarkSanitizeStrip(b *testing.B) {
	buf := make([]byte, 0, 4096)
	b.ReportAllocs()
	b.SetBytes(int64(len(steadyLog)))
	for b.Loop() {
		buf = AppendSafe(buf[:0], steadyLog, Strip)
	}
}

// BenchmarkSanitizeWords: text past ASCII with nothing to replace, a script or a kind of character each.
func BenchmarkSanitizeWords(b *testing.B) {
	for _, v := range [][2]string{
		{"latin", "Über den Wolken müßte die Freiheit wohl grenzenlos sein, été à la plage"},
		{"cyrillic", "Съешь же ещё этих мягких французских булок да выпей чаю"},
		{"han", "天地玄黃宇宙洪荒日月盈昃辰宿列張寒來暑往秋收冬藏閏餘成歲律呂調陽"},
		{"emoji", "😀🚀🔥🎉📦🧪🐛✨😀🚀🔥🎉📦🧪🐛✨"},
		{"directed", "\u200e-1,234.50\u00a0\u20aa 27\u200f/12\u200f/2026 កម្ពុជា\u200bថ្មី"},
		{"joined", "👩\u200d🚀 ❤\ufe0f\u200d🔥 می\u200cخواهم 1\ufe0f\u20e3"},
	} {
		b.Run(v[0], func(b *testing.B) {
			line := []byte(v[1])
			buf := make([]byte, 0, 4096)
			b.ReportAllocs()
			b.SetBytes(int64(len(line)))
			for b.Loop() {
				buf = AppendSafe(buf[:0], line, 0)
			}
		})
	}
}

// BenchmarkSanitizeASCII: a clean log line, the fast path.
func BenchmarkSanitizeASCII(b *testing.B) {
	line := []byte("2026-12-15T01:02:03Z web-1 GET /api/v1/items 200 12ms ok, the request served from the cache")
	buf := make([]byte, 0, 4096)
	b.ReportAllocs()
	b.SetBytes(int64(len(line)))
	for b.Loop() {
		buf = AppendSafe(buf[:0], line, 0)
	}
}
