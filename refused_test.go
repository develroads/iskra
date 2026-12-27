package iskra

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/develroads/iskra/internal/allocs"
)

// The tests of what a refused line is told, and in which shape.

var ask struct {
	json, breaking, yes, off bool
	host, kind, secret       string
	lanes                    int64
	texts                    []string
}

var asks = Cmd{
	Name: "asks", Help: "a table with --json's role", Flags: []Flag{
		{Name: "json", Short: 'j', Bool: &ask.json, Inherit: true, Role: RoleJSON, Help: "JSON"},
		{Name: "off", Bool: &ask.off, Help: "the group's own"},
	},
	Subs: []*Cmd{
		{Name: "docs", Help: "d", Effect: Read, Run: runOK},
		{Name: "change", Help: "c", Effect: Read, Run: runOK, Flags: []Flag{
			{Name: "breaking", Bool: &ask.breaking, Help: "it breaks"},
			{Name: "yes", Short: 'y', Bool: &ask.yes, Help: "yes"},
			{Name: "host", Str: &ask.host, Help: "the host"},
			{Name: "lanes", Short: 'n', Int: &ask.lanes, Min: 0, Max: 3, Help: "lanes"},
			{Name: "number", Int: &ask.lanes, Help: "a name that -n reads as its value"},
			{Name: "zero", Refuse: true, Switch: true, Why: "never"},
			{Name: "gone", Hidden: true, Switch: true},
		}, Args: []Arg{{Name: "kind", Str: &ask.kind, Enum: []string{"added", "changed", "fixed"}, Help: "what kind of change"}}},
	},
}

// ownJSON has --json on one command alone, not on the root.
var ownJSON = Cmd{Name: "own", Help: "o", Subs: []*Cmd{
	{Name: "ls", Help: "l", Effect: Read, Run: runOK, Flags: []Flag{{Name: "json", Bool: &ask.json, Role: RoleJSON, Help: "JSON"}}},
	{Name: "rm", Help: "r", Effect: Read, Run: runOK},
}}

var byPlaceJSON = Cmd{Name: "gj", Help: "g", Grammar: ByPlace, Subs: []*Cmd{
	{Name: "ls", Help: "l", Effect: Read, Run: runOK, Flags: []Flag{
		{Name: "json", Bool: &ask.json, Role: RoleJSON, Help: "JSON"}, {Name: "host", Str: &ask.host, Help: "h"}}},
	{Name: "add", Help: "a", Effect: Read, Run: runOK, Flags: []Flag{
		{Name: "json", Bool: &ask.json, Role: RoleJSON, Help: "JSON"}, {Name: "host", Str: &ask.host, Help: "h"}},
		Args: []Arg{{Name: "name", Str: &ask.kind, Help: "n"}}},
}}

