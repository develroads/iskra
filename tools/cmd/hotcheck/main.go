// hotcheck holds the functions tagged //iskra:hot: no call
// through an interface (a method promoted from an embedded one, a method
// value and a method expression included), none of a func value, no closure,
// no defer or go statement, and no string([]byte) conversion but where the
// compiler makes none (a comparison or a map index). A tag that is not on a
// function, or is misspelt, is an error too: it checks nothing. A line that
// ends in "//iskra:hot-waived <reason>" passes.
//
//	go run ./cmd/hotcheck -C <module root> -list scripts/hot.list ./decode ./internal/...
//
// It prints "file:line: function: what" for each finding and fails on any.
// With -list, the tagged functions are held to the file ("file function" a
// line), so that a tag lost fails; -update writes it.
//
// It reads each tagged function's own body, not those of the functions it
// calls: tag them as well. The other allocating forms (fmt, []byte(string),
// a concatenation, boxing into an interface) are scripts/escape's and the
// allocation tests' to catch.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// tag marks a function as hot, on a line of its own in its doc comment.
const tag = "//iskra:hot"

// waive, at the end of a line with the reason after it, lets the line's
// finding pass. One without a reason, or that lets nothing pass, fails.
const waive = "//iskra:hot-waived"

func main() {
	dir := flag.String("C", ".", "the module's root")
	list := flag.String("list", "", "the file of the tagged functions, from the module's root")
	update := flag.Bool("update", false, "write -list")
	flag.Parse()
	found, hot, err := check(*dir, flag.Args())
	if err == nil && *list != "" {
		err = hold(filepath.Join(*dir, *list), hot, *update)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hotcheck:", err)
		os.Exit(2)
	}
	for _, f := range found {
		fmt.Println(f)
	}
	if len(found) > 0 {
		os.Exit(1)
	}
	if len(hot) == 0 {
		fmt.Fprintln(os.Stderr, "hotcheck: no function is tagged", tag)
		os.Exit(2)
	}
	fmt.Printf("hotcheck: %d functions, clean\n", len(hot))
}

// hold compares the tagged functions with the list at path, or writes it.
func hold(path string, hot []string, update bool) error {
	text := strings.Join(hot, "\n") + "\n"
	if update {
		return os.WriteFile(path, []byte(text), 0o644)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if string(b) == text {
		return nil
	}
	was := strings.Split(strings.TrimSpace(string(b)), "\n")
	var diff []string
	for _, f := range was {
		if !slices.Contains(hot, f) {
			diff = append(diff, "no longer tagged: "+f)
		}
	}
	for _, f := range hot {
		if !slices.Contains(was, f) {
			diff = append(diff, "not listed: "+f)
		}
	}
	return fmt.Errorf("the tagged functions are not those of %s (scripts/hotcheck -update, with a reason in the commit):\n%s", path, strings.Join(diff, "\n"))
}

// pkg is what go list says of a package.
type pkg struct {
	ImportPath, Dir, Export string
	GoFiles                 []string
	DepOnly                 bool
}

// check type-checks the packages the patterns name, their imports read from
// the build's export data, and returns the findings and the tagged functions.
func check(dir string, patterns []string) (found, hot []string, err error) {
	cmd := exec.Command("go", append([]string{"list", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles,DepOnly"}, patterns...)...)
	cmd.Dir, cmd.Stderr = dir, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, nil, fmt.Errorf("go list: %w", err)
	}
	exports := map[string]string{}
	var pkgs []pkg
	for dec := json.NewDecoder(strings.NewReader(string(out))); ; {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, nil, err
		}
		exports[p.ImportPath] = p.Export
		if !p.DepOnly {
			pkgs = append(pkgs, p)
		}
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, nil, err
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if exports[path] == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(exports[path])
	})
	for _, p := range pkgs {
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return nil, nil, err
			}
			files = append(files, f)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{}, Uses: map[*ast.Ident]types.Object{}}
		conf := types.Config{Importer: imp}
		if _, err := conf.Check(p.ImportPath, fset, files, info); err != nil {
			return nil, nil, err
		}
		for _, f := range files {
			name := fset.Position(f.Package).Filename
			if rel, err := filepath.Rel(root, name); err == nil {
				name = filepath.ToSlash(rel)
			}
			fs, tagged := checkFile(f, info)
			fs = waived(fset, f, fs)
			for _, fn := range tagged {
				hot = append(hot, name+" "+fn)
			}
			for _, x := range fs {
				found = append(found, fmt.Sprintf("%s:%d: %s: %s", name, fset.Position(x.pos).Line, x.fn, x.what))
			}
		}
	}
	sort.Strings(found)
	sort.Strings(hot)
	return found, hot, nil
}

// finding is one thing a hot function may not hold.
type finding struct {
	pos      token.Pos
	fn, what string
}

// like is a comment meant as the tag, spelt otherwise or not.
var like = regexp.MustCompile(`(?i)^//\s*(go:)?iskra\W*hot\s*$`)

