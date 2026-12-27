package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestStdlibOnly: iskra/draw and iskra/ui import the standard library
// and iskra's own packages, nothing else, their tests and the check program included.
func TestStdlibOnly(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}",
		".", "../draw", "../layout", "../testkit", "./testdata/bars", "./testdata/procs", "./testdata/zestnew").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if !strings.HasPrefix(p, "github.com/develroads/iskra/") {
			t.Errorf("iskra/draw or iskra/ui imports %s", p)
		}
	}
}

// TestNoInit: a binary with iskra/draw and iskra/ui runs no init code of theirs (none, or a bare RET: the
// width tables, the palette and the spinner's frames are static data) and allocates nothing at init.
func TestNoInit(t *testing.T) {
	if testing.Short() {
		t.Skip("builds binaries")
	}
	for _, prog := range [][]string{{"bars", "-secs", "0"}, {"full"}, {"zestnew", "--no-input"}} { // in place; the full screen; questions
		noInit(t, prog)
	}
}

func noInit(t *testing.T, prog []string) {
	bin := filepath.Join(t.TempDir(), prog[0])
	if out, err := exec.Command("go", "build", "-o", bin, "./testdata/"+prog[0]).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out, err := exec.Command("go", "tool", "objdump", "-s",
		`^github\.com/develroads/iskra/(draw|ui)\.init(\.[0-9]+)?$`, bin).Output()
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
	cmd := exec.Command(bin, prog[1:]...)
	cmd.Env = append(os.Environ(), "GODEBUG=inittrace=1")
	trace, _ := cmd.CombinedOutput()
	for _, l := range strings.Split(string(trace), "\n") {
		if w := strings.Fields(l); len(w) > 2 && w[0] == "init" && strings.HasPrefix(w[1], "github.com/develroads") {
			t.Errorf("init work: %s", l)
		}
	}
}

// TestWindows: iskra/draw, iskra/ui and the check program build and vet for Windows (amd64, arm64) and the
// other systems.
func TestWindows(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-builds")
	}
	for _, target := range [][2]string{{"windows", "amd64"}, {"windows", "arm64"}, {"linux", "amd64"},
		{"linux", "arm64"}, {"freebsd", "amd64"}} {
		for _, args := range [][]string{{"build", "-o", os.DevNull, ".", "../draw"}, {"vet", ".", "../draw"},
			{"build", "-o", os.DevNull, "./testdata/bars"}, {"build", "-o", os.DevNull, "./testdata/full"},
			{"build", "-o", os.DevNull, "./testdata/gallery"}} {
			cmd := exec.Command("go", args...)
			cmd.Env = append(os.Environ(), "GOOS="+target[0], "GOARCH="+target[1], "CGO_ENABLED=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s/%s go %s: %v\n%s", target[0], target[1], strings.Join(args, " "), err, out)
			}
		}
	}
}
