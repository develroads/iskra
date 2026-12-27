package iskra

import (
	"unicode/utf8"
	"unsafe"
)

// unsafeString is b as a string without a copy, for an append that only reads it.
func unsafeString(b []byte) string { return unsafe.String(unsafe.SliceData(b), len(b)) }

// dist is the edit distance between two short names, in letters, in a fixed row (names past 31 letters are far: 99).
func dist(a, b string) int {
	const most = 31
	if len(a) > most*utf8.UTFMax || len(b) > most*utf8.UTFMax {
		return 99
	}
	var row [most + 1]int
	var to [most]rune
	n := 0
	for _, r := range b {
		if n == most {
			return 99
		}
		to[n] = r
		n++
		row[n] = n
	}
	i := 0
	for _, r := range a {
		if i++; i > most {
			return 99
		}
		prev := row[0]
		row[0] = i
		for j, t := range to[:n] {
			cur := row[j+1]
			v := prev
			if r != t {
				v++
			}
			row[j+1] = min(v, cur+1, row[j]+1)
			prev = cur
		}
	}
	return row[n]
}

func hasPrefix(s, pre string) bool { return len(s) >= len(pre) && s[:len(pre)] == pre }

func pad(b []byte, n int) []byte {
	for ; n > 0; n-- {
		b = append(b, ' ')
	}
	return b
}
