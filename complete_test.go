package iskra

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// The table's readers: completion over both grammars and with live values, the shells' stubs, the man page and Markdown,
// and the by-place roots' help, did-you-mean and completion (only for lines their grammar refuses).

var mx struct {
	host, dir, server, etc string
	n                      int64
}

// hostsSeen is what the fixture's completer was asked (the partial line's --dir, the prefix).
var hostsSeen [2]string

func hostsComp(p Partial, b []byte, prefix string) ([]byte, int) {
	hostsSeen = [2]string{p.Value("dir"), prefix}
	for _, h := range []string{"web1", "web2", "db"} {
		if hasPrefix(h, prefix) {
			b = append(b, h...)
			b = append(b, "\tpinned\n"...)
		}
	}
	return b, CompNoFileComp
}

// mixed: a GNU root with a by-place command under it (as a program has it that moves to GNU a command at a time:
// keygen and host add by place, up and secrets on GNU's) and the completion command.
var mixed = Cmd{
	Name: "mx", Help: "a mixed CLI",
	Flags: []Flag{{Name: "dir", Str: &mx.dir, Value: "<dir>", Help: "the state"}},
	Subs: []*Cmd{
		{Name: "up", Help: "deploy", Effect: Write, Run: runOK, Flags: []Flag{
			{Name: "host", Short: 'H', Str: &mx.host, Complete: hostsComp, Value: "<server>", Help: "the pinned host"},
			{Name: "dry-run", Switch: true, Help: "nothing sent"},
		}},
		{Name: "old", Help: "a by-place command", Grammar: ByPlace, Effect: Read, Run: runOK, OnError: oldErr,
			Args:  []Arg{{Name: "server", Str: &mx.server, Check: func(v string) bool { return v != "" && v[0] != '-' }, Help: "the server"}},
			Flags: []Flag{{Name: "etc", Str: &mx.etc, Value: "<dir>", Help: "the configuration"}, {Name: "n", Int: &mx.n, Help: "a number"}}},
		&CompletionCmd,
	},
}

func oldErr(c *Ctx) int {
	c.Out.Write([]byte("mx old: " + c.Err.At + " (the old words)\n"))
	return 2
}

func TestMixedGrammar(t *testing.T) {
	mustLint(t, &mixed)
	var c Ctx
	for _, tc := range []struct {
		line string
		code Code
	}{
		{"old web1 --etc /e", OK},
		{"old web1 --etc=/e", UnknownFlag}, // by place: no =
		{"old web1 -n 1", UnknownFlag},     // by place: no short flags
		{"old web1 --etc -x", OK},          // by place: the value is the next word
		{"old --help", Help},               // refused (the server's check), asks for help
		{"old web1 --help", Help},          // refused (no such flag), asks for help
		{"old web1 --etc --help", OK},      // a value: as before
		{"up -H web1 --dry-run", OK},
		{"--dir /d up --host=web1", OK},
	} {
		if got := Parse(&mixed, strings.Split(tc.line, " "), &c); got != tc.code {
			t.Errorf("%q: %s, want %s", tc.line, got.Name(), tc.code.Name())
		}
	}
	if Parse(&mixed, strings.Split("old web1 --etc -x", " "), &c); mx.etc != "-x" {
		t.Errorf("--etc %q", mx.etc)
	}
	tb := AppendTable(nil, &mixed)
	if !json.Valid(tb) || !bytes.Contains(tb, []byte(`"path":"mx old","help":"a by-place command","usage":"mx old <server> [flags]","effect":"read","grammar":"by-place"`)) {
		t.Errorf("the table does not say old's grammar:\n%s", tb)
	}
}

// TestGrammarName: the names the JSON table gives the grammars: the root's always, a command's own only under a root of
// the other one.
func TestGrammarName(t *testing.T) {
	leaf := Cmd{Name: "a", Help: "h", Effect: Read, Run: runOK}
	place := leaf
	place.Name, place.Grammar = "b", ByPlace
	for _, tc := range []struct {
		root Grammar
		want []string
	}{{GNU, []string{`"gnu"`, `"by-place"`}}, {ByPlace, []string{`"by-place"`}}} {
		var got []string
		b := string(AppendTable(nil, &Cmd{Name: "r", Help: "h", Grammar: tc.root, Subs: []*Cmd{&leaf, &place}}))
		for _, p := range strings.Split(b, `"grammar":`)[1:] {
			got = append(got, p[:strings.IndexAny(p, ",}")])
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("root %d: %q, want %q in\n%s", tc.root, got, tc.want, b)
		}
	}
}

