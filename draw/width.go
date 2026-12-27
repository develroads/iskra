package draw

import (
	"unicode/utf8"
	"unsafe"
)

// Clusters and their widths (tables.go, generated). A grapheme cluster is UAX #29's extended cluster (every rule, GB9c's conjuncts
// among them, held to the Unicode's own GraphemeBreakTest.txt); its width in a terminal's cells is:
//
//   - 2 when its base (its first code point that is not a Prepend) is East Asian Wide or Fullwidth, or has emoji
//     presentation (Emoji_Presentation), or is an emoji with VS16 (U+FE0F) after it, or the cluster is a regional
//     indicators' pair (a flag); an emoji-presentation base with VS15 (U+FE0E) is 1 (text presentation);
//   - 0 when it has no base (it begins with a combining mark, a joiner or a control): such a cluster draws nothing;
//   - 1 otherwise. East Asian Ambiguous is 1, as terminals give it outside a CJK locale.
//
// Terminals disagree on some of these (a flag, a ZWJ sequence, VS15 and VS16, a lone regional indicator): such a
// cluster is "uncertain", and the renderer addresses the cursor again after it (ratatui's way), so a terminal that
// drew it one cell narrower or wider shifts nothing after it.

// The grapheme-break classes (tables.go's bits 0-3).
const (
	cOther = iota
	cCR
	cLF
	cControl
	cExtend
	cZWJ
	cRI
	cPrepend
	cSpacingMark
	cL
	cV
	cT
	cLV
	cLVT
)

const (
	fWide      = 1 << 4
	fEmojiPres = 1 << 5
	fExtPict   = 1 << 6
	fEmoji     = 1 << 7
	incbShift  = 8
	incbLinker = 1
	incbCons   = 2
	incbExtend = 3
)

// prop is r's properties (tables.go's runs: the last run starting at or before r).
func prop(r rune) uint32 {
	key := uint32(r)<<11 | 0x7ff
	lo, hi := 1, len(runs)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if runs[m] <= key {
			lo = m + 1
		} else {
			hi = m
		}
	}
	p := runs[lo-1] & 0x7ff
	if p&15 == cLVT && uint32(r-0xac00)%28 == 0 { // Hangul: a syllable without a last consonant
		p ^= cLVT ^ cLV
	}
	return p
}

// decode is s's first rune and its size; an invalid byte is utf8.RuneError of size 1.
func decode(s string) (rune, int) {
	if s[0] < utf8.RuneSelf {
		return rune(s[0]), 1
	}
	return utf8.DecodeRuneInString(s)
}

// box is whether s begins with a line or a block, U+2500 to U+259F: one cell each, and nothing joins two.
func box(s string) bool {
	return len(s) >= 3 && s[0] == 0xe2 && (s[1]&^1 == 0x94 && s[2]&0xc0 == 0x80 || s[1] == 0x96 && s[2]&0xe0 == 0x80)
}

