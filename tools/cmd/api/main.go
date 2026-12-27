// api writes the exported API of the packages named as text, a line an
// identifier, sorted, as Go's own api/*.txt hold the standard library's: the
// type of every constant with its value, variable, function, type, exported
// field (with its place among them, for literals without keys, and its tag)
// and method, promoted ones included, and the same of the unexported and
// internal types that these lead to. It is what a caller can compile against,
// so a line changed or gone is a change a release must not make.
//
// The list is one for every platform: it is read as linux (amd64, arm64), darwin and windows,
// and an identifier one of them has and another has not (or has otherwise) is
// refused, whatever files each is built from.
//
// With -docs it also holds the exported documentation to stand by itself: no
// reference to how the repository is worked on (its folders, tests, plans
// and their steps), which a user of the module has not at hand.
//
//	api -C <module> -list <file> [-update] [-docs]
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/build"
	"go/doc"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func main() {
	dir := flag.String("C", ".", "the module's directory")
	list := flag.String("list", "", "the file that holds the API")
	update := flag.Bool("update", false, "write the file")
	docs := flag.Bool("docs", false, "refuse exported documentation that cites the repository's papers")
	flag.Parse()
	if err := run(*dir, *list, *update, *docs); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

// platforms are the targets the API must be one and the same on.
var platforms = []string{"linux/amd64", "linux/arm64", "darwin/arm64", "windows/amd64"}

func run(dir, list string, update, docs bool) error {
	if err := os.Chdir(dir); err != nil {
		return err
	}
	mod, err := exec.Command("go", "list", "-m").Output()
	if err != nil {
		return fmt.Errorf("go list: %w", err)
	}
	var lines []string
	for i, target := range platforms {
		got, err := read(strings.TrimSpace(string(mod)), target, docs && i == 0)
		if err != nil {
			return fmt.Errorf("%s: %w", target, err)
		}
		if i == 0 {
			lines = got
		} else if d := diff(lines, got); d != "" {
			return fmt.Errorf("the exported API differs by platform (- %s's, + %s's)\n%s", platforms[0], target, d)
		}
	}
	got := strings.Join(lines, "\n") + "\n"
	if update {
		return os.WriteFile(list, []byte(header+got), 0o644)
	}
	b, err := os.ReadFile(list)
	if err != nil {
		return err
	}
	want := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	want = slices.DeleteFunc(want, func(l string) bool { return strings.HasPrefix(l, "#") })
	if d := diff(want, lines); d != "" {
		return fmt.Errorf("the exported API is not %s's (- there, + now); if the change is meant: scripts/api -update\n%s", list, d)
	}
	fmt.Printf("api: %d lines, as %s, the same on %s\n", len(lines), list, strings.Join(platforms, ", "))
	return nil
}

// read lists the exported API of the module mod (the current directory) as target (GOOS/GOARCH) builds it.
func read(mod, target string, docs bool) ([]string, error) {
	goos, arch, _ := strings.Cut(target, "/")
	build.Default.GOOS, build.Default.GOARCH, build.Default.CgoEnabled = goos, arch, false
	l := lister{mod: mod, dirs: map[string]string{}, hidden: map[*types.TypeName]bool{}}
	// The directories themselves, not go list's packages: those leave out one
	// whose every file is another platform's.
	if err := l.walk(); err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil)
	var bad []string
	for path := range l.dirs {
		if internal(path) {
			continue
		}
		pkg, err := imp.Import(path)
		if err != nil {
			return nil, err
		}
		if pkg.Name() != "main" { // a program is run, and imported by nobody
			l.pkg(pkg)
		}
		if docs {
			b, err := docRefs(fset, path, l.dirs[path])
			if err != nil {
				return nil, err
			}
			bad = append(bad, b...)
		}
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("exported documentation cites the repository's papers; say the fact itself:\n%s", strings.Join(bad, "\n"))
	}
	slices.Sort(l.lines)
	return l.lines, nil
}

// header opens the list.
const header = `# The exported API of the module, one line an identifier: written by scripts/api -update, held by moon run check.
# After v1.0.0 lines are added, not changed or removed, with one exception. The values of the Error constants are here
# so that a change of one is deliberate, and are no promise to callers, who compare with the constants (the
# documentation of each Error type says so): such a value may change, with a line in the changelog.
`

// diff lists the lines of want that got has not (-) and the reverse (+).
func diff(want, got []string) string {
	var b strings.Builder
	for _, l := range want {
		if !slices.Contains(got, l) {
			fmt.Fprintln(&b, "-", l)
		}
	}
	for _, l := range got {
		if !slices.Contains(want, l) {
			fmt.Fprintln(&b, "+", l)
		}
	}
	return b.String()
}

