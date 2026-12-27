package iskra

import "strconv"

// AppendLine appends the line Parse took, word by word as it was given, but for the flags drop says yes to and their
// values (of a bundle, `-yf`, the letters that are left). Each word is written after a 0 byte and its length, a word a
// Pick took out after a 1, so that two lines never read as the same unless they are, the dropped flags aside. It is for
// a program that binds a yes to what was asked: the values of flags bound to no variable are there, and their order.
func (c *Ctx) AppendLine(b []byte, drop func(*Flag) bool) []byte {
	args := c.args
	at := *c // the parse's place in the line: Depth is how much of the path has been named
	at.Depth = 1
	rest := false
	for i := 0; i < len(args); i++ {
		w := args[i]
		if i == c.skip || i == c.skip2 {
			b = appendWord(b, 1, w)
			continue
		}
		group := i < c.from
		byPlace := !group && c.byPlace
		for d := 0; d < at.Depth && !byPlace; d++ {
			byPlace = at.Path[d].Grammar == ByPlace
		}
		if rest || len(w) < 2 || w[0] != '-' || byPlace && group { // a command's name, an argument, an empty word
			if group && at.Depth < c.Depth {
				at.Depth++
			}
			b = appendWord(b, 0, w)
			continue
		}
		if !group {
			at.Depth = c.Depth
		}
		var f *Flag // the last one w names
		has := false
		switch {
		case byPlace:
			if fi := byPlaceFlag(c.Cmd, w); fi >= 0 {
				f = &c.Cmd.Flags[fi]
			}
		case w == "--":
			rest = true
		case w[1] == '-':
			name := w[2:]
			for n := 0; n < len(name); n++ {
				if name[n] == '=' {
					name, has = name[:n], true
					break
				}
			}
			if d, fi := at.find(name, 0, group); fi >= 0 {
				f = &at.Path[d].Flags[fi]
			}
		default:
			b, f, has = at.appendBundle(b, w, group, drop)
		}
		dropped := f != nil && drop(f)
		if !dropped && (byPlace || w[1] == '-') {
			b = appendWord(b, 0, w)
		}
		if f == nil || !f.takesValue() || has {
			continue
		}
		for i++; i == c.skip || i == c.skip2; i++ {
			b = appendWord(b, 1, args[i])
		}
		if i < len(args) && !dropped {
			b = appendWord(b, 0, args[i])
		}
	}
	return b
}

// appendBundle appends a word of letters without those that are dropped: with the last flag it names, and whether that
// one's value is in the word.
func (c *Ctx) appendBundle(b []byte, w string, group bool, drop func(*Flag) bool) ([]byte, *Flag, bool) {
	n := len(b)
	b = append(b, '-')
	var f *Flag
	for k := 1; k < len(w); k++ {
		d, fi := c.find("", w[k], group)
		if fi < 0 { // not in a line that was taken
			break
		}
		f = &c.Path[d].Flags[fi]
		kept := !drop(f)
		if kept {
			b = append(b, w[k])
		}
		if f.takesValue() {
			if kept {
				b = append(b, w[k+1:]...)
			}
			if k+1 < len(w) {
				return wordAt(b, n), f, true
			}
		}
	}
	return wordAt(b, n), f, false
}

// wordAt makes what b ends with, from n on, a word as appendWord writes it, or nothing where it is a dash alone.
func wordAt(b []byte, n int) []byte {
	end := len(b)
	if end == n+1 {
		return b[:n]
	}
	b = appendWord(b, 0, unsafeString(b[n:]))
	return b[:n+copy(b[n:], b[end:])]
}

func appendWord(b []byte, kind byte, w string) []byte {
	b = append(b, kind)
	b = strconv.AppendInt(b, int64(len(w)), 10)
	b = append(b, ':')
	return append(b, w...)
}
