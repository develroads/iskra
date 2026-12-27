package iskra

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// FuzzParse: any line, over the GNU table and both by-place ones: no panic, no index past a word, an error's words free
// of control bytes and its JSON valid, a parse that succeeds walks again (NextFlag) to the same flags it set, help and
// the completion lookup of the same words answer, and a second parse of the line ends the same.
func FuzzParse(f *testing.F) {
	for _, l := range []string{"up --host web1 --lanes 3 -i a=1 c.yaml", "--json --dir /d up -yqH web1", "logs web -fn5",
		"volume rm a b c", "rollback --release 1 --release 2", "up -- --x", "up --format=jsonl --host=h", "secrets set K --file a",
		"--etc /e serve --port 80", "--verify pair --name n --grant g", "serve --away", "host add web1 --etc e", "-h", "up -Hh -i",
		"docs --x --json", "change --lanes --json", "--x ls --json", "change -yn1j fixd", "docs --json --x --json=false", "change -breaking", "change -host=1 chnged", "ls -host h",
		"--v --json run --x", "run --force --json", "docs -xj", "do --x --host it --json"} {
		f.Add(l)
	}
	f.Fuzz(func(t *testing.T, line string) {
		words := strings.Split(line, " ")
		if len(words) > 64 {
			words = words[:64]
		}
		for _, root := range []*Cmd{&app, &old, &cli, &asks, &ownJSON, &byPlaceJSON, &shadow, &picks} {
			var c Ctx
			code := Parse(root, words, &c)
			switch code {
			case OK:
				var k Cursor
				n := 0
				last := map[*Flag]string{}
				for fl, v, ok := c.NextFlag(&k); ok; fl, v, ok = c.NextFlag(&k) {
					if !c.Given(fl) {
						t.Fatalf("%q: NextFlag gave --%s, not given", line, fl.Name)
					}
					if n++; n > len(line)+1 {
						t.Fatalf("%q: NextFlag does not end", line)
					}
					last[fl] = v
				}
				// every flag of the command the line gave after its path is walked, with the value the parse bound
				d := c.Depth - 1
				for i := range c.Cmd.Flags {
					fl := &c.Cmd.Flags[i]
					before := false
					for a := 0; a < d; a++ {
						before = before || len(c.Path[a].Flags) > 0 && &c.Path[a].Flags[0] == &c.Cmd.Flags[0] && c.isGiven(a, i)
					}
					if !c.isGiven(d, i) || before {
						continue
					}
					v, walked := last[fl]
					switch {
					case !walked:
						t.Fatalf("%q: NextFlag missed --%s", line, fl.Name)
					case fl.Str != nil && *fl.Str != v:
						t.Fatalf("%q: --%s bound %q, NextFlag %q", line, fl.Name, *fl.Str, v)
					case fl.Int != nil:
						if want, _ := atoi(v); *fl.Int != want {
							t.Fatalf("%q: --%s bound %d, NextFlag %q", line, fl.Name, *fl.Int, v)
						}
					}
				}
			case Help:
			default:
				if c.Has(RoleJSON) && !strings.Contains(line, "=") && c.Mode() != JSON {
					t.Fatalf("%q: --json before what was refused, and not told in JSON", line)
				}
				if c.Mode() == JSON && !strings.Contains(line, "-") {
					t.Fatalf("%q: told in JSON, and no flag in it", line)
				}
				b := AppendError(nil, &c)
				for _, ch := range b {
					if ch < 0x20 && ch != '\n' || ch == 0x7f {
						t.Fatalf("%q: a control byte in the error: %q", line, b)
					}
				}
				if j := AppendErrorJSON(nil, &c); !json.Valid(j) {
					t.Fatalf("%q: the error's JSON: %s", line, j)
				}
			}
			// --json at a refused line's end holds, past a word that a flag may have taken for its value
			if root == &asks || root == &shadow {
				late := append(append([]string(nil), words...), "zz", "--json")
				var l Ctx
				if code := Parse(root, late, &l); code > Help && !slices.Contains(words, "--") && l.Mode() != JSON {
					t.Fatalf("%q: --json at its end, and not told in JSON", late)
				}
				Parse(root, words, &c)
			}
			AppendHelp(nil, &c)
			var again Ctx
			if Parse(root, words, &again) != code || again.Err != c.Err || again.Cmd != c.Cmd {
				t.Fatalf("%q: a second parse differs", line)
			}
			b := Complete(nil, root, words)
			if !bytes.HasSuffix(b, []byte("\n")) || bytes.LastIndexByte(b[:len(b)-1], '\n') >= 0 && b[bytes.LastIndexByte(b[:len(b)-1], '\n')+1] != ':' ||
				bytes.LastIndexByte(b[:len(b)-1], '\n') < 0 && b[0] != ':' {
				t.Fatalf("%q: the completion's last line: %q", line, b)
			}
		}
	})
}

// FuzzComplete: any partial line over the four tables (GNU, both by-place kinds, the mixed one with a completer): no
// panic; the answer is lines of `value[<TAB>description]` then one `:<directive>` of cobra's bits; each value starts
// with the word being typed (the binary filters, the stubs do not); no control byte but the separators.
func FuzzComplete(f *testing.F) {
	for _, l := range []string{"", "up --format j", "up --format=j", "--dir x secrets ", "up -yH ", "-", "-xy", "old web1 --",
		"--etc /e serve --p", "--verify pair --g", "host add w1 --", "up --host=w", "completion f", "old --etc=", "up -- --"} {
		f.Add(l)
	}
	f.Fuzz(func(t *testing.T, line string) {
		words := strings.Split(line, " ")
		if len(words) > 64 {
			words = words[:64]
		}
		last := words[len(words)-1]
		for _, root := range []*Cmd{&app, &old, &cli, &mixed} {
			b := Complete(nil, root, words)
			if len(b) < 3 || b[len(b)-1] != '\n' {
				t.Fatalf("%s %q: %q", root.Name, line, b)
			}
			lines := strings.Split(string(b[:len(b)-1]), "\n")
			d := lines[len(lines)-1]
			if n, err := strconv.Atoi(strings.TrimPrefix(d, ":")); err != nil || d[0] != ':' || n&^7 != 0 || n&CompError != 0 {
				t.Fatalf("%s %q: the directive %q", root.Name, line, d)
			}
			for _, l := range lines[:len(lines)-1] {
				v, _, _ := strings.Cut(l, "\t")
				if !strings.HasPrefix(v, last) {
					t.Fatalf("%s %q: %q does not start with %q", root.Name, line, v, last)
				}
				if strings.Count(l, "\t") > 1 {
					t.Fatalf("%s %q: %q", root.Name, line, l)
				}
			}
		}
	})
}
