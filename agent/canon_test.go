package agent

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/develroads/iskra"
	"github.com/develroads/iskra/internal/allocs"
)

// A table with all a line can say: flags bound to nothing, lists, letters, a group's flags before the command's word and
// after it, an argument by place, words a Pick takes out.
var cv = struct {
	json, yes, plan, q   bool
	dir, app, token, one string
	n                    int64
	tags, names          []string
}{tags: []string{7: ""}, names: []string{7: ""}}

var canonRoot = iskra.Cmd{Name: "c", Help: "c", Flags: []iskra.Flag{
	{Name: "json", Short: 'j', Bool: &cv.json, Inherit: true, Role: iskra.RoleJSON, Help: "j"},
	{Name: "yes", Short: 'y', Bool: &cv.yes, Inherit: true, Role: iskra.RoleYes, Help: "y"},
	{Name: "dir", Short: 'd', Str: &cv.dir, Inherit: true, Help: "d"},
	{Name: "note", Help: "bound to nothing, the group's"},
}, Subs: []*iskra.Cmd{
	{Name: "rm", Help: "r", Effect: iskra.Destructive, Run: run, Flags: []iskra.Flag{
		{Name: "app", Short: 'a', Str: &cv.app, Help: "a"},
		{Name: "pin", Short: 'p', Help: "bound to nothing"},
		{Name: "tag", Short: 't', List: &cv.tags, Help: "t"},
		{Name: "n", Short: 'n', Int: &cv.n, Help: "n"},
		{Name: "quiet", Short: 'q', Bool: &cv.q, Help: "q"},
		{Name: "plan", Bool: &cv.plan, Role: iskra.RolePlan, Help: "p"},
		{Name: "plan-token", Short: 'T', Str: &cv.token, Role: iskra.RoleToken, Help: "t"},
	}, Args: []iskra.Arg{{Name: "one", Str: &cv.one, Optional: true, Help: "o"}, {Name: "names", List: &cv.names, Optional: true, Help: "n"}}},
	{Name: "g", Help: "g", Grammar: iskra.ByPlace, Pick: takes("tunnel", 0), Subs: []*iskra.Cmd{
		{Name: "tunnel", Help: "t", Effect: iskra.Destructive, Run: run, Pick: takes("", 1), Flags: []iskra.Flag{
			{Name: "yes", Bool: &cv.yes, Role: iskra.RoleYes, Help: "y"},
			{Name: "app", Str: &cv.app, Help: "a"}, {Name: "pin", Help: "bound to nothing"}}},
	}},
}}

// takes picks the word given, or with "" the first after "tunnel" that is no flag.
func takes(word string, after int) func([]string) (int, int) {
	return func(args []string) (int, int) {
		seen := after == 0
		for i, a := range args {
			if seen && (a == word || word == "" && a != "" && a[0] != '-') {
				return 0, i
			}
			seen = seen || a == "tunnel"
		}
		return -1, -1
	}
}

var canonWords = strings.Fields(`rm g tunnel ls x -- - --app web --app=web -aweb -a --pin --pin=x -px --tag -tx --n 1 2 -n1 --quiet -q -qa
	--dir --dir=x -dx --note --note=web --json --yes -y -j -yq -qy -yaweb -qjy --plan --plan=false --plan-token --plan-token=x -Tx -yT --json=false`)

// read is all a handler can read of a line but how it is shown and answered.
func read(c *iskra.Ctx) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%q|%q|", c.AppendPath(nil), c.Pos[:c.NPos], c.Word)
	for d := range c.Depth {
		for i := range c.Path[d].Flags {
			f := &c.Path[d].Flags[i]
			if skipRole(f.Role) {
				continue
			}
			fmt.Fprintf(&b, "%s %v", f.Name, c.Given(f))
			switch {
			case f.Bool != nil:
				fmt.Fprint(&b, *f.Bool)
			case f.Str != nil:
				fmt.Fprintf(&b, "%q", *f.Str)
			case f.Int != nil:
				fmt.Fprint(&b, *f.Int)
			case f.List != nil:
				fmt.Fprintf(&b, "%q", *f.List)
			}
		}
	}
	var k iskra.Cursor
	for f, v, ok := c.NextFlag(&k); ok; f, v, ok = c.NextFlag(&k) {
		if !skipRole(f.Role) {
			fmt.Fprintf(&b, "|%s=%q", f.Name, v)
		}
	}
	for _, a := range c.Cmd.Args {
		if a.List != nil {
			fmt.Fprintf(&b, "|%q", *a.List)
		}
	}
	return b.String()
}

