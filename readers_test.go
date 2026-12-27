package iskra

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs (go test -update rewrites it):\n%s", name, got)
	}
}

// TestHelpGolden: every command's help, the errors' words and JSON, and the JSON table, held by golden files.
func TestHelpGolden(t *testing.T) {
	var b []byte
	var c Ctx
	for _, p := range []string{"", "up", "logs", "volume", "volume rm", "rollback", "secrets", "secrets set"} {
		if !Lookup(&app, strings.Fields(p), &c) {
			t.Fatal(p)
		}
		b = AppendHelp(b, &c)
		b = append(b, "-----\n"...)
	}
	golden(t, "help.txt", b)
	b = b[:0]
	for _, l := range []string{"up --hots x", "dwon", "volume lss", "up --host h --lanes 9", "up", "logs", "up --host h --format xml",
		"up -x", "up -Hh -q -z", "rollback --release 1 --release 2", "up --host h -i a -i b -i c -i d -i e", "up --host h a b",
		"up --host", "volume rm --plan=x", "secrets", "up --host \x1b]0;pwned\x07 --lanes \x1b[2J"} {
		code := Parse(&app, strings.Split(l, " "), &c)
		if code == OK || code == Help {
			t.Fatalf("%q parsed", l)
		}
		b = append(b, "$ app "...)
		b = append(b, l...)
		b = append(b, '\n')
		b = AppendError(b, &c)
		j := AppendErrorJSON(nil, &c)
		if !json.Valid(j) {
			t.Errorf("%q: not JSON: %s", l, j)
		}
		b = append(b, j...)
	}
	golden(t, "errors.txt", b)
	tb := AppendTable(nil, &app)
	if !json.Valid(tb) {
		t.Fatalf("the table is not JSON: %s", tb)
	}
	var pretty bytes.Buffer
	json.Indent(&pretty, tb, "", "  ")
	golden(t, "table.json", pretty.Bytes())
	tb = AppendTable(nil, &old)
	if !json.Valid(tb) {
		t.Fatalf("the by-place table is not JSON: %s", tb)
	}
}

// TestErrorSafe: a word of the line never reaches the terminal raw in an error's words (no ESC, no BEL, no C1).
func TestErrorSafe(t *testing.T) {
	var c Ctx
	Parse(&app, []string{"up", "--host", "h", "--lanes", "\x1b]52;c;cHduZWQ=\x07\xc2\x9b31m"}, &c)
	b := AppendError(nil, &c)
	for _, ch := range b {
		if ch < 0x20 && ch != '\n' || ch == 0x7f {
			t.Fatalf("a control byte %#x in %q", ch, b)
		}
	}
	if bytes.Contains(b, []byte{0xc2, 0x9b}) {
		t.Fatalf("a C1 CSI in %q", b)
	}
	// a lone 8-bit C1 byte (0x9b: CSI to a console not in UTF-8) and any other byte that is not UTF-8
	Parse(&app, []string{"up", "--host", "h", "--lanes", "\x9b31m\xff\xc2"}, &c)
	if b := AppendError(nil, &c); bytes.ContainsAny(b, "\x9b\xff\xc2") {
		t.Fatalf("a byte that is not UTF-8 in %q", b)
	}
}

// TestErrorSecret: a Secret flag's refused value is never repeated, in the text or the JSON.
func TestErrorSecret(t *testing.T) {
	var tok string
	root := Cmd{Name: "a", Help: "a", Effect: Read, Run: runOK, Flags: []Flag{
		{Name: "token", Str: &tok, Secret: true, MaxLen: 4, Help: "a token"},
	}}
	var c Ctx
	for _, line := range [][]string{{"--token", "hunter2-secret"}, {"--token=hunter2-secret"}} {
		if Parse(&root, line, &c) != BadValue {
			t.Fatalf("%q: %s", line, c.Err.Code.Name())
		}
		for _, b := range [][]byte{AppendError(nil, &c), AppendErrorJSON(nil, &c)} {
			if bytes.Contains(b, []byte("hunter")) {
				t.Errorf("%q: the secret in %q", line, b)
			}
		}
	}
}

