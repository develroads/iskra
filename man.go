package iskra

import "strconv"

// The documents : the whole table as a man page and as Markdown, from the same data as the help.
// Both are byte-stable (no date, the table's order), so a golden file holds them and a release writes them.

// visit appends fn's text for every visible command, depth first in the table's order, with c standing at it.
func visit(b []byte, c *Ctx, fn func([]byte, *Ctx) []byte) []byte {
	cmd := c.Cmd
	if cmd.Hidden {
		return b
	}
	b = fn(b, c)
	if c.Depth == MaxDepth {
		return b
	}
	for k, s := range cmd.Subs {
		if named(cmd.Subs[:k], s.Name) && cmd.Pick == nil {
			continue
		}
		c.Path[c.Depth] = s
		c.Depth++
		c.Cmd = s
		c.byPlace = c.grammar() == ByPlace
		b = visit(b, c, fn)
		c.Depth--
		c.Cmd = cmd
		c.byPlace = c.grammar() == ByPlace
	}
	return b
}

func rootCtx(c *Ctx, root *Cmd) {
	c.Root, c.Path[0], c.Depth, c.Cmd = root, root, 1, root
	c.byPlace = root.Grammar == ByPlace
}

// AppendMarkdown appends the table as Markdown: a section a command, its line, synopsis, paragraphs, sub-commands,
// arguments, flags (a table), examples and exit codes. For docs, and for agents (a binary's llms.txt).
func AppendMarkdown(b []byte, root *Cmd) []byte {
	var c Ctx
	rootCtx(&c, root)
	return visit(b, &c, mdCmd)
}

// mdCmd appends one command's section.
func mdCmd(b []byte, c *Ctx) []byte {
	cmd := c.Cmd
	if c.Depth == 1 {
		b = put(b, "# ")
	} else {
		b = put(b, "\n## ")
	}
	b = c.AppendPath(b)
	b = put(b, "\n\n")
	if cmd.Help != "" {
		b = mdText(b, cmd.Help)
		b = put(b, "\n\n")
	}
	b = put(b, "```\n")
	b = AppendUsage(b, c)
	b = put(b, "\n```\n")
	for _, l := range [2]string{cmd.Long, cmd.Term} {
		if l != "" {
			b = append(b, '\n')
			b = mdText(b, l)
			if l[len(l)-1] != '\n' {
				b = append(b, '\n')
			}
		}
	}
	if len(cmd.Subs) > 0 {
		b = put(b, "\nCommands:\n\n")
		for k, s := range cmd.Subs {
			if s.Hidden || named(cmd.Subs[:k], s.Name) {
				continue
			}
			b = put(b, "- `")
			b = c.AppendPath(b)
			b = append(b, ' ')
			b = put(b, s.Name)
			b = put(b, "`: ")
			b = mdText(b, s.Help)
			b = append(b, '\n')
		}
	}
	if len(cmd.Args) > 0 {
		b = put(b, "\nArguments:\n\n")
		for i := range cmd.Args {
			a := &cmd.Args[i]
			b = put(b, "- `<")
			b = put(b, a.Name)
			if a.List != nil {
				b = put(b, "...")
			}
			b = put(b, ">`: ")
			b = mdText(b, a.Help)
			b = appendOneOf(b, a.Enum)
			if a.Optional {
				b = put(b, " (optional)")
			}
			b = append(b, '\n')
		}
	}
	head := false
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if f.Hidden || f.Refuse || d != c.Depth-1 && !f.Inherit {
				continue
			}
			if !head {
				head = true
				b = put(b, "\n| Flag | Value | What |\n|---|---|---|\n")
			}
			b = put(b, "| `")
			if f.Short != 0 {
				b = append(b, '-', f.Short, '`', ',', ' ', '`')
			}
			b = put(b, "--")
			b = put(b, f.Name)
			b = put(b, "` | ")
			if f.takesValue() {
				var tmp [128]byte
				b = append(b, '`')
				b = mdCell(b, unsafeString(placeholder(tmp[:0], f)))
				b = append(b, '`')
			}
			b = put(b, " | ")
			b = mdCell(b, f.Help)
			b = flagNotes(b, f, d != c.Depth-1)
			b = put(b, " |\n")
		}
	}
	if len(cmd.Examples) > 0 {
		b = put(b, "\nExamples:\n\n```\n")
		for i := range cmd.Examples {
			e := &cmd.Examples[i]
			if e.Help != "" {
				b = put(b, "# ")
				b = put(b, e.Help)
				b = append(b, '\n')
			}
			b = put(b, c.Path[0].Name)
			b = append(b, ' ')
			b = put(b, e.Line)
			b = append(b, '\n')
		}
		b = put(b, "```\n")
	}
	if len(cmd.Exits) > 0 {
		b = put(b, "\nExit codes:\n\n")
		for _, e := range cmd.Exits {
			b = put(b, "- ")
			b = strconv.AppendInt(b, int64(e.Code), 10)
			b = put(b, ": ")
			b = mdText(b, e.Means)
			b = append(b, '\n')
		}
	}
	return b
}

