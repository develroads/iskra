package iskra

import (
	"strconv"
	"unicode/utf8"
)

var codeText = [...]string{
	NoCommand:      "a command is needed",
	UnknownCommand: "no such command",
	UnknownFlag:    "no such flag",
	NoValue:        "needs a value",
	BadValue:       "refused",
	Refused:        "refused",
	Repeated:       "given twice",
	TooMany:        "too many",
	MissingFlag:    "is needed",
	MissingArg:     "is needed",
	BadArg:         "refused",
	ExtraArg:       "an argument the command does not take",
}

var codeName = [...]string{
	OK:             "ok",
	Help:           "usage.help",
	NoCommand:      "usage.no_command",
	UnknownCommand: "usage.unknown_command",
	UnknownFlag:    "usage.unknown_flag",
	NoValue:        "usage.no_value",
	BadValue:       "usage.bad_value",
	Refused:        "usage.refused",
	Repeated:       "usage.repeated",
	TooMany:        "usage.too_many",
	MissingFlag:    "usage.missing_flag",
	MissingArg:     "usage.missing_arg",
	BadArg:         "usage.bad_arg",
	ExtraArg:       "usage.extra_arg",
}

// Name is the code's stable name ("usage.unknown_flag"): the JSON error's code.
func (code Code) Name() string {
	if int(code) < len(codeName) {
		return codeName[code]
	}
	return "usage"
}

// AppendPath appends the command's path ("app host add").
func (c *Ctx) AppendPath(b []byte) []byte {
	for d := 0; d < c.Depth; d++ {
		if d > 0 {
			b = append(b, ' ')
		}
		b = append(b, c.Path[d].Name...)
	}
	return b
}

// appendSafe appends s with what moves a terminal or is not seen (moves), and every byte that is not UTF-8 (a lone 0x9b is CSI to a console
// not in UTF-8), as '?': a word of the line cannot move the cursor or retitle the window when an error repeats it.
func appendSafe(b []byte, s string) []byte {
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n == 1, moves(s, i, r):
			b = instead(b, s, i, r)
		default:
			b = append(b, s[i:i+n]...)
		}
		i += n
	}
	return b
}

func (c *Ctx) appendAt(b []byte) []byte {
	e := &c.Err
	if e.Short {
		b = append(b, '-')
	}
	return appendSafe(b, e.At)
}

// message appends the error's first line, without the path.
func (c *Ctx) message(b []byte) []byte {
	e := &c.Err
	switch e.Code {
	case NoCommand:
		return append(b, codeText[NoCommand]...)
	case UnknownCommand, UnknownFlag, TooMany, ExtraArg:
		b = append(b, codeText[e.Code]...)
		b = append(b, ": "...)
		return c.appendAt(b)
	case NoValue, Repeated:
		b = c.appendAt(b)
		b = append(b, ' ')
		return append(b, codeText[e.Code]...)
	case BadValue:
		b = c.appendAt(b)
		if e.Flag != nil && e.Flag.Secret { // a secret is never repeated
			return append(b, ": refused (a secret: not shown)"...)
		}
		b = append(b, ": refused: "...)
		return appendSafe(b, e.V)
	case Refused:
		if e.Flag != nil && e.Flag.Why != "" {
			return append(b, e.Flag.Why...)
		}
		b = c.appendAt(b)
		return append(b, ": refused"...)
	case MissingFlag:
		b = append(b, "--"...)
		b = append(b, e.Flag.Name...)
		return append(b, " is needed"...)
	case MissingArg:
		b = append(b, '<')
		b = append(b, e.Arg.Name...)
		return append(b, "> is needed"...)
	case BadArg:
		b = append(b, '<')
		b = append(b, e.Arg.Name...)
		b = append(b, ">: refused: "...)
		return appendSafe(b, e.V)
	}
	return append(b, "refused"...)
}

