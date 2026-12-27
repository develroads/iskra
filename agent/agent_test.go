package agent

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/develroads/iskra"
	"github.com/develroads/iskra/internal/allocs"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// A table in the shape the effects need: a read, a write with --dry-run, a destructive one with --plan and
// --plan-token, the ladder's flags inherited from the root, a person's command (NoTool).
var v = struct {
	JSON, Plain, NoInput, Yes bool
	Dir, Token                string
	Plan, Dry                 bool
	App                       string
	Names                     []string
	Lanes                     int64
}{Names: []string{7: ""}}

var root = iskra.Cmd{
	Name: "demo", Help: "a demo of the agent layer",
	Flags: []iskra.Flag{
		{Name: "json", Bool: &v.JSON, Inherit: true, Role: iskra.RoleJSON, Help: "one JSON value on stdout"},
		{Name: "plain", Bool: &v.Plain, Inherit: true, Role: iskra.RolePlain, Help: "plain text: no colour, nothing redrawn"},
		{Name: "no-input", Bool: &v.NoInput, Inherit: true, Role: iskra.RoleNoInput, Help: "never ask: refuse instead"},
		{Name: "yes", Short: 'y', Bool: &v.Yes, Inherit: true, Role: iskra.RoleYes, Help: "answer yes where one asks"},
	},
	Faults: []iskra.Fault{{Code: "1", Means: "the link dropped", Retryable: true}},
	Subs:   []*iskra.Cmd{&lsCmd, &writeCmd, &rmCmd, &approveCmd},
}

func run(*iskra.Ctx) int { return 0 }

var lsCmd = iskra.Cmd{Name: "ls", Help: "list", Effect: iskra.Read, Run: run,
	Output: `{"type":"object","properties":{"names":{"type":"array","items":{"type":"string"}}},"required":["names"]}`,
	Flags:  []iskra.Flag{{Name: "dir", Str: &v.Dir, Default: ".", Value: "<folder>", Help: "the folder"}}}

var writeCmd = iskra.Cmd{Name: "write", Help: "write a file", Effect: iskra.Write, Run: run,
	Flags: []iskra.Flag{
		{Name: "dir", Str: &v.Dir, Default: ".", Value: "<folder>", Help: "the folder"},
		{Name: "dry-run", Bool: &v.Dry, Role: iskra.RolePlan, Help: "what would be written"},
	},
	Args: []iskra.Arg{{Name: "name", List: &v.Names, Optional: true, Help: "names"}}}

var rmCmd = iskra.Cmd{Name: "rm", Help: "remove an app", Effect: iskra.Destructive, Run: run,
	Events: `{"type":"object","required":["type"]}`, Output: `{"type":"object"}`,
	Flags: []iskra.Flag{
		{Name: "app", Str: &v.App, Need: true, Value: "<app>", Help: "the app"},
		{Name: "lanes", Int: &v.Lanes, Min: 0, Max: 3, Value: "<0-3>", Help: "lanes"},
		{Name: "plan", Bool: &v.Plan, Role: iskra.RolePlan, Help: "what would be removed, and its token"},
		{Name: "plan-token", Str: &v.Token, Role: iskra.RoleToken, Value: "<token>", Help: "what --plan printed"},
		{Name: "choice", Str: &v.Dir, Enum: []string{"a", "b"}, Value: "<a|b>", Help: "a choice"},
	}}

var approveCmd = iskra.Cmd{Name: "approve", Help: "a person signs", Effect: iskra.Write, Run: run, NoTool: true}

func parse(t testing.TB, c *iskra.Ctx, words ...string) {
	t.Helper()
	if code := iskra.Parse(&root, words, c); code != iskra.OK {
		t.Fatalf("%v: %v", words, code)
	}
}

func TestLint(t *testing.T) {
	if l := iskra.Lint(&root); len(l) > 0 {
		t.Fatal(l)
	}
}