// flagNotes appends what help adds after a flag's line: its default, required, repeatable, passed down.
func flagNotes(b []byte, f *Flag, inherited bool) []byte {
	if f.Default != "" && f.Bool == nil && !f.Secret {
		b = put(b, " (default ")
		b = put(b, f.Default)
		b = append(b, ')')
	}
	if f.Need {
		b = put(b, " (required)")
	}
	if f.List != nil {
		b = put(b, " (repeatable, at most ")
		b = strconv.AppendInt(b, int64(cap(*f.List)), 10)
		b = append(b, ')')
	}
	if inherited {
		b = put(b, " (a group's)")
	}
	return b
}

// mdText appends s with Markdown's inline marks escaped (the table's words are plain text).
func mdText(b []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		switch ch := s[i]; ch {
		case '\\', '`', '*', '_', '[', ']', '<', '>', '|':
			b = append(b, '\\', ch)
		default:
			b = append(b, ch)
		}
	}
	return b
}

// mdCell appends s inside a table's cell or code span: only the cell's bar escaped.
func mdCell(b []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		if s[i] == '|' {
			b = append(b, '\\')
		}
		b = append(b, s[i])
	}
	return b
}

// AppendMan appends the table as a man page (roff, man(7) macros) in the given section ("1", "8"): NAME, SYNOPSIS,
// DESCRIPTION, then a subsection a command with its synopsis, flags, examples and exit codes.
func AppendMan(b []byte, root *Cmd, section string) []byte {
	var c Ctx
	rootCtx(&c, root)
	b = put(b, ".TH ")
	for i := 0; i < len(root.Name); i++ {
		ch := root.Name[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		b = append(b, ch)
	}
	b = append(b, ' ')
	b = put(b, section)
	b = put(b, " \"\" \"")
	b = put(b, root.Name)
	b = put(b, "\"\n.SH NAME\n")
	b = roff(b, root.Name)
	b = put(b, ` \- `)
	b = roff(b, root.Help)
	b = put(b, "\n.SH SYNOPSIS\n")
	b = roffLine(b, unsafeString(AppendUsage(nil, &c)))
	if root.Long != "" {
		b = put(b, ".SH DESCRIPTION\n")
		b = roffText(b, root.Long)
	}
	b = put(b, ".SH COMMANDS\n")
	return visit(b, &c, manCmd)
}

// manCmd appends one command's subsection (the root's: its arguments and flags).
func manCmd(b []byte, c *Ctx) []byte {
	cmd := c.Cmd
	if c.Depth > 1 {
		b = append(b, ".SS \""...)
		b = roff(b, unsafeString(c.AppendPath(nil)))
		b = append(b, "\"\n"...)
		if cmd.Help != "" {
			b = roffLine(b, cmd.Help)
		}
		b = put(b, ".PP\n")
		b = roffLine(b, unsafeString(AppendUsage(nil, c)))
		for _, l := range [2]string{cmd.Long, cmd.Term} {
			if l != "" {
				b = put(b, ".PP\n")
				b = roffText(b, l)
			}
		}
	} else if len(cmd.Flags) == 0 && len(cmd.Args) == 0 {
		return b
	}
	for i := range cmd.Args {
		a := &cmd.Args[i]
		b = put(b, ".TP\n.I <")
		b = roff(b, a.Name)
		b = put(b, ">\n")
		b = roffLine(b, unsafeString(appendOneOf(append([]byte(nil), a.Help...), a.Enum)))
	}
	for d := c.Depth - 1; d >= 0; d-- {
		fl := c.Path[d].Flags
		for i := range fl {
			f := &fl[i]
			if f.Hidden || f.Refuse || d != c.Depth-1 && !f.Inherit {
				continue
			}
			b = put(b, ".TP\n.B")
			if f.takesValue() {
				b = append(b, 'I')
			}
			b = append(b, " \""...)
			if f.Short != 0 {
				b = append(b, '\\', '-', f.Short, ',', ' ')
			}
			b = put(b, `\-\-`)
			b = roff(b, f.Name)
			if f.takesValue() {
				var tmp [128]byte
				b = append(b, " \" \""...)
				b = roff(b, unsafeString(placeholder(tmp[:0], f)))
			}
			b = append(b, "\"\n"...)
			b = roffLine(b, unsafeString(flagNotes(append([]byte(nil), f.Help...), f, d != c.Depth-1)))
		}
	}
	if len(cmd.Examples) > 0 {
		b = put(b, ".PP\nExamples:\n.RS\n.nf\n")
		for i := range cmd.Examples {
			e := &cmd.Examples[i]
			b = roffLine(b, unsafeString(append(append(append([]byte(nil), c.Path[0].Name...), ' '), e.Line...)))
			if e.Help != "" {
				b = roffLine(b, "    "+e.Help)
			}
		}
		b = put(b, ".fi\n.RE\n")
	}
	if len(cmd.Exits) > 0 {
		b = put(b, ".PP\nExit codes:\n")
		for _, e := range cmd.Exits {
			b = put(b, ".TP\n")
			b = strconv.AppendInt(b, int64(e.Code), 10)
			b = append(b, '\n')
			b = roffLine(b, e.Means)
		}
	}
	return b
}

// roff appends s escaped for roff text: the backslash and the hyphen (a minus sign in a flag).
func roff(b []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		switch ch := s[i]; ch {
		case '\\':
			b = append(b, '\\', 'e')
		case '-':
			b = append(b, '\\', '-')
		case '"':
			b = append(b, '\\', '(', 'd', 'q')
		default:
			b = append(b, ch)
		}
	}
	return b
}

// roffLine appends one line of text: a leading '.' or '\” made literal (it would be a request).
func roffLine(b []byte, s string) []byte {
	if len(s) > 0 && (s[0] == '.' || s[0] == '\'') {
		b = append(b, '\\', '&')
	}
	b = roff(b, s)
	return append(b, '\n')
}

// roffText appends paragraphs: a line each, an empty line a new paragraph.
func roffText(b []byte, s string) []byte {
	for len(s) > 0 {
		n := 0
		for n < len(s) && s[n] != '\n' {
			n++
		}
		if n == 0 {
			b = put(b, ".PP\n")
		} else {
			b = roffLine(b, s[:n])
		}
		if n < len(s) {
			n++
		}
		s = s[n:]
	}
	return b
}

// put appends s: one call, not the inlined growth check at each of the documents' many appends (a smaller binary).
//
//go:noinline
func put(b []byte, s string) []byte { return append(b, s...) }