// Next is the first grapheme cluster of s: its length in bytes (≥ 1 when s is not empty), its width in cells (0, 1
// or 2), and whether it is uncertain: terminals disagree on its width, or it would join a cluster written right
// after it in the next cell (a Hangul jamo or syllable, a lone regional indicator, a Prepend, a conjunct's linker, a
// pictograph's joiner), so the renderer addresses that next cell apart. An invalid UTF-8 byte is a cluster of its own, 1 byte, width
// 1 (it is drawn as U+FFFD).
func Next(s string) (n, w int, uncertain bool) {
	if len(s) == 0 {
		return 0, 0, false
	}
	c := s[0]
	if c < utf8.RuneSelf && (len(s) == 1 || s[1] < utf8.RuneSelf) {
		switch {
		case c == '\r' && len(s) > 1 && s[1] == '\n':
			return 2, 0, false
		case c < 0x20 || c == 0x7f:
			return 1, 0, false
		}
		return 1, 1, false
	}
	if box(s) && (len(s) == 3 || s[3] < utf8.RuneSelf || box(s[3:])) { // lines, bars and blocks, which come in rows
		return 3, 1, false
	}
	r, k := decode(s)
	if r == utf8.RuneError && k == 1 {
		return 1, 1, false
	}
	p := prop(r)
	cls := p & 15
	n = k
	// the base: the first code point that is not a Prepend
	bp := p
	var (
		ri       = 0     // regional indicators in a row (GB12, GB13)
		nri      = 0     // regional indicators in the cluster
		pict     = false // an Extended_Pictographic, then Extend* (GB11's left side)
		pictZWJ  = false // ... then a ZWJ
		cons     = false // an InCB Consonant, then [Extend Linker]* (GB9c's left side)
		linker   = false // ... with a Linker among them
		vs15     = false
		vs16     = false
		joined   = false // a ZWJ sequence of pictographs
		cps      = 1
		hasBase  = cls != cPrepend
		emojiish = p&(fEmojiPres|fExtPict) != 0 || cls == cRI
	)
	if cls == cRI {
		ri, nri = 1, 1
	}
	pict = p&fExtPict != 0
	cons = (p>>incbShift)&3 == incbCons
	prev := cls
	for n < len(s) {
		r2, k2 := decode(s[n:])
		if r2 == utf8.RuneError && k2 == 1 {
			break
		}
		p2 := prop(r2)
		c2 := p2 & 15
		in := (p2 >> incbShift) & 3
		join := false
		switch {
		case prev == cCR && c2 == cLF: // GB3
			join = true
		case prev == cControl || prev == cCR || prev == cLF: // GB4
		case c2 == cControl || c2 == cCR || c2 == cLF: // GB5
		case prev == cL && (c2 == cL || c2 == cV || c2 == cLV || c2 == cLVT): // GB6
			join = true
		case (prev == cLV || prev == cV) && (c2 == cV || c2 == cT): // GB7
			join = true
		case (prev == cLVT || prev == cT) && c2 == cT: // GB8
			join = true
		case c2 == cExtend || c2 == cZWJ || c2 == cSpacingMark: // GB9, GB9a
			join = true
		case prev == cPrepend: // GB9b
			join = true
		case cons && linker && in == incbCons: // GB9c
			join = true
		case pictZWJ && p2&fExtPict != 0: // GB11
			join, joined = true, true
		case prev == cRI && c2 == cRI && ri%2 == 1: // GB12, GB13
			join = true
		}
		if !join {
			break
		}
		// the states the next pair reads
		switch {
		case p2&fExtPict != 0:
			pict, pictZWJ = true, false
		case c2 == cExtend && pict && !pictZWJ:
		case c2 == cZWJ && pict && !pictZWJ:
			pictZWJ = true
		default:
			pict, pictZWJ = false, false
		}
		switch in {
		case incbCons:
			cons, linker = true, false
		case incbLinker:
			linker = linker || cons
		case incbExtend:
		default:
			cons, linker = false, false
		}
		if c2 == cRI {
			ri++
			nri++
		} else {
			ri = 0
		}
		if !hasBase && c2 != cPrepend {
			bp, hasBase = p2, true
		}
		switch r2 {
		case 0xfe0e:
			vs15 = true
		case 0xfe0f:
			vs16 = true
		}
		emojiish = emojiish || p2&(fEmojiPres|fExtPict) != 0 || c2 == cRI
		prev = c2
		n += k2
		cps++
	}
	bc := bp & 15
	// a cluster that would join the next one written after it (a Hangul jamo or syllable a jamo may follow, a lone
	// regional indicator, a Prepend, a conjunct's linker, a pictograph's joiner): its neighbour is addressed apart
	open := prev == cL || prev == cV || prev == cT || prev == cLV || prev == cLVT || prev == cPrepend ||
		prev == cRI && ri%2 == 1 || cons && linker || pictZWJ
	switch {
	case !hasBase || bc == cExtend || bc == cZWJ || bc == cControl || bc == cCR || bc == cLF || bc == cSpacingMark:
		w = 0
	case bc == cRI:
		w, uncertain = 1, true
		if nri == 2 {
			w = 2
		}
	case bp&fEmojiPres != 0 && vs15 && bp&fWide == 0:
		w, uncertain = 1, true
	case bp&(fWide|fEmojiPres) != 0:
		w = 2
		uncertain = cps > 1 && emojiish
	case vs16 && bp&fEmoji != 0:
		w, uncertain = 2, true
	default:
		w = 1
		uncertain = joined || (cps > 1 && emojiish)
	}
	return n, w, uncertain || open && w > 0
}

// Width is s's width in cells: its clusters' widths summed.
func Width(s string) int {
	w := 0
	for i := 0; i < len(s); {
		// a run of printable ASCII, a cell a byte (a combining mark after its last byte joins it: left to Next)
		j := i
		for j < len(s) && s[j]-0x20 < 0x5f && (j+1 == len(s) || s[j+1] < utf8.RuneSelf) {
			j++
		}
		w += j - i
		if i = j; i == len(s) {
			break
		}
		n, cw, _ := Next(s[i:])
		w += cw
		i += n
	}
	return w
}

// WidthBytes is Width of b.
func WidthBytes(b []byte) int { return Width(unsafe.String(unsafe.SliceData(b), len(b))) }

// Fit is the length in bytes of s's longest prefix of whole clusters that fits in w cells, and that prefix's width.
func Fit(s string, w int) (n, used int) {
	for n < len(s) {
		k, cw, _ := Next(s[n:])
		if used+cw > w {
			break
		}
		used += cw
		n += k
	}
	return n, used
}
