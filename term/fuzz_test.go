package term

import (
	"slices"
	"testing"
	"unsafe"
)

// events decodes b as a reader would: the bytes come in chunks (cuts), each decoded while events are whole
// (not final); at the end what is left is decoded final. Adjacent paste texts are joined (a chunk's edge may split
// a paste's text, nothing else).
func events(t *testing.T, b []byte, cuts []int) []string {
	var d Decoder
	var out []string
	var buf []byte
	add := func(ev Event, n int, from []byte) {
		if n < 0 || n > len(from) {
			t.Fatalf("%q: %d bytes taken of %d", b, n, len(from))
		}
		if len(ev.Data) > 0 {
			lo := uintptr(unsafe.Pointer(unsafe.SliceData(from)))
			p := uintptr(unsafe.Pointer(unsafe.SliceData(ev.Data)))
			if p < lo || p+uintptr(len(ev.Data)) > lo+uintptr(len(from)) {
				t.Fatalf("%q: Data outside the bytes given", b)
			}
		}
		if ev.Kind == KindNone || ev.Kind > KindUnknown {
			t.Fatalf("%q: kind %d", b, ev.Kind)
		}
		if ev.Kind == KindPaste { // the raw text, joined to a paste text before it
			if len(out) > 0 && len(out[len(out)-1]) >= len(pasted) && out[len(out)-1][:len(pasted)] == pasted {
				out[len(out)-1] += string(ev.Data)
				return
			}
			out = append(out, pasted+string(ev.Data))
			return
		}
		out = append(out, desc(ev))
	}
	last := 0
	for _, c := range append(cuts, len(b)) {
		if c < last || c > len(b) {
			continue
		}
		buf = append(buf, b[last:c]...)
		last = c
		for len(buf) > 0 {
			ev, n := d.Decode(buf, false)
			if n == 0 {
				break
			}
			add(ev, n, buf)
			buf = buf[n:]
		}
	}
	for len(buf) > 0 {
		ev, n := d.Decode(buf, true)
		if n == 0 {
			if d.paste && len(buf) < len(pasteEnd) && pasteEnd[:len(buf)] == string(buf) {
				out = append(out, "waits")
				break
			}
			t.Fatalf("%q: final, no progress at %q", b, buf)
		}
		add(ev, n, buf)
		buf = buf[n:]
	}
	return out
}

// FuzzDecode: any bytes decode without a panic, each call takes what it says from the bytes given and points
// into them, a final call always makes progress, and the events do not depend on how the bytes were cut into reads
// (paste text aside, which a cut may split: its bytes are the same).
func FuzzDecode(f *testing.F) {
	for _, s := range []string{"a", "\x1b", "\x1b[A", "\x1b[1;5A", "\x1b[97;5u", "\x1b[97:65:97;2;65u", "\x1bOP",
		"\x1b[200~x\x1b[201~", "\x1b[<0;1;1M", "\x1b[M !!", "\x1b]11;rgb:0/0/0\a", "\x1bP1+r524742\x1b\\",
		"\x1b[?2026;2$y", "\x1b[?62c", "\x1b[48;1;2;3;4t", "\xe2\x82\xac", "\x1b\x1b[A", "\x1b[27;5;105~"} {
		f.Add([]byte(s), uint8(1), uint8(3))
	}
	f.Fuzz(func(t *testing.T, b []byte, c1, c2 uint8) {
		whole := events(t, b, nil)
		cut := events(t, b, []int{int(c1) % (len(b) + 1), int(c2) % (len(b) + 1)})
		if !slices.Equal(whole, cut) {
			t.Fatalf("%q: whole %q, cut at %d,%d %q", b, whole, c1, c2, cut)
		}
		// every read final (the input quiet after each): the events differ (a lone ESC is a key), but each call
		// takes what it says, makes progress but for a paste's end marker, and an end marker whole after the
		// paste opened always closes it
		var d Decoder
		rest := b
		for _, c := range []int{int(c1) % (len(b) + 1), len(b)} {
			if c < len(b)-len(rest) {
				continue
			}
			chunk := rest[:c-(len(b)-len(rest))]
			for len(chunk) > 0 {
				ev, n := d.Decode(chunk, true)
				if n == 0 {
					if !d.paste || len(chunk) >= len(pasteEnd) || pasteEnd[:len(chunk)] != string(chunk) {
						t.Fatalf("%q: no progress at %q", b, chunk)
					}
					break
				}
				if n > len(chunk) || ev.Kind == KindNone {
					t.Fatalf("%q: %d of %d", b, n, len(chunk))
				}
				if ev.Kind == KindPaste && index(ev.Data, pasteEnd) >= 0 {
					t.Fatalf("%q: an end marker given as paste text", b)
				}
				chunk = chunk[n:]
				rest = rest[n:]
			}
		}
	})
}

