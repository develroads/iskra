package term

import (
	"strings"
	"unicode/utf8"
	"unsafe"
)

// The input decoder: a terminal's bytes into events, one at a time, as values. An event's Data
// is a sub-slice of the bytes given (a paste's text, a reply's payload, an unknown sequence), never a copy: nothing
// is allocated. Terminal bytes are untrusted (anything can write to a terminal: a paste, a program's output read
// back, a remote host over ssh): every sequence is bounded, every number saturates, and any byte string decodes to
// some sequence of events (FuzzDecode).
//
// What it reads: UTF-8 text and the C0 keys; xterm's legacy keys (CSI and SS3 cursor keys with modifiers, the
// `CSI n ~` editing and function keys, `CSI Z` for Shift-Tab, `CSI 27;m;k ~` of modifyOtherKeys); an Alt prefix (ESC
// before a key); the kitty keyboard protocol's `CSI code:shifted:base ; mods:event ; text u` (every flag's form;
// Enable pushes flag 1, disambiguate, where the probe found the protocol); bracketed paste (2004); focus (1004); SGR
// mouse (1006) and X10 mouse; in-band resize (2048); the probe's replies (DA1, DECRPM, the kitty flags, XTGETTCAP,
// OSC 10/11 colours, a cursor report).

// Kind is what an event is.
type Kind uint8

const (
	// KindNone: no event (Decode wants more bytes).
	KindNone Kind = iota
	// KindKey: a key (Key, Mod, Type; Shifted and Base from the kitty protocol; Data the kitty text field's raw
	// digits when sent).
	KindKey
	// KindPasteStart and KindPasteEnd bracket a paste; KindPaste is its text (Data), in one or more events. A paste's
	// bytes are never keys.
	KindPasteStart
	KindPaste
	KindPasteEnd
	// KindMouse: Button (0 left, 1 middle, 2 right, 3 none; 64+ wheel, 128+ extra buttons), Mod, X and Y (0-based),
	// Type (Press, Release, or Motion).
	KindMouse
	// KindFocus and KindBlur: the terminal's window gained or lost the focus (mode 1004).
	KindFocus
	KindBlur
	// KindResize: in-band resize (mode 2048): X columns, Y rows.
	KindResize
	// KindDA1: the primary device attributes' reply (`CSI ? ... c`), Data its parameters. The probe's sentinel.
	KindDA1
	// KindMode: a DECRPM reply (`CSI ? mode ; value $ y`): X the mode, Y the value (0 not recognised, 1 set, 2
	// reset, 3 permanently set, 4 permanently reset). Mod has ModPrivate for a DEC private mode.
	KindMode
	// KindKittyFlags: the kitty keyboard protocol's flags reply (`CSI ? flags u`), X the flags.
	KindKittyFlags
	// KindCap: an XTGETTCAP reply (`DCS 1 + r name=value ST`, or `DCS 0 + r ... ST` refused): X 1 when valid, Data
	// the hex-encoded payload.
	KindCap
	// KindColor: an OSC 10, 11 or 12 reply (`OSC 11 ; rgb:rrrr/gggg/bbbb ST`): X the OSC number, Data the colour.
	KindColor
	// KindCursor: a cursor position report (`CSI ? row ; col R`, or `CSI row ; col R` with a row past 1): X, Y
	// 0-based.
	KindCursor
	// KindUnknown: a sequence read whole and not understood (Data), or one past the decoder's bounds.
	KindUnknown
)

// Key is a Unicode code point, or one of the named keys above Unicode's range.
type Key uint32

// The named keys. The kitty protocol's private-use keys (57358 to 57454) are above them in its order, the keypad's and F13 to F35 among
// them; the others (a modifier alone, the media keys) have no name here.
const (
	KeyEscape Key = 0x110000 + iota
	KeyEnter
	KeyTab
	KeyBackspace
	KeyInsert
	KeyDelete
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyPageUp
	KeyPageDown
	KeyHome
	KeyEnd
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	keyCapsLock // kitty's 57358
)

