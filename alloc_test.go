package iskra

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
)

// The line that the times are measured with: 11 words, 2 levels, flags of both levels, an enum checked, an integer
// parsed, a list, a positional.
var (
	helpLine     = []string{"up", "--help"}
	completeLine = []string{"__complete", "up", "--format", "j"}
	badKind      = []string{"change", "fixd"}
	oneDash      = []string{"change", "-breaking"}
	lateJSON     = []string{"change", "--x", "-yn1", "fixed", "--host", "h", "--json"}
)

var line11 = []string{"--json", "up", "--host", "web1", "--lanes", "3", "--format=jsonl", "-i", "a=1", "-y", "c.yaml"}

var (
	byPlaceLine     = []string{"--verify", "pair", "--name", "n", "--grant", "a"}
	badFlag         = []string{"up", "--hots", "web1"}
	badValue        = []string{"up", "--host", "h", "--lanes", "9"}
	partial         = []string{"up", "--format", "j"}
	flagsLine       = []string{"up", "--l"} // the words a process's argv holds (Complete passes them to a Completer)
	completerLine   = []string{"--dir", "/d", "up", "--host", "w"}
	byPlaceComplete = []string{"--etc", "/e", "serve", "--p"}
	sink            [16 << 10]byte
)

// TestZeroAlloc: the parse, the help, the completion lookup, an error's text (words and JSON) and the JSON
// table allocate nothing.
func TestZeroAlloc(t *testing.T) {
	var c Ctx
	for name, fn := range map[string]func(){
		"parse": func() {
			if Parse(&app, line11, &c) != OK || g.lanes != 3 || g.format != "jsonl" || g.stack != "c.yaml" {
				t.Fatal("parse")
			}
		},
		"parse by place": func() {
			if Parse(&old, byPlaceLine, &c) != OK {
				t.Fatal("parse by place")
			}
		},
		"help": func() {
			Lookup(&app, []string{"up"}, &c)
			if len(AppendHelp(sink[:0], &c)) == 0 {
				t.Fatal("help")
			}
		},
		"complete": func() {
			if b := Complete(sink[:0], &app, partial); string(b) != "json\njsonl\n:4\n" {
				t.Fatalf("complete: %q", b)
			}
		},
		"complete flags":    func() { Complete(sink[:0], &app, flagsLine) },
		"complete by place": func() { Complete(sink[:0], &old, byPlaceLine) },
		"complete completer": func() {
			if b := Complete(sink[:0], &mixed, completerLine); string(b) != "web1\tpinned\nweb2\tpinned\n:4\n" {
				t.Fatalf("complete completer: %q", b)
			}
		},
		"error": func() {
			Parse(&app, badFlag, &c)
			AppendError(sink[:0], &c)
		},
		"error json": func() {
			Parse(&app, badValue, &c)
			AppendErrorJSON(sink[:0], &c)
		},
		"error, the nearest value": func() {
			Parse(&asks, badKind, &c)
			AppendError(sink[:0], &c)
			AppendErrorJSON(sink[:0], &c)
		},
		"error, one dash": func() {
			Parse(&asks, oneDash, &c)
			AppendError(sink[:0], &c)
			AppendErrorJSON(sink[:0], &c)
		},
		"error, --json after it": func() {
			if Parse(&asks, lateJSON, &c); c.Mode() != JSON {
				t.Fatal("not JSON")
			}
		},
		"table": func() { AppendTable(sink[:0], &app) },
		"main": func() { // the whole front, a run (0 mallocs in Main), help, a refused line, completion
			c.Out, c.ErrOut = io.Discard, io.Discard
			Main(&app, line11, &c)
			Main(&app, helpLine, &c)
			Main(&app, badFlag, &c)
			Main(&asks, lateJSON, &c)
			Main(&app, completeLine, &c)
		},
		"next flag": func() {
			Parse(&app, line11, &c)
			var k Cursor
			for _, _, ok := c.NextFlag(&k); ok; _, _, ok = c.NextFlag(&k) {
			}
		},
	} {
		if n := allocs.In(1000, fn); n != 0 {
			t.Errorf("%s: %v allocs/op", name, n)
		}
	}
}

func BenchmarkParse(b *testing.B) {
	var c Ctx
	b.ReportAllocs()
	for b.Loop() {
		Parse(&app, line11, &c)
	}
}

func BenchmarkParseByPlace(b *testing.B) {
	var c Ctx
	b.ReportAllocs()
	for b.Loop() {
		Parse(&old, byPlaceLine, &c)
	}
}

func BenchmarkComplete(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Complete(sink[:0], &app, partial)
	}
}

func BenchmarkCompleteByPlace(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Complete(sink[:0], &old, byPlaceComplete)
	}
}

// BenchmarkCompleter: the lookup and a completer's call (the fixture's: no I/O, the lookup's own cost).
func BenchmarkCompleter(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		Complete(sink[:0], &mixed, completerLine)
	}
}

func BenchmarkHelp(b *testing.B) {
	var c Ctx
	Lookup(&app, []string{"up"}, &c)
	b.ReportAllocs()
	for b.Loop() {
		AppendHelp(sink[:0], &c)
	}
}

func BenchmarkError(b *testing.B) {
	var c Ctx
	Parse(&app, badFlag, &c)
	b.ReportAllocs()
	for b.Loop() {
		AppendError(sink[:0], &c)
	}
}

func BenchmarkErrorValue(b *testing.B) {
	var c Ctx
	Parse(&asks, badKind, &c)
	b.ReportAllocs()
	for b.Loop() {
		AppendError(sink[:0], &c)
	}
}

// BenchmarkRefusedMode: whether a refused line asks for JSON, read over the whole of it.
func BenchmarkRefusedMode(b *testing.B) {
	var c Ctx
	Parse(&asks, lateJSON, &c)
	b.ReportAllocs()
	for b.Loop() {
		c.Mode()
	}
}

func BenchmarkTable(b *testing.B) {
	n := len(AppendTable(sink[:0], &app))
	b.SetBytes(int64(n))
	b.ReportAllocs()
	for b.Loop() {
		AppendTable(sink[:0], &app)
	}
}

// TestMainNilOut: a Ctx without writers prints to the process's stdout (and errors to stderr), never panics.
func TestMainNilOut(t *testing.T) {
	var c Ctx
	r, w, _ := os.Pipe()
	was := os.Stdout
	os.Stdout = w
	code := Main(&app, helpLine, &c)
	os.Stdout = was
	w.Close()
	b, _ := io.ReadAll(r)
	if code != 0 || !bytes.Contains(b, []byte("Usage:")) {
		t.Fatalf("%d %q", code, b)
	}
}
