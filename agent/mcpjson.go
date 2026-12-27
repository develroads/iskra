package agent

import "unicode/utf8"

// The MCP server's JSON reader: a strict scanner over one message's bytes, no decoding into Go values
// and no allocation. A message is validated whole first (RFC 8259's grammar; strings valid UTF-8 with no lone
// surrogate, I-JSON's rule (RFC 7493); nesting at most jsonDepth), then read by spans: an object's members are walked
// in place, a string's raw bytes compared or unescaped into a caller's buffer. The objects the server reads (the
// message, params, _meta, arguments) are refused with a duplicate key or a key written with an escape, so no two
// readers of the same bytes (the client's, ours) can see two different requests.

// jsonDepth is the deepest nesting a message may have (arrays and objects).
const jsonDepth = 32

// span is a value's bytes, msg[a:b].
type span struct{ a, b int }

func (s span) ok() bool { return s.b > s.a }

func ws(b []byte, i int) int {
	for uint(i) < uint(len(b)) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') { // uint: no bounds check
		i++
	}
	return i
}

// jvalue is the end of the JSON value starting at i (whitespace before it skipped by the caller), or -1.
func jvalue(b []byte, i, depth int) int {
	if i >= len(b) {
		return -1
	}
	switch c := b[i]; {
	case c == '{':
		if depth >= jsonDepth {
			return -1
		}
		i = ws(b, i+1)
		if i < len(b) && b[i] == '}' {
			return i + 1
		}
		for {
			if i >= len(b) || b[i] != '"' {
				return -1
			}
			if i = jstring(b, i); i < 0 {
				return -1
			}
			i = ws(b, i)
			if i >= len(b) || b[i] != ':' {
				return -1
			}
			if i = jvalue(b, ws(b, i+1), depth+1); i < 0 {
				return -1
			}
			i = ws(b, i)
			if i >= len(b) {
				return -1
			}
			if b[i] == '}' {
				return i + 1
			}
			if b[i] != ',' {
				return -1
			}
			i = ws(b, i+1)
		}
	case c == '[':
		if depth >= jsonDepth {
			return -1
		}
		i = ws(b, i+1)
		if i < len(b) && b[i] == ']' {
			return i + 1
		}
		for {
			if i = jvalue(b, i, depth+1); i < 0 {
				return -1
			}
			i = ws(b, i)
			if i >= len(b) {
				return -1
			}
			if b[i] == ']' {
				return i + 1
			}
			if b[i] != ',' {
				return -1
			}
			i = ws(b, i+1)
		}
	case c == '"':
		return jstring(b, i)
	case c == 't':
		return jword(b, i, "true")
	case c == 'f':
		return jword(b, i, "false")
	case c == 'n':
		return jword(b, i, "null")
	case c == '-' || c >= '0' && c <= '9':
		return jnumber(b, i)
	}
	return -1
}

func jword(b []byte, i int, w string) int {
	if len(b)-i < len(w) || string(b[i:i+len(w)]) != w {
		return -1
	}
	return i + len(w)
}

func digits(b []byte, i int) int {
	for uint(i) < uint(len(b)) && b[i] >= '0' && b[i] <= '9' {
		i++
	}
	return i
}

func jnumber(b []byte, i int) int {
	if b[i] == '-' {
		i++
	}
	switch {
	case i < len(b) && b[i] == '0':
		i++
	case i < len(b) && b[i] >= '1' && b[i] <= '9':
		i = digits(b, i)
	default:
		return -1
	}
	if i < len(b) && b[i] == '.' {
		j := digits(b, i+1)
		if j == i+1 {
			return -1
		}
		i = j
	}
	if i < len(b) && (b[i] == 'e' || b[i] == 'E') {
		i++
		if i < len(b) && (b[i] == '+' || b[i] == '-') {
			i++
		}
		j := digits(b, i)
		if j == i {
			return -1
		}
		i = j
	}
	return i
}

func hex4(b []byte, i int) rune {
	if len(b)-i < 4 {
		return -1
	}
	var r rune
	for _, c := range b[i : i+4] {
		var v byte
		switch {
		case c >= '0' && c <= '9':
			v = c - '0'
		case c >= 'a' && c <= 'f':
			v = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			v = c - 'A' + 10
		default:
			return -1
		}
		r = r<<4 | rune(v)
	}
	return r
}

// jesc reads the escape at b[i] ('\\'): the rune and the index after it, or -1. A \u surrogate must be a pair.
func jesc(b []byte, i int) (rune, int) {
	if i+1 >= len(b) {
		return 0, -1
	}
	switch b[i+1] {
	case '"', '\\', '/':
		return rune(b[i+1]), i + 2
	case 'b':
		return '\b', i + 2
	case 'f':
		return '\f', i + 2
	case 'n':
		return '\n', i + 2
	case 'r':
		return '\r', i + 2
	case 't':
		return '\t', i + 2
	case 'u':
		r := hex4(b, i+2)
		switch {
		case r < 0 || r >= 0xdc00 && r <= 0xdfff:
			return 0, -1
		case r >= 0xd800 && r <= 0xdbff:
			if len(b)-i < 12 || b[i+6] != '\\' || b[i+7] != 'u' {
				return 0, -1
			}
			lo := hex4(b, i+8)
			if lo < 0xdc00 || lo > 0xdfff {
				return 0, -1
			}
			return 0x10000 + (r-0xd800)<<10 + (lo - 0xdc00), i + 12
		}
		return r, i + 6
	}
	return 0, -1
}

