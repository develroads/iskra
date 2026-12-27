package term

import (
	"unicode/utf8"
	"unsafe"

	"github.com/develroads/iskra/internal/unseen"
)

// The output sanitizer: text from outside (a container's log line, a service's
// name a host sent, a file's path, a release's label) never reaches the terminal raw. Every byte that could change
// the terminal's state becomes '?': C0 controls (ESC among them), DEL, the C1 controls (U+0080 to U+009F), every
// byte that is not UTF-8, and the bidirectional overrides and isolates (U+202A to U+202E, U+2066 to U+2069), which
// reorder what is shown after them ("Trojan Source"). So does every character that nobody sees, where nothing needs it
// (internal/unseen has the rule): a space of no width, a soft hyphen, a blank letter, a tag. With
// them two names look the same. A mark of direction is dropped, since numbers and dates of Arabic and Hebrew are written with
// some, but for one inside a word or a number that goes from left to right. So a log line cannot retitle the window, move the cursor,
// write the clipboard (OSC 52), ring, or hide text. What is kept is printable UTF-8, and tab and line feed when the
// caller says so. That holds for a terminal reading UTF-8 (every terminal this package drives today): one in an
// 8-bit locale that honours C1 controls reads a continuation byte 0x80-0x9F of valid UTF-8 as one (U+011B is
// c4 9b, and 0x9b is CSI there), so for such a terminal the caller keeps ASCII only (ASCII: every rune past it '?').
//
// With Strip, an escape sequence (CSI, OSC, DCS, SOS, PM, APC to its end, or ESC with its intermediates and final
// byte) is dropped whole instead, so a program's coloured log reads as its words; a sequence cut short is dropped to
// the text's end. Either way nothing of it reaches the terminal. AppendSafe allocates nothing when b has the room
// for the result.

// Keep is what AppendSafe keeps or drops.
type Keep uint8

const (
	// Tab keeps a horizontal tab.
	Tab Keep = 1 << iota
	// Newline keeps a line feed (a carriage return is still '?': it would overwrite the line's start).
	Newline
	// Strip drops escape sequences whole instead of showing their bytes with a '?' for the ESC.
	Strip
	// ASCII keeps ASCII only: every rune past it is '?' (a terminal not in UTF-8).
	ASCII
)

// AppendSafe appends s to b with every byte that could change the terminal's state replaced (or, with Strip, every
// escape sequence dropped), and every character that nobody sees where nothing needs it. s is a text from its start: a
// joiner or a variation selector at the front of a later piece has nothing to stand on, and is a '?'.
func AppendSafe(b, s []byte, k Keep) []byte {
	return AppendSafeString(b, unsafe.String(unsafe.SliceData(s), len(s)), k)
}

// AppendSafeString is AppendSafe of a string.
func AppendSafeString(b []byte, s string, k Keep) []byte {
	i, had := 0, len(b)
	for i < len(s) {
		// a run of printable ASCII, appended whole
		rest := s[i:]
		j := 0
		for j < len(rest) && rest[j]-0x20 < 0x5f {
			j++
		}
		b = append(b, rest[:j]...)
		i += j
		if i == len(s) {
			break
		}
		c := s[i]
		switch {
		case c == '\t' && k&Tab != 0, c == '\n' && k&Newline != 0:
			b = append(b, c)
			i++
		case c == 0x1b && k&Strip != 0:
			n := i + escLen(s[i:])
			if uint(n) >= uint(len(s)) {
				return b
			}
			s, i = s[n:], 0 // what follows stands on nothing of it
		case c < 0x80:
			b = append(b, '?')
			i++
		default:
			// a run of what is shown as it is, appended whole, and what ends it
			from, n, drop := i, 0, false
			for uint(i) < uint(len(s)) && s[i] >= utf8.RuneSelf {
				if t := s[i:]; len(t) > 1 && t[0]-0xc3 < 0xd8-0xc3 && t[0] != 0xcd && t[1]&0xc0 == 0x80 && k&ASCII == 0 {
					i += 2 // U+00C0 to U+05FF, but for the row of U+034F: letters and marks, all seen
					continue
				}
				var r rune
				if r, n = utf8.DecodeRuneInString(s[i:]); k&ASCII != 0 || r == utf8.RuneError && n == 1 || r < 0xa0 ||
					!unseen.Plain(r) && (i == 0 && len(b) > had || !unseen.Kept(s, i, r)) { // what follows a sequence is no beginning
					drop = unseen.Dropped(s, i, r)
					break
				}
				i, n = i+n, 0
			}
			if from < i {
				b = append(b, s[from:i]...)
			}
			if n > 0 && !drop {
				b = append(b, '?')
			}
			i += n
		}
	}
	return b
}

// escLen is the length of the escape sequence at the front of s (s[0] is ESC): to its final byte, its string's
// terminator, or s's end.
func escLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
			if s[i] < 0x20 || s[i] > 0x7e { // malformed: the sequence ends before the byte (shown or replaced)
				return i
			}
		}
		return len(s)
	case ']', 'P', 'X', '^', '_':
		for i := 2; i < len(s); i++ {
			switch s[i] {
			case 0x07:
				return i + 1
			case 0x1b:
				if i+1 < len(s) && s[i+1] == '\\' {
					return i + 2
				}
				return i // another sequence starts: this one ends unterminated
			}
		}
		return len(s)
	}
	// ESC, intermediate bytes (space to /), a final byte (0 to ~): ESC ( B, ESC 7, ESC c
	i := 1
	for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
		i++
	}
	if i < len(s) && s[i] >= 0x30 && s[i] <= 0x7e {
		return i + 1
	}
	return i // cut short or malformed: what was read dropped, the next byte judged on its own
}