// kittyFirst and kittyLast bound the kitty protocol's private-use key codes that are keys of their own.
const (
	kittyFirst = 57358
	kittyLast  = 57454
)

// The keys that the kitty protocol tells apart: the keypad's, and F13 on.
const (
	KeyF13        = keyCapsLock + 57376 - kittyFirst // F13 to F35: KeyF13 + n - 13
	KeyKP0        = keyCapsLock + 57399 - kittyFirst // KP_0 to KP_9: KeyKP0 + n
	KeyKPDecimal  = keyCapsLock + 57409 - kittyFirst
	KeyKPDivide   = keyCapsLock + 57410 - kittyFirst
	KeyKPMultiply = keyCapsLock + 57411 - kittyFirst
	KeyKPSubtract = keyCapsLock + 57412 - kittyFirst
	KeyKPAdd      = keyCapsLock + 57413 - kittyFirst
	KeyKPEnter    = keyCapsLock + 57414 - kittyFirst
	KeyKPEqual    = keyCapsLock + 57415 - kittyFirst
	keyKPBegin    = keyCapsLock + 57427 - kittyFirst
)

// Mod is a set of modifiers, the kitty protocol's bits (its value less one). xterm's modifier parameter has the same
// bits for Shift, Alt and Ctrl; its fourth (8) is xterm's Meta, read here as kitty's Super (what kitty, ghostty and
// WezTerm send for it in their legacy encoding).
type Mod uint16

const (
	ModShift Mod = 1 << iota
	ModAlt
	ModCtrl
	ModSuper
	ModHyper
	ModMeta
	ModCapsLock
	ModNumLock
	// ModPrivate marks a DECRPM reply about a DEC private mode (`CSI ?`).
	ModPrivate Mod = 1 << 15
	// modBad marks a modifier parameter past the eight bits (a sequence then unknown).
	modBad Mod = 1 << 14
)

// Type is a key's or a mouse button's event: a press (the default), a repeat or a release (kitty's flag 2), or a
// mouse motion.
type Type uint8

const (
	Press Type = iota
	Repeat
	Release
	Motion
)

// Event is one decoded input. Data points into the bytes given to Decode: it is valid until they are overwritten.
type Event struct {
	Kind    Kind
	Type    Type
	Mod     Mod
	Button  uint8
	Key     Key
	Shifted rune // kitty: the key with Shift, when it reports alternates (flag 4)
	Base    rune // kitty: the key on a PC-101 layout
	X, Y    int
	Data    []byte
}

// Decoder holds the state between events: whether a bracketed paste is open. The zero value is ready.
type Decoder struct {
	paste bool
}

// Bounds: a CSI sequence longer than maxCSI bytes, or an OSC, DCS, SOS, PM or APC string longer than maxString, is
// cut and given as KindUnknown (its rest is read as what it looks like).
const (
	maxCSI    = 128
	maxString = 4096
	maxParams = 8 // a kitty key has 3, in-band resize 5; DA1's list is read raw
	maxSub    = 4
	numMax    = 1 << 24 // a number saturates here
)

// pasteEnd ends a bracketed paste.
const pasteEnd = "\x1b[201~"

// Decode reads one event from the front of b and says how many bytes it took. With n == 0 the bytes are a prefix
// of a longer sequence: call again with more (a read appended), or with final set once no more is coming soon (a
// lone ESC is then the Escape key). With final set and b not empty, n is at least 1, except inside a bracketed paste
// when b is the start of the paste's end marker: those bytes wait for the rest (Reset gives the paste up). A caller
// keeps the bytes from n on for the next call.
func (d *Decoder) Decode(b []byte, final bool) (ev Event, n int) {
	if len(b) == 0 {
		return Event{}, 0
	}
	if c := b[0]; c >= 0x20 && c < 0x7f && !d.paste { // printable ASCII: the commonest input, inlined
		return Event{Kind: KindKey, Key: Key(c)}, 1
	}
	if d.paste {
		return d.pasted(b, final)
	}
	ev, n = decodeOne(b, final)
	switch ev.Kind {
	case KindPasteStart:
		d.paste = true
	}
	return ev, n
}

