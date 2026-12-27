package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

const top = "../../.."

// TestFaults: this repository is clean, and with one fault planted it is not.
func TestFaults(t *testing.T) {
	copied := func(t *testing.T) string {
		dir := t.TempDir()
		files := []string{"go.mod", "roads.json", "moon.yml"}
		for _, g := range []string{".github/workflows/*", ".changes/*"} {
			m, _ := filepath.Glob(filepath.Join(top, g))
			for _, f := range m {
				f, _ = filepath.Rel(top, f)
				files = append(files, f)
			}
		}
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(top, f))
			if err != nil {
				t.Fatal(err)
			}
			os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
			if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	if f := check(copied(t)); len(f) != 0 {
		t.Fatalf("faults where there are none: %q", f)
	}
	const changeset = ".changes/fixed-a-key.md"
	for _, c := range []struct{ name, file, old, new, want string }{
		{"a token that writes", ".github/workflows/check.yml", "contents: read", "contents: write", "contents: write"},
		{"a token that writes all", ".github/workflows/weekly.yml", "permissions:\n  contents: read", "permissions: write-all", "write-all"},
		{"no permissions", ".github/workflows/check.yml", "permissions:\n  contents: read\n", "", "no permissions"},
		{"a job that writes", ".github/workflows/check.yml", "  systems:\n", "  systems:\n    permissions:\n      packages: write\n", "packages: write"},
		{"pull_request_target", ".github/workflows/check.yml", "  pull_request:", "  pull_request_target:", "pull_request_target"},
		{"pull_request_target in a list", ".github/workflows/weekly.yml", "on:\n  schedule:\n    - cron: '17 4 * * 1'\n  workflow_dispatch:\n", "on: [push, pull_request_target]\n", "pull_request_target"},
		{"an action by its tag", ".github/workflows/check.yml", "@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch", "@v7\n        with:\n          fetch", "actions/checkout@v7"},
		{"the first 7 digits of a commit", ".github/workflows/check.yml", "@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch", "@3d3c42e # v7.0.1\n        with:\n          fetch", "actions/checkout@3d3c42e is not"},
		{"a commit less a digit", ".github/workflows/check.yml", "@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch", "@3d3c42e5aac5ba805825da76410c181273ba90b # v7.0.1\n        with:\n          fetch", "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b is not"},
		{"a commit and a digit", ".github/workflows/check.yml", "@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch", "@3d3c42e5aac5ba805825da76410c181273ba90b10 # v7.0.1\n        with:\n          fetch", "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b10 is not"},
		{"a gate that is none", "roads.json", `"land": ["check-full"]`, `"land": ["nope"]`, `"nope"`},
		{"a landing without a gate", "roads.json", `"land": ["check-full"]`, `"land": []`, "no gate"},
		{"a second of fuzzing", "roads.json", `"10m"`, `"1s"`, "1s"},
		{"a gate of a task that is none", "roads.json", "iskra:check-full", "iskra:chek-full", "chek-full"},
		{"a kind that is none", changeset, "", "---\nkind: nonsense\n---\n\nA key.\n", "nonsense"},
		{"no head", changeset, "", "A key.\n", "begins with"},
		{"no words", changeset, "", "---\nkind: fixed\n---\n\n", "begins with"},
		{"a word unknown in the head", changeset, "", "---\nkind: fixed\nbraking: true\n---\n\nA key.\n", "braking"},
		{"breaking and none", changeset, "", "---\nkind: none\nbreaking: true\n---\n\nA key.\n", "breaking"},
		{"a changeset of another name", ".changes/fixed-a-key.txt", "", "---\nkind: fixed\n---\n\nA key.\n", "passed over"},
		{"Go's patch release", "go.mod", "go 1.27\n", "go 1.27.5\n", "go.mod"},
		{"a requirement", "go.mod", "go 1.27\n", "go 1.27\n\nrequire golang.org/x/sys v0.30.0\n", "go.mod"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := copied(t)
			path := filepath.Join(dir, c.file)
			b, _ := os.ReadFile(path)
			s := c.new
			if c.old != "" {
				if !strings.Contains(string(b), c.old) {
					t.Fatalf("%q is not in %s", c.old, c.file)
				}
				s = strings.Replace(string(b), c.old, c.new, 1)
			}
			if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
			if f := check(dir); len(f) != 1 || !strings.Contains(f[0], c.want) {
				t.Errorf("%q, want one fault with %q", f, c.want)
			}
		})
	}
}