// internal reports whether path is a package other modules cannot import.
func internal(path string) bool { return slices.Contains(strings.Split(path, "/"), "internal") }

// A lister gathers the lines.
type lister struct {
	mod    string // the module's path
	lines  []string
	dirs   map[string]string        // the module's packages
	hidden map[*types.TypeName]bool // unexported and internal types listed because the API leads to them
}

// walk fills dirs: the module's directories with a Go file that is not a
// test's, as the go command walks them.
func (l *lister) walk() error {
	return filepath.WalkDir(".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		n, dir := e.Name(), filepath.Dir(p)
		if e.IsDir() {
			if p == "." {
				return nil
			}
			_, err := os.Stat(filepath.Join(p, "go.mod"))
			if err == nil || n[0] == '.' || n[0] == '_' || n == "testdata" || n == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") && n[0] != '.' && n[0] != '_' {
			l.dirs[pathpkg.Join(l.mod, filepath.ToSlash(dir))] = dir
		}
		return nil
	})
}

// qual writes a package in a type: of the module by its path in it (the root
// by its name), any other by its whole path, so that no two are written alike.
func (l *lister) qual(p *types.Package) string {
	if rel, ok := strings.CutPrefix(p.Path(), l.mod+"/"); ok {
		return rel
	}
	if p.Path() == l.mod {
		return p.Name()
	}
	return p.Path()
}

func (l *lister) add(p *types.Package, format string, a ...any) {
	l.lines = append(l.lines, "pkg "+p.Path()+", "+fmt.Sprintf(format, a...))
}

// pkg adds p's lines.
func (l *lister) pkg(p *types.Package) {
	l.add(p, "package %s", p.Name())
	scope := p.Scope()
	for _, name := range scope.Names() {
		o := scope.Lookup(name)
		if !o.Exported() {
			continue
		}
		typ := types.TypeString(o.Type(), l.qual)
		switch o := o.(type) {
		case *types.Const:
			l.add(p, "const %s %s = %s", name, typ, o.Val().ExactString())
			l.reach(o.Type())
		case *types.Var:
			l.add(p, "var %s %s", name, typ)
			l.reach(o.Type())
		case *types.Func:
			l.add(p, "func %s%s", name, strings.TrimPrefix(typ, "func"))
			l.reach(o.Type())
		case *types.TypeName:
			l.typ(o)
		}
	}
}

// reach adds the lines of the module's types that t leads to and that no
// package lists as its own: a caller has their exported fields and methods.
func (l *lister) reach(t types.Type) {
	switch t := t.(type) {
	case *types.Alias:
		l.reach(types.Unalias(t))
	case *types.Named:
		for a := range t.TypeArgs().Types() {
			l.reach(a)
		}
		o := t.Origin().Obj()
		if o.Pkg() == nil || l.dirs[o.Pkg().Path()] == "" || l.listed(o) || l.hidden[o] {
			return
		}
		l.hidden[o] = true
		l.typ(o)
	case *types.TypeParam:
		l.reach(t.Constraint())
	case *types.Pointer:
		l.reach(t.Elem())
	case *types.Slice:
		l.reach(t.Elem())
	case *types.Array:
		l.reach(t.Elem())
	case *types.Chan:
		l.reach(t.Elem())
	case *types.Map:
		l.reach(t.Key())
		l.reach(t.Elem())
	case *types.Signature:
		for v := range t.Params().Variables() {
			l.reach(v.Type())
		}
		for v := range t.Results().Variables() {
			l.reach(v.Type())
		}
		for p := range t.TypeParams().TypeParams() {
			l.reach(p)
		}
	case *types.Struct:
		for f := range t.Fields() {
			l.reach(f.Type())
		}
	case *types.Interface:
		for m := range t.Methods() {
			l.reach(m.Type())
		}
		for e := range t.EmbeddedTypes() {
			l.reach(e)
		}
	case *types.Union:
		for e := range t.Terms() {
			l.reach(e.Type())
		}
	}
}

// listed reports whether o is a type that its package lists: exported, of a
// package others can import.
func (l *lister) listed(o *types.TypeName) bool { return o.Exported() && !internal(o.Pkg().Path()) }