// pasted reads inside a bracketed paste: its text up to the end marker, as it is (a paste's ESC is text).
func (d *Decoder) pasted(b []byte, final bool) (Event, int) {
	i := index(b, pasteEnd)
	if i == 0 {
		d.paste = false
		return Event{Kind: KindPasteEnd}, len(pasteEnd)
	}
	if i > 0 {
		return Event{Kind: KindPaste, Data: b[:i]}, i
	}
	// no end marker: keep back a tail that may be its start
	k := len(b)
	for j := 1; j < len(pasteEnd) && j <= len(b); j++ {
		if string(b[len(b)-j:]) == pasteEnd[:j] {
			k = len(b) - j
		}
	}
	if k == 0 {
		// only the end marker's start: wait for the rest, even when final (a paste has no lone-ESC question to
		// settle, and its end must not be taken for text: the keys after it would be paste text for good)
		return Event{}, 0
	}
	return Event{Kind: KindPaste, Data: b[:k]}, k
}

// Reset ends a paste the decoder is in (a program that gives up on one, e.g. after a time with no end marker).
func (d *Decoder) Reset() { d.paste = false }

func index(b []byte, s string) int {
	return strings.Index(unsafe.String(unsafe.SliceData(b), len(b)), s)
}

func key(k Key, m Mod) Event { return Event{Kind: KindKey, Key: k, Mod: m} }

// decodeOne reads one event outside a paste.
func decodeOne(b []byte, final bool) (Event, int) {
	c := b[0]
	switch {
	case c == 0x1b:
		return escape(b, final)
	case c == '\r' || c == '\n':
		return key(KeyEnter, 0), 1
	case c == '\t':
		return key(KeyTab, 0), 1
	case c == 0x7f:
		return key(KeyBackspace, 0), 1
	case c == 0x08:
		return key(KeyBackspace, ModCtrl), 1
	case c == 0:
		return key(' ', ModCtrl), 1
	case c < 0x1b:
		return key(Key('a'+c-1), ModCtrl), 1
	case c < 0x20:
		return key(Key("\\]^_"[c-0x1c]), ModCtrl), 1
	case c < 0x80:
		return key(Key(c), 0), 1
	}
	if !final && !utf8.FullRune(b) {
		return Event{}, 0
	}
	r, n := utf8.DecodeRune(b)
	return key(Key(r), 0), n // an invalid byte: U+FFFD, one byte taken
}

// escape reads from an ESC.
func escape(b []byte, final bool) (Event, int) {
	if len(b) == 1 {
		if final {
			return key(KeyEscape, 0), 1
		}
		return Event{}, 0
	}
	switch b[1] {
	case '[':
		ev, n := csi(b, final)
		if n == 0 && final { // a CSI cut short: Alt-[ then the rest as keys
			return key('[', ModAlt), 2
		}
		return ev, n
	case 'O':
		if len(b) < 3 {
			if final {
				return key('O', ModAlt), 2
			}
			return Event{}, 0
		}
		if c := b[2]; c >= '2' && c <= '9' {
			// an older terminal's modified F1-F4 or arrow (ESC O 5 P: Ctrl-F1), the modifier as xterm's, less one
			if len(b) < 4 {
				if final {
					return key('O', ModAlt), 2
				}
				return Event{}, 0
			}
			if ev := ss3(b[3]); ev.Kind == KindKey {
				ev.Mod = Mod(c - '1')
				return ev, 4
			}
			return key('O', ModAlt), 2
		}
		if b[2] < 0x40 || b[2] > 0x7e { // no SS3 final: Alt-O, the byte read on its own
			return key('O', ModAlt), 2
		}
		return ss3(b[2]), 3
	case ']', 'P', 'X', '^', '_':
		return str(b, final)
	case 0x1b:
		// ESC ESC [ or ESC ESC O: Alt with a key's sequence (Alt-Up in some terminals); ESC ESC otherwise: the Escape
		// key, then the next ESC on its own
		if len(b) < 3 {
			if final {
				return key(KeyEscape, 0), 1
			}
			return Event{}, 0
		}
		if b[2] == '[' || b[2] == 'O' {
			ev, n := escape(b[1:], final)
			if n == 0 {
				return Event{}, 0
			}
			// a whole key sequence (not escape()'s Alt-[ or Alt-O for one cut short: then Escape, and the rest
			// read on its own)
			if ev.Kind == KindKey && n >= 3 {
				ev.Mod |= ModAlt
				return ev, n + 1
			}
		}
		return key(KeyEscape, 0), 1
	}
	ev, n := decodeOne(b[1:], final)
	if n == 0 {
		return Event{}, 0
	}
	ev.Mod |= ModAlt
	return ev, n + 1
}