// TestRefusedJSON: --json holds for a refused line wherever it stands, before or after what was wrong, without an OnError.
func TestRefusedJSON(t *testing.T) {
	mustLint(t, &asks)
	mustLint(t, &ownJSON)
	mustLint(t, &byPlaceJSON)
	for _, tc := range []struct {
		root *Cmd
		line string
		json bool
	}{
		{&asks, "docs --json --x", true},
		{&asks, "docs --x --json", true},
		{&asks, "--x docs --json", true},
		{&asks, "dcos --json", true},
		{&asks, "--json", true}, // no command
		{&asks, "docs --x", false},
		{&asks, "docs --x --json=true", true},
		{&asks, "docs --x --json=false", false},
		{&asks, "docs --json --x --json=false", false}, // the last one holds, as on a line that is taken
		{&asks, "docs --json=yes", true},
		{&asks, "docs --x -- --json", false}, // a word, not a flag
		{&asks, "docs --x -j", true},
		{&asks, "change --x -yj", true},
		{&asks, "change --x -yn1 -j", true},
		{&asks, "change --x -yn -j", false},        // -n's value
		{&asks, "change --x --host --json", false}, // --host's value
		{&asks, "change --lanes --json", true},     // refused as a value: the flag was meant
		{&asks, "change --lanes=9 fixed --json", true},
		{&asks, "change fixd --json", true},
		{&asks, "--off docs --off --json", true},
		{&ownJSON, "ls --x --json", true},
		{&ownJSON, "--x ls --json", true},
		{&ownJSON, "--json ls", true}, // no flag of the root's: refused, and still told in JSON
		{&ownJSON, "rm --json", false},
		{&byPlaceJSON, "ls --x --json", true},
		{&byPlaceJSON, "ls --json --x", true},
		{&byPlaceJSON, "ls --x --host --json", false},
		{&byPlaceJSON, "add --host --json --x", true}, // --host is <name>, by its place
		{&byPlaceJSON, "ls --x --json=true", false},   // by place there is no --k=v
	} {
		var out, errOut bytes.Buffer
		c := Ctx{Out: &out, ErrOut: &errOut}
		if code := Main(tc.root, w(tc.line), &c); code != 2 || out.Len() > 0 {
			t.Errorf("%s %s: exit %d, out %q", tc.root.Name, tc.line, code, out.String())
		}
		if got := json.Valid(errOut.Bytes()); got != tc.json || (c.Mode() == JSON) != tc.json {
			t.Errorf("%s %s: JSON %v, mode %v, want %v: %s", tc.root.Name, tc.line, got, c.Mode(), tc.json, errOut.String())
		}
	}
	var c Ctx // an OnError reads the same answer from Mode, and a line taken after a refused one its own
	Parse(&asks, w("docs --x --json"), &c)
	if Parse(&asks, w("docs"), &c); c.Mode() != Plain {
		t.Error("a line without --json, after a refused one with it")
	}
}

// TestMainStreams: a handler, and an OnError, may write to c.ErrOut and read c.In whatever the Ctx was given.
func TestMainStreams(t *testing.T) {
	var out bytes.Buffer
	cat := func(c *Ctx) int {
		b, _ := io.ReadAll(c.In)
		c.Out.Write(b)
		c.ErrOut.Write([]byte("an error\n"))
		return 1
	}
	root := Cmd{Name: "r", Help: "r", Effect: Read, Run: cat, OnError: func(c *Ctx) int { c.ErrOut.Write([]byte("refused\n")); return 3 }}
	c := Ctx{Out: &out, In: strings.NewReader("input\n")}
	if code := Main(&root, nil, &c); code != 1 || out.String() != "input\nan error\n" {
		t.Errorf("%d %q", code, out.String())
	}
	if c.ErrOut != nil {
		t.Error("ErrOut stays set: the Ctx's next line would take it for one of its own")
	}
	out.Reset()
	if code := Main(&root, []string{"--x"}, &c); code != 3 || out.String() != "refused\n" || c.ErrOut != nil {
		t.Errorf("%d %q", code, out.String())
	}
	was := os.Stdin
	defer func() { os.Stdin = was }()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = r
	w.WriteString("typed\n")
	w.Close()
	out.Reset()
	c = Ctx{Out: &out}
	if Main(&root, nil, &c); out.String() != "typed\nan error\n" {
		t.Errorf("no In: %q", out.String())
	}
}