// TestWithoutRoads: what holds nobody up is that roads cannot be had: no Go, no network, no right to read it. All else fails, a Go that is too old
// and an address where nothing is too: a hook that checks nothing would else look like one that found nothing.
func TestWithoutRoads(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hooks are shell scripts")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("no git")
	}
	for _, c := range []struct {
		name            string
		version, build  string // what the go that stands for the real one says of itself, "" that it does not run; and why it builds nothing, "" that it does
		hook, byItsName int    // the exit codes of commit-msg and pre-commit, and of roads
		says            string
	}{
		{"no go that runs", "", "", 0, 69, "no go on PATH"},
		{"private", "go1.27.5", "fatal: could not read Username for 'https://github.com': terminal prompts disabled", 0, 69, "could not read Username"},
		{"no network", "go1.27.5", "go: dial tcp: lookup x: no such host", 0, 69, "no such host"},
		{"the proxy is off", "go1.27.5", "go: github.com/develroads/roads@v0.0.0-1: module lookup disabled by GOPROXY=off", 0, 69, "GOPROXY=off"},
		{"nothing at its address", "go1.27.5", "go: github.com/develroads/roads@v0.0.0-1: reading https://x/y.zip: 404 Not Found", 1, 1, "404 Not Found"},
		{"an older go", "go1.26.0", "go: go.mod requires go >= 1.27 (running go 1.26.0; GOTOOLCHAIN=local)", 1, 1, "needs Go 1.27 or newer, and go1.26.0"},
		{"another roads than go.sum's", "go1.27.5", "verifying github.com/develroads/roads@v0.0.0-1: checksum mismatch", 1, 1, "checksum mismatch"},
		{"a go.mod that does not parse", "go1.27.5", "go: errors parsing go.mod:", 1, 1, "errors parsing"},
		{"does not build", "go1.27.5", "main.go:1:1: expected 'package'", 1, 1, "expected 'package'"},
		{"there", "go1.27.5", "", 7, 7, "roads ran"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, bin := t.TempDir(), t.TempDir()
			run := func(name string, a ...string) (string, int) {
				cmd := exec.Command(name, a...)
				cmd.Dir = dir
				cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GOPROXY=off", "GIT_ALLOW_PROTOCOL=file",
					"VERSION=" + c.version, "BUILD=" + c.build}
				out, _ := cmd.CombinedOutput()
				return string(out), cmd.ProcessState.ExitCode()
			}
			if out, code := run(git, "init", "-q"); code != 0 {
				t.Fatal(out)
			}
			for _, f := range []string{".githooks/roads", ".githooks/commit-msg", ".githooks/pre-commit", "tools/roads/go.mod", "tools/roads/go.sum"} {
				b, err := os.ReadFile(filepath.Join(top, f))
				if err != nil {
					t.Fatal(err)
				}
				os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
				os.WriteFile(filepath.Join(dir, f), b, 0o755)
			}
			// go version | env NAME | -C DIR build … -o FILE PACKAGE
			os.WriteFile(filepath.Join(bin, "go"), []byte(`#!/bin/sh
[ -n "$VERSION" ] || exit 1
case "$1 $2" in
"version ") echo "go version $VERSION" ;;
"env GOPROXY") echo off ;;
"env GONOPROXY") echo ;;
"env GOVERSION") echo "$VERSION" ;;
"-C tools/roads")
  [ "$3" = build ] || { echo "asked to $3" >&2; exit 2; }
  [ -z "$BUILD" ] || { echo "$BUILD" >&2; exit 1; }
  while [ "$1" != -o ]; do shift; done
  printf '#!/bin/sh\necho roads ran; exit 7\n' >"$2"; chmod +x "$2" ;;
*) echo "asked for $*" >&2; exit 2 ;;
esac
`), 0o755)
			for range 2 { // asked again it is the same: what is kept for a day is only that it cannot be had
				for _, h := range []string{"commit-msg", "pre-commit"} {
					if out, code := run(".githooks/"+h, "message"); code != c.hook {
						t.Errorf("%s ends with %d, not %d: %s", h, code, c.hook, out)
					}
				}
				if out, code := run(".githooks/roads", "changes"); code != c.byItsName || !strings.Contains(out, c.says) {
					t.Errorf("roads ends with %d, not %d and %q: %s", code, c.byItsName, c.says, out)
				}
			}
		})
	}
	os.Setenv("PATH", "/usr/bin:/bin")
	// moon's changes: only 69 is "cannot be had"
	b, err := os.ReadFile(filepath.Join(top, "moon.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var moon struct {
		Tasks map[string]struct{ Script string }
	}
	if err := yaml.Unmarshal(b, &moon); err != nil || moon.Tasks["changes"].Script == "" {
		t.Fatal("moon.yml has no script for changes", err)
	}
	for exit, want := range map[string]int{"0": 0, "69": 0, "1": 1, "2": 2, "70": 70} {
		dir := t.TempDir()
		os.Mkdir(filepath.Join(dir, ".githooks"), 0o755)
		os.WriteFile(filepath.Join(dir, ".githooks/roads"), []byte("#!/bin/sh\nexit "+exit+"\n"), 0o755)
		cmd := exec.Command("/bin/sh", "-c", moon.Tasks["changes"].Script)
		cmd.Dir = dir
		cmd.Run()
		if got := cmd.ProcessState.ExitCode(); got != want {
			t.Errorf("roads ends with %s, moon's changes with %d, not %d", exit, got, want)
		}
	}
}

