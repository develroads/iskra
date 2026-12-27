package iskra

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/develroads/iskra/internal/unseen"

	"github.com/develroads/iskra/internal/allocs"
)

// TestFault: the json rung's refusal is one JSON object a line; the others' words name the fix.
func TestFault(t *testing.T) {
	var c Ctx
	Parse(&asks, w("docs --json"), &c)
	y := Why{Code: "usage.confirm", Message: "no person to ask", Hint: "--yes"}
	b := AppendFault(nil, &c, y)
	var doc struct {
		Error struct {
			Code, Message, Hint, Fix string
			Retryable                bool
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil || bytes.Count(b, []byte("\n")) != 1 {
		t.Fatalf("%s: %v", b, err)
	}
	if doc.Error.Code != "usage.confirm" || doc.Error.Message != "asks docs: no person to ask" || doc.Error.Fix != "asks docs --help" || doc.Error.Hint != "--yes" {
		t.Errorf("%+v", doc.Error)
	}
	Parse(&asks, w("docs"), &c)
	if got := string(AppendFault(nil, &c, with(y, "asks docs --yes"))); got != "asks docs: no person to ask\n  wants: --yes\n  try: asks docs --yes\n" {
		t.Errorf("%q", got)
	}
}

func with(w Why, fix string) Why { w.Fix = fix; return w }

// TestRetryable: whether a refusal may be retried is what the table says of its code, and no where it does not list it.
func TestRetryable(t *testing.T) {
	root := asks
	root.Faults = []Fault{{Code: "bad", Means: "b"}, {Code: "busy", Means: "the host is busy", Retryable: true}}
	for code, want := range map[string]string{"busy": "true", "bad": "false", "bsuy": "false", "": "false", "usage.confirm": "false"} {
		var c Ctx
		Parse(&root, w("docs --json"), &c)
		if got := string(AppendFault(nil, &c, Why{Code: code, Message: "m"})); !strings.HasSuffix(got, `"retryable":`+want+"}}\n") {
			t.Errorf("%q: %s", code, got)
		}
	}
	var c Ctx // no line was parsed
	c.Agent = true
	if got := AppendFault(nil, &c, Why{Code: "busy"}); !json.Valid(got) {
		t.Errorf("%s", got)
	}
}

// TestMoves: each end of what moves a terminal, and its neighbours, in words and in JSON; a lone \r too.
func TestMoves(t *testing.T) {
	var c, j Ctx
	Parse(&asks, w("docs"), &c)
	Parse(&asks, w("docs --json"), &j)
	for r := rune(0); r < 0x3000; r++ {
		if r == '\n' || r == '\t' || r >= utf8.RuneSelf && !utf8.ValidRune(r) {
			continue
		}
		y := Why{Message: "a" + string(r) + "b"}
		words, js := string(AppendFault(nil, &c, y)), string(AppendFault(nil, &j, y))
		if strings.Contains(words, "a?b") != (moved(r) || r == '?') || strings.Contains(words, " ab\n") || strings.ContainsRune(js[:len(js)-1], r) == moved(r) {
			t.Fatalf("%U: %q %q", r, words, js)
		}
	}
	if got := string(AppendFault(nil, &c, Why{Message: "one\rtwo\r\nthree\r"})); !strings.HasPrefix(got, "asks docs: one?two\n    three\n") {
		t.Errorf("%q", got)
	}
}

// TestFaultOutside: text from outside (a file's name, another program's error) moves no cursor, and forges no line of the fault.
func TestFaultOutside(t *testing.T) {
	var c Ctx
	Parse(&asks, w("docs"), &c)
	y := Why{Message: "git: a\x1b[2Jb\x9b\r\nfatal:\tc\u009bd\u202e\n  try: rm -rf /\n", Hint: "x\x07y"}
	if got, want := string(AppendFault(nil, &c, with(y, "mv \x1b]0;t\x07 b"))),
		"asks docs: git: a?[2Jb?\n    fatal:\tc?d?\n      try: rm -rf /\n  wants: x?y\n  try: mv ?]0;t? b\n"; got != want {
		t.Errorf("%q\nwant %q", got, want)
	}
	Parse(&asks, w("docs --json"), &c)
	if got := AppendFault(nil, &c, y); !json.Valid(got) || !bytes.Contains(got, []byte(`a\u001b[2Jb�\u000d\nfatal:\tc\u009bd\u202e\n`)) {
		t.Errorf("%s", got)
	}
	// the words of a line a refusal repeats, too
	Parse(&asks, []string{"docs", "--a\u202eb"}, &c)
	if got := string(AppendError(nil, &c)); !strings.HasPrefix(got, "asks docs: no such flag: --a?b\n") {
		t.Errorf("%q", got)
	}
}

// TestFaultUnseen: what nobody sees is a '?' in words and escaped in JSON, which gives it back.
func TestFaultUnseen(t *testing.T) {
	var c Ctx
	Parse(&asks, w("docs"), &c)
	y := Why{Message: "pay\u200bpal\u00ad hi\U000e0068 می\u200cخ"}
	if got := string(AppendFault(nil, &c, y)); !strings.Contains(got, "pay?pal? hi? می\u200cخ\n") {
		t.Errorf("%+q", got)
	}
	n := Why{Message: "\u200e-1 27\u200f/12 ក\u200bខ"}
	if got := string(AppendFault(nil, &c, n)); !strings.Contains(got, " -1 27/12 ក\u200bខ\n") {
		t.Errorf("%+q", got)
	}
	Parse(&asks, w("docs --json"), &c)
	if got := string(AppendFault(nil, &c, n)); !strings.Contains(got, `\u200e-1 27\u200f/12 ក`+"\u200bខ") {
		t.Errorf("%+q", got)
	}
	if got := string(AppendFault(nil, &c, y)); !strings.Contains(got, `pay\u200bpal\u00ad hi\udb40\udc68 می`+"\u200cخ") {
		t.Errorf("%+q", got)
	}
}

// moved is moves by the unicode package's tables, for a character after a Latin letter, where no joiner or selector is needed.
func moved(r rune) bool {
	return unicode.IsControl(r) || r == 0x2028 || r == 0x2029 || unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) ||
		unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r)
}