const pasted = "\x00paste:"

// FuzzLate reads a stream as Read does while the probe's answers may still come, cut into reads anywhere. The first piece is what
// the probe read. Whatever the bytes are: none is invented, and those held stay within the room. Where they are
// keys and answers: each host's reading of them, every read taken as whole, has the keys, all and in order, and no other.
func FuzzLate(f *testing.F) {
	f.Add([]byte("\x00\x01\x02"), []byte{3, 9, 200, 1}, false)
	f.Add([]byte("ab\x1b]11;rgb:10"), []byte{4, 9}, true)
	f.Add([]byte("\x1b[?62;22cq\x1b[A\x1bP1+r524742\x1b\\x"), []byte{2, 3, 5, 7}, true)
	f.Add([]byte("\x03\x04\x10\x05\x04"), []byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, false)
	replies := [...]string{"\x1b[?2026;2$y", "\x1b[?1u", "\x1bP1+r524742=382f\x1b\\", "\x1b]11;rgb:1010/ffff/0a0a\x1b\\", "\x1b]11;rgb:10/10/10\a", "\x1b[?62;22c"}
	f.Fuzz(func(t *testing.T, data, cuts []byte, raw bool) {
		data = data[:min(len(data), 300)]
		stream, keys := data, ""
		if !raw {
			stream = nil
			for _, c := range data {
				if int(c) < 2*len(replies) {
					stream = append(stream, replies[int(c)%len(replies)]...)
				} else {
					k := 'g' + c%20 // no letter of an answer's own
					stream, keys = append(stream, k), keys+string(rune(k))
				}
			}
		}
		tm := &Term{owed: 1}
		var got []byte
		var d Decoder
		typed := ""
		at := 0
		for i := 0; at < len(stream); i++ {
			n := min(len(stream)-at, 200)
			if i < len(cuts) {
				n = min(int(cuts[i])%40+1, n)
			}
			if !raw && stream[at+n-1] == 0x1b && at+n < len(stream) && stream[at+n] != '\\' {
				n++ // a lone ESC is the Escape key, whatever comes after
				if at+n < len(stream) && stream[at+n-1] == 0x1b {
					t.Fatal("two in a row")
				}
			}
			tm.join(stream[at:at+n], true)
			at += n
			if tm.cut < 0 || tm.cut > tm.npend || tm.npend > len(tm.pend) || tm.cut == 1 || tm.cut > maxHeld {
				t.Fatalf("%d held of %d", tm.cut, tm.npend)
			}
			var b [512]byte
			k := tm.give(b[:])
			for tm.npend > tm.cut && raw {
				got = append(got, b[:k]...)
				k = tm.give(b[:])
			}
			if tm.npend != tm.cut {
				t.Fatalf("%d left, %d held", tm.npend, tm.cut)
			}
			got = append(got, b[:k]...)
			for p := 0; p < k && !raw; {
				ev, m := d.Decode(b[p:k], true)
				if m == 0 {
					break
				}
				if p += m; ev.Kind == KindKey {
					typed += string(rune(ev.Key))
				}
			}
		}
		if typed != keys {
			t.Fatalf("%q: typed %q, read as %q", stream, keys, typed)
		}
		i := 0
		for _, c := range stream { // got is stream with parts left out
			if i < len(got) && got[i] == c {
				i++
			}
		}
		if i != len(got) {
			t.Fatalf("%q read as %q", stream, got)
		}
		for n := range stream {
			if k, more := sequence(stream[n:]); k < 0 || k > len(stream)-n || k > 0 && more {
				t.Fatalf("%q: %d, %v", stream[n:], k, more)
			}
		}
	})
}
