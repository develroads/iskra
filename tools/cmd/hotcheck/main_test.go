package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const src = `package p

type stopper interface{ Stop() bool }

type con struct{}

func (con) Stop() bool { return false }

//iskra:hot
func iface(s stopper) bool { return s.Stop() }

//iskra:hot
func concrete(c con) bool { return c.Stop() }

// closure is hot.
//
//iskra:hot
func closure(x int) int {
	f := func() int { return x }
	return f()
}

//iskra:hot
func deferred() {
	defer concrete(con{})
}

//iskra:hot
func started() {
	go concrete(con{})
}

//iskra:hot
func copies(b []byte) string { return string(b) }

//iskra:hot
func compares(a, b []byte, m map[string]int) bool { return string(a) == string(b) || m[string(a)] > 0 }

// cold may do all of it.
func cold(s stopper, b []byte) string {
	defer func() { s.Stop() }()
	return string(b)
}

func holds() {
	//iskra:hot
	concrete(con{})
}

type inner struct{ stopper }

type outer struct{ *inner }

//iskra:hot
func promoted(o outer) bool { return o.Stop() }

//iskra:hot
func value(s stopper) bool {
	f := s.Stop
	return f()
}

//iskra:hot
func expression(s stopper) bool { return stopper.Stop(s) }

//iskra:hot
func bound(c con) { keep = c.Stop }

var keep func() bool

type table struct{ f [2]func(int) int }

//iskra:hot
func funcs(g func(int) int, t *table) int { return g(1) + t.f[0](2) }

//iskra:hot
func ranged(seq func(func(int) bool)) (n int) {
	for x := range seq {
		n += x
	}
	return n
}

type num interface{ ~int | ~uint }

func twice[T num](x T) T { return 2 * x }

type box[T any] struct{ x T }

// Nothing here to find.
//
//iskra:hot
func (b *box[T]) clean(x int) int { return twice(x) + twice[int](x) + len([]byte{1}) + int(uint8(x)) + min(x, 3) }

// iskra:hot
func spaced() {}

//iskra-hot
func dashed() {}

//ISKRA:Hot
func upper() {}

//iskra:hot
func hooked(g func()) {
	g() //iskra:hot-waived nil but in tests
	g() //iskra:hot-waived
	_ = 1 //iskra:hot-waived nothing here
}
`

// TestCheck: each thing a hot function may not hold is found, at its line,
// and nothing else is; the tagged functions are held to a list.
func TestCheck(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"go.mod": "module p\n\ngo 1.27\n", "p.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, hot, err := check(dir, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"p.go:101: -: a misspelt tag, want //iskra:hot",
		"p.go:107: -: a waiver without a reason",
		"p.go:108: -: a waiver with nothing to waive",
		"p.go:10: iface: a call through an interface (Stop)",
		"p.go:19: closure: a closure",
		"p.go:20: closure: a call of a func value",
		"p.go:25: deferred: defer",
		"p.go:30: started: a go statement",
		"p.go:34: copies: string(b) copies",
		"p.go:46: -: the tag is not in a function's doc comment",
		"p.go:55: promoted: a call through an interface (Stop)",
		"p.go:59: value: an interface's method as a value (Stop)",
		"p.go:60: value: a call of a func value",
		"p.go:64: expression: a call through an interface (Stop)",
		"p.go:67: bound: a method value (Stop)",
		"p.go:74: funcs: a call of a func value",
		"p.go:74: funcs: a call of a func value",
		"p.go:78: ranged: a range over a func",
		"p.go:95: -: a misspelt tag, want //iskra:hot",
		"p.go:98: -: a misspelt tag, want //iskra:hot",
	}
	if got := strings.Join(found, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("found\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
	names := "p.go bound p.go box.clean p.go closure p.go compares p.go concrete p.go copies p.go deferred p.go expression " +
		"p.go funcs p.go hooked p.go iface p.go promoted p.go ranged p.go started p.go value"
	if got := strings.Join(hot, " "); got != names {
		t.Errorf("tagged\n%s\nwant\n%s", got, names)
	}

	// The list: written, held, and a tag lost or a new one said.
	list := filepath.Join(dir, "hot.list")
	if err := hold(list, hot, false); err == nil {
		t.Error("no list, no error")
	}
	if err := hold(list, hot, true); err != nil {
		t.Fatal(err)
	}
	if err := hold(list, hot, false); err != nil {
		t.Error(err)
	}
	if err := hold(list, hot[1:], false); err == nil || !strings.Contains(err.Error(), "no longer tagged: p.go bound") {
		t.Errorf("a tag lost: %v", err)
	}
	if err := hold(list, append(hot, "p.go fresh"), false); err == nil || !strings.Contains(err.Error(), "not listed: p.go fresh") {
		t.Errorf("a new tag: %v", err)
	}
	if _, _, err := check(dir, []string{"./gone"}); err == nil {
		t.Error("a pattern of no package: no error")
	}
}