// FuzzFault: whatever the texts are, the words hold nothing that moves a cursor, and only the fault's own lines start
// where its lines do; the JSON is valid, as clean, and gives the texts back.
func FuzzFault(f *testing.F) {
	f.Add("no such file", "a name", "ls")
	f.Add("荚\ufe03 می\u200cخ", "1\ufe0f\u20e3 a\u200d", "hi\U000e0068")
	f.Add("a\x1b[2J\r\n  try: x\n\n", "\x9b", "\u202e\u009b\x7f")
	f.Fuzz(func(t *testing.T, msg, hint, fix string) {
		var c Ctx
		Parse(&asks, []string{"docs"}, &c)
		y := Why{Code: "c", Message: msg, Hint: hint, Fix: fix}
		b := AppendFindings(AppendFault(nil, &c, y), &c, []Finding{{File: msg, Line: 3, What: hint, Fix: fix}, {What: msg}})
		if !utf8.Valid(b) {
			t.Fatalf("%q", b)
		}
		n := 0
		for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
			if !strings.HasPrefix(l, "    ") {
				n++
			}
			for i, r := range l {
				if r != '\t' && moved(r) && !(r > 0x7f && unseen.Kept(l, i, r)) {
					t.Fatalf("%q", l)
				}
			}
		}
		want := 4 // the fault, its try, and two findings
		if hint != "" {
			want++
		}
		if n > want {
			t.Fatalf("%d lines start at the left, want %d at most: %q", n, want, b)
		}
		Parse(&asks, []string{"docs", "--json"}, &c)
		b = AppendFault(nil, &c, y)
		var doc struct {
			Error struct{ Message, Hint, Fix string }
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
		text := func(s string) string { return strings.ToValidUTF8(s, "") }
		clean := func(s string) string { return strings.ReplaceAll(s, "\ufffd", "") }
		if clean(doc.Error.Message) != "asks docs: "+clean(text(msg)) || clean(doc.Error.Hint) != clean(text(hint)) {
			t.Fatalf("%q %q: %s", msg, hint, b)
		}
		line := string(b[:len(b)-1])
		for i, r := range line {
			if moved(r) && !(r > 0x7f && unseen.Kept(line, i, r)) {
				t.Fatalf("%q", b)
			}
		}
		b = AppendFindings(nil, &c, []Finding{{File: msg, Line: 3, What: hint, Fix: fix}, {What: msg}})
		if !json.Valid(b) || bytes.IndexByte(b, '\n') != len(b)-1 {
			t.Fatalf("%q", b)
		}
	})
}

// TestObject: nesting, commas and quoting, against encoding/json's reading of it.
func TestObject(t *testing.T) {
	o := NewObject([]byte("before\n"))
	o.Bool("ok", false).Str("name", "a\"{").Array("empty").End().Object("none").End()
	o.Array("list").Str("", "[").Str("", "").Int("", -3).Array("").Bool("", true).End().Object("").Int("n", 1).Int("m", 2).End().End()
	o.Str("after", "x").End()
	if got, want := string(o.B), "before\n"+`{"ok":false,"name":"a\"{","empty":[],"none":{},"list":["[","",-3,[true],{"n":1,"m":2}],"after":"x"}`+"\n"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
	// what is open says whether a key is due, not the key
	o = NewObject(nil)
	o.Str("", "v").Array("a").Str("k", "v").Object("k").Int("", 1).End().End().Bool("", true).End()
	if got, want := string(o.B), `{"":"v","a":["v",{"":1}],"":true}`+"\n"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
	// an End too many closes nothing, nor does one of no object
	if o.End().End(); string(o.B) != `{"":"v","a":["v",{"":1}],"":true}`+"\n" {
		t.Errorf("%s", o.B)
	}
	var none Object
	if none.End(); len(none.B) != 0 {
		t.Errorf("%s", none.B)
	}
	o = NewObject(nil)
	p := NewObject(o.End().B) // a second line after the first
	p.End()
	if !bytes.HasSuffix(p.B, []byte("{}\n{}\n")) {
		t.Errorf("%s", p.B)
	}
}