// typ adds a type's lines.
func (l *lister) typ(o *types.TypeName) {
	name, t, p := o.Name(), o.Type(), o.Pkg()
	if o.IsAlias() {
		l.add(p, "type %s = %s", name, types.TypeString(types.Unalias(t), l.qual))
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		hidden := ""
		for f := range u.Fields() {
			if !f.Exported() {
				hidden = ", with unexported fields"
			}
		}
		if !types.Comparable(t) {
			hidden += ", not comparable"
		}
		l.add(p, "type %s struct%s", name, hidden)
		n := 0
		for i := range u.NumFields() {
			f, tag := u.Field(i), ""
			if u.Tag(i) != "" {
				tag = fmt.Sprintf(" %q", u.Tag(i))
			}
			if f.Embedded() {
				l.promoted(o, f, map[types.Type]bool{})
			}
			if !f.Exported() {
				continue
			}
			n++
			typ := types.TypeString(f.Type(), l.qual)
			if f.Embedded() {
				l.add(p, "type %s struct, field %d, embedded %s%s", name, n, typ, tag)
			} else {
				l.add(p, "type %s struct, field %d, %s %s%s", name, n, f.Name(), typ, tag)
			}
			l.reach(f.Type())
		}
	default:
		l.add(p, "type %s %s", name, types.TypeString(u, l.qual))
		l.reach(u)
	}
	if types.IsInterface(t) {
		return // its methods are in its line
	}
	value := types.NewMethodSet(t)
	all := types.NewMethodSet(types.NewPointer(t))
	for m := range all.Methods() {
		if !m.Obj().Exported() {
			continue
		}
		recv := "*" + name
		if value.Lookup(m.Obj().Pkg(), m.Obj().Name()) != nil {
			recv = name
		}
		l.add(p, "method (%s) %s%s", recv, m.Obj().Name(), strings.TrimPrefix(types.TypeString(m.Type(), l.qual), "func"))
		l.reach(m.Type())
	}
}

// promoted adds the exported fields that o's struct has through f, an
// embedded one whose type no package lists.
func (l *lister) promoted(o *types.TypeName, f *types.Var, seen map[types.Type]bool) {
	t := types.Unalias(f.Type())
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || l.listed(n.Obj()) || seen[t] {
		return
	}
	seen[t] = true
	u, ok := t.Underlying().(*types.Struct)
	if !ok {
		return
	}
	for g := range u.Fields() {
		if g.Embedded() {
			l.promoted(o, g, seen)
		}
		if !g.Exported() {
			continue
		}
		if got, _, _ := types.LookupFieldOrMethod(o.Type(), true, o.Pkg(), g.Name()); got == g { // not shadowed
			l.add(o.Pkg(), "type %s struct, promoted %s %s", o.Name(), g.Name(), types.TypeString(g.Type(), l.qual))
			l.reach(g.Type())
		}
	}
}

// papers matches a reference to the repository's own documents and tests, to
// a plan's section, step, gate or question by its number, or to a package or command that its user cannot reach.
var papers = regexp.MustCompile(`§|(?i:\bspec\s+([0-9]{3}|section))|\b(docs|internal|scripts|cmd)/|\btools/(cmd|compare)\b|(?i:\bthe owner\b)|\(owner\b|\bQ[0-9]+\b|\b(TK|CG)[0-9]+\b|(?i:\bthe research\b)|\bCONTRIBUTING\.md\b|\b(Test|Fuzz|Benchmark)[A-Z]`)

// docRefs returns the lines of the package's exported documentation, as go
// doc shows it, that papers matches.
func docRefs(fset *token.FileSet, path, dir string) ([]string, error) {
	bp, err := build.Default.ImportDir(dir, 0)
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, f := range bp.GoFiles {
		a, err := parser.ParseFile(fset, dir+"/"+f, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		files = append(files, a)
	}
	p, err := doc.NewFromFiles(fset, files, path)
	if err != nil {
		return nil, err
	}
	var bad []string
	check := func(what, text string) {
		for l := range strings.Lines(text) {
			if papers.MatchString(l) {
				bad = append(bad, path+" "+what+": "+strings.TrimSpace(l))
			}
		}
	}
	// decl checks a declaration's doc and the comments inside it, on fields
	// and constants.
	decl := func(what, text string, d *ast.GenDecl) {
		check(what, text)
		if d == nil {
			return
		}
		ast.Inspect(d, func(n ast.Node) bool {
			if c, ok := n.(*ast.CommentGroup); ok && c != d.Doc {
				check(what, c.Text())
			}
			return true
		})
	}
	values := func(vs []*doc.Value) {
		for _, v := range vs {
			decl(strings.Join(v.Names, ","), v.Doc, v.Decl)
		}
	}
	funcs := func(fs []*doc.Func) {
		for _, f := range fs {
			check(f.Name, f.Doc)
		}
	}
	check("package", p.Doc)
	values(p.Consts)
	values(p.Vars)
	funcs(p.Funcs)
	for _, t := range p.Types {
		decl(t.Name, t.Doc, t.Decl)
		values(t.Consts)
		values(t.Vars)
		funcs(t.Funcs)
		funcs(t.Methods)
	}
	return bad, nil
}