// Two picked forms of one name are one MCP tool at most; the lint says so, and NoTool on one
// answers it.
func TestLintToolNames(t *testing.T) {
	run := func(*iskra.Ctx) int { return 0 }
	a := iskra.Cmd{Name: "add", Help: "a", Effect: iskra.Read, Run: run, Args: []iskra.Arg{{Name: "x", Optional: true, Help: "x"}}}
	b := a
	g := iskra.Cmd{Name: "g", Help: "g", Grammar: iskra.ByPlace, Pick: func([]string) (int, int) { return 0, 0 },
		Subs: []*iskra.Cmd{&a, &b}}
	r := iskra.Cmd{Name: "r", Help: "r", Grammar: iskra.ByPlace, Subs: []*iskra.Cmd{&g}}
	found := false
	for _, p := range iskra.Lint(&r) {
		found = found || strings.Contains(p, "both tools")
	}
	if !found {
		t.Fatal("two tools of one name not said")
	}
	b.NoTool = true
	for _, p := range iskra.Lint(&r) {
		if strings.Contains(p, "both tools") {
			t.Fatal(p)
		}
	}
}

// TestMode: the ladder's rungs from the environment and the line.
func TestMode(t *testing.T) {
	var c iskra.Ctx
	for _, tc := range []struct {
		env   iskra.Mode
		agent bool
		words []string
		want  iskra.Mode
	}{
		{iskra.Rich, false, []string{"ls"}, iskra.Rich},
		{iskra.Plain, false, []string{"ls"}, iskra.Plain},
		{iskra.Rich, false, []string{"ls", "--plain"}, iskra.Plain},
		{iskra.Rich, false, []string{"--plain", "ls"}, iskra.Plain},
		{iskra.Rich, false, []string{"ls", "--json"}, iskra.JSON},
		{iskra.Plain, false, []string{"--json", "ls", "--plain"}, iskra.JSON},
		{iskra.Rich, false, []string{"ls", "--json=false"}, iskra.Rich},
		{iskra.Rich, true, []string{"ls"}, iskra.JSON},
	} {
		c.Env, c.Agent = tc.env, tc.agent
		parse(t, &c, tc.words...)
		if got := c.Mode(); got != tc.want {
			t.Errorf("%v (env %v, agent %v): %v, want %v", tc.words, tc.env, tc.agent, got, tc.want)
		}
	}
	c.Agent = false
}

// TestGate: the effects' rule (a prompt without a terminal or with --no-input: exit 2, and the flag that
// answers it named).
func TestGate(t *testing.T) {
	key := [32]byte{1, 2, 3}
	const now = 1_800_000_000
	var c iskra.Ctx
	type tc struct {
		tty   bool
		agent bool
		words []string
		want  Verdict
		code  string
		says  string
	}
	cases := []tc{
		{false, false, []string{"ls"}, Run, "", ""},
		{false, false, []string{"write"}, Refuse, "usage.confirm", "no terminal to ask: --yes runs it"},
		{true, false, []string{"write"}, Ask, "", ""},
		{true, false, []string{"write", "--no-input"}, Refuse, "usage.confirm", "--no-input"},
		{true, false, []string{"write", "--json"}, Refuse, "usage.confirm", "json rung"},
		{true, true, []string{"write"}, Refuse, "usage.confirm", "json rung"},
		{false, false, []string{"write", "--yes"}, Run, "", ""},
		{false, false, []string{"-y", "write"}, Run, "", ""},
		{true, false, []string{"rm", "--app", "web"}, Ask, "", ""},
		{false, false, []string{"rm", "--app", "web", "--yes"}, Run, "", ""},
		{false, false, []string{"rm", "--app", "web", "--yes", "--json"}, Refuse, "usage.plan_token", "--plan"},
		{false, true, []string{"rm", "--app", "web", "--yes"}, Refuse, "usage.plan_token", "--plan"},
		{false, true, []string{"rm", "--app", "web", "--yes", "--plan-token", "p2.1.00"}, Refuse, "usage.plan_token", "not a plan token"},
	}
	for _, x := range cases {
		c.InTTY, c.Agent, c.Env = x.tty, x.agent, iskra.Plain
		parse(t, &c, x.words...)
		got, why := Gate(&c, &key, now)
		if got != x.want || why.Code != x.code || !strings.Contains(why.Message+why.Hint, x.says) {
			t.Errorf("%v (tty %v, agent %v): %v %+v", x.words, x.tty, x.agent, got, why)
		}
	}
	// the token a --plan run printed runs the same line (with --yes), and only it
	c.Agent, c.InTTY = true, false
	parse(t, &c, "rm", "--app", "web", "--lanes", "2", "--plan")
	tok := string(AppendToken(nil, &key, now+TokenLife, &c))
	for _, x := range []struct {
		words []string
		want  Verdict
		says  string
	}{
		{[]string{"rm", "--app", "web", "--lanes", "2", "--yes", "--plan-token", tok}, Run, ""},
		{[]string{"rm", "--lanes", "2", "--app", "web", "--plan-token", tok, "-y", "--json"}, Refuse, "another line"}, // a command may read the order (NextFlag)
		{[]string{"--json", "rm", "--app", "web", "-y", "--lanes", "2", "--plan-token", tok}, Run, ""},                // how it is shown and answered stands anywhere
		{[]string{"rm", "--app", "web", "--lanes", "2", "--plan-token", tok}, Refuse, "--yes"},
		{[]string{"rm", "--app", "web2", "--lanes", "2", "--yes", "--plan-token", tok}, Refuse, "another line"},
		{[]string{"rm", "--app", "web", "--yes", "--plan-token", tok}, Refuse, "another line"},
		{[]string{"rm", "--app", "web", "--lanes", "3", "--yes", "--plan-token", tok}, Refuse, "another line"},
		{[]string{"rm", "--app", "web", "--lanes", "2", "--choice", "a", "--yes", "--plan-token", tok}, Refuse, "another line"},
	} {
		parse(t, &c, x.words...)
		got, why := Gate(&c, &key, now)
		if got != x.want || !strings.Contains(why.Message+why.Hint, x.says) {
			t.Errorf("%v: %v %+v", x.words, got, why)
		}
	}
	parse(t, &c, "rm", "--app", "web", "--lanes", "2", "--yes", "--plan-token", tok)
	if got, why := Gate(&c, &key, now+TokenLife+1); got != Refuse || why.Message != "--plan-token: expired" {
		t.Errorf("expired: %v %+v", got, why)
	}
	other := [32]byte{9}
	if got, why := Gate(&c, &other, now); got != Refuse || !strings.Contains(why.Message, "another line") {
		t.Errorf("another key: %v %+v", got, why)
	}
	// a token whose expiry is further than a token lives was not printed by Token
	far := string(AppendToken(nil, &key, now+TokenLife+5, &c))
	if why := CheckToken(far, &key, now, &c); why != "not a plan token" {
		t.Errorf("far: %q", why)
	}
	c.Agent = false
}