// how: the words that only say how a line is shown and answered. A line with none of them is bound as it was given.
func how(w string) bool {
	return strings.Contains(w, "json") || strings.Contains(w, "yes") || strings.Contains(w, "plan") || w[0] == '-' && strings.ContainsAny(w, "yjT")
}

func canonOf(line []string) (canon, reads string, ok bool) {
	var c iskra.Ctx
	if iskra.Parse(&canonRoot, line, &c) != iskra.OK {
		return "", "", false
	}
	return string(AppendCanon(nil, &c)), read(&c), true
}

// FuzzCanon: two lines of which a handler can read anything different never bind as the same.
func FuzzCanon(f *testing.F) {
	line := func(s string) (b []byte) {
		for _, w := range strings.Fields(s) {
			b = append(b, byte(slices.Index(canonWords, w)))
		}
		return b
	}
	f.Add(line("rm --pin web x"), line("rm --pin x x"))
	f.Add(line("g tunnel rm"), line("g tunnel ls"))
	f.Add(line("g --app tunnel web ls"), line("g tunnel --app web ls --yes"))
	f.Add(line("rm -- --yes"), line("rm --"))
	f.Add(line("rm --app --json"), line("rm --app web"))
	f.Add(line("rm -yq x"), line("rm -q --json x"))
	f.Add(line("--note web rm"), line("--note x rm"))
	f.Add(line("rm -yT x web"), line("rm web"))
	f.Fuzz(func(t *testing.T, a, b []byte) {
		if len(a) > 12 || len(b) > 12 {
			return
		}
		words := func(b []byte) (l []string, plain bool) {
			plain = true
			for _, i := range b {
				w := canonWords[int(i)%len(canonWords)]
				l, plain = append(l, w), plain && !how(w)
			}
			return l, plain
		}
		la, pa := words(a)
		lb, pb := words(b)
		ca, ra, oka := canonOf(la)
		cb, rb, okb := canonOf(lb)
		if !oka || !okb {
			return
		}
		if ca == cb && (ra != rb || pa && pb && !slices.Equal(la, lb)) {
			t.Fatalf("%q and %q bind the same\n%s\n%s", la, lb, ra, rb)
		}
	})
}

// TestCanonDiffers: pairs of lines that differ, in one thing each; TestCanonSame: the plan's line and the one that follows.
func TestCanonDiffers(t *testing.T) {
	for _, p := range [][2]string{
		{"rm --pin web x", "rm --pin x x"},
		{"rm -px", "rm -pweb"},
		{"rm --app web --app x", "rm --app x"},
		{"rm --app web --tag x", "rm --tag x --app web"}, // NextFlag gives them in their order
		{"--note web rm", "--note x rm"},
		{"--dir x rm", "rm --dir x"},
		{"g tunnel rm", "g tunnel ls"},
		{"g tunnel ls --pin x", "g tunnel ls --pin web"},
		{"rm x web", "rm x x"},
		{"rm x a b", "rm x a2:b"},
		{"rm x a", "rm x a a"},
		{"rm -- --yes", "rm --"},
		{"rm --app --json", "rm"},
		{"rm --app --yes x", "rm --app x"},
		{"rm -a -y", "rm -a -j"},
		{"rm --tag -y", "rm --tag -j"},
		{"rm -qa y", "rm -qa j"},
	} {
		ca, _, oka := canonOf(strings.Fields(p[0]))
		cb, _, okb := canonOf(strings.Fields(p[1]))
		if !oka || !okb || ca == cb {
			t.Errorf("%q and %q: taken %v %v, %q", p[0], p[1], oka, okb, ca)
		}
	}
	// no word can be written so that it reads as two
	names := []string{"a", "b"}
	a, _, _ := canonOf(append([]string{"rm", "x"}, names...))
	for _, n := range []string{"a\x001:b", "a 1:b", "a1:b"} {
		if b, _, _ := canonOf([]string{"rm", "x", n}); a == b {
			t.Errorf("%q binds as two words", n)
		}
	}
}

