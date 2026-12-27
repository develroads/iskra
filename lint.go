package iskra

import (
	"strconv"
)

// Lint is what is wrong with a table, a line a problem ("app up: --host: no help"); nil when nothing. Each binary
// runs it in go test, so a table that fails it does not merge. It checks names, duplicates, bindings, a flag's and a
// command's help, declared effects, a GNU command that writes without --plan or --dry-run, the limits, examples
// (each parsed), and help no wider than 100 columns.
func Lint(root *Cmd) []string {
	var l linter
	l.root = root
	var c Ctx
	c.Root, c.Path[0], c.Depth, c.Cmd = root, root, 1, root
	l.cmd(&c)
	return l.out
}

type linter struct {
	root *Cmd
	out  []string
}

func (l *linter) add(c *Ctx, what string) {
	l.out = append(l.out, string(c.AppendPath(nil))+": "+what)
}

func nameOK(s string) bool {
	if s == "" || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
			return false
		}
	}
	return true
}

func lineOK(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '\t' || s[i] == '\n' || s[i] == '\r' {
			return false
		}
	}
	return true
}

// enumOK: each value one word a shell's completion can hand back (the stubs split at the tab, the lines at \n).
func enumOK(vs []string) bool {
	for _, v := range vs {
		if v == "" || !lineOK(v) {
			return false
		}
		for i := 0; i < len(v); i++ {
			if v[i] == ' ' {
				return false
			}
		}
	}
	return true
}

func (l *linter) cmd(c *Ctx) {
	cmd := c.Cmd
	g := c.grammar()
	if !nameOK(cmd.Name) {
		l.add(c, "the name is not [a-z0-9-]")
	}
	if cmd.Grammar > ByPlace {
		l.add(c, "a grammar that is not GNU or by place")
	}
	if g == ByPlace {
		for d := 0; d < c.Depth-1; d++ {
			for i := range c.Path[d].Flags {
				if f := &c.Path[d].Flags[i]; f.Inherit && !f.Hidden {
					l.add(c, "--"+f.Name+" is passed down to a by-place command, which reads its own flags only")
				}
			}
		}
	}
	if !cmd.Hidden && cmd.Help == "" {
		l.add(c, "no help")
	}
	if !lineOK(cmd.Help) {
		l.add(c, "help is one line")
	}
	if cmd.Run == nil && len(cmd.Subs) == 0 {
		l.add(c, "neither runs nor has sub-commands")
	}
	if cmd.Run != nil && cmd.Effect == Undeclared {
		l.add(c, "runs, and declares no effect (Read, Write, Destructive)")
	}
	if cmd.Effect > Destructive {
		l.add(c, "an effect that is not Read, Write or Destructive")
	}
	if g == GNU && cmd.Run != nil && cmd.Effect >= Write && !cmd.NoTool && !c.hasFlag("plan") && !c.hasFlag("dry-run") {
		l.add(c, "writes, and has neither --plan nor --dry-run") // a person's command (NoTool) is its own plan
	}
	if cmd.Output != "" && (cmd.Output[0] != '{' || cmd.Output[len(cmd.Output)-1] != '}') {
		l.add(c, "Output is not a JSON Schema object")
	}
	if cmd.Events != "" && (cmd.Events[0] != '{' || cmd.Events[len(cmd.Events)-1] != '}') {
		l.add(c, "Events is not a JSON Schema object")
	}
	if cmd.Events != "" && cmd.Output == "" {
		l.add(c, "streams Events, and declares no Output (the stream's last line)")
	}
	if cmd.Pick != nil {
		if g != ByPlace {
			l.add(c, "a Pick in the GNU grammar (the path comes first there)")
		}
		for _, s := range cmd.Subs {
			if len(s.Subs) > 0 {
				l.add(c, s.Name+": a picked command has no sub-commands")
			}
		}
		if len(cmd.Subs) == 0 && (len(cmd.Args) > 0 || c.Depth == 1) {
			l.add(c, "a picked leaf takes no Args and is no root")
		}
	}
	if len(cmd.Flags) > MaxFlags {
		l.add(c, "more than MaxFlags flags")
	}
	for i, s := range cmd.Subs { // a picked pair (one name, two forms) is one MCP tool at most: its name says which
		for _, o := range cmd.Subs[:i] {
			if s != nil && o != nil && s.Name == o.Name && s.Run != nil && o.Run != nil && !s.Hidden && !o.Hidden &&
				!s.NoTool && !o.NoTool {
				l.add(c, s.Name+": two commands of this name are both tools (NoTool on one)")
			}
		}
	}
	for i, s := range cmd.Subs {
		if s == nil {
			l.add(c, "a nil sub-command")
			continue
		}
		for _, t := range cmd.Subs[:i] {
			if t != nil && t.Name == s.Name && cmd.Pick == nil {
				l.add(c, s.Name+": two sub-commands of that name")
			}
		}
	}
	for i := range cmd.Flags {
		l.flag(c, i)
	}
	l.args(c)
	for i := range cmd.Examples {
		l.example(c, &cmd.Examples[i])
	}
	for _, e := range cmd.Exits {
		if !lineOK(e.Means) || e.Means == "" {
			l.add(c, "exit "+strconv.Itoa(e.Code)+": what it means, one line")
		}
	}
	if !cmd.Hidden {
		b := AppendHelp(nil, c)
		for i, n, at := 0, 0, 0; at <= len(b); at++ { // columns: runes a line
			if at == len(b) || b[at] == '\n' {
				if n > 100 {
					l.add(c, "help line "+strconv.Itoa(i+1)+" is "+strconv.Itoa(n)+" columns (100 at most)")
				}
				i, n = i+1, 0
			} else if b[at]&0xC0 != 0x80 {
				n++
			}
		}
	}
	if c.Depth == MaxDepth && len(cmd.Subs) > 0 {
		l.add(c, "deeper than MaxDepth")
		return
	}
	for _, s := range cmd.Subs {
		if s == nil {
			continue
		}
		c.Path[c.Depth] = s
		c.Depth++
		c.Cmd = s
		l.cmd(c)
		c.Depth--
		c.Cmd = cmd
	}
}