func TestParseToken(t *testing.T) {
	var exp int64
	var mac [16]byte
	for _, s := range []string{"p2.1.0123456789abcdef0123456789abcdef", "p2.9223372036854775807.0123456789abcdef0123456789abcdef"} {
		if !parseToken(s, &exp, &mac) {
			t.Errorf("%q refused", s)
		}
	}
	for _, s := range []string{"", "p2.", "p2.0.0123456789abcdef0123456789abcdef", "p2.01.0123456789abcdef0123456789abcdef",
		"p2.9223372036854775808.0123456789abcdef0123456789abcdef", "p2.1.0123456789ABCDEF0123456789abcdef",
		"p2.1.0123456789abcdef0123456789abcde", "p2.1.0123456789abcdef0123456789abcdef0", "p1.1.0123456789abcdef0123456789abcdef",
		"p2.-1.0123456789abcdef0123456789abcdef", "p2.1-0123456789abcdef0123456789abcdef", "p2.12345678901234567890.0123456789abcdef0123456789abcdef"} {
		if parseToken(s, &exp, &mac) {
			t.Errorf("%q taken", s)
		}
	}
}

// FuzzToken: any string is a token or refused without a panic; a token taken is written back the same, and
// CheckToken never says "" for a token not made with the key.
func FuzzToken(f *testing.F) {
	key := [32]byte{7}
	var c iskra.Ctx
	parse(f, &c, "rm", "--app", "web")
	f.Add("p2.1800000600.0123456789abcdef0123456789abcdef")
	f.Add(string(AppendToken(nil, &key, 1_800_000_600, &c)))
	f.Add("p2.")
	f.Add("p2.99999999999999999999.0123456789abcdef0123456789abcdef")
	f.Fuzz(func(t *testing.T, s string) {
		var exp int64
		var mac [16]byte
		if parseToken(s, &exp, &mac) {
			if exp <= 0 {
				t.Fatalf("%q: expiry %d", s, exp)
			}
			var back []byte
			back = append(back, "p2."...)
			back = append(back, []byte(itoa(exp))...)
			back = append(back, '.')
			const hx = "0123456789abcdef"
			for _, x := range mac {
				back = append(back, hx[x>>4], hx[x&15])
			}
			if string(back) != s {
				t.Fatalf("%q read back as %q", s, back)
			}
		}
		if CheckToken(s, &key, 1_800_000_000, &c) == "" && s != string(AppendToken(nil, &key, exp, &c)) {
			t.Fatalf("%q passed", s)
		}
	})
}

