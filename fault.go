package iskra

import (
	"strconv"
	"unicode/utf8"

	"github.com/develroads/iskra/internal/unseen"
)

// Why is a refusal the program decides, as data: its code (one of the root's Faults), what is wrong, what would answer
// it ("" nothing), and the next command to run ("" the command's --help).
type Why struct {
	Code, Message, Hint, Fix string
}

// AppendFault appends a refusal the program decided (AppendError has the parser's): under the json rung one JSON object,
// a line (`{"error":{"code","message","hint","fix","retryable"}}`, the message after the command's path); otherwise
// words, the path and message, the hint, and `try: <fix>`. Whether the same line may be run again is what the root's
// Faults say of the code, and no for a code they do not have: neither the compiler nor Lint sees such a one, so a
// program's tests should.
//
// The texts may come from outside, a file's name or another program's error: in the words a control character is '?',
// and a further line is indented, so that none passes for a line of the fault; in JSON they are escaped.
func AppendFault(b []byte, c *Ctx, w Why) []byte {
	if c.Mode() == JSON {
		b = append(b, `{"error":{"code":`...)
		b = append(appendQ(b, w.Code), `,"message":`...)
		n := len(b)
		b = append(append(c.AppendPath(b), ": "...), w.Message...)
		b = quoteFrom(b, n)
		if w.Hint != "" {
			b = appendQ(append(b, `,"hint":`...), w.Hint)
		}
		b = append(b, `,"fix":`...)
		if n = len(b); w.Fix != "" {
			b = appendQ(b, w.Fix)
		} else {
			b = quoteFrom(append(c.AppendPath(b), " --help"...), n)
		}
		b = strconv.AppendBool(append(b, `,"retryable":`...), c.retryable(w.Code))
		return append(b, "}}\n"...)
	}
	b = append(c.AppendPath(b), ": "...)
	b = append(appendLines(b, w.Message), '\n')
	if w.Hint != "" {
		b = append(b, "  wants: "...)
		b = append(appendLines(b, w.Hint), '\n')
	}
	if w.Fix == "" {
		return c.appendTry(b)
	}
	b = append(b, "  try: "...)
	return append(appendLines(b, w.Fix), '\n')
}

// retryable is what the root's Faults say of code.
func (c *Ctx) retryable(code string) bool {
	if c.Root != nil {
		for i := range c.Root.Faults {
			if f := &c.Root.Faults[i]; f.Code == code {
				return f.Retryable
			}
		}
	}
	return false
}

// Finding is one thing a checker found: where (a file and its line, "" and 0 where there is none), what is wrong, and
// what to do about it ("" nothing).
type Finding struct {
	File      string
	Line      int
	What, Fix string
}

// AppendFindings appends all a checker found: under the json rung one JSON object, a line (`{"ok":false,"findings":
// [{"file","line","what","fix"}]}`, ok where there are none), otherwise words, and nothing where nothing was found:
//
//	notes/a.md:3: no title
//	    # A title
//
// A command that tells more in JSON writes an Object of its own, with Object.Findings. The texts are made safe as
// AppendFault's are.
func AppendFindings(b []byte, c *Ctx, fs []Finding) []byte {
	if c.Mode() == JSON {
		o := NewObject(b)
		o.Bool("ok", len(fs) == 0).Findings("findings", fs).End()
		return o.B
	}
	for i := range fs {
		f := &fs[i]
		if f.File != "" {
			b = append(appendSafe(b, f.File), ':')
		} else if f.Line > 0 {
			b = append(b, "line "...)
		}
		if f.Line > 0 {
			b = append(strconv.AppendInt(b, int64(f.Line), 10), ':')
		}
		if f.File != "" || f.Line > 0 {
			b = append(b, ' ')
		}
		b = append(appendLines(b, f.What), '\n')
		if f.Fix != "" {
			b = append(b, "    "...)
			b = append(appendLines(b, f.Fix), '\n')
		}
	}
	return b
}