// ss3 is ESC O x: the cursor keys in application mode, Home, End, F1 to F4, the keypad's Enter.
func ss3(c byte) Event {
	switch c {
	case 'A':
		return key(KeyUp, 0)
	case 'B':
		return key(KeyDown, 0)
	case 'C':
		return key(KeyRight, 0)
	case 'D':
		return key(KeyLeft, 0)
	case 'H':
		return key(KeyHome, 0)
	case 'F':
		return key(KeyEnd, 0)
	case 'P', 'Q', 'R', 'S':
		return key(KeyF1+Key(c-'P'), 0)
	case 'M':
		return key(KeyKPEnter, 0)
	}
	return Event{Kind: KindUnknown}
}

// str reads an OSC, DCS, SOS, PM or APC string to its terminator (ST, ESC \; BEL ends an OSC too).
func str(b []byte, final bool) (Event, int) {
	intro := b[1]
	for i := 2; i < len(b); i++ {
		if i > maxString {
			return Event{Kind: KindUnknown, Data: b[:i]}, i
		}
		switch {
		case b[i] == 0x07 && intro == ']':
			return strEvent(intro, b[2:i], b[:i+1]), i + 1
		case b[i] == 0x1b:
			if i+1 >= len(b) {
				if final {
					return Event{Kind: KindUnknown, Data: b[:i]}, i
				}
				return Event{}, 0
			}
			if b[i+1] == '\\' {
				return strEvent(intro, b[2:i], b[:i+2]), i + 2
			}
			// an ESC that is no ST: the string ends unterminated, the ESC starts what follows
			return Event{Kind: KindUnknown, Data: b[:i]}, i
		}
	}
	if final {
		return Event{Kind: KindUnknown, Data: b}, len(b)
	}
	return Event{}, 0
}

// strEvent: the replies the probe asks for; anything else is unknown.
func strEvent(intro byte, body, whole []byte) Event {
	switch intro {
	case ']':
		// OSC 10, 11, 12 ; colour
		if len(body) > 3 && body[0] == '1' && body[1] >= '0' && body[1] <= '2' && body[2] == ';' {
			return Event{Kind: KindColor, X: 10 + int(body[1]-'0'), Data: body[3:]}
		}
	case 'P':
		// XTGETTCAP: 1 + r payload (valid), 0 + r payload (refused)
		if len(body) >= 3 && (body[0] == '0' || body[0] == '1') && body[1] == '+' && body[2] == 'r' {
			return Event{Kind: KindCap, X: int(body[0] - '0'), Data: body[3:]}
		}
	}
	return Event{Kind: KindUnknown, Data: whole}
}

// params is a CSI sequence's parameters: up to maxParams fields, each up to maxSub colon-separated values; has
// marks the values given (bit field*maxSub+sub).
type params struct {
	v   [maxParams][maxSub]int32
	has uint32
	n   int // fields
	raw []byte
}

func (p *params) get(i, sub int, def int32) int32 {
	if i >= p.n || p.has&(1<<(i*maxSub+sub)) == 0 {
		return def
	}
	return p.v[i][sub]
}

// field is the raw bytes of field i (kitty's text: code points as colon-separated decimals).
func (p *params) field(i int) []byte {
	f, start := 0, 0
	for j, c := range p.raw {
		if c == ';' {
			if f == i {
				return p.raw[start:j]
			}
			f++
			start = j + 1
		}
	}
	if f == i {
		return p.raw[start:]
	}
	return nil
}

