package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCount(t *testing.T) {
	dir := t.TempDir()
	src := `package p

var t [4]int

func A(s []int, i int) int {
	return s[i]
}

type T struct{}

func (T) B(s []int, i int) int {
	f := func() int { return s[i+1] }
	return s[i] + f()
}
`
	if err := os.MkdirAll(filepath.Join(dir, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "p", "p.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	in := "# example.com/p\np/p.go:6:10: Found IsInBounds\np/p.go:12:28: Found IsInBounds\np/p.go:13:10: Found IsSliceInBounds\np/p.go:3:1: Found IsInBounds\n"
	got, err := count(strings.NewReader(in), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := "p/p.go (package) 1\np/p.go A 1\np/p.go T.B 2\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if _, err := count(strings.NewReader("p/p.go:x: Found IsInBounds\n"), dir); err == nil {
		t.Error("a malformed line was accepted")
	}
}
