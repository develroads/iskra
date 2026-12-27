package iskra

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

type pcase struct {
	line []string
	code Code
	at   string // the error's word, or the command's path on OK
	ok   func() bool
}

func w(s string) []string { return strings.Fields(s) }

func runCases(t *testing.T, root *Cmd, cases []pcase) {
	t.Helper()
	for _, tc := range cases {
		var c Ctx
		code := Parse(root, tc.line, &c)
		got := c.Err.At
		if code == OK {
			got = string(c.AppendPath(nil))
		}
		if code != tc.code || tc.at != "" && got != tc.at {
			t.Errorf("%q: %s %q (%+v), want %s %q", tc.line, code.Name(), got, c.Err, tc.code.Name(), tc.at)
			continue
		}
		if tc.ok != nil && !tc.ok() {
			t.Errorf("%q: the values: %+v", tc.line, g)
		}
	}
}

func TestParseGNU(t *testing.T) {
	mustLint(t, &app)
	runCases(t, &app, []pcase{
		{w("up --host web1"), OK, "app up", func() bool { return g.host == "web1" && g.lanes == 0 && g.dir == "~/.app" && g.format == "text" }},
		{w("up --host=web1 --lanes=3 -i a=1 --image b=2 c.yaml --json --dir /x"), OK, "app up", func() bool {
			return g.lanes == 3 && slices.Equal(g.images, []string{"a=1", "b=2"}) && g.stack == "c.yaml" && g.json && g.dir == "/x"
		}},
		{w("--json --dir /d up -H web1"), OK, "app up", func() bool { return g.json && g.dir == "/d" && g.host == "web1" }},
		{w("up -yqH web1"), OK, "app up", func() bool { return g.yes && g.quiet && g.host == "web1" }},
		{w("up -Hweb1 -iX=1"), OK, "app up", func() bool { return g.host == "web1" && g.images[0] == "X=1" }},
		{w("up --host web1 -- --not-a-flag"), OK, "app up", func() bool { return g.stack == "--not-a-flag" }},
		{w("up --host web1 -"), OK, "app up", func() bool { return g.stack == "-" }},
		{w("up --host -5"), OK, "app up", func() bool { return g.host == "-5" }},
		{w("up --plan=true --plan=false --host h"), OK, "app up", func() bool { return !g.plan }},
		{w("up"), MissingFlag, "", nil},
		{w("up --host"), NoValue, "--host", nil},
		{w("up --hots web1"), UnknownFlag, "--hots", nil},
		{w("up --hots=web1"), UnknownFlag, "--hots", nil},
		{w("up --host h --lanes 4"), BadValue, "--lanes", nil},
		{w("up --host h --lanes x"), BadValue, "--lanes", nil},
		{w("up --host h --format xml"), BadValue, "--format", nil},
		{w("up --host h --plan=yes"), BadValue, "--plan", nil},
		{w("up --host h -i 1 -i 2 -i 3 -i 4 -i 5"), TooMany, "i", nil},
		{w("up --host h a.yaml b.yaml"), ExtraArg, "b.yaml", nil},
		{w("up -x"), UnknownFlag, "x", nil},
		{w("up --host h --help"), Help, "", nil},
		{w("up -h"), Help, "", nil},
		{w("-h"), Help, "", nil},
		{nil, NoCommand, "", nil},
		{w("dwon"), UnknownCommand, "dwon", nil},
		{w("logs web -fn 5"), OK, "app logs", func() bool { return g.follow && g.tail == 5 && g.name == "web" }},
		{w("logs web"), OK, "app logs", func() bool { return !g.follow && g.tail == 100 }},
		{w("logs"), MissingArg, "", nil},
		{w("logs web --tail"), NoValue, "--tail", nil},
		{w("logs web -n"), NoValue, "n", nil},
		{w("volume"), OK, "app volume", nil},
		{w("volume ls"), OK, "app volume ls", nil},
		{w("volume rm a b c"), OK, "app volume rm", func() bool { return slices.Equal(g.names, []string{"a", "b", "c"}) }},
		{w("volume rm a b c d"), TooMany, "d", nil},
		{w("volume rm"), MissingArg, "", nil},
		{w("rollback --release 3 --release 4"), Repeated, "--release", nil},
		{w("rollback --release 3"), OK, "app rollback", func() bool { return g.release == "3" }},
		{w("secrets set K --file a --file b"), OK, "app secrets set", func() bool { return slices.Equal(g.files, []string{"a", "b"}) }},
		{w("secrets"), NoCommand, "", nil},
		{w("secrets set"), MissingArg, "", nil},
		{w("up --old v --host h"), OK, "app up", nil},
		{w("up --json=false --host h"), OK, "app up", func() bool { return !g.json }},
		{[]string{"up", "--host", "h", ""}, OK, "app up", func() bool { return g.stack == "" }},
		{w("up --host h --dir"), NoValue, "--dir", nil},
		{w("volume --json ls"), OK, "app volume ls", func() bool { return g.json }},
		{w("volume --plan rm"), UnknownFlag, "--plan", nil},
	})
}