// csi reads ESC [ ... final. Its shape: a private marker (< = > ?), parameter bytes (digits, ; and :), intermediate
// bytes (space to /), a final byte (@ to ~).
func csi(b []byte, final bool) (Event, int) {
	i := 2
	var private byte
	if i < len(b) && b[i] >= '<' && b[i] <= '?' {
		private = b[i]
		i++
	}
	ps := i
	for i < len(b) && b[i] >= '0' && b[i] <= '?' { // parameter bytes (< = > ? past the first: no meaning here)
		i++
	}
	pe := i
	is := i
	for i < len(b) && b[i] >= 0x20 && b[i] <= 0x2f {
		i++
	}
	if i >= len(b) {
		if i > maxCSI {
			return Event{Kind: KindUnknown, Data: b[:maxCSI]}, maxCSI
		}
		return Event{}, 0 // more to come; with final set escape() makes it Alt-[
	}
	if i > maxCSI {
		return Event{Kind: KindUnknown, Data: b[:maxCSI]}, maxCSI
	}
	f := b[i]
	if f < 0x40 || f > 0x7e { // a byte no CSI holds: the sequence ends malformed before it
		return Event{Kind: KindUnknown, Data: b[:i]}, i
	}
	n := i + 1
	inter := b[is:i]
	var p params
	p.raw = b[ps:pe]
	parse(&p)
	ev := csiEvent(private, inter, f, &p, b[:n])
	if ev.Kind == KindMouse && f == 'M' && private == 0 && pe == ps && len(inter) == 0 {
		// X10 mouse: CSI M then three bytes, each a value + 32
		if len(b) < n+3 {
			if final {
				return Event{Kind: KindUnknown, Data: b}, len(b)
			}
			return Event{}, 0
		}
		cb, cx, cy := int(b[n])-32, int(b[n+1])-33, int(b[n+2])-33
		ev = mouse(cb, cx, cy, false)
		return ev, n + 3
	}
	return ev, n
}

// parse fills p from its raw bytes; numbers saturate at numMax, fields past maxParams and values past maxSub are
// dropped.
func parse(p *params) {
	if len(p.raw) == 0 {
		return
	}
	var f, s uint
	p.n = 1
	for _, c := range p.raw {
		switch {
		case c == ';':
			f++
			s = 0
			if f < maxParams {
				p.n = int(f) + 1
			}
		case c == ':':
			s++
		case c >= '0' && c <= '9':
			if f < maxParams && s < maxSub {
				p.has |= 1 << (f*maxSub + s)
				v := p.v[f][s]*10 + int32(c-'0')
				if v > numMax {
					v = numMax
				}
				p.v[f][s] = v
			}
		}
		// '<' to '?' inside the parameters: taken as nothing (csiEvent refuses such a sequence)
	}
}

// mods is xterm's and kitty's modifier parameter (1 + bits) and kitty's event type after a colon.
func mods(p *params, i int) (Mod, Type) {
	m := p.get(i, 0, 1) - 1
	if m < 0 {
		m = 0
	}
	t := p.get(i, 1, 1)
	ty := Press
	switch t {
	case 2:
		ty = Repeat
	case 3:
		ty = Release
	}
	if m > 0xff {
		return modBad, ty
	}
	return Mod(m), ty
}

// csiEvent maps a whole CSI sequence: unknown when its parameters hold a private marker's byte, or a modifier
// past eight bits.
func csiEvent(private byte, inter []byte, f byte, p *params, whole []byte) Event {
	for _, c := range p.raw {
		if c >= '<' {
			return Event{Kind: KindUnknown, Data: whole}
		}
	}
	ev := csiKind(private, inter, f, p, whole)
	if ev.Kind == KindKey && ev.Mod&modBad != 0 {
		return Event{Kind: KindUnknown, Data: whole}
	}
	return ev
}