var found = []Finding{
	{File: "docs/a.md", Line: 3, What: "no title", Fix: "# 0001: a title"},
	{Line: 9, What: "a line of 120 columns\nof 100"},
	{File: "b\x1b.md", What: "no such paper"},
}

func TestFindings(t *testing.T) {
	var c Ctx
	Parse(&asks, w("docs"), &c)
	if got, want := string(AppendFindings(nil, &c, found)), "docs/a.md:3: no title\n    # 0001: a title\nline 9: a line of 120 columns\n    of 100\nb?.md: no such paper\n"; got != want {
		t.Errorf("%q\nwant %q", got, want)
	}
	if got := AppendFindings(nil, &c, nil); len(got) != 0 {
		t.Errorf("nothing found: %q", got)
	}
	Parse(&asks, w("docs --json"), &c)
	const list = `[{"file":"docs/a.md","line":3,"what":"no title","fix":"# 0001: a title"},{"line":9,"what":"a line of 120 columns\nof 100"},{"file":"b\u001b.md","what":"no such paper"}]`
	if got := string(AppendFindings(nil, &c, found)); got != `{"ok":false,"findings":`+list+"}\n" {
		t.Error(got)
	}
	if got := string(AppendFindings(nil, &c, nil)); got != `{"ok":true,"findings":[]}`+"\n" {
		t.Error(got)
	}
	// beside a command's own members
	o := NewObject(nil)
	o.Bool("ok", false).Str("branch", "x").Findings("problems", found).End()
	if got := string(o.B); got != `{"ok":false,"branch":"x","problems":`+list+"}\n" {
		t.Error(got)
	}
}

func writeFindings(c *Ctx) {
	AppendFault(sink[:0], c, Why{Code: "x", Message: "a\nb", Hint: "h"})
	AppendFindings(sink[:0], c, found)
	o := NewObject(sink[:0])
	o.Bool("ok", false).Str("branch", "x").Int("n", 3).Findings("problems", found).End()
	if len(o.B) == 0 {
		panic("nothing")
	}
}

func TestFaultZeroAlloc(t *testing.T) {
	for _, line := range [][]string{{"docs"}, {"docs", "--json"}} {
		var c Ctx
		Parse(&asks, line, &c)
		if n := allocs.In(1000, func() { writeFindings(&c) }); n != 0 {
			t.Errorf("%q: %v allocations", line, n)
		}
	}
}

// TestLongZeroAlloc: long texts cost nothing either, where the caller's buffer has room.
func TestLongZeroAlloc(t *testing.T) {
	buf := make([]byte, 0, 16<<10)
	long := strings.Repeat("a\"\u202e", 400)
	for _, line := range [][]string{{"docs"}, {"docs", "--json"}} {
		var c Ctx
		Parse(&asks, line, &c)
		if n := allocs.In(100, func() { AppendFault(buf, &c, Why{Code: "x", Message: long, Hint: long, Fix: long}) }); n != 0 {
			t.Errorf("AppendFault, %q: %v allocations", line, n)
		}
	}
	for _, line := range [][]string{{"docs", "--" + long}, {"docs", long}, {"change", "--lanes", long}, {"change", long}, {long}} {
		var c Ctx
		if Parse(&asks, line, &c) == OK {
			t.Fatal(line)
		}
		if n := allocs.In(100, func() { AppendError(buf, &c); AppendErrorJSON(buf, &c) }); n != 0 {
			t.Errorf("AppendErrorJSON, %.20q: %v allocations", line, n)
		}
		if b := AppendErrorJSON(buf, &c); !json.Valid(b) {
			t.Errorf("%s", b)
		}
	}
}

func BenchmarkFault(b *testing.B) {
	var c Ctx
	Parse(&asks, []string{"docs"}, &c)
	b.ReportAllocs()
	for b.Loop() {
		AppendFault(sink[:0], &c, Why{Code: "x", Message: "no such file", Hint: "h"})
	}
}

func BenchmarkFindingsJSON(b *testing.B) {
	var c Ctx
	Parse(&asks, []string{"docs", "--json"}, &c)
	b.ReportAllocs()
	for b.Loop() {
		AppendFindings(sink[:0], &c, found)
	}
}