func TestParseByPlace(t *testing.T) {
	mustLint(t, &old)
	mustLint(t, &cli)
	runCases(t, &old, []pcase{
		{w("serve"), OK, "old serve", func() bool { return o.etc == "/etc/x" && o.port == 7460 }},
		{w("--etc /e serve --port 80"), OK, "old serve", func() bool { return o.etc == "/e" && o.port == 80 }},
		{w("--etc serve keygen"), UnknownCommand, "keygen", func() bool { return o.etc == "serve" }},
		{w("serve --port +0080 --no-tmpfs"), OK, "old serve", func() bool { return o.port == 80 && o.noTmpfs }},
		{w("serve --port 0"), BadValue, "--port", nil},
		{w("serve --port=80"), UnknownFlag, "--port=80", nil},
		{w("serve --etc"), NoValue, "--etc", nil},
		{w("serve --etc --port"), OK, "old serve", func() bool { return o.etc == "--port" }},
		{w("serve extra"), ExtraArg, "extra", nil},
		{w("serve -p 1"), UnknownFlag, "-p", nil},
		{w("serve --ledger rel"), BadValue, "--ledger", nil},
		{w("serve --ledger /abs"), OK, "old serve", nil},
		{w("serve --cron-s 5"), OK, "old serve", nil},
		{w("serve --away"), Refused, "--away", nil},
		{w("serve --report"), NoValue, "--report", nil},
		{w("serve --report x"), Refused, "--report", nil},
		{w("serve --help"), Help, "", nil}, // a refused line that asks for help gets it
		{w("serve -h"), Help, "", nil},
		{w("--help"), Help, "", nil},
		{w("serve --etc --help"), OK, "old serve", func() bool { return o.etc == "--help" }}, // a value: taken as before
		{w("serve --port 0 --help"), BadValue, "--port", nil},                                // refused before it
		{w("serve extra --help"), ExtraArg, "extra", nil},
		{w("bogus --help"), Help, "", nil},
		{[]string{"serve", "--etc", strings.Repeat("e", 201)}, BadValue, "--etc", nil},
		{nil, NoCommand, "", nil},
		{w("--port 80"), NoCommand, "", nil},
		{w("--port 0"), BadValue, "--port", nil},
		{w("bogus --port 80"), UnknownCommand, "bogus", nil},
		{w("bogus --port 0"), BadValue, "--port", nil},
		{w("--verify pair --name a --grant x --grant y"), OK, "old pair", func() bool {
			return o.verify && o.word == "a" && slices.Equal(o.grants, []string{"x", "y"})
		}},
		{w("pair --name a --name b"), Repeated, "--name", nil},
		{w("pair --grant 1 --grant 2 --grant 3"), TooMany, "--grant", nil},
		{w("pair --etc x"), UnknownFlag, "--etc", nil},
	})
	runCases(t, &cli, []pcase{
		{w("host add web1 --etc e"), OK, "cli host add", func() bool { return o.word == "web1" && o.etc == "e" }},
		{w("host add --etc e"), BadArg, "--etc", nil},
		{w("host add --help"), Help, "", nil}, // the server's word refused, and it asks for help
		{w("host -h"), Help, "", nil},
		{w("--help"), Help, "", nil},
		{w("host add"), MissingArg, "", nil},
		{w("host"), NoCommand, "", nil},
		{w("host rm web1"), UnknownCommand, "rm", nil},
		{w("host --etc x add web1"), UnknownCommand, "--etc", nil},
		{w("host add web1 x"), ExtraArg, "x", nil},
	})
}