func itoa(n int64) string { return string(appendInt(nil, n)) }

func appendInt(b []byte, n int64) []byte {
	if n >= 10 {
		b = appendInt(b, n/10)
	}
	return append(b, byte('0'+n%10))
}

// TestCanon: two lines differing in any value bind differently; the ladder's flags do not count, wherever they stand.
func TestCanon(t *testing.T) {
	var c iskra.Ctx
	canon := func(w ...string) string {
		parse(t, &c, w...)
		return string(AppendCanon(nil, &c))
	}
	a := canon("write", "x", "y")
	for _, w := range [][]string{{"write", "xy"}, {"write", "x", "y", "z"}, {"write", "--dir", ".", "x", "y"}, {"write", "y", "x"}} {
		if canon(w...) == a {
			t.Errorf("%v binds as write x y", w)
		}
	}
	for _, w := range [][]string{{"write", "x", "y", "--json", "--yes"}, {"--plain", "write", "--no-input", "x", "y", "--dry-run"}} {
		if canon(w...) != a {
			t.Errorf("%v binds differently", w)
		}
	}
}

// TestCanonLongList: a list's every word is bound by the token, those past MaxPos too.
func TestCanonLongList(t *testing.T) {
	names := []string{49: ""}
	rm := iskra.Cmd{Name: "rm", Help: "r", Effect: iskra.Destructive, Run: run, Args: []iskra.Arg{{Name: "name", List: &names, Help: "n"}}}
	line := make([]string, 50)
	for i := range line {
		line[i] = "n"
	}
	canon := func() string {
		var c iskra.Ctx
		if code := iskra.Parse(&rm, line, &c); code != iskra.OK {
			t.Fatal(code.Name())
		}
		return string(AppendCanon(nil, &c))
	}
	a := canon()
	line[49] = "x"
	if canon() == a {
		t.Error("the 50th name is not bound")
	}
	rm.Grammar, line = iskra.ByPlace, line[:1]
	if got := canon(); got != "rm\x001:n" {
		t.Errorf("a by-place command's one name: %q", got)
	}
}

// TestStream: the version record first; every line one JSON object with its type; 0 allocations a line.
func TestStream(t *testing.T) {
	var out bytes.Buffer
	s := Stream{W: &out}
	s.Version("demo", "demo rm")
	s.Begin("progress").Str("step", "plan \"x\"\n").Int("ms", 41).Bool("done", false).Raw("o", []byte(`{"a":1}`)).Bytes("b", []byte{0xff, 1}).End()
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 2 || lines[0] != `{"type":"version","v":1,"program":"demo","command":"demo rm"}` {
		t.Fatalf("%q", out.String())
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &m); err != nil || m["type"] != "progress" || m["step"] != "plan \"x\"\n" || m["b"] != "�\u0001" {
		t.Fatalf("%s: %v %v", lines[1], err, m)
	}
	s.W = discard{}
	if n := allocs.In(1000, func() {
		s.Begin("progress").Str("step", "data").Int("bytes", 1<<30).Bool("done", false).Bytes("svc", svc).End()
	}); n != 0 {
		t.Errorf("an event: %v allocations", n)
	}
}

var svc = []byte("api")

type discard struct{}

func (discard) Write(b []byte) (int, error) { return len(b), nil }

func BenchmarkStream(b *testing.B) {
	s := Stream{W: discard{}}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s.Begin("progress").Str("step", "data").Int("bytes", int64(i)).Bool("done", false).Bytes("svc", svc).End()
	}
}

// TestRoleZeroAlloc: the ladder's answers (Mode, Has, CanAsk, Value) allocate nothing, as the parse.
func TestRoleZeroAlloc(t *testing.T) {
	var c iskra.Ctx
	words := []string{"--json", "rm", "--app", "web", "--plan-token", "p2.1.x", "-y"}
	if n := allocs.In(1000, func() {
		iskra.Parse(&root, words, &c)
		_ = c.Mode() == iskra.JSON && c.Has(iskra.RoleYes) && !c.CanAsk() && c.Value(iskra.RoleToken) != ""
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkMode(b *testing.B) {
	var c iskra.Ctx
	words := []string{"--json", "rm", "--app", "web", "--plan-token", "p2.1.x", "-y"}
	iskra.Parse(&root, words, &c)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if c.Mode() != iskra.JSON || !c.Has(iskra.RoleYes) || c.CanAsk() {
			b.Fatal()
		}
	}
}

func TestPace(t *testing.T) {
	p := Pace{Every: 5e9}
	n := 0
	for now := int64(0); now < 60e9; now += 1e8 { // 600 chances in a minute
		if p.Due(now) {
			n++
		}
	}
	if n != 12 {
		t.Fatalf("%d lines in a minute", n)
	}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		os.MkdirAll("testdata", 0o755)
		os.WriteFile(p, got, 0o644)
		return
	}
	want, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s differs (go test -update rewrites it):\n%s", name, got)
	}
}