// Object writes one JSON object into a buffer of the caller's, B, commas and quoting its own; it allocates nothing while
// B has room.
//
//	o := iskra.NewObject(buf[:0])
//	o.Bool("ok", false).Array("papers")
//	for _, p := range papers {
//		o.Object("").Str("file", p.File).Int("line", int64(p.Line)).End()
//	}
//	o.End().End()
//	c.Out.Write(o.B) // {"ok":false,"papers":[{"file":"a.md","line":3}]} and a newline
//
// A member is written under its key; an element of an array has none, and what is given as one is left out. NewObject
// makes an Object; the last End ends its line, and one more does nothing. At most 62 objects and arrays are open at once.
type Object struct {
	B    []byte
	open uint64 // what is open, the innermost lowest: 1 an array, 0 an object; above them a 1
}

// NewObject opens an object at b's end.
func NewObject(b []byte) Object { return Object{B: append(b, '{'), open: 0b10} }

// key begins a member, or in an array an element: no value ends as an open object or array does, so the last byte tells
// whether a comma is due.
func (o *Object) key(k string) {
	if n := len(o.B); n > 0 && o.B[n-1] != '{' && o.B[n-1] != '[' {
		o.B = append(o.B, ',')
	}
	if o.open&1 == 0 {
		o.B = append(appendQ(o.B, k), ':')
	}
}

// Str adds a string.
func (o *Object) Str(k, v string) *Object {
	o.key(k)
	o.B = appendQ(o.B, v)
	return o
}

// Int adds a whole number.
func (o *Object) Int(k string, v int64) *Object {
	o.key(k)
	o.B = strconv.AppendInt(o.B, v, 10)
	return o
}

// Bool adds a boolean.
func (o *Object) Bool(k string, v bool) *Object {
	o.key(k)
	o.B = strconv.AppendBool(o.B, v)
	return o
}

// Object opens an object in this one, until its End.
func (o *Object) Object(k string) *Object {
	o.key(k)
	o.B, o.open = append(o.B, '{'), o.open<<1
	return o
}

// Array opens an array, until its End.
func (o *Object) Array(k string) *Object {
	o.key(k)
	o.B, o.open = append(o.B, '['), o.open<<1|1
	return o
}

// Findings adds an array of what a checker found, each as AppendFindings has it.
func (o *Object) Findings(k string, fs []Finding) *Object {
	o.Array(k)
	for i := range fs {
		f := &fs[i]
		o.Object("")
		if f.File != "" {
			o.Str("file", f.File)
		}
		if f.Line > 0 {
			o.Int("line", int64(f.Line))
		}
		o.Str("what", f.What)
		if f.Fix != "" {
			o.Str("fix", f.Fix)
		}
		o.End()
	}
	return o.End()
}

// End closes what was opened last; the outermost object's ends the line.
func (o *Object) End() *Object {
	if o.open < 2 {
		return o
	}
	if o.open&1 != 0 {
		o.B = append(o.B, ']')
	} else {
		o.B = append(o.B, '}')
	}
	if o.open >>= 1; o.open == 1 {
		o.B = append(o.B, '\n')
	}
	return o
}

// moves says whether a terminal does something at r, which begins at s[i], or shows the text around it in another order (C0,
// DEL, C1, Unicode's directional overrides), or whether nobody sees r and nothing there needs it.
func moves(s string, i int, r rune) bool {
	return uint32(r)-0x20 >= 0x5f && !unseen.Plain(r) && !unseen.Kept(s, i, r)
}

// instead appends the '?' for r, the character at s[i], or nothing where it can be left out.
func instead(b []byte, s string, i int, r rune) []byte {
	if unseen.Dropped(s, i, r) {
		return b
	}
	return append(b, '?')
}

// appendLines is appendSafe of a text that may have several lines: its tabs stay, its line breaks too, but for one at
// the end, and each further line is indented by four.
func appendLines(b []byte, s string) []byte {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\n':
			b = append(b, "\n    "...)
		case r == '\r' && s[i+1] == '\n': // there is a next: none is last
		case r == '\t':
			b = append(b, '\t')
		case r == utf8.RuneError && n == 1, moves(s, i, r):
			b = instead(b, s, i, r)
		default:
			b = append(b, s[i:i+n]...)
		}
		i += n
	}
	return b
}