// TestNextFlag: the flags again in the order given, values included, after the path and the arguments.
func TestNextFlag(t *testing.T) {
	for _, tc := range []struct {
		root *Cmd
		line string
		want string
	}{
		{&app, "up -yqH web1 --lanes=2 -iA -- --x", "yes= quiet= host=web1 lanes=2 image=A"},
		{&app, "logs web -fn5 --json", "follow= tail=5 json="},
		{&old, "--verify pair --name n --grant g", "verify= name=n grant=g"},
		{&old, "--etc /e serve --no-tmpfs --port 1", "etc=/e no-tmpfs= port=1"},
		{&cli, "host add web1 --etc e --etc f", "etc=e etc=f"},
	} {
		var c Ctx
		if code := Parse(tc.root, w(tc.line), &c); code != OK {
			t.Fatalf("%s: %s", tc.line, code.Name())
		}
		var got []string
		var k Cursor
		for f, v, ok := c.NextFlag(&k); ok; f, v, ok = c.NextFlag(&k) {
			got = append(got, f.Name+"="+v)
		}
		if s := strings.Join(got, " "); s != tc.want {
			t.Errorf("%s: %s, want %s", tc.line, s, tc.want)
		}
	}
}

func TestGiven(t *testing.T) {
	var c Ctx
	Parse(&app, w("up --host h --lanes 0"), &c)
	up := app.Subs[0]
	if !c.Given(&up.Flags[0]) || !c.Given(&up.Flags[1]) || c.Given(&up.Flags[3]) || c.Given(&app.Flags[0]) {
		t.Error("Given")
	}
	Parse(&app, w("--json up --host h"), &c)
	if !c.Given(&app.Flags[1]) {
		t.Error("Given: a group's flag")
	}
}

func TestAtoi(t *testing.T) {
	for _, s := range []string{"0", "-0", "+0", "7460", "+80", "-1", "00000000000000000000000000001", "9223372036854775807",
		"9223372036854775808", "-9223372036854775808", "-9223372036854775809", "", "+", "-", "1_0", "0x10", " 1", "1 ",
		"18446744073709551616", "99999999999999999999"} {
		n, ok := atoi(s)
		m, err := strconv.ParseInt(s, 10, 64)
		if ok != (err == nil) || ok && n != m {
			t.Errorf("atoi(%q) = %d %v, strconv %d %v", s, n, ok, m, err)
		}
	}
}

func FuzzAtoi(f *testing.F) {
	for _, s := range []string{"0", "-9223372036854775808", "+1", "9223372036854775808", "1_0"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n, ok := atoi(s)
		m, err := strconv.ParseInt(s, 10, 64)
		if ok != (err == nil) || ok && n != m {
			t.Fatalf("atoi(%q) = %d %v, strconv %d %v", s, n, ok, m, err)
		}
	})
}

// TestPickedLeaf: a picked command's own Pick takes one more word out, wherever it stands; Word is that word.
func TestPickedLeaf(t *testing.T) {
	for _, tc := range []struct {
		line     string
		code     Code
		word, at string
		etc      string
	}{
		{"tunnel status", OK, "status", "", "/etc/x"},
		{"--etc /e tunnel --port 80 status", OK, "status", "", "/e"},
		{"tunnel --etc status", OK, "", "", "status"},
		{"tunnel", OK, "", "", "/etc/x"},
		{"tunnel status extra", ExtraArg, "", "extra", ""},
		{"tunnel  status", ExtraArg, "", "", ""},
		{"tunnel status --bogus", UnknownFlag, "", "--bogus", ""},
	} {
		var c Ctx
		code := Parse(&old, strings.Split(tc.line, " "), &c)
		if code != tc.code || code == OK && (c.Word != tc.word || o.etc != tc.etc || c.Cmd.Name != "tunnel") ||
			code != OK && c.Err.At != tc.at {
			t.Errorf("%q: %s word %q at %q etc %q, want %s %q %q %q", tc.line, code.Name(), c.Word, c.Err.At, o.etc,
				tc.code.Name(), tc.word, tc.at, tc.etc)
		}
	}
}