// TestValueTold: a value that is not one of an Enum's, a flag's or an argument's, is told which there are and the nearest.
func TestValueTold(t *testing.T) {
	enum := []string{"added", "changed", "fixed"}
	root := Cmd{Name: "r", Help: "r", Effect: Read, Run: runOK, Flags: []Flag{
		{Name: "kind", Str: &ask.host, Enum: enum, Help: "k"},
		{Name: "code", Str: &ask.secret, Enum: enum, Secret: true, Help: "s"},
	}, Args: []Arg{{Name: "what", Str: &ask.kind, Enum: enum, Help: "what it is"}, {Name: "rest", List: &ask.texts, Enum: enum, Optional: true, Why: "one of three", Help: "r"}}}
	ask.texts = []string{3: ""}
	for _, tc := range []struct{ line, words, hint string }{
		{"fixd", "r: <what>: refused: fixd\n  did you mean fixed?\n  wants: one of added, changed, fixed\n", "did you mean fixed? one of added, changed, fixed"},
		{"other", "r: <what>: refused: other\n  wants: one of added, changed, fixed\n", "one of added, changed, fixed"},
		{"", "r: <what> is needed\n  wants: one of added, changed, fixed\n", "one of added, changed, fixed"},
		{"fixed addd", "r: <rest>: refused: addd\n  did you mean added?\n  wants: one of three\n", "did you mean added? one of three"},
		{"fixed --kind chnged", "r: --kind: refused: chnged\n  did you mean changed?\n  wants: one of added, changed, fixed\n", "did you mean changed? one of added, changed, fixed"},
		{"fixed --code fixd", "r: --code: refused (a secret: not shown)\n  wants: one of added, changed, fixed\n", "one of added, changed, fixed"},
	} {
		var c Ctx
		Parse(&root, w(tc.line), &c)
		if got := string(AppendError(nil, &c)); got != tc.words+"  try: r --help\n" {
			t.Errorf("%q: %q, want %q", tc.line, got, tc.words)
		}
		var doc struct{ Error struct{ Hint string } }
		if err := json.Unmarshal(AppendErrorJSON(nil, &c), &doc); err != nil || doc.Error.Hint != tc.hint {
			t.Errorf("%q: hint %q %v, want %q", tc.line, doc.Error.Hint, err, tc.hint)
		}
	}
}

func TestNear(t *testing.T) {
	types := []string{"feat", "fix", "docs", "refactor"}
	for _, tc := range [][2]string{{"faet", "feat"}, {"fxi", "fix"}, {"refator", "refactor"}, {"feat", ""}, {"zebra", ""}, {"", ""}, {"x", ""}} {
		if got := Near(tc[0], types); got != tc[1] {
			t.Errorf("Near(%q) = %q, want %q", tc[0], got, tc[1])
		}
	}
}

// TestNearLetters: letters are counted, not bytes; at most 2 apart, fewer than the word has, up to 31 of them; the first of
// two as near.
func TestNearLetters(t *testing.T) {
	s31, s32 := strings.Repeat("š", 31), strings.Repeat("š", 32)
	for _, tc := range []struct {
		word string
		of   []string
		want string
	}{
		{"čaša", []string{"casa"}, "casa"}, // 2 letters, 4 bytes
		{"čašž", []string{"casa"}, ""},     // 3
		{"š", []string{"s"}, ""},           // 1 of 1 letter, though of 2 bytes
		{"šč", []string{"sc"}, ""},         // 2 of 2
		{"abcd", []string{"abxy"}, "abxy"}, // 2
		{"abcd", []string{"axyz"}, ""},     // 3
		{"abcd", []string{"abcx", "abcy"}, "abcx"},
		{"abcd", []string{"abxy", "abcy", "abcz"}, "abcy"},
		{"abcd", []string{"abcx", "abcd"}, ""},
		{s31, []string{s31[2:]}, s31[2:]},
		{s31[2:], []string{s31}, s31},
		{s32, []string{s31}, ""},
		{s31, []string{s32}, ""},
		{"\xffbcd", []string{"abcd"}, "abcd"},
		{"", []string{"a"}, ""},
	} {
		if got := Near(tc.word, tc.of); got != tc.want {
			t.Errorf("Near(%q, %q) = %q, want %q", tc.word, tc.of, got, tc.want)
		}
		if n := allocs.In(100, func() { Near(tc.word, tc.of) }); n != 0 {
			t.Errorf("Near(%q): %v allocations", tc.word, n)
		}
	}
}

