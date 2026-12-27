package iskra

import "strconv"

// Completion directives: cobra's bitmask, the last line of an answer (`:4`).
const (
	CompDefault    = 0 // the shell may complete files
	CompError      = 1
	CompNoSpace    = 2
	CompNoFileComp = 4
)

// Complete appends a shell's candidates for words, the line after the program's name with the word being typed
// last ("" for a new word), in cobra's `__complete` format: a line a candidate (`value<TAB>description`), then
// `:<directive>`. It walks the table as the parse would (the path by its words, a by-place command's Pick, its
// arguments by place) and binds nothing. The table's own values (sub-commands, flags, Enum) allocate nothing; a
// flag's or argument's Completer is called for its live values.
func Complete(b []byte, root *Cmd, words []string) []byte {
	var c Ctx
	c.Root, c.Path[0], c.Depth, c.Cmd, c.skip, c.skip2 = root, root, 1, root, -1, -1
	c.byPlace = root.Grammar == ByPlace
	last, all := "", words
	if len(words) > 0 {
		last, words = words[len(words)-1], words[:len(words)-1]
	}
	c.args = words
	var want *Flag // the flag the last word is the value of
	// the path: sub-commands by their words (GNU: a group's flags before them), or by a by-place command's Pick
	i := 0
	group := true // still choosing the command: the last word may name a sub-command
	for want == nil {
		cur := c.Cmd
		if cur.Pick != nil && c.byPlace {
			// the Pick reads the whole line, the word being typed too (a host command takes `add` with one word after
			// it); a command whose own word is the one typed is still being chosen
			sub, w := cur.Pick(all[i:])
			if sub < 0 || w < 0 || i+w >= len(words) {
				sub, w = cur.Pick(words[i:])
			}
			if sub < 0 && i < len(words) { // a sub-command by its name: one its Pick takes only whole (completion <shell>)
				for k, s := range cur.Subs {
					if s.Name == words[i] && s.Pick == nil {
						sub, w = k, 0
						break
					}
				}
			}
			if w >= 0 && i+w < len(words) {
				c.skip = i + w
			}
			group = sub < 0
			if sub >= 0 && sub < len(cur.Subs) && c.Depth < MaxDepth {
				c.enter1(cur.Subs[sub])
				if s := c.Cmd; s.Pick != nil && len(s.Subs) == 0 {
					if _, w := s.Pick(words[i:]); w >= 0 && i+w < len(words) && i+w != c.skip {
						c.skip2 = i + w
					}
				}
			}
			break
		}
		if len(cur.Subs) == 0 || c.Depth == MaxDepth {
			group = false
			break
		}
		i = c.at(i)
		if i >= len(words) {
			break
		}
		w := words[i]
		if !c.byPlace && len(w) > 1 && w[0] == '-' {
			if w == "--" {
				group = false
				break
			}
			i++
			if f, hasV := c.completeFlag(w); f != nil && f.takesValue() && !hasV {
				if i >= len(words) {
					want, group = f, false
				}
				i++
			}
			continue
		}
		var next *Cmd
		for _, s := range cur.Subs {
			if s.Name == w {
				next = s
				break
			}
		}
		if next == nil {
			group = false
			break
		}
		c.enter1(next)
		i++
	}
	c.from = i
	cur := c.Cmd
	// the command's words: flags (and the value each takes), positionals; what the last word is wanted as
	rest := false
	npos := 0
	if c.byPlace { // the arguments by place first, whatever they look like
		for npos < len(cur.Args) {
			if i = c.at(i); i >= len(words) {
				break
			}
			npos++
			i++
		}
	}
	for ; want == nil; i++ {
		if i = c.at(i); i >= len(words) {
			break
		}
		w := words[i]
		if !rest && !c.byPlace && w == "--" {
			rest = true
			continue
		}
		if !rest && len(w) > 1 && w[0] == '-' {
			if f, hasV := c.completeFlag(w); f != nil && f.takesValue() && !hasV {
				j := c.at(i + 1)
				if j >= len(words) {
					want = f
				}
				i = j
			}
			continue
		}
		if c.byPlace && w == "" {
			continue
		}
		npos++
	}
	dir := CompDefault
	switch {
	case want != nil:
		b, dir = c.values(b, want.Enum, want.Complete, "", last)
	case !rest && !c.byPlace && len(last) > 2 && last[0] == '-' && last[1] == '-' && hasEq(last):
		n := 0
		for last[n] != '=' {
			n++
		}
		dir = CompNoFileComp
		if f, _ := c.completeFlag(last[:n]); f != nil && f.takesValue() {
			b, dir = c.values(b, f.Enum, f.Complete, last[:n+1], last[n+1:])
		}
	case !rest && len(last) > 0 && last[0] == '-' && (!c.byPlace || npos >= len(cur.Args)):
		dir = CompNoFileComp
		if len(last) > 1 && last[1] != '-' { // "-x", "-xy": a short one or a bundle, complete as it is
			break
		}
		pre := ""
		if len(last) > 2 {
			pre = last[2:]
		}
		for d := c.Depth - 1; d >= 0; d-- {
			fl := c.Path[d].Flags
			for k := range fl {
				f := &fl[k]
				if f.Hidden || f.Refuse || d != c.Depth-1 && (c.byPlace || !f.Inherit) || !hasPrefix(f.Name, pre) {
					continue
				}
				b = append(b, "--"...)
				b = append(b, f.Name...)
				b = append(b, '\t')
				b = append(b, f.Help...)
				b = append(b, '\n')
			}
		}
	case group && len(cur.Subs) > 0:
		dir = CompNoFileComp
		for k, s := range cur.Subs {
			if s.Hidden || !hasPrefix(s.Name, last) || named(cur.Subs[:k], s.Name) {
				continue
			}
			b = append(b, s.Name...)
			b = append(b, '\t')
			b = append(b, s.Help...)
			b = append(b, '\n')
		}
	default:
		var a *Arg
		if npos < len(cur.Args) {
			a = &cur.Args[npos]
		} else if n := len(cur.Args); n > 0 && cur.Args[n-1].List != nil {
			a = &cur.Args[n-1]
		}
		if a != nil {
			b, dir = c.values(b, a.Enum, a.Complete, "", last)
		}
	}
	b = append(b, ':')
	b = strconv.AppendInt(b, int64(dir), 10)
	return append(b, '\n')
}

