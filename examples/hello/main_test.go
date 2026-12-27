package main

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/develroads/iskra"
)

// TestHello: what it prints. The first line is what roads.json says it prints: a release asks the published program for it.
func TestHello(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "hello, 火花: 4 cells wide\n"},
		{[]string{"Ana"}, "hello, Ana: 3 cells wide\n"},
		{[]string{"a\x1b[2Jb"}, "hello, a?[2Jb: 6 cells wide\n"}, // what a terminal would obey is not passed on
	} {
		name = ""
		var out, err bytes.Buffer
		line := iskra.Ctx{Out: &out, ErrOut: &err}
		if code := iskra.Main(&root, c.args, &line); code != 0 || out.String() != c.want || err.Len() != 0 {
			t.Errorf("%q: %d, %q, %q", c.args, code, out.String(), err.String())
		}
		if c.args == nil {
			b, err := os.ReadFile("../../roads.json")
			if err != nil {
				t.Skip(err) // the module alone, without the repository
			}
			var r struct{ Program struct{ Prints string } }
			if err := json.Unmarshal(b, &r); err != nil || r.Program.Prints+"\n" != c.want {
				t.Errorf("roads.json has %q (%v)", r.Program.Prints, err)
			}
		}
	}
	if l := iskra.Lint(&root); l != nil {
		t.Error(l)
	}
}