func csiKind(private byte, inter []byte, f byte, p *params, whole []byte) Event {
	unknown := Event{Kind: KindUnknown, Data: whole}
	if len(inter) > 1 {
		return unknown
	}
	if len(inter) == 1 {
		// DECRPM: CSI ? mode ; value $ y (or without ? for an ANSI mode)
		if inter[0] == '$' && f == 'y' && (private == '?' || private == 0) && p.n == 2 {
			ev := Event{Kind: KindMode, X: int(p.get(0, 0, 0)), Y: int(p.get(1, 0, 0))}
			if private == '?' {
				ev.Mod = ModPrivate
			}
			return ev
		}
		return unknown
	}
	switch private {
	case '?':
		switch f {
		case 'c':
			return Event{Kind: KindDA1, Data: p.raw}
		case 'u':
			return Event{Kind: KindKittyFlags, X: int(p.get(0, 0, 0))}
		case 'R':
			return Event{Kind: KindCursor, Y: int(p.get(0, 0, 1)) - 1, X: int(p.get(1, 0, 1)) - 1}
		}
		return unknown
	case '<':
		if (f == 'M' || f == 'm') && p.n == 3 {
			ev := mouse(int(p.get(0, 0, 0)), int(p.get(1, 0, 1))-1, int(p.get(2, 0, 1))-1, f == 'm')
			return ev
		}
		return unknown
	case 0:
	default:
		return unknown
	}
	switch f {
	case 'A', 'B', 'C', 'D', 'E', 'F', 'H', 'P', 'Q', 'S':
		// CSI 1 ; m X: a cursor key or F1-F4 with modifiers (kitty: 1 ; m:t)
		if p.n > 2 || (p.n >= 1 && p.get(0, 0, 1) != 1) {
			return unknown
		}
		m, t := mods(p, 1)
		ev := key(letterKey(f), m)
		ev.Type = t
		return ev
	case 'R':
		// xterm's F3 with modifiers is CSI 1 ; m R, as a cursor report of row 1 is: taken as F3 (this package never
		// asks for an unmarked report; the probe asks none). Another row is a cursor report.
		if p.n <= 2 && p.get(0, 0, 1) == 1 {
			m, t := mods(p, 1)
			ev := key(KeyF3, m)
			ev.Type = t
			return ev
		}
		if p.n == 2 {
			return Event{Kind: KindCursor, Y: int(p.get(0, 0, 1)) - 1, X: int(p.get(1, 0, 1)) - 1}
		}
		return unknown
	case 'Z':
		if p.n > 2 {
			return unknown
		}
		m, _ := mods(p, 1)
		return key(KeyTab, m|ModShift)
	case 'I':
		if p.n == 0 {
			return Event{Kind: KindFocus}
		}
	case 'O':
		if p.n == 0 {
			return Event{Kind: KindBlur}
		}
	case 'M':
		if p.n == 0 {
			return Event{Kind: KindMouse} // X10: csi() reads its three bytes
		}
	case 't':
		if p.n >= 3 && p.get(0, 0, 0) == 48 {
			return Event{Kind: KindResize, Y: int(p.get(1, 0, 0)), X: int(p.get(2, 0, 0))}
		}
	case '~':
		return tilde(p, whole)
	case 'u':
		return kitty(p, whole)
	}
	return unknown
}

func letterKey(f byte) Key {
	switch f {
	case 'A':
		return KeyUp
	case 'B':
		return KeyDown
	case 'C':
		return KeyRight
	case 'D':
		return KeyLeft
	case 'E':
		return keyKPBegin
	case 'F':
		return KeyEnd
	case 'H':
		return KeyHome
	case 'P':
		return KeyF1
	case 'Q':
		return KeyF2
	}
	return KeyF4 // 'S'
}

