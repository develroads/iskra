// Package unseen knows the characters that nobody sees, and where one of them is needed. With them two names that differ look the
// same, a search does not find a word, and a text carries another, which a language model reads and a person does not. What shows
// text from outside writes a '?' in their place.
//
// They are Unicode's Default_Ignorable_Code_Point, the interlinear marks (U+FFF9 to U+FFFB), the separators of lines and
// paragraphs (U+2028, U+2029), and the controls that lay out hieroglyphs (U+13430 to U+1343F), which no terminal obeys. The other
// format controls (General_Category Cf) are seen, such as the Arabic number signs. These are needed, each in its place alone (Kept):
//
//   - a joiner (U+200C, U+200D) beside a letter of a script that is written with them, U+200D after an emoji too;
//   - a break between words (U+200B) beside a letter of Thai, Lao, Khmer or Burmese, which have no spaces there;
//   - one variation selector after a character that Unicode has that variant of (tables.go), or after an ideograph (U+FE00 to U+FE02,
//     U+E0100 to U+E01EF) or a Mongolian letter (its own, and U+180E);
//   - the tags of the flags of England, Scotland and Wales, whole.
//
// The marks of direction (U+200E, U+200F, U+061C), which systems write into Arabic and Hebrew numbers and dates, are left out
// (Dropped), but for one between two letters or digits that are written from left to right.
//
// What it does not catch is in docs/design.md.
package unseen

import "unicode/utf8"

// Plain is whether r can be shown wherever it stands: no control character, and none that nobody sees.
func Plain(r rune) bool {
	return uint32(r)-0xae < 0x300-0xae || uint32(r)-0x3165 < 0xfe00-0x3165 || plain(r) // the most of all text, without a call
}

func plain(r rune) bool {
	switch {
	case r < 0x300:
		return r >= 0xa0 && r != 0xad || r >= 0x20 && r < 0x7f
	case r < 0x2000:
		return r != 0x34f && r != 0x61c && r != 0x115f && r != 0x1160 && r != 0x17b4 && r != 0x17b5 && (r < 0x180b || r > 0x180f)
	case r < 0x2070:
		return r < 0x200b || r > 0x200f && r < 0x2028 || r > 0x202e && r < 0x2060
	case r < 0xfe00:
		return r != 0x3164
	case r < 0x10000:
		return r > 0xfe0f && r != 0xfeff && r != 0xffa0 && (r < 0xfff0 || r > 0xfffb)
	}
	return r < 0x13430 || r > 0x1343f && r < 0x1bca0 || r > 0x1bca3 && r < 0x1d173 || r > 0x1d17a && r < 0xe0000 || r > 0xe0fff
}

// Stands is whether r, which is not Plain, is of a kind that something needs: a joiner, a selector, or a tag.
//
//go:noinline
func Stands(r rune) bool {
	return r >= 0x180b && (r <= 0x180d || r == 0x180f || r&^1 == 0x200c || r&^15 == 0xfe00 || r >= 0xe0020 && r <= 0xe007f || r >= 0xe0100 && r <= 0xe01ef)
}

// Kept is whether r, the character at s[i], which is not Plain, is needed there. It needs what stands beside it: s is the text from
// its start.
func Kept(s string, i int, r rune) bool {
	if r&^7 != 0x2008 && !Stands(r) && r != 0x180e || mark(r) {
		return false
	}
	b, k := utf8.DecodeLastRuneInString(s[:i])
	switch {
	case k == 0: // a piece of a longer text
		return beside(s, i, r)
	case r == b: // some write two of them
		c, _ := utf8.DecodeLastRuneInString(s[:i-k])
		return c != r && r&^7 == 0x2008 && Kept(s, i-k, b)
	case r&^7 == 0x2008: // the joiners and U+200B: after what is seen, or a selector
		if !Plain(b) && (b&^7 == 0x2008 || !Stands(b) || !Kept(s, i-k, b)) {
			return false
		}
		return r == 0x200d && within(emoji, b) || within(scripts(r), b) || beside(s, i, r)
	case r < 0x2000:
		return within(mongolian, b)
	case r >= 0xe0020 && r <= 0xe007f:
		return flag(s, i)
	case b < utf8.RuneSelf: // a key of a telephone: its character, a selector, U+20E3
		return (b >= '0' && b <= '9' || b == '#' || b == '*') && r&^1 == 0xfe0e && len(s) >= i+6 && s[i+3:i+6] == "\u20e3"
	case b < 0x3400 || b > 0xfaff && b < 0x20000 || !within(ideographs, b):
		return variant(b, r)
	}
	return r <= 0xfe02 || r > 0xffff
}

// Dropped is whether r, the character at s[i], which is not Plain, is a mark of direction that is left out, with no '?' for it.
func Dropped(s string, i int, r rune) bool {
	return mark(r) && !(rightmost(s[:i]) && leftmost(s[i:]))
}

const most = 8 // marks in a row that are looked past: more are no honest text, and are shown

// rightmost is whether s ends in a letter or digit written from left to right, marks of direction after it or not.
func rightmost(s string) bool {
	for range most {
		r, n := utf8.DecodeLastRuneInString(s)
		if !mark(r) {
			return within(rightward, r)
		}
		s = s[:len(s)-n]
	}
	return true
}

