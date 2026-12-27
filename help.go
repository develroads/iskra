package iskra

import "strconv"

// AppendUsage appends the command's synopsis: its path, then its own Usage, or what the table says (a sub-command,
// the arguments, [flags]).
func AppendUsage(b []byte, c *Ctx) []byte {
	cmd := c.Cmd
	b = c.AppendPath(b)
	if cmd.Usage != "" {
		b = append(b, ' ')
		return append(b, cmd.Usage...)
	}
	if len(cmd.Subs) > 0 {
		if cmd.Run != nil {
			b = append(b, " [<command>]"...)
		} else {
			b = append(b, " <command>"...)
		}
	}
	for i := range cmd.Args {
		a := &cmd.Args[i]
		b = append(b, ' ')
		if a.Optional {
			b = append(b, '[')
		}
		b = append(b, '<')
		b = append(b, a.Name...)
		b = append(b, '>')
		if a.List != nil {
			b = append(b, "..."...)
		}
		if a.Optional {
			b = append(b, ']')
		}
	}
	if c.visibleFlags() {
		b = append(b, " [flags]"...)
	}
	return b
}

func (c *Ctx) visibleFlags() bool {
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			if !fl[i].Hidden && !fl[i].Refuse && (d == c.Depth-1 || fl[i].Inherit) {
				return true
			}
		}
	}
	return false
}

// placeholder appends a valued flag's placeholder: its Value, its Enum as <a|b>, or <n> for a number.
func placeholder(b []byte, f *Flag) []byte {
	switch {
	case f.Value != "":
		return append(b, f.Value...)
	case len(f.Enum) > 0:
		b = append(b, '<')
		for i, e := range f.Enum {
			if i > 0 {
				b = append(b, '|')
			}
			b = append(b, e...)
		}
		return append(b, '>')
	case f.Int != nil:
		return append(b, "<n>"...)
	}
	return append(b, "<value>"...)
}

// flagSpec appends "-f, --name <value>" (or "    --name <value>").
func flagSpec(b []byte, f *Flag) []byte {
	if f.Short != 0 {
		b = append(b, '-', f.Short, ',', ' ')
	} else {
		b = append(b, "    "...)
	}
	b = append(b, "--"...)
	b = append(b, f.Name...)
	if f.takesValue() {
		b = append(b, ' ')
		b = placeholder(b, f)
	}
	return b
}

func flagLine(b []byte, f *Flag, wd int) []byte {
	n := len(b)
	b = append(b, "  "...)
	b = flagSpec(b, f)
	b = pad(b, wd+4-(len(b)-n))
	b = append(b, f.Help...)
	if f.Default != "" && f.Bool == nil && !f.Secret {
		b = append(b, " (default "...)
		b = append(b, f.Default...)
		b = append(b, ')')
	}
	if f.Need {
		b = append(b, " (required)"...)
	}
	if f.List != nil {
		b = append(b, " (repeatable, at most "...)
		b = strconv.AppendInt(b, int64(cap(*f.List)), 10)
		b = append(b, ')')
	}
	return append(b, '\n')
}

func specLen(f *Flag) int {
	var tmp [128]byte
	return len(flagSpec(tmp[:0], f))
}

// AppendHelp appends the help of the command c stands at (after Parse, or Lookup): the line, the synopsis, the
// paragraphs, its commands, arguments, flags (its own, then those its groups pass down), examples and exit codes.
func AppendHelp(b []byte, c *Ctx) []byte {
	cmd := c.Cmd
	b = c.AppendPath(b)
	if cmd.Help != "" {
		b = append(b, ": "...)
		b = append(b, cmd.Help...)
	}
	b = append(b, "\n\nUsage: "...)
	b = AppendUsage(b, c)
	b = append(b, '\n')
	for _, l := range [2]string{cmd.Long, cmd.Term} {
		if l != "" {
			b = append(b, '\n')
			b = append(b, l...)
			if l[len(l)-1] != '\n' {
				b = append(b, '\n')
			}
		}
	}
	if len(cmd.Subs) > 0 {
		wd := 0
		for _, s := range cmd.Subs {
			if !s.Hidden && len(s.Name) > wd {
				wd = len(s.Name)
			}
		}
		if wd > 0 {
			b = append(b, "\nCommands:\n"...)
		}
		for k, s := range cmd.Subs {
			if s.Hidden {
				continue
			}
			if named(cmd.Subs[:k], s.Name) { // another form of one name (a by-place Pick's): its line under the first
				b = pad(b, wd+4)
				b = append(b, "or: "...)
			} else {
				b = append(b, "  "...)
				b = append(b, s.Name...)
				b = pad(b, wd-len(s.Name)+2)
			}
			b = append(b, s.Help...)
			b = append(b, '\n')
		}
	}
	if len(cmd.Args) > 0 {
		wd := 0
		for i := range cmd.Args {
			if n := len(cmd.Args[i].Name) + 2; n > wd {
				wd = n
			}
		}
		b = append(b, "\nArguments:\n"...)
		for i := range cmd.Args {
			a := &cmd.Args[i]
			b = append(b, "  <"...)
			b = append(b, a.Name...)
			b = append(b, '>')
			b = pad(b, wd-len(a.Name)-2+2)
			b = append(b, a.Help...)
			b = appendOneOf(b, a.Enum)
			b = append(b, '\n')
		}
	}
	wd := 0
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if !f.Hidden && !f.Refuse && (d == c.Depth-1 || f.Inherit) {
				if n := specLen(f); n > wd {
					wd = n
				}
			}
		}
	}
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		head := false
		for i := range fl {
			f := &fl[i]
			if f.Hidden || f.Refuse || d != c.Depth-1 && !f.Inherit {
				continue
			}
			if !head {
				head = true
				if d == c.Depth-1 {
					b = append(b, "\nFlags:\n"...)
				} else {
					b = append(b, "\nFlags of "...)
					for k := 0; k <= d; k++ {
						if k > 0 {
							b = append(b, ' ')
						}
						b = append(b, c.Path[k].Name...)
					}
					b = append(b, ":\n"...)
				}
			}
			b = flagLine(b, f, wd)
		}
	}
	if len(cmd.Examples) > 0 {
		b = append(b, "\nExamples:\n"...)
		for i := range cmd.Examples {
			e := &cmd.Examples[i]
			b = append(b, "  "...)
			b = append(b, c.Path[0].Name...)
			b = append(b, ' ')
			b = append(b, e.Line...)
			b = append(b, '\n')
			if e.Help != "" {
				b = append(b, "      "...)
				b = append(b, e.Help...)
				b = append(b, '\n')
			}
		}
	}
	if len(cmd.Exits) > 0 {
		b = append(b, "\nExit codes:\n"...)
		for _, e := range cmd.Exits {
			b = append(b, "  "...)
			b = strconv.AppendInt(b, int64(e.Code), 10)
			b = append(b, "  "...)
			b = append(b, e.Means...)
			b = append(b, '\n')
		}
	}
	return b
}

// appendOneOf appends " (one of a, b, c)" for a value with fixed values the help line does not show otherwise.
func appendOneOf(b []byte, enum []string) []byte {
	if len(enum) == 0 {
		return b
	}
	b = append(b, " (one of "...)
	for i, e := range enum {
		if i > 0 {
			b = append(b, ", "...)
		}
		b = append(b, e...)
	}
	return append(b, ')')
}