// grammar is the grammar of the command c stands at: ByPlace when a command on its path says so.
func (c *Ctx) grammar() Grammar {
	for d := 0; d < c.Depth; d++ {
		if c.Path[d].Grammar == ByPlace {
			return ByPlace
		}
	}
	return GNU
}

// hasFlag: the command has a flag of that name, its own or passed down.
func (c *Ctx) hasFlag(name string) bool {
	d, fi := c.find(name, 0, false)
	return d >= 0 && fi >= 0
}

func (l *linter) flag(c *Ctx, i int) {
	cmd := c.Cmd
	f := &cmd.Flags[i]
	g := c.grammar()
	at := func(what string) { l.add(c, "--"+f.Name+": "+what) }
	if !nameOK(f.Name) {
		at("the name is not [a-z0-9-]")
	}
	switch {
	case f.Role > RoleToken:
		at("a role iskra does not have")
	case f.Role == RoleToken && f.Str == nil:
		at("--plan-token's role binds a string")
	case f.Role != NoRole && f.Role != RoleToken && f.Bool == nil:
		at("a role of the ladder or the effects binds a bool")
	}
	for _, o := range cmd.Flags[:i] {
		if o.Name == f.Name {
			at("two flags of that name")
		}
		if f.Short != 0 && o.Short == f.Short {
			at("two flags of the letter " + string(f.Short))
		}
	}
	for d := 0; d < c.Depth-1; d++ {
		for _, o := range c.Path[d].Flags {
			if o.Inherit && o.Name == f.Name {
				at("a name a group passes down already")
			}
			if o.Inherit && f.Short != 0 && o.Short == f.Short {
				at("the letter " + string(f.Short) + " a group passes down already")
			}
		}
	}
	if f.Short != 0 && (g == ByPlace || !(f.Short >= 'a' && f.Short <= 'z' || f.Short >= 'A' && f.Short <= 'Z' || f.Short >= '0' && f.Short <= '9') || f.Short == 'h') {
		at("a short letter: GNU only, a letter or digit, not h (help's)")
	}
	if g == ByPlace && f.Inherit {
		at("Inherit is the GNU grammar's")
	}
	n := 0
	for _, bound := range []bool{f.Bool != nil, f.Str != nil, f.Int != nil, f.List != nil} {
		if bound {
			n++
		}
	}
	if n > 1 {
		at("bound more than once (Bool, Str, Int, List: one)")
	}
	if f.Switch && n > 0 {
		at("Switch is for a flag bound to nothing")
	}
	if !f.Hidden && !f.Refuse && f.Help == "" {
		at("no help")
	}
	if !lineOK(f.Help) || !lineOK(f.Why) {
		at("help and why are one line")
	}
	if f.Refuse && f.Why == "" {
		at("refused, and Why does not say why")
	}
	if !f.takesValue() {
		if len(f.Enum) > 0 || f.Min != 0 || f.Max != 0 || f.MaxLen != 0 || f.Check != nil || f.Value != "" || f.Complete != nil {
			at("takes no value, and has a value's checks")
		}
		if f.Default != "" && f.Default != "true" && f.Default != "false" {
			at("a switch's default is true or false")
		}
		if f.Need {
			at("a switch cannot be required")
		}
	}
	if f.List != nil {
		if cap(*f.List) == 0 {
			at("a List with no room (its capacity is the most values it takes)")
		}
		if f.Default != "" || f.Once {
			at("a List has no default and is not Once")
		}
	}
	if f.Int == nil && (f.Min != 0 || f.Max != 0) {
		at("Min and Max are an Int's")
	}
	if f.Min > f.Max {
		at("Min above Max")
	}
	if f.Int != nil && f.Default != "" {
		if _, ok := atoi(f.Default); !ok {
			at("the default is not a whole number")
		}
	}
	if !enumOK(f.Enum) {
		at("an Enum value that is empty or holds a space, a tab or a line break")
	}
	if len(f.Enum) > 0 && f.Complete != nil {
		at("Enum and a Completer: the Enum's values are the ones completed")
	}
	if f.Need && (f.Hidden || f.Refuse) {
		at("required, and hidden or refused")
	}
	// a default is a value the line could give: within MaxLen and passing Check (Min..Max are not checked: an Int's
	// default may be an out-of-range "not given": -1)
	if f.Str != nil && f.Default != "" {
		if f.MaxLen > 0 && len(f.Default) > f.MaxLen {
			at("the default is longer than MaxLen")
		}
		if f.Check != nil && !f.Check(f.Default) {
			at("the default fails Check")
		}
	}
	if len(f.Enum) > 0 && f.Default != "" {
		in := false
		for _, e := range f.Enum {
			in = in || e == f.Default
		}
		if !in {
			at("the default is not one of Enum")
		}
	}
}

