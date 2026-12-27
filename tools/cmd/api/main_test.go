package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tool on a small module: the list written and held; a field, a constant's
// value, a promoted method or a signature changed fails with both lines; a
// citation in exported documentation fails, one in a plain comment does not.
func TestAPI(t *testing.T) {
	const src = `// Package m is a module.
package m

import "example.com/m/internal/in"

// Kind is a kind. A comment of §1.
type Kind uint8

// The kinds.
const (
	A Kind = iota
	B // the second
)

// T is a T.
type T struct {
	// X is x.
	X int
	y int // spec 001 §2, hidden
	in.Base
}

// F does f.
func (t *T) F(a, b int) error {
	// spec 001 §3
	return nil
}
`
	clean := strings.Replace(src, " A comment of §1.", "", 1)
	dir, write := module(t)
	write("internal/in/in.go", "package in\n\n// Base is hidden (spec 001).\ntype Base struct{}\n\nfunc (Base) G() {}\n")
	list := filepath.Join(dir, "api.txt")

	write("m.go", src)
	if err := run(dir, list, true, true); err == nil || !strings.Contains(err.Error(), "example.com/m Kind: Kind is a kind") {
		t.Fatalf("a citation in exported documentation: %v", err)
	}
	write("m.go", clean)
	if err := run(dir, list, true, true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	want := `pkg example.com/m, const A m.Kind = 0
pkg example.com/m, const B m.Kind = 1
pkg example.com/m, method (*T) F(a int, b int) error
pkg example.com/m, method (T) G()
pkg example.com/m, package m
pkg example.com/m, type Kind uint8
pkg example.com/m, type T struct, field 1, X int
pkg example.com/m, type T struct, field 2, embedded internal/in.Base
pkg example.com/m, type T struct, with unexported fields
pkg example.com/m/internal/in, method (Base) G()
pkg example.com/m/internal/in, type Base struct
`
	if string(got) != header+want {
		t.Fatalf("got\n%swant\n%s", got, want)
	}
	if err := run(dir, list, false, true); err != nil {
		t.Errorf("unchanged: %v", err)
	}
	for _, c := range [][3]string{
		{"X int", "X int64", "+ pkg example.com/m, type T struct, field 1, X int64"},
		{"\tA Kind = iota\n", "\tNone Kind = iota\n\tA\n", "- pkg example.com/m, const A m.Kind = 0"},
		{"F(a, b int) error", "F(a int) error", "- pkg example.com/m, method (*T) F(a int, b int) error"},
		{"\tin.Base\n", "\tb in.Base\n", "- pkg example.com/m, method (T) G()"},
		{"y int", "y []int", "+ pkg example.com/m, type T struct, with unexported fields, not comparable"},
	} {
		write("m.go", strings.Replace(clean, c[0], c[1], 1))
		if err := run(dir, list, false, true); err == nil || !strings.Contains(err.Error(), c[2]+"\n") {
			t.Errorf("%q for %q: %v, want %q", c[1], c[0], err, c[2])
		}
	}
}

// module makes a module in a new directory and returns it with a function
// that writes a file of it. The test ends in the directory it began in.
func module(t *testing.T) (dir string, write func(name, s string)) {
	dir = t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(wd) })
	write = func(name, s string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.27\n")
	return dir, write
}