// TestReaders: the tool list (read-only and with writes) and the usage spec, golden; the tools are JSON and
// leave out the ladder's flags, the person's command and, read-only, every write.
func TestReaders(t *testing.T) {
	ro, rw := AppendTools(nil, &root, false, nil), AppendTools(nil, &root, true, nil)
	golden(t, "tools.json", rw)
	var doc struct {
		Tools []struct {
			Name        string
			InputSchema struct {
				Properties map[string]any
			}
			Annotations map[string]bool
		}
	}
	if err := json.Unmarshal(ro, &doc); err != nil || len(doc.Tools) != 1 || doc.Tools[0].Name != "ls" || !doc.Tools[0].Annotations["readOnlyHint"] {
		t.Fatalf("read-only: %v %s", err, ro)
	}
	if err := json.Unmarshal(rw, &doc); err != nil || len(doc.Tools) != 3 {
		t.Fatalf("write: %v %s", err, rw)
	}
	for _, tl := range doc.Tools {
		for _, k := range []string{"json", "plain", "no-input"} {
			if _, ok := tl.InputSchema.Properties[k]; ok {
				t.Errorf("%s takes --%s", tl.Name, k)
			}
		}
		if tl.Name == "approve" {
			t.Error("a NoTool command is a tool")
		}
	}
	if !bytes.Equal(rw, AppendTools(nil, &root, true, nil)) {
		t.Error("not byte-stable")
	}
	u := AppendUsageSpec(nil, &root, "0.1.0")
	golden(t, "usage.kdl", u)
	if err := kdlShape(u); err != "" {
		t.Error(err)
	}
}

// kdlShape is a structural check of the spec (no KDL parser here): strings closed, braces balanced, each line a
// node of the usage spec's kinds.
func kdlShape(b []byte) string {
	depth := 0
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		l = strings.TrimSpace(l)
		if l == "}" {
			depth--
			continue
		}
		if strings.HasPrefix(l, "//") {
			continue
		}
		in, esc := false, false
		for i := 0; i < len(l); i++ {
			switch ch := l[i]; {
			case esc:
				esc = false
			case ch == '\\' && in:
				esc = true
			case ch == '"':
				in = !in
			case ch < 0x20:
				return "a control byte in " + l
			}
		}
		if in {
			return "an open string: " + l
		}
		if strings.HasSuffix(l, "{") {
			depth++
		}
		node := strings.Fields(l)[0]
		switch node {
		case "name", "bin", "version", "about", "long_about", "flag", "arg", "cmd", "choices", "long_help":
		default:
			return "a node usage has not: " + node
		}
	}
	if depth != 0 {
		return "braces not balanced"
	}
	return ""
}

// TestStdlibOnly: iskra/agent imports the standard library and iskra's own packages only.
func TestStdlibOnly(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if p == "github.com/develroads/iskra/internal/allocs" { // its tests' alone
			if deps, err := exec.Command("go", "list", "-deps", ".").Output(); err != nil || strings.Contains(string(deps), p) {
				t.Errorf("a program would have %s in it, or: %v", p, err)
			}
			continue
		}
		if !strings.HasPrefix(p, "github.com/develroads/iskra") || strings.Contains(p, "/internal") && !strings.HasSuffix(p, "/internal/unseen") {
			t.Errorf("iskra/agent imports %s", p)
		}
	}
}

// TestWindows: builds and vets for Windows.
func TestWindows(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-builds")
	}
	for _, arch := range []string{"amd64", "arm64"} {
		for _, args := range [][]string{{"build", "-o", os.DevNull, "."}, {"vet", "."}} {
			cmd := exec.Command("go", args...)
			cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("GOOS=windows GOARCH=%s go %s: %v\n%s", arch, strings.Join(args, " "), err, out)
			}
		}
	}
}