// TestByPlaceMain: a by-place command's refused line prints its old words on Out byte for byte; the nearest name and the
// next action go to ErrOut only; help is answered for a refused line that asks for it; __complete only for a line
// the grammar refuses.
func TestByPlaceMain(t *testing.T) {
	var out, errOut bytes.Buffer
	run := func(line string) int {
		out.Reset()
		errOut.Reset()
		c := Ctx{Out: &out, ErrOut: &errOut}
		return Main(&mixed, strings.Split(line, " "), &c)
	}
	if code := run("old web1 --ect /e"); code != 2 || out.String() != "mx old: --ect (the old words)\n" ||
		errOut.String() != "  did you mean --etc?\n  try: mx old --help\n" {
		t.Errorf("%d %q %q", code, out.String(), errOut.String())
	}
	// without ErrOut, nothing but the old words
	out.Reset()
	c := Ctx{Out: &out}
	if Main(&mixed, []string{"old", "web1", "--ect", "/e"}, &c); out.String() != "mx old: --ect (the old words)\n" {
		t.Errorf("%q", out.String())
	}
	if code := run("old web1 --help"); code != 0 || !strings.HasPrefix(out.String(), "mx old: a by-place command\n\nUsage: mx old <server> [flags]") || errOut.Len() > 0 {
		t.Errorf("help: %d %q %q", code, out.String(), errOut.String())
	}
	var o2 Ctx
	o2.Out, o2.ErrOut = &out, &errOut
	out.Reset()
	if code := Main(&old, []string{"__complete", "ser"}, &o2); code != 0 || out.String() != "serve\tserve\n:4\n" {
		t.Errorf("by place, __complete: %d %q", code, out.String())
	}
	// a by-place root whose grammar takes `__complete` (an argument by place) runs the line as before
	var got string
	took := Cmd{Name: "took", Help: "takes any word", Grammar: ByPlace, Effect: Read,
		Args: []Arg{{Name: "w", Str: &got, Help: "a word"}}, Run: func(c *Ctx) int { return 7 }}
	out.Reset()
	if code := Main(&took, []string{"__complete", "x"}, &o2); code != 0 || out.String() != ":0\n" {
		t.Errorf("a line the grammar refuses: %d %q", code, out.String())
	}
	if code := Main(&took, []string{"__complete"}, &o2); code != 7 || got != "__complete" {
		t.Errorf("a line the grammar takes: %d %q", code, got)
	}
}