// What a caller sees through types that no package lists, the order and tags
// of fields, and a package with no name yet: each change fails.
func TestAPIReached(t *testing.T) {
	const src = `package m

import (
	"example.com/m/deep"
	"example.com/m/internal/in"
)

type Point struct{ X, Y int }

type Tagged struct {
	N int ` + "`json:\"n\"`" + `
}

type inner struct{ P int }
type base struct {
	Q int
	*inner
	S int
}

type T struct {
	base
	S string // shadows base.S
}

type hidden struct{ Field int }

func (*hidden) M(int) {}

func Get() *hidden { return nil }

var List map[string][]in.Inside

func Out(deep.D) {}
`
	const inside = "package in\n\ntype Inside struct{ A int }\n\ntype Unused struct{ B int }\n"
	dir, write := module(t)
	write("m.go", src)
	write("internal/in/in.go", inside)
	write("deep/deep.go", "package deep\n\ntype D struct{ Z int }\n")
	list := filepath.Join(dir, "api.txt")
	if err := run(dir, list, true, true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	for l, want := range map[string]int{
		"m, type T struct, promoted Q int":                  1,
		"m, type T struct, promoted P int":                  1,
		"m, type T struct, promoted S int":                  0,
		"m, type hidden struct, field 1, Field int":         1,
		"m, method (*hidden) M(int)":                        1,
		"m/internal/in, type Inside struct, field 1, A int": 1,
		"m/internal/in, type Unused struct":                 0,
		"m/deep, type D struct, field 1, Z int":             1, // once, though m leads to it too
	} {
		if n := strings.Count(string(b), "pkg example.com/"+l+"\n"); n != want {
			t.Errorf("%q: %d times, want %d", l, n, want)
		}
	}
	for _, c := range [][4]string{
		{"field order", "X, Y int", "Y, X int", "- pkg example.com/m, type Point struct, field 1, X int"},
		{"tag", `json:"n"`, `json:"m"`, "- pkg example.com/m, type Tagged struct, field 1, N int \"json:\\\"n\\\"\""},
		{"promoted field gone", "	Q int\n", "", "- pkg example.com/m, type T struct, promoted Q int"},
		{"promoted field retyped, two levels down", "P int", "P uint", "- pkg example.com/m, type T struct, promoted P int"},
		{"unexported type's field", "Field int", "Field uint", "- pkg example.com/m, type hidden struct, field 1, Field int"},
		{"unexported type's method", "M(int)", "M(string)", "- pkg example.com/m, method (*hidden) M(int)"},
	} {
		if !strings.Contains(src, c[1]) {
			t.Fatalf("%s: no %q", c[0], c[1])
		}
		write("m.go", strings.Replace(src, c[1], c[2], 1))
		if err := run(dir, list, false, true); err == nil || !strings.Contains(err.Error(), c[3]+"\n") {
			t.Errorf("%s: %v, want %q", c[0], err, c[3])
		}
	}
	write("m.go", src)
	write("internal/in/in.go", strings.Replace(inside, "A int", "A uint", 1))
	if err := run(dir, list, false, true); err == nil || !strings.Contains(err.Error(), "+ pkg example.com/m/internal/in, type Inside struct, field 1, A uint\n") {
		t.Errorf("an internal type's field: %v", err)
	}
	write("internal/in/in.go", inside)
	write("empty/empty.go", "package empty\n")
	if err := run(dir, list, false, true); err == nil || !strings.Contains(err.Error(), "+ pkg example.com/m/empty, package empty\n") {
		t.Errorf("a new package: %v", err)
	}
}

// An API that one platform has and another has not, or has otherwise, is refused; files of one platform behind one
// API are not.
func TestAPIPlatforms(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		bad   bool
	}{
		{"one platform's function", map[string]string{"m_windows.go": "package m\n\nfunc W() {}\n"}, true},
		{"one architecture's function", map[string]string{"m_arm64.go": "package m\n\nfunc A() {}\n"}, true},
		{"another type", map[string]string{"m_windows.go": "package m\n\ntype H uintptr\n", "m_unix.go": "//go:build unix\n\npackage m\n\ntype H int\n"}, true},
		{"the same on each", map[string]string{"m_windows.go": "package m\n\nfunc W() { w() }\n\nfunc w() {}\n", "m_unix.go": "//go:build unix\n\npackage m\n\nfunc W() {}\n"}, false},
		{"unexported alone", map[string]string{"m_linux.go": "package m\n\nfunc l() {}\n"}, false},
		{"a generator", map[string]string{"gen.go": "//go:build ignore\n\npackage main\n\nfunc G() {}\n"}, false},
		{"a program", map[string]string{"cmd/p/main.go": "package main\n\nfunc main() {}\n", "cmd/p/w_windows.go": "package main\n\nfunc W() {}\n"}, false},
	} {
		dir, write := module(t)
		write("m.go", "package m\n\nfunc F() {}\n")
		for n, src := range c.files {
			write(n, src)
		}
		err := run(dir, filepath.Join(dir, "api.txt"), true, false)
		if bad := err != nil && strings.Contains(err.Error(), "differs by platform"); bad != c.bad || !c.bad && err != nil {
			t.Errorf("%s: %v, want refused %v", c.name, err, c.bad)
		}
	}
}

func TestPapers(t *testing.T) {
	for s, want := range map[string]bool{
		"spec 001 §2": true, "see spec section 4.10": true, "(owner, 2026-12-20)": true, "since Q12": true,
		"(internal/oklab mixes them)": true, "held by tools/cmd/api": true, "docs/design.md": true,
		"the owner decided": true, "(spec 004 TK5, CG8)": true, "the research's §4.6": true,
		"held by TestNoInit": true, "an MCP tools/list result": false, "a test of its own": false, "level Q symbols": false, "ISO/IEC 18004 clause 8": false,
		"an internal value": false, "the buffer's owner": false,
	} {
		if papers.MatchString(s) != want {
			t.Errorf("%q: matched should be %v", s, want)
		}
	}
}

// Two types of one name, from packages of one name, are not written alike.
func TestAPISameName(t *testing.T) {
	const src = "package m\n\nimport \"text/template\"\n\nfunc F(*template.Template) {}\n"
	dir, write := module(t)
	list := filepath.Join(dir, "api.txt")
	write("m.go", src)
	if err := run(dir, list, true, true); err != nil {
		t.Fatal(err)
	}
	write("m.go", strings.Replace(src, "text/", "html/", 1))
	if err := run(dir, list, false, true); err == nil || !strings.Contains(err.Error(), "+ pkg example.com/m, func F(*html/template.Template)\n") {
		t.Errorf("text/template for html/template: %v", err)
	}
	const two = "package m\n\nimport \"example.com/m/a/x\"\n\nvar V x.T\n"
	write("m.go", two)
	write("a/x/x.go", "package x\n\ntype T int\n")
	write("b/x/x.go", "package x\n\ntype T int\n")
	if err := run(dir, list, true, true); err != nil {
		t.Fatal(err)
	}
	write("m.go", strings.Replace(two, "m/a/x", "m/b/x", 1))
	if err := run(dir, list, false, true); err == nil || !strings.Contains(err.Error(), "+ pkg example.com/m, var V b/x.T\n") {
		t.Errorf("b/x.T for a/x.T: %v", err)
	}
}