// shared is a GNU group and its sub-command naming one list of flags: a flag given before
// the sub-command's word is kept, Given, and once only across both.
var (
	sh       struct{ etc, name string }
	shFlags  = []Flag{{Name: "etc", Str: &sh.etc, Default: "/d", Help: "e"}, {Name: "name", Str: &sh.name, Once: true, Help: "n"}}
	shServe  = Cmd{Name: "serve", Help: "s", Effect: Read, Run: runOK, Flags: shFlags}
	sharedGN = Cmd{Name: "sh", Help: "a group", Flags: shFlags, Subs: []*Cmd{&shServe}}
)

func TestSharedFlagsGNU(t *testing.T) {
	var c Ctx
	if code := Parse(&sharedGN, []string{"--etc", "/x", "serve"}, &c); code != OK || sh.etc != "/x" || !c.Given(&shFlags[0]) {
		t.Fatalf("--etc /x serve: %s etc %q given %v", code.Name(), sh.etc, c.Given(&shFlags[0]))
	}
	if code := Parse(&sharedGN, []string{"--name", "a", "serve", "--name", "b"}, &c); code != Repeated {
		t.Fatalf("--name twice: %s", code.Name())
	}
	if code := Parse(&sharedGN, []string{"serve"}, &c); code != OK || sh.etc != "/d" || c.Given(&shFlags[0]) {
		t.Fatalf("serve: %s etc %q", code.Name(), sh.etc)
	}
}

// TestVariadicRequired: a List argument that is not Optional needs one word at least (`volume rm <name>...`).
func TestVariadicRequired(t *testing.T) {
	var c Ctx
	if code := Parse(&app, []string{"volume", "rm"}, &c); code != MissingArg || c.Err.Arg == nil || c.Err.Arg.Name != "names" {
		t.Fatalf("volume rm: %s", code.Name())
	}
	if code := Parse(&app, []string{"volume", "rm", "a", "b"}, &c); code != OK || len(g.names) != 2 {
		t.Fatalf("volume rm a b: %s %q", code.Name(), g.names)
	}
}

// TestHelpInBundle: `-h` asks for help inside a bundle of short switches too (`-yh`).
func TestHelpInBundle(t *testing.T) {
	var c Ctx
	for _, l := range [][]string{{"up", "-yh"}, {"-h"}, {"up", "-h"}} {
		if code := Parse(&app, l, &c); code != Help {
			t.Errorf("%q: %s", l, code.Name())
		}
	}
}

// wide is a command whose list has more room than MaxPos, after an argument of its own.
var (
	wd = struct {
		kind string
		text []string
	}{text: []string{39: ""}}
	wide = Cmd{Name: "wide", Help: "w", Effect: Read, Run: runOK, Args: []Arg{
		{Name: "kind", Str: &wd.kind, Help: "the kind"}, {Name: "text", List: &wd.text, Help: "the text"}}}
)

// TestListRoom: a List argument's words are held by its own room, past MaxPos, and the refusal of one more names it.
func TestListRoom(t *testing.T) {
	mustLint(t, &wide)
	line := []string{"k"}
	for i := range 40 {
		line = append(line, strconv.Itoa(i))
	}
	var c Ctx
	if code := Parse(&wide, line, &c); code != OK || !slices.Equal(wd.text, line[1:]) || wd.kind != "k" {
		t.Fatalf("40 words of 40: %s, %d taken", code.Name(), len(wd.text))
	}
	if c.NPos != 1 || c.Pos[0] != "k" {
		t.Errorf("Pos: %q, want the word of <kind> alone", c.Pos[:c.NPos])
	}
	if code := Parse(&wide, append(line, "more"), &c); code != TooMany || c.Err.Arg != &wide.Args[1] {
		t.Fatalf("41 words of 40: %s %+v", code.Name(), c.Err)
	}
	if got, want := string(AppendError(nil, &c)), "wide: too many: more\n  wants: at most 40 of them\n  try: wide --help\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := string(AppendErrorJSON(nil, &c)); !strings.Contains(got, `"hint":"at most 40 of them"`) {
		t.Error(got)
	}
}