// leftmost is whether s begins with one.
func leftmost(s string) bool {
	for range most {
		r, n := utf8.DecodeRuneInString(s)
		if !mark(r) {
			return within(rightward, r)
		}
		s = s[n:]
	}
	return true
}

func mark(r rune) bool { return r == 0x61c || r&^1 == 0x200e }

// beside is whether the character after r, at s[i], is a letter that r is written with.
func beside(s string, i int, r rune) bool {
	t := scripts(r)
	if t == nil {
		return false
	}
	next, _ := utf8.DecodeRuneInString(s[i+3:]) // the four are 3 bytes each
	return within(t, next) && Plain(next) && !within(prefixed, next)
}

// scripts are the letters that r is written with.
func scripts(r rune) ranges {
	switch r {
	case 0x200b:
		return spaceless
	case 0x200c, 0x200d:
		return joining
	}
	return nil
}

// In is whether something in s[i:j], a cluster of s, is not shown.
func In(s string, i, j int) bool {
	for k, r := range s[i:j] {
		if !Plain(r) && !Kept(s, i+k, r) {
			return true
		}
	}
	return false
}

// ranges are the first and the last of each run of characters.
type ranges [][2]rune

//go:noinline
func within(t ranges, r rune) bool {
	for _, p := range t {
		if r >= p[0] && r <= p[1] {
			return true
		}
	}
	return false
}

var (
	// joining are the scripts in which a joiner may change how a text is written: from Hebrew on, no Latin, Greek or Cyrillic, no
	// ideographs, kana or Hangul. Their selectors are among them.
	joining = ranges{{0x590, 0x10ff}, {0x1200, 0x1cff}, {0xa800, 0xabff}, {0xfb1d, 0xfdff}, {0xfe70, 0xfefc}, {0x10840, 0x11fff}, {0x1e900, 0x1e95f}}
	// prefixed are written with the letter after them (Grapheme_Cluster_Break=Prepend): without one a screen leaves them out.
	prefixed = ranges{{0x600, 0x605}, {0x6dd, 0x6dd}, {0x70f, 0x70f}, {0x890, 0x891}, {0x8e2, 0x8e2}, {0xd4e, 0xd4e}, {0x110bd, 0x110cd},
		{0x111c2, 0x111c3}, {0x113d1, 0x113d1}, {0x1193f, 0x11941}, {0x11a84, 0x11a89}, {0x11d46, 0x11d46}, {0x11f02, 0x11f02}}
	// spaceless are Thai and Lao, Burmese, Khmer, and what Burmese has more.
	spaceless = ranges{{0xe00, 0xeff}, {0x1000, 0x109f}, {0x1780, 0x17ff}, {0x19e0, 0x19ff}, {0xa9e0, 0xa9ff}, {0xaa60, 0xaa7f}}
	mongolian = ranges{{0x1820, 0x1878}, {0x1880, 0x18aa}}
	// emoji are those that U+200D joins, and the selector after one.
	emoji      = ranges{{0x1f000, 0x1faff}, {0xfe0f, 0xfe0f}, {0x2600, 0x27bf}}
	ideographs = ranges{{0x3400, 0x4dbf}, {0x4e00, 0x9fff}, {0xf900, 0xfaff}, {0x20000, 0x3ffff}}
	// rightward are the letters and digits written from left to right, and some signs among them.
	rightward = ranges{{'0', '9'}, {'A', 'Z'}, {'a', 'z'}, {0xaa, 0xaa}, {0xb5, 0xb5}, {0xba, 0xba}, {0xc0, 0x58f}, {0x900, 0x1fff}, {0x2c00, 0x2dff},
		{0x3040, 0xd7ff}, {0xf900, 0xfaff}, {0xff10, 0xffdc}, {0x10000, 0x107ff}, {0x11000, 0x1e7ff}, {0x20000, 0x3ffff}}
)

// variant is whether Unicode has a variant of b by the selector r, one of U+FE00 to U+FE0F.
func variant(b, r rune) bool {
	lo, hi := 0, len(variants)
	for lo < hi { // the last run that begins at b or before it
		if m := int(uint(lo+hi) >> 1); variants[m]>>15 <= uint32(b) {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo == 0 {
		return false
	}
	v := variants[lo-1]
	if uint32(b)-v>>15 > v>>7&0xff {
		return false
	}
	if v&0x7f == 0 {
		return r&^1 == 0xfe0e
	}
	return r < 0xfe07 && v>>(uint32(r)&7)&1 != 0
}

// flag is whether the tag at s[i] is one of those after a black flag that make it England's, Scotland's or Wales's.
func flag(s string, i int) bool {
	for k := i; i < 4 || s[i-4:i] != "\U0001f3f4"; { // no further back than the sixth tag
		if i -= 4; i < 4 || i < k-5*4 {
			return false
		}
	}
	tags := uint64(0) // the letters they stand for
	for n, r := range s[i:] {
		if r>>7 != 0xe0000>>7 {
			return false
		}
		if tags = tags<<8 | uint64(r&0x7f); n == 5*4 {
			break
		}
	}
	return tags == 'g'<<40|'b'<<32|'e'<<24|'n'<<16|'g'<<8|0x7f || tags == 'g'<<40|'b'<<32|'s'<<24|'c'<<16|'t'<<8|0x7f ||
		tags == 'g'<<40|'b'<<32|'w'<<24|'l'<<16|'s'<<8|0x7f
}
