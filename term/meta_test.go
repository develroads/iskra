package term

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestStdlibOnly: iskra/term imports the standard library and internal/unseen, nothing
// else (not x/sys: raw mode and the window's size go through syscall), its tests included.
func TestStdlibOnly(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}",
		".", "./testdata/termcheck").Output()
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
		if !strings.HasPrefix(p, "github.com/develroads/iskra/term") && p != "github.com/develroads/iskra/internal/unseen" {
			t.Errorf("iskra/term imports %s", p)
		}
	}
}

// TestNoInit: a binary with iskra/term runs no init code of the package's (none, or a bare RET), and its
// init allocates nothing an empty program's does not (GODEBUG=inittrace=1): its errors are constants, its tables
// static data.
func TestNoInit(t *testing.T) {
	if testing.Short() {
		t.Skip("builds binaries")
	}
	d := t.TempDir()
	bin := filepath.Join(d, "termcheck")
	if out, err := exec.Command("go", "build", "-o", bin, "./testdata/termcheck").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	bareInit(t, bin)
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "GODEBUG=inittrace=1")
	trace, _ := cmd.CombinedOutput()
	for _, l := range strings.Split(string(trace), "\n") {
		if w := strings.Fields(l); len(w) > 2 && w[0] == "init" && strings.HasPrefix(w[1], "github.com/develroads") {
			t.Errorf("init work: %s", l)
		}
	}
}

// bareInit fails t unless every init function of iskra/term in bin is a bare RET (or there is none).
func bareInit(t *testing.T, bin string) {
	t.Helper()
	out, err := exec.Command("go", "tool", "objdump", "-s", `^github\.com/develroads/iskra/term\.init(\.[0-9]+)?$`, bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range strings.Split(string(out), "TEXT ")[1:] {
		var ops []string
		for _, l := range strings.Split(fn, "\n")[1:] {
			f := strings.Split(l, "\t")
			if len(f) < 4 {
				continue
			}
			if op := strings.Fields(f[len(f)-2] + " " + f[len(f)-1]); len(op) > 0 {
				ops = append(ops, op[0])
			}
		}
		if len(ops) != 1 || ops[0] != "RET" {
			name, _, _ := strings.Cut(fn, "(")
			t.Errorf("%s is not a bare RET: %v", name, ops)
		}
	}
}

// TestNoInitWindows: the same for windows/amd64 and arm64 builds (the console's files and
// signal_other.go are Windows' own: a host build never links them).
func TestNoInitWindows(t *testing.T) {
	if testing.Short() {
		t.Skip("builds binaries")
	}
	for _, arch := range []string{"amd64", "arm64"} {
		bin := filepath.Join(t.TempDir(), "termcheck.exe")
		cmd := exec.Command("go", "build", "-o", bin, "./testdata/termcheck")
		cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", arch, err, out)
		}
		bareInit(t, bin)
	}
}

// TestWindows: iskra/term and its check program build and vet for windows/amd64 and windows/arm64 (the
// console's modes), and the systems with no terminal support here build too (plain).
func TestWindows(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-builds")
	}
	for _, target := range [][2]string{{"windows", "amd64"}, {"windows", "arm64"}, {"linux", "amd64"},
		{"linux", "arm64"}, {"linux", "ppc64le"}, {"freebsd", "amd64"}} {
		for _, args := range [][]string{{"build", "-o", os.DevNull, "."}, {"vet", "."},
			{"build", "-o", os.DevNull, "./testdata/termcheck"}} {
			cmd := exec.Command("go", args...)
			cmd.Env = append(os.Environ(), "GOOS="+target[0], "GOARCH="+target[1], "CGO_ENABLED=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s/%s go %s: %v\n%s", target[0], target[1], strings.Join(args, " "), err, out)
			}
		}
	}
}