// TestListCheck: a List argument's words each pass its Check.
func TestListCheck(t *testing.T) {
	var files []string
	root := Cmd{Name: "lc", Help: "l", Effect: Read, Run: runOK, Args: []Arg{
		{Name: "file", List: &files, Check: func(s string) bool { return s != "bad" }, Why: "a good one", Help: "f"}}}
	files = make([]string, 4)
	for line, want := range map[string]Code{"a b": OK, "bad": BadArg, "a bad": BadArg, "a b bad": BadArg} {
		var c Ctx
		if code := Parse(&root, w(line), &c); code != want || code != OK && c.Err.V != "bad" {
			t.Errorf("%s: %s %+v", line, code.Name(), c.Err)
		}
	}
}

// TestOneDash: a long flag's name after one dash is told as the flag that was meant, where the letters are not a
// bundle that is taken.
func TestOneDash(t *testing.T) {
	const try = "  try: asks change --help\n"
	for _, tc := range []struct{ line, want string }{
		{"change -breaking", "asks change: no such flag: -breaking\n  did you mean --breaking?\n" + try},
		{"change -breaking=true x", "asks change: no such flag: -breaking\n  did you mean --breaking?\n" + try},
		{"change -yes", "asks change: no such flag: -yes\n  did you mean --yes?\n" + try},      // its first letter is a flag
		{"change -host h", "asks change: no such flag: -host\n  did you mean --host?\n" + try}, // not the help its h asks for
		{"change -json", "asks change: no such flag: -json\n  did you mean --json?\n" + try},
		{"change -number 5", "asks change: no such flag: -number\n  did you mean --number?\n" + try}, // -n's value would be "umber"
		{"change -number=5", "asks change: no such flag: -number\n  did you mean --number?\n" + try},
		{"change -b", "asks change: no such flag: -b\n" + try},
		{"change -yb", "asks change: no such flag: -b\n" + try},
		{"change -braeking", "asks change: no such flag: -b\n" + try}, // no guess at a bundle
		{"change -gone", "asks change: no such flag: -g\n" + try},     // hidden: not told
		{"change -off", "asks change: no such flag: -o\n" + try},      // the group's own: not taken here
		{"change -zap", "asks change: no such flag: -z\n" + try},
		{"change -zero", "asks change: no such flag: -z\n" + try}, // refused whatever way it is written: not meant
		{"-off -x", "asks: no such flag: -off\n  did you mean --off?\n  try: asks --help\n"},
	} {
		var c Ctx
		code := Parse(&asks, w(tc.line), &c)
		if got := string(AppendError(nil, &c)); code != UnknownFlag || got != tc.want {
			t.Errorf("%s: %s %q, want %q", tc.line, code.Name(), got, tc.want)
		}
	}
	var c Ctx
	if code := Parse(&asks, w("change -nine"), &c); code != BadValue || c.Err.V != "ine" { // no flag of that name
		t.Errorf("-nine: %s %q", code.Name(), c.Err.V)
	}
	if code := Parse(&asks, w("change -n9"), &c); code != BadValue || c.Err.V != "9" {
		t.Errorf("-n9: %s %q", code.Name(), c.Err.V)
	}
	if code := Parse(&asks, w("change -help"), &c); code != Help {
		t.Errorf("-help: %s", code.Name())
	}
	if Parse(&byPlaceJSON, w("ls -host h"), &c); string(AppendHint(nil, &c)) != "  did you mean --host?\n  try: gj ls --help\n" || c.Err.At != "-host" {
		t.Errorf("by place: %q %q", c.Err.At, AppendHint(nil, &c))
	}
	if Parse(&byPlaceJSON, w("ls -host=abcdef"), &c); strings.Contains(string(AppendHint(nil, &c)), "mean") { // = is of the name there
		t.Errorf("by place: %q", AppendHint(nil, &c))
	}
}