// want appends what a refused value should have been ("" none): the flag's or arg's Why, else what its checks say.
func (c *Ctx) want(b []byte) []byte {
	e := &c.Err
	if e.Arg != nil && (e.Code == BadArg || e.Code == MissingArg) {
		switch {
		case e.Arg.Why != "":
			return append(b, e.Arg.Why...)
		case len(e.Arg.Enum) > 0:
			return appendEnumWords(b, e.Arg.Enum)
		}
		return append(b, e.Arg.Help...)
	}
	f := e.Flag
	if e.Code == TooMany {
		var l *[]string
		if f != nil {
			l = f.List
		} else if e.Arg != nil {
			l = e.Arg.List
		}
		if l == nil {
			return b
		}
		b = append(b, "at most "...)
		b = strconv.AppendInt(b, int64(cap(*l)), 10)
		return append(b, " of them"...)
	}
	if f == nil || e.Code == Refused {
		return b
	}
	if e.Code == NoValue || e.Code == BadValue || e.Code == MissingFlag {
		if f.Why != "" {
			return append(b, f.Why...)
		}
		switch {
		case f.Bool != nil:
			b = append(b, "true or false"...)
		case len(f.Enum) > 0:
			b = appendEnumWords(b, f.Enum)
		case f.Int != nil && (f.Min != 0 || f.Max != 0):
			b = append(b, "a whole number from "...)
			b = strconv.AppendInt(b, f.Min, 10)
			b = append(b, " to "...)
			b = strconv.AppendInt(b, f.Max, 10)
		case f.Int != nil:
			b = append(b, "a whole number"...)
		case f.MaxLen > 0:
			b = append(b, "at most "...)
			b = strconv.AppendInt(b, int64(f.MaxLen), 10)
			b = append(b, " bytes"...)
		case f.Value != "":
			b = append(b, f.Value...)
		}
		return b
	}
	return b
}

func appendEnumWords(b []byte, enum []string) []byte {
	b = append(b, "one of "...)
	for i, v := range enum {
		if i > 0 {
			b = append(b, ", "...)
		}
		b = append(b, v...)
	}
	return b
}

// Near is the word of a list nearest to word, as "did you mean" names one: at most 2 letters put in, left out or
// changed, and fewer than word has; of two as near the first. It is "" where none is, where word is itself in the list,
// and for a word of more than 31 letters.
func Near(word string, of []string) string {
	best, bd := "", 3
	for _, v := range of {
		d := dist(word, v)
		if d == 0 {
			return ""
		}
		if d < bd && d < utf8.RuneCountInString(word) {
			best, bd = v, d
		}
	}
	return best
}

// near is what a refused word was most likely meant to be, "" none: the visible name nearest it, or of a value the
// nearest of its Enum. True: a flag's name.
func (c *Ctx) near() (string, bool) {
	e := &c.Err
	best, bd := "", 3
	switch e.Code {
	case BadArg, BadValue:
		if e.Arg != nil {
			return Near(e.V, e.Arg.Enum), false
		}
		if e.Flag != nil && !e.Flag.Secret {
			return Near(e.V, e.Flag.Enum), false
		}
	case UnknownCommand:
		for _, s := range c.Cmd.Subs {
			if d := dist(e.At, s.Name); !s.Hidden && d > 0 && d < bd && d < utf8.RuneCountInString(e.At) { // 0: a word a by-place Pick refused whole
				best, bd = s.Name, d
			}
		}
		return best, false
	case UnknownFlag:
		if e.Flag != nil { // named after one dash
			return e.Flag.Name, true
		}
		if e.Short {
			return "", true
		}
		name := e.At
		for len(name) > 0 && name[0] == '-' {
			name = name[1:]
		}
		for d := c.Depth - 1; d >= 0; d-- {
			fl := c.Path[d].Flags
			for i := range fl {
				f := &fl[i]
				if f.Hidden || f.Refuse || d != c.Depth-1 && !f.Inherit {
					continue
				}
				if k := dist(name, f.Name); k > 0 && k < bd && k < utf8.RuneCountInString(name) {
					best, bd = f.Name, k
				}
			}
		}
		return best, true
	}
	return "", false
}

