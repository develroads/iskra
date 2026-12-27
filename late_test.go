package iskra

import (
	"bytes"
	"testing"
)

var lt struct {
	json, vb, force bool
	v, host, word   string
}

// shadow is a table whose leaf has a flag of the name, and the letter, of its root's, of another kind.
var shadow = Cmd{Name: "sh", Help: "s", Flags: []Flag{
	{Name: "json", Short: 'j', Bool: &lt.json, Inherit: true, Role: RoleJSON, Help: "JSON"},
	{Name: "v", Short: 'V', Bool: &lt.vb, Help: "the root's: a switch"},
	{Name: "at", Str: &lt.host, Help: "the root's alone"},
}, Subs: []*Cmd{
	{Name: "run", Help: "r", Effect: Read, Run: runOK, Flags: []Flag{
		{Name: "v", Short: 'V', Str: &lt.v, Help: "the leaf's: a value"},
		{Name: "force", Refuse: true, Why: "no force here"},
		{Name: "once", Str: &lt.host, Once: true, Help: "once"},
	}},
}}

// picks takes the word "do", wherever it stands, and "it" after that: between a flag and its value too.
var picks = Cmd{Name: "pk", Help: "p", Grammar: ByPlace, Pick: pickWord("do"), Subs: []*Cmd{
	{Name: "do", Help: "d", Effect: Read, Run: runOK, Pick: pickWord("it"), Flags: []Flag{
		{Name: "json", Bool: &lt.json, Role: RoleJSON, Help: "JSON"}, {Name: "host", Str: &lt.host, Help: "h"},
		{Name: "x", Refuse: true, Switch: true, Why: "no x"}}},
}}

// dashed and dashed2 have a Pick, the group's and the leaf's, that takes the word --json itself: it is no flag then.
var dashed = Cmd{Name: "da", Help: "d", Grammar: ByPlace, Pick: pickWord("--json"), Subs: picks.Subs}
var dashed2 = Cmd{Name: "db", Help: "d", Grammar: ByPlace, Pick: pickWord("do"), Subs: []*Cmd{
	{Name: "do", Help: "d", Effect: Read, Run: runOK, Pick: pickWord("--json"), Flags: picks.Subs[0].Flags}}}

func pickWord(word string) func([]string) (int, int) {
	return func(args []string) (int, int) {
		for i, a := range args {
			if a == word {
				return 0, i
			}
		}
		return -1, -1
	}
}

// TestJSONAfterStop: what the parse saw counts as it saw it, and only the words after its stop are read anew.
func TestJSONAfterStop(t *testing.T) {
	mustLint(t, &picks)
	mustLint(t, &shadow)
	for _, tc := range []struct {
		root *Cmd
		line string
		json bool
	}{
		{&shadow, "--v --json run --x", true}, // the root's --v is a switch, the leaf's takes a value
		{&shadow, "-V --json run --x", true},
		{&shadow, "--x --v --json run", true},
		{&shadow, "--json run --x --json=false", false},
		{&shadow, "--json=false run --x --json", true},
		{&shadow, "run --x --v --json", false}, // the leaf's value
		{&shadow, "run --force --json", true},  // a flag refused whatever its value
		{&shadow, "run --x --force --json", true},
		{&shadow, "run --once a --once --json", true},
		{&shadow, "run --at --json", true}, // no flag of the leaf's
		{&shadow, "run --x --at --json", true},
		{&asks, "docs -xj", true},
		{&asks, "docs -jx", true},
		{&asks, "change -n9j", false}, // -n's value
		{&asks, "docs -json", true},
		{&asks, "docs -x", false},
		{&picks, "do --x --host it --json", false}, // the picked word is out of the line: --json is --host's value
		{&picks, "--x --host do --json it", false},
		{&picks, "do --x --host it h --json", true},
		{&picks, "do it --x --json", true},
		{&dashed, "--x --json", false},
		{&dashed, "--x --json --json", true},
		{&dashed2, "do --x --json", false},
		{&dashed2, "do --x --json --json", true},
		{&byPlaceJSON, "ls --x -host --json", true}, // no flag there: it takes nothing along
	} {
		var out bytes.Buffer
		c := Ctx{Out: &out}
		if code := Main(tc.root, w(tc.line), &c); code != 2 || (c.Mode() == JSON) != tc.json || (out.Bytes()[0] == '{') != tc.json {
			t.Errorf("%s %s: exit %d, %v, want JSON %v: %s", tc.root.Name, tc.line, code, c.Mode(), tc.json, out.String())
		}
	}
}

// TestNoHintInJSON: an OnError of a by-place command that answered in JSON gets no words after it.
func TestNoHintInJSON(t *testing.T) {
	ls := *byPlaceJSON.Subs[0]
	ls.OnError = func(c *Ctx) int { c.ErrOut.Write([]byte("{}\n")); return 2 }
	root := Cmd{Name: "gj", Help: "g", Grammar: ByPlace, Subs: []*Cmd{&ls}}
	for line, want := range map[string]string{"ls --hots a --json": "{}\n", "ls --hots a": "{}\n  did you mean --host?\n  try: gj ls --help\n"} {
		var out, errOut bytes.Buffer
		c := Ctx{Out: &out, ErrOut: &errOut}
		if Main(&root, w(line), &c); errOut.String() != want {
			t.Errorf("%s: %q, want %q", line, errOut.String(), want)
		}
	}
}