// values appends a value's candidates: its Enum's that start with prefix, else its Completer's, each after pre (a
// `--name=` the shell's word carries); with neither, the shell's files.
func (c *Ctx) values(b []byte, enum []string, comp Completer, pre, prefix string) ([]byte, int) {
	if len(enum) > 0 {
		for _, e := range enum {
			if hasPrefix(e, prefix) {
				b = append(b, pre...)
				b = append(b, e...)
				b = append(b, '\n')
			}
		}
		return b, CompNoFileComp
	}
	if comp == nil {
		return b, CompDefault
	}
	n := len(b)
	b, dir := comp(Partial{Cmd: c.Cmd, path: c.Path, depth: c.Depth, words: c.args, skip: c.skip, skip2: c.skip2, byPlace: c.byPlace}, b, prefix)
	if pre == "" || len(b) == n {
		return b, dir
	}
	var tmp [1024]byte // the candidates again, each after pre (more than this costs an allocation, never a cut)
	got := append(tmp[:0], b[n:]...)
	b = b[:n]
	for s := 0; s < len(got); {
		e := s
		for e < len(got) && got[e] != '\n' {
			e++
		}
		b = append(b, pre...)
		b = append(b, got[s:e]...)
		b = append(b, '\n')
		s = e + 1
	}
	return b, dir
}

// enter1 puts cmd on the path, for a reader that binds nothing (Complete).
func (c *Ctx) enter1(cmd *Cmd) {
	c.Path[c.Depth] = cmd
	c.Depth++
	c.Cmd = cmd
	c.byPlace = c.byPlace || cmd.Grammar == ByPlace
}

// named: a visible sub-command of that name is among subs (a by-place command's forms share a word: `host add`).
func named(subs []*Cmd, name string) bool {
	for _, s := range subs {
		if s.Name == name && !s.Hidden {
			return true
		}
	}
	return false
}