// asksJSON says whether a refused line asks for JSON: what the parse saw of it, and then what the words from its stop
// on say. They are read as the parse reads words (a flag's value is no flag, nor is a word after GNU's `--`), but for
// what is refused: that takes no value along, and hides no letter behind it. The flag may be of a command named after
// it. The last one holds.
func (c *Ctx) asksJSON() bool {
	p := Partial{Cmd: c.Cmd, path: c.Path, depth: c.Depth, words: c.args, skip: c.skip, skip2: c.skip2, byPlace: c.byPlace}
	whole := p
	whole.json(c.stop, nil, false)
	return p.json(c.stop, &whole, c.Has(RoleJSON))
}

// json walks the words from stop on, putting the commands they name on p's path; on is what holds before them. A flag
// p's path does not have is looked for on whole's, the path at the line's end.
func (p *Partial) json(stop int, whole *Partial, on bool) bool {
	for i := stop; i < len(p.words); i++ {
		w := p.words[i]
		if i == p.skip || i == p.skip2 {
			continue
		}
		if len(w) < 2 || w[0] != '-' {
			for k := 0; k < len(p.Cmd.Subs) && p.depth < MaxDepth; k++ {
				if s := p.Cmd.Subs[k]; s.Name == w {
					p.Cmd, p.path[p.depth] = s, s
					p.depth++
					break
				}
			}
			continue
		}
		if w == "--" && !p.byPlace {
			break
		}
		name, v, has := w[1:], "", false
		if w[1] == '-' {
			name = w[2:]
		}
		for n := 0; n < len(name) && !p.byPlace; n++ {
			if name[n] == '=' {
				name, v, has = name[:n], name[n+1:], true
				break
			}
		}
		f := p.read(name, 0, whole)                                            // the flag that may take the next word
		if w[1] != '-' && (len(name) == 1 || f == nil || f.Role != RoleJSON) { // letters: of the names only -json counts
			f = nil
			for k := 1; k < len(w) && !p.byPlace; k++ {
				if f = p.read("", w[k], whole); f == nil {
					continue
				}
				if f.takesValue() {
					has = k+1 < len(w)
					break
				}
				on = on || f.Role == RoleJSON
			}
		}
		switch {
		case f == nil:
		case !f.takesValue():
			if f.Role == RoleJSON {
				on = v != "false"
			}
		case !has && i != stop && !f.Refuse:
			for i++; i == p.skip || i == p.skip2; i++ {
			}
		}
	}
	return on
}

// read is the flag a word of p's line names, as the parse would find it: a command's own and what is passed down to it,
// of a group every one of its path. Of a command named later only --json counts: whether another takes a value is not
// known where it stands.
func (p *Partial) read(name string, short byte, whole *Partial) *Flag {
	for d := p.depth - 1; d >= 0; d-- {
		fl := p.path[d].Flags
		for i := range fl {
			f := &fl[i]
			if (name != "" && f.Name == name || short != 0 && f.Short == short) &&
				(d == p.depth-1 || f.Inherit || !p.byPlace && len(p.Cmd.Subs) > 0) {
				return f
			}
		}
	}
	if whole != nil {
		if f := whole.flag(name, short); f != nil && f.Role == RoleJSON {
			return f
		}
	}
	return nil
}

// AppendError appends the error as words: the path and what was wrong, the nearest name, what was wanted, and the
// next command to run.
//
//	app secrets set: no such flag: --hots
//	  did you mean --host?
//	  try: app secrets set --help
func AppendError(b []byte, c *Ctx) []byte {
	b = c.AppendPath(b)
	b = append(b, ": "...)
	b = c.message(b)
	b = append(b, '\n')
	if n, flag := c.near(); n != "" {
		b = append(b, "  did you mean "...)
		if flag {
			b = append(b, "--"...)
		}
		b = append(b, n...)
		b = append(b, "?\n"...)
	}
	n := len(b)
	b = append(b, "  wants: "...)
	if w := c.want(b); len(w) > len(b) {
		b = append(w, '\n')
	} else {
		b = b[:n]
	}
	return c.appendTry(b)
}

