package iskra

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestStdlibOnly: iskra imports the standard library and nothing else
// (not x/sys), but for internal/unseen; its tests internal/allocs too, which imports testing.
func TestStdlibOnly(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if p == "github.com/develroads/iskra/internal/allocs" && !shipped(t, ".", p) {
			continue
		}
		if p == "github.com/develroads/iskra/internal/unseen" { // ours, and it imports unicode/utf8 alone
			continue
		}
		if p != "github.com/develroads/iskra" && p != "github.com/develroads/iskra.test" &&
			!strings.HasPrefix(p, "github.com/develroads/iskra [") {
			t.Errorf("iskra imports %s", p)
		}
	}
}

// shipped is whether p is among what a program that imports pkg is built from.
func shipped(t *testing.T, pkg, p string) bool {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", pkg).Output()
	if err != nil {
		t.Fatal(err)
	}
	return slices.Contains(strings.Fields(string(out)), p)
}

// TestNoInitAllocs (0 mallocs before Main): a binary with iskra and a table (testdata/demo) allocates in no
// package init that an empty program using os does not (GODEBUG=inittrace=1). It caught `unicode`'s 4 allocations,
// linked through bytes and strings by the lint.
func TestNoInitAllocs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two binaries")
	}
	d := t.TempDir()
	empty := filepath.Join(d, "empty.go")
	if err := os.WriteFile(empty, []byte("package main\n\nimport \"os\"\n\nfunc main() { os.Stdout.WriteString(\"\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	allocs := func(src string) map[string]bool {
		bin := filepath.Join(d, filepath.Base(src)+".bin")
		if out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		cmd := exec.Command(bin)
		cmd.Env = append(os.Environ(), "GODEBUG=inittrace=1")
		out, _ := cmd.CombinedOutput()
		m := map[string]bool{}
		for _, l := range strings.Split(string(out), "\n") {
			if w := strings.Fields(l); len(w) > 2 && w[0] == "init" && !strings.HasSuffix(l, " 0 allocs") {
				m[w[1]] = true
			}
		}
		return m
	}
	floor, got := allocs(empty), allocs("./testdata/demo")
	for p := range got {
		if !floor[p] {
			t.Errorf("package %s allocates in its init (an empty program's do not)", p)
		}
	}
}

// TestNoInit (the table is link-time data): a binary with a table of a deploy tool's shape (testdata/demo) has no init code
// of iskra's or of its table's: no init function in either package, or one that is a bare RET. A table that needs
// init code (a slice of an array variable, say) fails here.
func TestNoInit(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a binary")
	}
	bin := filepath.Join(t.TempDir(), "demo")
	if out, err := exec.Command("go", "build", "-o", bin, "./testdata/demo").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out, err := exec.Command("go", "tool", "objdump", "-s", `^(main|github\.com/develroads/iskra)\.init(\.[0-9]+)?$`, bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	checkBareInit(t, string(out))
	nm, err := exec.Command("go", "tool", "nm", bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m) D main\.root$`).Match(nm) {
		t.Errorf("the table main.root is not static data:\n%s", grepLines(string(nm), "main."))
	}
}

// checkBareInit: every init function in objdump's text is RET alone (its stack check aside); none is better.
func checkBareInit(t *testing.T, dump string) {
	t.Helper()
	for _, fn := range strings.Split(dump, "TEXT ")[1:] {
		name, _, _ := strings.Cut(fn, "(")
		var ops []string
		for _, l := range strings.Split(fn, "\n")[1:] {
			f := strings.Split(l, "\t")
			if len(f) < 4 {
				continue
			}
			op := strings.Fields(f[len(f)-2] + " " + f[len(f)-1])
			if len(op) > 0 {
				ops = append(ops, op[0])
			}
		}
		if len(ops) != 1 || ops[0] != "RET" {
			t.Errorf("%s is not a bare RET: %v", name, ops)
		}
	}
}

func grepLines(s, sub string) string {
	var b strings.Builder
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// TestWindows: iskra builds and vets for windows/amd64 and windows/arm64.
func TestWindows(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-builds")
	}
	for _, arch := range []string{"amd64", "arm64"} {
		for _, args := range [][]string{{"build", "-o", os.DevNull, "."}, {"vet", "."}, {"build", "-o", os.DevNull, "./testdata/demo"}} {
			cmd := exec.Command("go", args...)
			cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("GOOS=windows GOARCH=%s go %s: %v\n%s", arch, strings.Join(args, " "), err, out)
			}
		}
	}
}