func TestCompleteByPlace(t *testing.T) {
	for _, tc := range []struct {
		root       *Cmd
		line, want string
	}{
		{&mixed, "", "up\tdeploy\nold\ta by-place command\ncompletion\tthe shell's completion script (bash, zsh, fish, powershell, nushell)\n:4\n"},
		{&mixed, "up --host w", "web1\tpinned\nweb2\tpinned\n:4\n"},
		{&mixed, "up --host=w", "--host=web1\tpinned\n--host=web2\tpinned\n:4\n"},
		{&mixed, "up -H d", "db\tpinned\n:4\n"},
		{&mixed, "--dir /x up --host ", "web1\tpinned\nweb2\tpinned\ndb\tpinned\n:4\n"},
		{&mixed, "--dir ", ":0\n"}, // the group's flag wants a value: files
		{&mixed, "completion ", "bash\nzsh\nfish\npowershell\nnushell\n:4\n"},
		{&mixed, "completion f", "fish\n:4\n"},
		{&mixed, "old ", ":0\n"},                                                 // its argument: anything
		{&mixed, "old -", ":0\n"},                                                // by place: an argument, not a flag
		{&mixed, "old web1 --", "--etc\tthe configuration\n--n\ta number\n:4\n"}, // by place: its own flags only
		{&mixed, "old web1 --etc ", ":0\n"},
		{&mixed, "old web1 --etc=", ":4\n"}, // by place there is no --k=v: a flag of that name, none
		{&old, "", "serve\tserve\npair\tpair\ntunnel\ta tunnel's <sub>\n:4\n"},
		{&old, "--etc /e ", "serve\tserve\npair\tpair\ntunnel\ta tunnel's <sub>\n:4\n"},
		{&old, "--etc /e serve --p", "--port\tthe port\n:4\n"},
		{&old, "--verify pair --g", "--grant\ta grant\n:4\n"}, // the Pick's command, its word anywhere
		{&old, "pair --verify --", "--verify\tcheck\n--grant\ta grant\n--name\tthe name\n:4\n"},
		{&cli, "host ", "add\tpin a host\n:4\n"},
		{&app, "up -yq", ":4\n"}, // a bundle: as it is (FuzzComplete: no --q... for -yq)
		{&app, "up -", "--host\tthe pinned host\n--lanes\ttransfer lanes\n--image\ta service's image\n--plan\tshow what would change, change nothing\n--format\tthe output\n--yes\tno confirm\n--quiet\tsay less\n--dir\tthe state's directory\n--json\tone JSON value on stdout\n:4\n"},
		{&cli, "host add w1 --", "--etc\tthe configuration\n:4\n"},
	} {
		words := strings.Split(tc.line, " ")
		if got := string(Complete(nil, tc.root, words)); got != tc.want {
			t.Errorf("%s %q:\n  got  %q\n  want %q", tc.root.Name, tc.line, got, tc.want)
		}
	}
	Complete(nil, &mixed, strings.Split("--dir /x up -H web1 --host w", " "))
	if hostsSeen != [2]string{"/x", "w"} {
		t.Errorf("the completer saw %q", hostsSeen)
	}
	Complete(nil, &mixed, strings.Split("up --dir=/y --host w", " "))
	if hostsSeen != [2]string{"/y", "w"} {
		t.Errorf("the completer saw %q", hostsSeen)
	}
}

func TestStubs(t *testing.T) {
	var all []byte
	for _, sh := range Shells {
		s := AppendStub(nil, sh, "my-app")
		if len(s) == 0 {
			t.Fatalf("%s: no stub", sh)
		}
		all = append(all, "===== "+sh+"\n"...)
		all = append(all, s...)
		// never eval: no line of a stub evaluates text (comments may say how the stub itself is loaded)
		for i, l := range strings.Split(string(s), "\n") {
			code, _, _ := strings.Cut(l, "#")
			for _, bad := range []string{"eval", "Invoke-Expression", "iex ", "source", "ScriptBlock]::Create", "Invoke-Command"} {
				if strings.Contains(code, bad) {
					t.Errorf("%s line %d: %q", sh, i+1, l)
				}
			}
		}
		if n := strings.Count(string(s), "\n"); n > 40 {
			t.Errorf("%s: %d lines (40 at most)", sh, n)
		}
		if !strings.Contains(string(s), "my-app __complete") && !strings.Contains(string(s), "'my-app' __complete") &&
			!strings.Contains(string(s), "^($spans | first) __complete") { // nushell: the program as typed (./my-app)
			t.Errorf("%s: does not call the binary", sh)
		}
	}
	if len(AppendStub(nil, "csh", "x")) != 0 {
		t.Error("a stub for csh")
	}
	golden(t, "stubs.txt", all)
}

func TestDocsGolden(t *testing.T) {
	golden(t, "app.md", AppendMarkdown(nil, &app))
	golden(t, "app.1", AppendMan(nil, &app, "1"))
	golden(t, "mixed.md", AppendMarkdown(nil, &mixed))
	golden(t, "old.8", AppendMan(nil, &old, "8"))
}