// checkFile checks f's tagged functions and names them.
func checkFile(f *ast.File, info *types.Info) (found []finding, hot []string) {
	onFunc := map[*ast.Comment]bool{}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Doc == nil || fn.Body == nil {
			continue
		}
		tagged := false
		for _, c := range fn.Doc.List {
			if c.Text == tag {
				onFunc[c], tagged = true, true
			}
		}
		if tagged {
			hot = append(hot, name(fn))
			found = append(found, checkFunc(fn, info)...)
		}
	}
	for _, g := range f.Comments {
		for _, c := range g.List {
			switch {
			case c.Text == tag && !onFunc[c]:
				found = append(found, finding{c.Pos(), "-", "the tag is not in a function's doc comment"})
			case c.Text != tag && like.MatchString(c.Text):
				found = append(found, finding{c.Pos(), "-", "a misspelt tag, want " + tag})
			}
		}
	}
	return found, hot
}

// waived takes the waived findings out of f's, and adds a waiver without a
// reason or a finding.
func waived(fset *token.FileSet, f *ast.File, found []finding) []finding {
	for _, g := range f.Comments {
		for _, c := range g.List {
			why, ok := strings.CutPrefix(c.Text, waive)
			if !ok {
				continue
			}
			line := fset.Position(c.Pos()).Line
			n := len(found)
			found = slices.DeleteFunc(found, func(x finding) bool { return fset.Position(x.pos).Line == line })
			if len(found) == n {
				found = append(found, finding{c.Pos(), "-", "a waiver with nothing to waive"})
			} else if strings.TrimSpace(why) == "" {
				found = append(found, finding{c.Pos(), "-", "a waiver without a reason"})
			}
		}
	}
	return found
}

// name is fn's, with its receiver's type: "det.scan".
func name(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	t := ast.Unparen(fn.Recv.List[0].Type)
	if p, ok := t.(*ast.StarExpr); ok {
		t = ast.Unparen(p.X)
	}
	switch x := t.(type) { // generic
	case *ast.IndexExpr:
		t = x.X
	case *ast.IndexListExpr:
		t = x.X
	}
	return types.ExprString(t) + "." + fn.Name.Name
}

// checkFunc checks one function's body.
func checkFunc(fn *ast.FuncDecl, info *types.Info) (found []finding) {
	add := func(n ast.Node, what string) { found = append(found, finding{n.Pos(), fn.Name.Name, what}) }
	free := map[ast.Expr]bool{} // conversions the compiler does without a copy
	called := map[ast.Expr]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			add(n, "a closure")
		case *ast.DeferStmt:
			add(n, "defer")
		case *ast.GoStmt:
			add(n, "a go statement")
		case *ast.BinaryExpr:
			switch n.Op {
			case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
				free[ast.Unparen(n.X)], free[ast.Unparen(n.Y)] = true, true
			}
		case *ast.IndexExpr:
			if t := info.TypeOf(n.X); t != nil {
				if _, ok := t.Underlying().(*types.Map); ok {
					free[ast.Unparen(n.Index)] = true
				}
			}
		case *ast.CallExpr:
			if tv := info.Types[n.Fun]; tv.IsType() {
				if len(n.Args) == 1 && isString(tv.Type) && isBytes(info.TypeOf(n.Args[0])) && !free[n] {
					add(n, "string(b) copies")
				}
				return true
			}
			called[ast.Unparen(n.Fun)] = true
			if !static(n.Fun, info) {
				add(n, "a call of a func value")
			}
		case *ast.RangeStmt:
			if t := info.TypeOf(n.X); t != nil {
				if _, ok := t.Underlying().(*types.Signature); ok {
					add(n, "a range over a func")
				}
			}
		case *ast.SelectorExpr:
			s := info.Selections[n]
			if s == nil || s.Kind() == types.FieldVal {
				return true
			}
			// The method's own receiver: an interface's when s's type
			// only embeds it.
			recv := s.Obj().(*types.Func).Signature().Recv()
			switch {
			case recv != nil && types.IsInterface(recv.Type()) && called[n]:
				add(n, "a call through an interface ("+n.Sel.Name+")")
			case recv != nil && types.IsInterface(recv.Type()):
				add(n, "an interface's method as a value ("+n.Sel.Name+")")
			case s.Kind() == types.MethodVal && !called[n]:
				add(n, "a method value ("+n.Sel.Name+")")
			}
		}
		return true
	})
	return found
}

// static reports whether a call of fun is to a function known when it is
// compiled (an interface's method is the selector's own finding, a literal
// the closure's).
func static(fun ast.Expr, info *types.Info) bool {
	if info.Types[fun].IsBuiltin() {
		return true
	}
	isFunc := func(id *ast.Ident) bool {
		_, ok := info.Uses[id].(*types.Func)
		return ok
	}
	switch x := ast.Unparen(fun).(type) {
	case *ast.Ident:
		return isFunc(x)
	case *ast.SelectorExpr:
		return isFunc(x.Sel)
	case *ast.IndexExpr:
		return static(x.X, info)
	case *ast.IndexListExpr:
		return static(x.X, info)
	case *ast.FuncLit:
		return true
	}
	return false
}

func isString(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

func isBytes(t types.Type) bool {
	if t == nil {
		return false
	}
	s, ok := t.Underlying().(*types.Slice)
	if !ok {
		return false
	}
	b, ok := s.Elem().Underlying().(*types.Basic)
	return ok && (b.Kind() == types.Byte || b.Kind() == types.Rune)
}