func (l *linter) args(c *Ctx) {
	cmd := c.Cmd
	optional := false
	for i := range cmd.Args {
		a := &cmd.Args[i]
		at := func(what string) { l.add(c, "<"+a.Name+">: "+what) }
		if !nameOK(a.Name) {
			at("the name is not [a-z0-9-]")
		}
		if a.Help == "" {
			at("no help")
		}
		if !lineOK(a.Help) {
			at("help is one line")
		}
		if !enumOK(a.Enum) {
			at("an Enum value that is empty or holds a space, a tab or a line break")
		}
		if (a.Str != nil) == (a.List != nil) {
			at("bind one of Str and List")
		}
		if a.List != nil {
			if i != len(cmd.Args)-1 {
				at("a List argument is the last")
			}
			if cap(*a.List) == 0 {
				at("a List with no room")
			}
		}
		if !a.Optional && a.List == nil && optional {
			at("required after an optional one")
		}
		optional = optional || a.Optional
		if len(a.Enum) > 0 && a.Complete != nil {
			at("Enum and a Completer: the Enum's values are the ones completed")
		}
		if c.grammar() == ByPlace && (a.Optional || a.List != nil) {
			at("arguments are by place: required, one word each")
		}
		for j := range cmd.Flags {
			if cmd.Flags[j].Name == a.Name {
				at("an argument and a flag of one name (the JSON Schema's properties)")
			}
		}
	}
	if len(cmd.Args) > MaxPos {
		l.add(c, "more than MaxPos arguments")
	}
}

func (l *linter) example(c *Ctx, e *Example) {
	if !lineOK(e.Line) || !lineOK(e.Help) {
		l.add(c, "the example `"+e.Line+"`: its line and help are one line each")
	}
	var words []string // the line split at spaces, as a shell would split a plain one
	for i := 0; i < len(e.Line); {
		for i < len(e.Line) && e.Line[i] == ' ' {
			i++
		}
		j := i
		for j < len(e.Line) && e.Line[j] != ' ' {
			j++
		}
		if j > i {
			words = append(words, e.Line[i:j])
		}
		i = j
	}
	var p Ctx
	if code := Parse(l.root, words, &p); code != OK || p.Cmd != c.Cmd {
		why := "parses to another command"
		if code != OK {
			why = string(AppendError(nil, &p))
		}
		for len(why) > 0 && why[len(why)-1] == '\n' {
			why = why[:len(why)-1]
		}
		l.add(c, "the example `"+e.Line+"`: "+why)
	}
}