// TestLintReaders: a flag passed down to a by-place command, which never reads
// it; an argument's help, an Enum value and an example that would break a completion line, the man page or Markdown.
func TestLintReaders(t *testing.T) {
	var s string
	bad := Cmd{Name: "lt", Help: "x", Flags: []Flag{{Name: "dir", Str: &s, Inherit: true, Help: "d"}}, Subs: []*Cmd{
		{Name: "old", Grammar: ByPlace, Help: "x", Run: runOK, Effect: Read},
		{Name: "new", Help: "x", Run: runOK, Effect: Read,
			Flags:    []Flag{{Name: "f", Str: &s, Enum: []string{"a b", "c"}, Help: "f"}},
			Args:     []Arg{{Name: "p", Str: &s, Help: "two\tcells", Enum: []string{"x", ""}}},
			Examples: []Example{{Line: "new x\n.so /etc/passwd", Help: "y"}}},
	}}
	got := strings.Join(Lint(&bad), "\n")
	for _, want := range []string{
		"lt old: --dir is passed down to a by-place command, which reads its own flags only",
		"lt new: --f: an Enum value that is empty or holds a space, a tab or a line break",
		"lt new: <p>: help is one line",
		"lt new: <p>: an Enum value that is empty or holds a space, a tab or a line break",
		"its line and help are one line each",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the lint missed %q:\n%s", want, got)
		}
	}
}

// TestNearNotItself: a word a by-place Pick refused though it names a command (a daemon's `completion` alone) or a flag
// gets no "did you mean" of itself.
func TestNearNotItself(t *testing.T) {
	var c Ctx
	c.Root, c.Path[0], c.Depth, c.Cmd = &old, &old, 1, &old
	c.Err = Error{Code: UnknownCommand, At: old.Subs[0].Name}
	if n, _ := c.near(); n != "" {
		t.Errorf("an unknown command named as a command: did you mean %q", n)
	}
	c.Err = Error{Code: UnknownFlag, At: "--" + old.Flags[0].Name}
	if n, _ := c.near(); n != "" {
		t.Errorf("an unknown flag named as a flag: did you mean %q", n)
	}
}

// TestPartialValue: a Completer reads another flag's value as the parse would.
func TestPartialValue(t *testing.T) {
	var vs struct{ dir, tag, etc string }
	var got string
	probe := func(p Partial, b []byte, _ string) ([]byte, int) {
		got = p.Value("dir") + "|" + p.Value("etc")
		return b, CompNoFileComp
	}
	tbl := Cmd{Name: "pv", Help: "x",
		Flags: []Flag{{Name: "dir", Short: 'd', Str: &vs.dir, Help: "d"}},
		Subs: []*Cmd{
			{Name: "run", Help: "x", Effect: Read, Run: runOK, Flags: []Flag{
				{Name: "tag", Short: 't', Str: &vs.tag, Help: "t"}, {Name: "q", Short: 'q', Switch: true, Help: "q"},
				{Name: "x", Str: &vs.tag, Complete: probe, Help: "x"}},
				Args: []Arg{{Name: "w", List: &[]string{7: ""}, Optional: true, Complete: probe, Help: "w"}}},
			{Name: "old", Grammar: ByPlace, Help: "x", Effect: Read, Run: runOK, Flags: []Flag{
				{Name: "name", Str: &vs.tag, Help: "n"}, {Name: "etc", Str: &vs.etc, Help: "e"},
				{Name: "x", Str: &vs.tag, Complete: probe, Help: "x"}}},
		}}
	for _, tc := range []struct{ line, want string }{
		{"--dir /a run --x ", "/a|"},
		{"-d /a run --x ", "/a|"},                 // the short letter
		{"-d/a run --x ", "/a|"},                  // attached
		{"--dir=/a run --x ", "/a|"},              // GNU's =
		{"run --tag --dir --x ", "|"},             // --dir is --tag's value
		{"run -qt --dir --x ", "|"},               // a bundle's last letter takes the next word
		{"--dir /a run -- --dir /b ", "/a|"},      // after --, a word
		{"old --name --etc --etc /e --x ", "|/e"}, // by place: --name's value is the word --etc
	} {
		got = ""
		Complete(nil, &tbl, strings.Split(tc.line, " "))
		if got != tc.want {
			t.Errorf("%q: %q, want %q", tc.line, got, tc.want)
		}
	}
}
