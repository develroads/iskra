package agent

import (
	"strings"

	"github.com/develroads/iskra"
)

// A tool call's arguments as the command's words (the Server's line): its path, then each flag given, in the
// table's order (the command's own first, then what its groups pass down: the inputSchema's order), then the
// arguments, in their order. GNU: a flag `--name=value` (one word, whatever the value looks like), a true boolean
// `--name`, and the arguments after "--", so no value is ever read as a flag. ByPlace (whose words are read by place,
// with no "=" and no "--"): the arguments right after the path, then `--name` and its value as two words (the value
// always the next word). The parse that follows checks every value as a typed line's (enums, ranges, checks, rooms,
// what is required); here only the JSON types are.

// lineOf appends t's line for the arguments at args (none: no arguments) to line: the words, or why not (a sentence
// for the model).
func (s *Server) lineOf(line []string, msg []byte, args span, t *tool) ([]string, string) {
	var c iskra.Ctx
	if !iskra.Lookup(s.Root, t.words, &c) || c.Cmd != t.cmd {
		return line, "the tool's command is not in the table"
	}
	byPlace := placed(&c)
	line = append(line, t.words...)
	m, _ := object(msg, args)
	for k, _, ok := m.next(); ok; k, _, ok = m.next() {
		if !known(&c, string(msg[k.a+1:k.b-1])) {
			return line, "arguments: " + string(msg[k.a:k.b]) + " is no input of " + t.name + " (its inputSchema names them)"
		}
	}
	cmd := c.Cmd
	if byPlace { // the arguments by place, first
		var why string
		if line, why = appendArgs(line, msg, args, cmd, true); why != "" {
			return line, why
		}
	}
	var seen [iskra.MaxDepth * 8]string // names taken at a deeper level (a shallower flag of the same name is not the input)
	ns := 0
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if !input(&c, d, f) || shadowed(seen[:ns], f.Name) {
				continue
			}
			if ns < len(seen) {
				seen[ns] = f.Name
				ns++
			}
			v := field(msg, args, f.Name)
			if !v.ok() {
				continue
			}
			var why string
			if line, why = appendFlag(line, msg, v, f, byPlace); why != "" {
				return line, why
			}
		}
	}
	if !byPlace {
		var why string
		if line, why = appendArgs(line, msg, args, cmd, false); why != "" {
			return line, why
		}
	}
	return line, ""
}

func shadowed(seen []string, name string) bool {
	for _, n := range seen {
		if n == name {
			return true
		}
	}
	return false
}

// known says whether name is an input of c's command: a flag input takes, or an argument.
func known(c *iskra.Ctx, name string) bool {
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			if f := &fl[i]; f.Name == name && input(c, d, f) {
				return true
			}
		}
	}
	for i := range c.Cmd.Args {
		if c.Cmd.Args[i].Name == name {
			return true
		}
	}
	return false
}

// str is the string value at v, unescaped, or why not. By place (byPlace): never one starting with '-', since such a
// command's own code may scan every word of its line for a flag or a sub-command (a Pick, cloudflare's --backups).
func str(msg []byte, v span, name string, byPlace bool) (string, string) {
	if msg[v.a] != '"' {
		return "", name + ": a string"
	}
	w := string(unq(nil, msg, v))
	if strings.IndexByte(w, 0) >= 0 {
		return "", name + ": no NUL in a value"
	}
	if byPlace && len(w) > 0 && w[0] == '-' {
		return "", name + ": no value starting with - here"
	}
	return w, ""
}

func appendFlag(line []string, msg []byte, v span, f *iskra.Flag, byPlace bool) ([]string, string) {
	name := "--" + f.Name
	switch {
	case f.Bool != nil || f.Switch:
		switch {
		case string(msg[v.a:v.b]) == "true":
			return append(line, name), ""
		case string(msg[v.a:v.b]) == "false":
			if f.Bool == nil || f.Default != "true" {
				return line, "" // the default: not given
			}
			if byPlace {
				return line, f.Name + ": cannot be false here"
			}
			return append(line, name+"=false"), ""
		}
		return line, f.Name + ": a boolean"
	case f.Int != nil:
		n := msg[v.a:v.b]
		ok := len(n) > 0 && len(n) <= 20 && (n[0] == '-' || n[0] >= '0' && n[0] <= '9')
		for _, ch := range n {
			ok = ok && (ch == '-' || ch >= '0' && ch <= '9')
		}
		if !ok {
			return line, f.Name + ": an integer"
		}
		if byPlace {
			return append(line, name, string(n)), ""
		}
		return append(line, name+"="+string(n)), ""
	case f.List != nil:
		if msg[v.a] != '[' {
			return line, f.Name + ": an array of strings"
		}
		it := elems{b: msg, i: v.a + 1, e: v.b - 1}
		for e, ok := it.next(); ok; e, ok = it.next() {
			w, why := str(msg, e, f.Name+"'s items", byPlace)
			if why != "" {
				return line, why
			}
			if byPlace {
				line = append(line, name, w)
			} else {
				line = append(line, name+"="+w)
			}
		}
		return line, ""
	}
	w, why := str(msg, v, f.Name, byPlace)
	if why != "" {
		return line, why
	}
	if byPlace {
		return append(line, name, w), ""
	}
	return append(line, name+"="+w), ""
}

// appendArgs appends the command's arguments given at args, in their order: after "--" (GNU), by place (ByPlace).
func appendArgs(line []string, msg []byte, args span, cmd *iskra.Cmd, byPlace bool) ([]string, string) {
	dash := false
	missing := ""
	for i := range cmd.Args {
		a := &cmd.Args[i]
		v := field(msg, args, a.Name)
		if !v.ok() {
			if missing == "" {
				missing = a.Name
			}
			continue
		}
		if missing != "" {
			return line, a.Name + ": given without " + missing + " before it"
		}
		if !byPlace && !dash {
			line, dash = append(line, "--"), true
		}
		if a.List != nil {
			if msg[v.a] != '[' {
				return line, a.Name + ": an array of strings"
			}
			it := elems{b: msg, i: v.a + 1, e: v.b - 1}
			n := 0
			for e, ok := it.next(); ok; e, ok = it.next() {
				if n++; byPlace && n > 1 { // one word an argument, by place: a second would be read as a flag
					return line, a.Name + ": one item here"
				}
				w, why := str(msg, e, a.Name+"'s items", byPlace)
				if why != "" {
					return line, why
				}
				line = append(line, w)
			}
			continue
		}
		w, why := str(msg, v, a.Name, byPlace)
		if why != "" {
			return line, why
		}
		line = append(line, w)
	}
	return line, ""
}

// elems walks a validated array's elements in place.
type elems struct {
	b    []byte
	i, e int
}

func (a *elems) next() (span, bool) {
	i := ws(a.b, a.i)
	if i < a.e && a.b[i] == ',' {
		i = ws(a.b, i+1)
	}
	if i >= a.e {
		return span{}, false
	}
	j := jvalue(a.b, i, 0)
	a.i = j
	return span{i, j}, true
}

// placed: a command on c's path is iskra.ByPlace, and so are all below it.
func placed(c *iskra.Ctx) bool {
	for _, cmd := range c.Path[:c.Depth] {
		if cmd.Grammar == iskra.ByPlace {
			return true
		}
	}
	return false
}
