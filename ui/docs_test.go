package ui

import (
	"bytes"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The code in the documents is built, and its whole programs run: what a reader copies works.

// known is what a piece of code in the documents may use beside its own: the terminal, and a program's data.
const known = `
var t *term.Term

type file struct {
	id   uint64
	Name string
	Size int64
}

var files []file

var sizes []string
`

var imports = []string{"cmp", "context", "errors", "fmt", "io", "os", "strings", "testing", "time", "github.com/develroads/iskra",
	"github.com/develroads/iskra/draw", "github.com/develroads/iskra/layout", "github.com/develroads/iskra/term",
	"github.com/develroads/iskra/testkit", "github.com/develroads/iskra/ui"}

var goBlock = regexp.MustCompile("(?ms)^```go\n(.*?)^```$")

// buildDocs builds the code of the document at path in dir: its whole programs, in their order.
func buildDocs(path, dir string) (bins []string, err error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	root, err := filepath.Abs("..")
	if err != nil {
		return nil, err
	}
	mod := "module docs\n\ngo 1.27\n\nrequire github.com/develroads/iskra v0.0.0\n\nreplace github.com/develroads/iskra => " + strconv.Quote(root) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600); err != nil {
		return nil, err
	}
	blocks := goBlock.FindAllSubmatchIndex(text, -1)
	if len(blocks) == 0 {
		return nil, errors.New("no code in " + path)
	}
	for i, at := range blocks {
		code, name := string(text[at[2]:at[3]]), fmt.Sprintf("p%02d", i)
		whole := strings.HasPrefix(code, "package main\n")
		if !whole {
			code = snippet(name, code)
		}
		// what the compiler says names the document's line
		line := bytes.Count(text[:at[2]], []byte("\n")) + 1
		abs, _ := filepath.Abs(path)
		if whole {
			code = "//line " + abs + ":" + strconv.Itoa(line) + "\n" + code
		} else {
			code = strings.Replace(code, "//HERE\n", "//line "+abs+":"+strconv.Itoa(line)+"\n", 1)
		}
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(dir, name, "main.go"), []byte(code), 0o600); err != nil {
			return nil, err
		}
		if whole {
			bins = append(bins, filepath.Join(dir, "bin", name))
		}
	}
	for _, args := range [][]string{{"vet", "./..."}, {"build", "-o", "bin/", "./..."}} {
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("go %s: %w\n%s", args[0], err, out)
		}
	}
	return bins, nil
}

// snippet is a piece of code as a package: its declarations as they are, statements in a function.
func snippet(name, code string) string {
	b := "package " + name + "\n\nimport (\n"
	for _, p := range imports {
		if regexp.MustCompile(`\b` + filepath.Base(p) + `\.[A-Z]`).MatchString(code + known) {
			b += strconv.Quote(p) + "\n"
		}
	}
	b += ")\n" + known
	if _, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+code, 0); err == nil {
		return b + "\n//HERE\n" + code
	}
	return b + "\nfunc _() {\n//HERE\n" + code + "}\n"
}

// docsOnPty runs a document's programs where there is a terminal (docs_pty_test.go).
var docsOnPty func(t *testing.T, path string, bins []string)

// TestDocs: all of the code builds and vets. Where there is no terminal the programs end by themselves, say why and write no
// escape byte; on one they do what the document says.
func TestDocs(t *testing.T) {
	if testing.Short() {
		t.Skip("builds programs")
	}
	for _, path := range []string{"../README.md", "../docs/guide.md"} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			bins, err := buildDocs(path, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			for _, bin := range bins {
				var out bytes.Buffer
				cmd := exec.Command(bin)
				cmd.Stdout, cmd.Stderr = &out, &out
				err := cmd.Run()
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 2 || out.Len() == 0 || bytes.IndexByte(out.Bytes(), 0x1b) >= 0 {
					t.Errorf("%s: %v, want exit status 2 and a word: %q", filepath.Base(bin), err, out.Bytes())
				}
			}
			if docsOnPty != nil {
				docsOnPty(t, path, bins)
			}
		})
	}
}