// tildeKeys: CSI n ~ by n (0: none).
var tildeKeys = [35]Key{
	1: KeyHome, 2: KeyInsert, 3: KeyDelete, 4: KeyEnd, 5: KeyPageUp, 6: KeyPageDown, 7: KeyHome, 8: KeyEnd,
	11: KeyF1, 12: KeyF2, 13: KeyF3, 14: KeyF4, 15: KeyF5,
	17: KeyF6, 18: KeyF7, 19: KeyF8, 20: KeyF9, 21: KeyF10,
	23: KeyF11, 24: KeyF12, 25: KeyF13, 26: KeyF13 + 1, 28: KeyF13 + 2, 29: KeyF13 + 3,
	31: KeyF13 + 4, 32: KeyF13 + 5, 33: KeyF13 + 6, 34: KeyF13 + 7,
}

// tilde is CSI n ; m ~: the editing and function keys, the paste's brackets, modifyOtherKeys' CSI 27 ; m ; k ~.
func tilde(p *params, whole []byte) Event {
	n := p.get(0, 0, -1)
	switch {
	case n == 200 && p.n == 1:
		return Event{Kind: KindPasteStart}
	case n == 201 && p.n == 1:
		return Event{Kind: KindPasteEnd} // an end with no start: told, nothing else
	case n == 27 && p.n == 3:
		m, _ := mods(p, 1)
		k := legacyCode(p.get(2, 0, -1))
		if k == 0 {
			break
		}
		return key(k, m)
	case n == 57427 && p.n <= 2:
		m, t := mods(p, 1)
		ev := key(keyKPBegin, m)
		ev.Type = t
		return ev
	case n >= 0 && int(n) < len(tildeKeys) && tildeKeys[n] != 0 && p.n <= 2:
		m, t := mods(p, 1)
		ev := key(tildeKeys[n], m)
		ev.Type = t
		return ev
	}
	return Event{Kind: KindUnknown, Data: whole}
}

// legacyCode is a key code of modifyOtherKeys or kitty: the C0 keys' codes as named keys, a scalar value as itself,
// kitty's private-use keys as theirs; 0 for none.
//
//go:noinline
func legacyCode(c int32) Key {
	switch {
	case c == 27:
		return KeyEscape
	case c == 13:
		return KeyEnter
	case c == 9:
		return KeyTab
	case c == 127 || c == 8:
		return KeyBackspace
	case c >= kittyFirst && c <= kittyLast:
		return keyCapsLock + Key(c-kittyFirst)
	case c < 0x20 || c > utf8.MaxRune || (c >= 0xd800 && c <= 0xdfff):
		return 0
	}
	return Key(c)
}

// kitty is CSI code:shifted:base ; mods:event ; text u.
func kitty(p *params, whole []byte) Event {
	if p.n == 0 || p.n > 3 {
		return Event{Kind: KindUnknown, Data: whole}
	}
	m, t := mods(p, 1)
	code := p.get(0, 0, -1)
	var k Key
	if code == 0 && p.n == 3 {
		// text with no key: its first code point
		k = legacyCode(p.get(2, 0, -1))
	} else {
		k = legacyCode(code)
	}
	if k == 0 {
		return Event{Kind: KindUnknown, Data: whole}
	}
	ev := key(k, m)
	ev.Type = t
	if s := p.get(0, 1, -1); s > 0 && legacyCode(s) == Key(s) {
		ev.Shifted = rune(s)
	}
	if s := p.get(0, 2, -1); s > 0 && legacyCode(s) == Key(s) {
		ev.Base = rune(s)
	}
	if p.n == 3 {
		ev.Data = p.field(2)
	}
	return ev
}

// mouse is an SGR or X10 mouse report's button code and place.
func mouse(cb, x, y int, release bool) Event {
	ev := Event{Kind: KindMouse, X: x, Y: y}
	if cb&4 != 0 {
		ev.Mod |= ModShift
	}
	if cb&8 != 0 {
		ev.Mod |= ModAlt
	}
	if cb&16 != 0 {
		ev.Mod |= ModCtrl
	}
	ev.Button = uint8(cb&3 | cb&(64|128))
	switch {
	case release:
		ev.Type = Release
	case cb&32 != 0:
		ev.Type = Motion
	}
	if ev.X < 0 {
		ev.X = 0
	}
	if ev.Y < 0 {
		ev.Y = 0
	}
	return ev
}