// TestLint: moon's lint runs repocheck on this repository and fails where repocheck does, and check has lint, so no gate goes without it.
func TestLint(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the task is a shell script")
	}
	b, err := os.ReadFile(filepath.Join(top, "moon.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var moon struct {
		Tasks map[string]struct {
			Script string
			Deps   []string
		}
	}
	if err := yaml.Unmarshal(b, &moon); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(moon.Tasks["check"].Deps, "lint") || !slices.Contains(moon.Tasks["check-full"].Deps, "check") {
		t.Error("check does not run lint, or check-full not check")
	}
	for _, exit := range []string{"0", "1"} {
		dir, bin := t.TempDir(), t.TempDir()
		os.Mkdir(filepath.Join(dir, "tools"), 0o755)
		os.Mkdir(filepath.Join(dir, ".bin"), 0o755)
		for _, f := range []string{".bin/staticcheck", ".bin/actionlint"} {
			os.WriteFile(filepath.Join(dir, f), []byte("#!/bin/sh\n"), 0o755)
		}
		// go -C tools run ./cmd/NAME args
		os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\n[ \"$*\" != \"-C tools run ./cmd/repocheck $PWD\" ] || { echo repocheck ran; exit "+exit+"; }\n"), 0o755)
		cmd := exec.Command("/bin/sh", "-c", moon.Tasks["lint"].Script)
		cmd.Dir, cmd.Env = dir, []string{"PATH=" + bin + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		if !strings.Contains(string(out), "repocheck ran") || (err != nil) != (exit == "1") {
			t.Errorf("repocheck ends with %s, lint with %v: %s", exit, err, out)
		}
	}
}