func (c *Ctx) appendTry(b []byte) []byte {
	if c.Depth == 0 {
		return b
	}
	b = append(b, "  try: "...)
	b = c.AppendPath(b)
	return append(b, " --help\n"...)
}

// AppendHint appends what a binary's own words for a refused line (an OnError's) lack: the nearest name, when there
// is one, and the next command to run.
//
//	did you mean --etc?
//	try: app serve --help
func AppendHint(b []byte, c *Ctx) []byte {
	if n, flag := c.near(); n != "" {
		b = append(b, "  did you mean "...)
		if flag {
			b = append(b, "--"...)
		}
		b = append(b, n...)
		b = append(b, "?\n"...)
	}
	return c.appendTry(b)
}

// AppendErrorJSON appends the error as one JSON object, a line:
//
//	{"error":{"code":"usage.unknown_flag","message":"app up: no such flag: --hots","at":"--hots",
//	"hint":"did you mean --host?","fix":"app up --help","retryable":false}}
func AppendErrorJSON(b []byte, c *Ctx) []byte {
	b = append(b, `{"error":{"code":`...)
	b = appendQ(b, c.Err.Code.Name())
	b = append(b, `,"message":`...)
	n := len(b)
	b = quoteFrom(c.message(append(c.AppendPath(b), ": "...)), n)
	if c.Err.At != "" {
		b = append(b, `,"at":`...)
		n = len(b)
		if c.Err.Short {
			b = append(b, '-')
		}
		b = quoteFrom(append(b, c.Err.At...), n)
	}
	bare := len(b)
	b = append(b, `,"hint":`...)
	n = len(b)
	if m, flag := c.near(); m != "" {
		b = append(b, "did you mean "...)
		if flag {
			b = append(b, "--"...)
		}
		b = append(append(b, m...), "? "...)
	}
	k := len(b)
	if b = c.want(b); len(b) == k && k > n { // nothing but the name
		b = b[:k-1]
	}
	if len(b) > n { // a value's: which there are, too
		b = quoteFrom(b, n)
	} else {
		b = b[:bare]
	}
	if c.Depth > 0 {
		b = append(b, `,"fix":`...)
		n = len(b)
		b = quoteFrom(append(c.AppendPath(b), " --help"...), n)
	}
	return append(b, `,"retryable":false}}`+"\n"...)
}

const hexDigits = "0123456789abcdef"

// appendQ appends s as a JSON string: quotes, backslashes and all that moves a terminal or is not seen escaped, a byte that is not UTF-8 as
// U+FFFD (the line's words are anyone's bytes; the JSON stays valid).
func appendQ(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); {
		ch := s[i]
		if ch < utf8.RuneSelf {
			switch {
			case ch == '"' || ch == '\\':
				b = append(b, '\\', ch)
			case ch == '\n':
				b = append(b, '\\', 'n')
			case ch == '\t':
				b = append(b, '\\', 't')
			case ch < 0x20 || ch == 0x7f:
				b = append(b, '\\', 'u', '0', '0', hexDigits[ch>>4], hexDigits[ch&15])
			default:
				b = append(b, ch)
			}
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			b = append(b, `�`...)
		case moves(s, i, r):
			u := uint32(r)
			if r >= 0x10000 { // UTF-16's two halves, the first below
				u = (0xdc00|u&0x3ff)<<16 | (0xd7c0 + u>>10)
			}
			for ; u != 0; u >>= 16 {
				b = append(b, '\\', 'u', hexDigits[u>>12&15], hexDigits[u>>8&15], hexDigits[u>>4&15], hexDigits[u&15])
			}
		default:
			b = append(b, s[i:i+n]...)
		}
		i += n
	}
	return append(b, '"')
}

// quoteFrom makes what b has from n on a JSON string, in b's own room.
func quoteFrom(b []byte, n int) []byte {
	end := len(b)
	b = appendQ(b, unsafeString(b[n:]))
	return b[:n+copy(b[n:], b[end:])]
}

// appendQB is appendQ of bytes (no conversion: the compiler keeps the string header on the stack).
func appendQB(b, s []byte) []byte {
	return appendQ(b, unsafeString(s))
}
