// bcefunc counts the bounds checks the compiler left, per function: it
// reads `go build -gcflags=-d=ssa/check_bce` output on stdin ("file:line:col:
// Found IsInBounds"), finds the function each line is in by parsing the
// file, and prints "file function count" lines, sorted (a
// committed count per hot function). Paths are taken relative to -C.
//
//	go build -gcflags=-d=ssa/check_bce ./internal/... 2>&1 | go run ./cmd/bcefunc -C <module root>
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func main() {
	dir := flag.String("C", ".", "the directory the paths are relative to")
	flag.Parse()
	out, err := count(os.Stdin, *dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bcefunc:", err)
		os.Exit(1)
	}
	fmt.Print(out)
}

// span is a function's lines in a file.
type span struct {
	name       string
	start, end int
}

func count(r io.Reader, dir string) (string, error) {
	funcs := map[string][]span{} // by file
	counts := map[string]int{}   // "file function"
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, "Found IsInBounds") && !strings.Contains(line, "Found IsSliceInBounds") {
			continue
		}
		parts := strings.SplitN(line, ":", 3)
		if len(parts) < 3 {
			return "", fmt.Errorf("unexpected line %q", line)
		}
		file := filepath.ToSlash(parts[0])
		n, err := strconv.Atoi(parts[1])
		if err != nil {
			return "", fmt.Errorf("unexpected line %q", line)
		}
		spans, ok := funcs[file]
		if !ok {
			if spans, err = parseFuncs(filepath.Join(dir, file)); err != nil {
				return "", err
			}
			funcs[file] = spans
		}
		name := "(package)"
		for _, s := range spans {
			if n >= s.start && n <= s.end {
				name = s.name
			}
		}
		counts[file+" "+name]++
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s %d\n", k, counts[k])
	}
	return b.String(), nil
}

// parseFuncs returns the spans of the file's functions and methods
// ("Type.Method"); a function literal counts in its enclosing function.
func parseFuncs(path string) ([]span, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var spans []span
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := fd.Name.Name
		if fd.Recv != nil && len(fd.Recv.List) > 0 {
			t := fd.Recv.List[0].Type
			if s, ok := t.(*ast.StarExpr); ok {
				t = s.X
			}
			if id, ok := t.(*ast.Ident); ok {
				name = id.Name + "." + name
			} else if ix, ok := t.(*ast.IndexExpr); ok {
				if id, ok := ix.X.(*ast.Ident); ok {
					name = id.Name + "." + name
				}
			}
		}
		spans = append(spans, span{name, fset.Position(fd.Pos()).Line, fset.Position(fd.End()).Line})
	}
	return spans, nil
}