func TestComplete(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{"", "up\tdeploy a stack\nlogs\ta service's log\nvolume\tvolumes\nrollback\tback to a release\nsecrets\tsecrets\n:4\n"},
		{"v", "volume\tvolumes\n:4\n"},
		{"volume r", "rm\tremove volumes\n:4\n"},
		{"up --format j", "json\njsonl\n:4\n"},
		{"up --format=j", "--format=json\n--format=jsonl\n:4\n"},
		{"up --la", "--lanes\ttransfer lanes\n:4\n"},
		{"up --j", "--json\tone JSON value on stdout\n:4\n"},
		{"up --o", ":4\n"},          // hidden
		{"up --host ", ":0\n"},      // a value with no fixed values: the shell's files
		{"up --host web1 ", ":0\n"}, // a positional: files
		{"up -yH ", ":0\n"},         // a bundle's last letter takes the value
		{"up -iX --format ", "text\njson\njsonl\n:4\n"},
		{"--dir x secrets ", "set\ta secret\n:4\n"},
		{"up -- --", ":0\n"},
	} {
		words := strings.Split(tc.line, " ")
		if got := string(Complete(nil, &app, words)); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.line, got, tc.want)
		}
	}
}

func TestLintFinds(t *testing.T) {
	var s string
	var room []string
	bad := Cmd{Name: "Bad", Subs: []*Cmd{
		{Name: "x", Help: "x", Run: runOK, Effect: Write, Flags: []Flag{
			{Name: "a", Str: &s, Bool: new(bool), Help: "a"},
			{Name: "a", Short: 'h', Str: &s},
			{Name: "l", List: &room, Help: "l", Default: "z"},
			{Name: "n", Int: new(int64), Default: "x", Min: 3, Max: 1, Help: "n"},
			{Name: "r", Refuse: true},
			{Name: "s", Switch: true, Enum: []string{"a"}, Help: "s"},
			{Name: "m", Str: &s, MaxLen: 2, Default: "long", Help: "m"},
			{Name: "c", Str: &s, Check: func(v string) bool { return v == "ok" }, Default: "bad", Help: "c"},
			{Name: "nh", Str: &s, Need: true, Hidden: true},
			{Name: "nr", Need: true, Refuse: true, Why: "never"},
			{Name: "d", Short: 'd', Str: &s, Help: "d"},
		}, Args: []Arg{{Name: "o", Str: &s, Optional: true, Help: "o"}, {Name: "q", Str: &s, Help: "q"}},
			Examples: []Example{{Line: "x --zz", Help: "no"}}},
		{Name: "x", Help: "dup\tline", Run: runOK},
		{Name: "y"},
	}}
	bad.Flags = []Flag{{Name: "dir", Short: 'd', Str: &s, Inherit: true, Help: "the directory"}}
	got := strings.Join(Lint(&bad), "\n")
	for _, want := range []string{
		"Bad: the name is not [a-z0-9-]", "Bad: no help", "Bad x: writes, and has neither --plan nor --dry-run",
		"--a: bound more than once", "--a: two flags of that name", "--a: no help", "a short letter",
		"--l: a List with no room", "--l: a List has no default", "--n: Min above Max", "--n: the default is not a whole number",
		"--r: refused, and Why does not say why", "--s: takes no value, and has a value's checks",
		"<q>: required after an optional one", "the example `x --zz`", "x: two sub-commands of that name",
		"help is one line", "runs, and declares no effect", "Bad y: neither runs nor has sub-commands",
		// a value that could never be given, a flag that could never be met, a letter taken
		"--m: the default is longer than MaxLen", "--c: the default fails Check", "--nh: required, and hidden or refused",
		"--nr: required, and hidden or refused", "--d: the letter d a group passes down already",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the lint does not say %q:\n%s", want, got)
		}
	}
}

// TestLongWordWhole: a word past the fixed buffers (Main's 16 KB, the JSON error's 512 bytes) is still repeated
// whole in the error (it costs an allocation, never a cut).
func TestLongWordWhole(t *testing.T) {
	long := strings.Repeat("x", 20<<10)
	var c Ctx
	Parse(&app, []string{"up", "--" + long}, &c)
	if b := AppendError(scratch[:0], &c); !bytes.Contains(b, []byte(long)) {
		t.Fatal("the text error cut the word")
	}
	if b := AppendErrorJSON(nil, &c); !bytes.Contains(b, []byte(long)) || !json.Valid(b) {
		t.Fatal("the JSON error cut the word")
	}
}