func TestCanonSame(t *testing.T) {
	for _, p := range [][2]string{
		{"rm --app web x --plan", "rm --app web x --yes --plan-token tok"},
		{"rm -q x --plan", "--json rm -yq x --plan-token=tok"},
		{"rm -aweb --plan", "-y rm -yaweb -Ttok"},
		{"rm -q --plan", "rm -qyTtok"},
		{"rm -q --plan", "rm -qyT tok"},
		{"rm --plan -- -y", "rm --json=false --yes -- -y"},
		{"g tunnel ls --app web", "g tunnel ls --yes --app web"},
	} {
		ca, _, oka := canonOf(strings.Fields(p[0]))
		cb, _, okb := canonOf(strings.Fields(p[1]))
		if !oka || !okb || ca != cb {
			t.Errorf("%q and %q: taken %v %v\n%q\n%q", p[0], p[1], oka, okb, ca, cb)
		}
	}
}

// TestOldToken: a token of the first version, which bound less, is refused as none.
func TestOldToken(t *testing.T) {
	key := [32]byte{1}
	var c iskra.Ctx
	parse(t, &c, "rm", "--app", "web")
	tok := string(AppendToken(nil, &key, 600, &c))
	if why := CheckToken(tok, &key, 1, &c); why != "" || tok[:3] != "p2." {
		t.Errorf("%s: %s", tok, why)
	}
	if why := CheckToken("p1."+tok[3:], &key, 1, &c); why != "not a plan token" {
		t.Errorf("p1: %q", why)
	}
}

// TestCanonAll: of every line of up to three of the words after a command's, or before it, those that bind the same read the same.
func TestCanonAll(t *testing.T) {
	type first struct {
		line  []string
		reads string
	}
	seen := map[string]first{}
	taken := 0
	try := func(line []string) {
		canon, reads, ok := canonOf(line)
		if !ok {
			return
		}
		taken++
		f, was := seen[canon]
		if !was {
			seen[canon] = first{slices.Clone(line), reads}
		} else if f.reads != reads || !slices.Equal(line, f.line) && !slices.ContainsFunc(line, how) && !slices.ContainsFunc(f.line, how) {
			t.Fatalf("%q and %q bind the same\n%s\n%s", f.line, line, f.reads, reads)
		}
	}
	for _, a := range canonWords {
		for _, b := range canonWords {
			for _, c := range canonWords {
				try([]string{"rm", a, b, c})
				try([]string{"g", "tunnel", a, b, c})
				try([]string{a, b, "rm", c})
				try([]string{"g", a, "tunnel", b, c})
			}
			try([]string{"rm", a, b})
		}
	}
	if taken < 10_000 || len(seen) > taken*9/10 {
		t.Errorf("%d lines taken, %d bound apart: too few to tell", taken, len(seen))
	}
}

// TestCanonZeroAlloc: a line is bound without an allocation, however long its words are.
func TestCanonZeroAlloc(t *testing.T) {
	long := strings.Repeat("w", 900)
	line := []string{"--json", "rm", "-yqa" + long, "--pin", long, "--plan-token", "x", "--tag=" + long, "x", long}
	var c iskra.Ctx
	if code := iskra.Parse(&canonRoot, line, &c); code != iskra.OK {
		t.Fatal(code.Name())
	}
	buf := make([]byte, 0, 8<<10)
	if n := allocs.In(1000, func() { AppendCanon(buf, &c) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