// jstring is the end of the string starting at b[i] ('"'), or -1.
func jstring(b []byte, i int) int {
	i++
	for uint(i) < uint(len(b)) { // uint: no bounds check
		c := b[i]
		switch {
		case c == '"':
			return i + 1
		case c == '\\':
			if _, i = jesc(b, i); i < 0 {
				return -1
			}
		case c < 0x20:
			return -1
		case c < utf8.RuneSelf:
			i++
		default:
			r, n := utf8.DecodeRune(b[i:])
			if r == utf8.RuneError && n <= 1 {
				return -1
			}
			i += n
		}
	}
	return -1
}

// unq appends the string s (a validated string's span, quotes included) unescaped.
func unq(dst, b []byte, s span) []byte {
	for i := s.a + 1; i < s.b-1; {
		if b[i] != '\\' {
			j := i
			for j < s.b-1 && b[j] != '\\' {
				j++
			}
			dst = append(dst, b[i:j]...)
			i = j
			continue
		}
		r, n := jesc(b, i)
		dst = utf8.AppendRune(dst, r)
		i = n
	}
	return dst
}

// plain says whether the string at s has no escape (its raw bytes are its value).
func plain(b []byte, s span) bool {
	for i := s.a + 1; i < s.b-1; i++ {
		if b[i] == '\\' {
			return false
		}
	}
	return true
}

// is says whether the value at s is the string w, written without an escape.
func is(b []byte, s span, w string) bool {
	return s.b-s.a == len(w)+2 && b[s.a] == '"' && string(b[s.a+1:s.b-1]) == w
}

// members walks a validated object's members in place.
type members struct {
	b    []byte
	i, e int
}

// object starts a walk over the object at s; false when s is no object.
func object(b []byte, s span) (members, bool) {
	if !s.ok() || b[s.a] != '{' {
		return members{}, false
	}
	return members{b: b, i: s.a + 1, e: s.b - 1}, true
}

// next is the next member's key (its string's span) and value, false at the end.
func (m *members) next() (k, v span, ok bool) {
	i := ws(m.b, m.i)
	if i < m.e && m.b[i] == ',' {
		i = ws(m.b, i+1)
	}
	if i >= m.e {
		return span{}, span{}, false
	}
	j := jstring(m.b, i)
	k = span{i, j}
	i = ws(m.b, j) + 1 // the ':'
	i = ws(m.b, i)
	j = jvalue(m.b, i, 0)
	v = span{i, j}
	m.i = j
	return k, v, true
}

// maxMembers is the most members an object the server reads may have (a command's inputs are far fewer).
const maxMembers = 256

// maxKey bounds a key the strict reader takes (a flag's name, _meta's keys: well under it), so comparing the keys
// pairwise costs at most maxMembers²/2 × maxKey bytes (8 MB), whatever the line.
const maxKey = 256

// strict says whether the object at s has no key written with an escape or longer than maxKey, no key twice and at
// most maxMembers members (the objects the server reads: the message, params, _meta, arguments). One pass gathers the keys' spans,
// then the keys alone are compared (not re-scanning the values): O(len + members^2 * key), on the stack.
func strict(b []byte, s span) bool {
	m, ok := object(b, s)
	if !ok {
		return false
	}
	var keys [maxMembers]span
	n := 0
	for k, _, ok := m.next(); ok; k, _, ok = m.next() {
		if n == maxMembers || k.b-k.a > maxKey || !plain(b, k) {
			return false
		}
		keys[n] = k
		n++
	}
	for i := 0; i < n; i++ {
		ki := b[keys[i].a:keys[i].b]
		for j := i + 1; j < n; j++ {
			if string(ki) == string(b[keys[j].a:keys[j].b]) {
				return false
			}
		}
	}
	return true
}

// field is the value of key w in the object at s (zero span: none).
func field(b []byte, s span, w string) span {
	m, ok := object(b, s)
	if !ok {
		return span{}
	}
	for k, v, ok := m.next(); ok; k, v, ok = m.next() {
		if is(b, k, w) {
			return v
		}
	}
	return span{}
}

// compact appends the validated JSON value at s without its insignificant whitespace (a line of the stdio framing
// holds no newline).
func compact(dst, b []byte, s span) []byte {
	for i := s.a; i < s.b; {
		c := b[i]
		switch {
		case c == '"':
			j := jstring(b, i)
			dst = append(dst, b[i:j]...)
			i = j
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		default:
			dst = append(dst, c)
			i++
		}
	}
	return dst
}