// Partial is the line a Completer completes: the command it stands at and the words before the one being typed.
// Passed by value: a completion's Ctx stays on the stack.
type Partial struct {
	Cmd     *Cmd
	path    [MaxDepth]*Cmd
	depth   int
	words   []string
	skip    int
	skip2   int
	byPlace bool
}

// Words are the words before the one being typed (after the program's name).
func (p Partial) Words() []string { return p.words }

// Value is what the partial line gave a flag of that long name, on the command or a group above it ("" none; the
// last when given twice), read as the parse reads the words: a flag's value is never taken for a flag, GNU's
// `--name=v`, `-n v`, `-nv` and a bundle count, and nothing after GNU's `--` is a flag.
func (p Partial) Value(name string) string {
	var want *Flag
	for d := p.depth - 1; d >= 0 && want == nil; d-- {
		fl := p.path[d].Flags
		for i := range fl {
			if fl[i].Name == name {
				want = &fl[i]
				break
			}
		}
	}
	if want == nil {
		return ""
	}
	v := ""
	words := p.words
	for i := 0; i < len(words); i++ {
		if i == p.skip || i == p.skip2 {
			continue
		}
		w := words[i]
		if len(w) < 2 || w[0] != '-' {
			continue
		}
		var f *Flag
		attached, has := "", false
		if p.byPlace {
			if fi := byPlaceFlag(p.Cmd, w); fi >= 0 {
				f = &p.Cmd.Flags[fi]
			}
		} else if w == "--" {
			break
		} else if w[1] == '-' {
			n := w[2:]
			for k := 0; k < len(n); k++ {
				if n[k] == '=' {
					n, attached, has = n[:k], n[k+1:], true
					break
				}
			}
			f = p.flag(n, 0)
		} else { // -abc: letters until one that takes a value, the rest its value
			for k := 1; k < len(w); k++ {
				if f = p.flag("", w[k]); f == nil || f.takesValue() {
					if f != nil && k+1 < len(w) {
						attached, has = w[k+1:], true
					}
					break
				}
			}
		}
		if f == nil || !f.takesValue() {
			continue
		}
		if !has {
			j := i + 1
			for j == p.skip || j == p.skip2 {
				j++
			}
			if j >= len(words) {
				break
			}
			attached, i = words[j], j
		}
		if f == want {
			v = attached
		}
	}
	return v
}

// flag is a flag of the path by its long name or its letter (any level: completion is forgiving).
func (p Partial) flag(name string, short byte) *Flag {
	for d := p.depth - 1; d >= 0; d-- {
		fl := p.path[d].Flags
		for i := range fl {
			if f := &fl[i]; name != "" && f.Name == name || short != 0 && f.Short == short {
				return f
			}
		}
	}
	return nil
}

func hasEq(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			return true
		}
	}
	return false
}

// completeFlag is the flag a word names (GNU: any flag on the path, completion is forgiving; ByPlace: the command's
// own, `--name` exactly), and whether the word carries its value (GNU's --k=v, or -kv).
func (c *Ctx) completeFlag(w string) (*Flag, bool) {
	if c.byPlace {
		if fi := byPlaceFlag(c.Cmd, w); fi >= 0 {
			return &c.Cmd.Flags[fi], false
		}
		return nil, false
	}
	if w[1] == '-' {
		name := w[2:]
		hasV := false
		for n := 0; n < len(name); n++ {
			if name[n] == '=' {
				name, hasV = name[:n], true
				break
			}
		}
		if d, fi := c.find(name, 0, true); fi >= 0 {
			return &c.Path[d].Flags[fi], hasV
		}
		return nil, false
	}
	for j := 1; j < len(w); j++ { // a bundle: the first letter that takes a value takes the rest
		d, fi := c.find("", w[j], true)
		if fi < 0 {
			return nil, false
		}
		f := &c.Path[d].Flags[fi]
		if f.takesValue() {
			return f, j+1 < len(w)
		}
		if j == len(w)-1 {
			return f, false
		}
	}
	return nil, false
}
