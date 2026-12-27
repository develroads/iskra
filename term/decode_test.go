package term

import (
	"strconv"
	"strings"
	"testing"
)

// desc is an event in words, for the vectors.
func desc(ev Event) string {
	var b strings.Builder
	mod := func() {
		for i, n := range []string{"shift", "alt", "ctrl", "super", "hyper", "meta", "caps", "num"} {
			if ev.Mod&(1<<i) != 0 {
				b.WriteString(n + "+")
			}
		}
	}
	switch ev.Kind {
	case KindKey:
		mod()
		b.WriteString(keyName(ev.Key))
		switch ev.Type {
		case Repeat:
			b.WriteString(" repeat")
		case Release:
			b.WriteString(" release")
		}
		if ev.Shifted != 0 {
			b.WriteString(" shifted=" + string(ev.Shifted))
		}
		if ev.Base != 0 {
			b.WriteString(" base=" + string(ev.Base))
		}
		if ev.Data != nil {
			b.WriteString(" text=" + string(ev.Data))
		}
	case KindPasteStart:
		b.WriteString("paste-start")
	case KindPaste:
		b.WriteString("paste " + strconv.Quote(string(ev.Data)))
	case KindPasteEnd:
		b.WriteString("paste-end")
	case KindMouse:
		b.WriteString("mouse ")
		mod()
		b.WriteString(strconv.Itoa(int(ev.Button)))
		b.WriteString([]string{" press", "", " release", " motion"}[ev.Type])
		b.WriteString(" " + strconv.Itoa(ev.X) + "," + strconv.Itoa(ev.Y))
	case KindFocus:
		b.WriteString("focus")
	case KindBlur:
		b.WriteString("blur")
	case KindResize:
		b.WriteString("resize " + strconv.Itoa(ev.X) + "x" + strconv.Itoa(ev.Y))
	case KindDA1:
		b.WriteString("da1 " + string(ev.Data))
	case KindMode:
		b.WriteString("mode " + strconv.Itoa(ev.X) + "=" + strconv.Itoa(ev.Y))
		if ev.Mod&ModPrivate != 0 {
			b.WriteString(" private")
		}
	case KindKittyFlags:
		b.WriteString("kitty-flags " + strconv.Itoa(ev.X))
	case KindCap:
		b.WriteString("cap " + strconv.Itoa(ev.X) + " " + string(ev.Data))
	case KindColor:
		b.WriteString("color " + strconv.Itoa(ev.X) + " " + string(ev.Data))
	case KindCursor:
		b.WriteString("cursor " + strconv.Itoa(ev.Y) + "," + strconv.Itoa(ev.X))
	case KindUnknown:
		b.WriteString("unknown " + strconv.Quote(string(ev.Data)))
	default:
		b.WriteString("none")
	}
	return b.String()
}

// The kitty keys without a name of their own in the package.
const (
	keyScrollLock     = keyCapsLock + 1
	keyNumLock        = keyCapsLock + 2
	keyPrintScreen    = keyCapsLock + 3
	keyPause          = keyCapsLock + 4
	keyMenu           = keyCapsLock + 5
	keyF35            = keyCapsLock + 57398 - kittyFirst
	keyKPSeparator    = keyCapsLock + 57416 - kittyFirst
	keyKPLeft         = keyCapsLock + 57417 - kittyFirst // KP_LEFT .. KP_DELETE: Left, Right, Up, Down, PageUp,
	keyKPDelete       = keyCapsLock + 57426 - kittyFirst // PageDown, Home, End, Insert, Delete
	keyMediaPlay      = keyCapsLock + 57428 - kittyFirst // MEDIA_PLAY .. MEDIA_RECORD, then the volume keys
	keyMuteVolume     = keyCapsLock + 57440 - kittyFirst
	keyLeftShift      = keyCapsLock + 57441 - kittyFirst // LEFT_SHIFT .. RIGHT_META, then ISO levels 3 and 5
	keyIsoLevel5Shift = keyCapsLock + kittyLast - kittyFirst
)

func keyName(k Key) string {
	names := map[Key]string{KeyEscape: "esc", KeyEnter: "enter", KeyTab: "tab", KeyBackspace: "backspace",
		KeyInsert: "insert", KeyDelete: "delete", KeyLeft: "left", KeyRight: "right", KeyUp: "up", KeyDown: "down",
		KeyPageUp: "pgup", KeyPageDown: "pgdn", KeyHome: "home", KeyEnd: "end", keyCapsLock: "capslock",
		keyScrollLock: "scrolllock", keyNumLock: "numlock", keyPrintScreen: "printscreen", keyPause: "pause",
		keyMenu: "menu", KeyKPDecimal: "kp.", KeyKPDivide: "kp/", KeyKPMultiply: "kp*", KeyKPSubtract: "kp-",
		KeyKPAdd: "kp+", KeyKPEnter: "kpenter", KeyKPEqual: "kp=", keyKPSeparator: "kpsep", keyKPLeft: "kpleft",
		keyKPDelete: "kpdelete", keyKPBegin: "kpbegin", keyMediaPlay: "play", keyMuteVolume: "mute",
		keyLeftShift: "leftshift", keyIsoLevel5Shift: "iso5"}
	if n, ok := names[k]; ok {
		return n
	}
	switch {
	case k >= KeyF1 && k <= KeyF12:
		return "f" + strconv.Itoa(int(k-KeyF1)+1)
	case k >= KeyF13 && k <= keyF35:
		return "f" + strconv.Itoa(int(k-KeyF13)+13)
	case k >= KeyKP0 && k <= KeyKP0+9:
		return "kp" + strconv.Itoa(int(k-KeyKP0))
	case k < 0x110000:
		return string(rune(k))
	}
	return "key" + strconv.Itoa(int(k))
}

// all decodes b whole (final), event by event.
func all(b []byte) []string {
	var d Decoder
	var out []string
	for len(b) > 0 {
		ev, n := d.Decode(b, true)
		if n == 0 && d.paste {
			out = append(out, "waits "+strconv.Quote(string(b)))
			break
		}
		if n <= 0 || n > len(b) {
			panic("no progress")
		}
		out = append(out, desc(ev))
		b = b[n:]
	}
	return out
}

// TestDecodeVectors: xterm's legacy keys (its ctlseqs: PC-style function keys, the cursor keys in normal and
// application mode, the modifier parameter), the kitty keyboard protocol's functional keys and its examples, and
// the other sequences the decoder reads.
func TestDecodeVectors(t *testing.T) {
	for _, v := range []struct{ in, want string }{
		// C0 and text
		{"a", "a"}, {"A", "A"}, {"\r", "enter"}, {"\n", "enter"}, {"\t", "tab"}, {"\x7f", "backspace"},
		{"\x08", "ctrl+backspace"}, {"\x01", "ctrl+a"}, {"\x03", "ctrl+c"}, {"\x1a", "ctrl+z"},
		{"\x00", "ctrl+ "}, {"\x1c", "ctrl+\\"}, {"\x1d", "ctrl+]"}, {"\x1f", "ctrl+_"},
		{"é", "é"}, {"€", "€"}, {"😀", "😀"}, {"\xff", "\ufffd"}, {"\xe2\x82", "\ufffd|\ufffd"},
		// Escape and Alt
		{"\x1b", "esc"}, {"\x1ba", "alt+a"}, {"\x1b\x01", "alt+ctrl+a"}, {"\x1b\r", "alt+enter"},
		{"\x1b\x1b", "esc|esc"}, {"\x1b\x1b[A", "alt+up"}, {"\x1b[", "alt+["}, {"\x1bO", "alt+O"},
		// xterm: cursor keys, normal and application mode, with modifiers
		{"\x1b[A", "up"}, {"\x1b[B", "down"}, {"\x1b[C", "right"}, {"\x1b[D", "left"},
		{"\x1b[H", "home"}, {"\x1b[F", "end"}, {"\x1bOA", "up"}, {"\x1bOD", "left"}, {"\x1bOH", "home"},
		{"\x1bOF", "end"}, {"\x1b[1;2A", "shift+up"}, {"\x1b[1;3B", "alt+down"}, {"\x1b[1;5C", "ctrl+right"},
		{"\x1b[1;6D", "shift+ctrl+left"}, {"\x1b[1;8H", "shift+alt+ctrl+home"}, {"\x1b[1;9F", "super+end"},
		// xterm: PC-style function keys
		{"\x1bOP", "f1"}, {"\x1bOQ", "f2"}, {"\x1bOR", "f3"}, {"\x1bOS", "f4"},
		{"\x1b[1;2P", "shift+f1"}, {"\x1b[1;5Q", "ctrl+f2"}, {"\x1b[1;3R", "alt+f3"}, {"\x1b[1;5S", "ctrl+f4"},
		{"\x1b[15~", "f5"}, {"\x1b[17~", "f6"}, {"\x1b[18~", "f7"}, {"\x1b[19~", "f8"}, {"\x1b[20~", "f9"},
		{"\x1b[21~", "f10"}, {"\x1b[23~", "f11"}, {"\x1b[24~", "f12"}, {"\x1b[15;2~", "shift+f5"},
		{"\x1b[24;5~", "ctrl+f12"}, {"\x1b[25~", "f13"}, {"\x1b[34~", "f20"},
		// xterm: the editing keypad
		{"\x1b[2~", "insert"}, {"\x1b[3~", "delete"}, {"\x1b[5~", "pgup"}, {"\x1b[6~", "pgdn"},
		{"\x1b[1~", "home"}, {"\x1b[4~", "end"}, {"\x1b[7~", "home"}, {"\x1b[8~", "end"},
		{"\x1b[3;5~", "ctrl+delete"}, {"\x1b[5;3~", "alt+pgup"}, {"\x1b[Z", "shift+tab"},
		{"\x1bOM", "kpenter"},
		// xterm: modifyOtherKeys (CSI 27 ; m ; k ~)
		{"\x1b[27;5;105~", "ctrl+i"}, {"\x1b[27;6;59~", "shift+ctrl+;"}, {"\x1b[27;5;13~", "ctrl+enter"},
		{"\x1b[27;2;9~", "shift+tab"},
		// kitty: functional keys (its table)
		{"\x1b[27u", "esc"}, {"\x1b[13u", "enter"}, {"\x1b[9u", "tab"}, {"\x1b[127u", "backspace"},
		{"\x1b[2;5~", "ctrl+insert"}, {"\x1b[1;5D", "ctrl+left"}, {"\x1b[1;5E", "ctrl+kpbegin"},
		{"\x1b[57427~", "kpbegin"},
		{"\x1b[57358u", "capslock"}, {"\x1b[57359u", "scrolllock"}, {"\x1b[57360u", "numlock"},
		{"\x1b[57361u", "printscreen"}, {"\x1b[57362u", "pause"}, {"\x1b[57363u", "menu"},
		{"\x1b[57376u", "f13"}, {"\x1b[57398u", "f35"}, {"\x1b[57399u", "kp0"}, {"\x1b[57408u", "kp9"},
		{"\x1b[57409u", "kp."}, {"\x1b[57410u", "kp/"}, {"\x1b[57411u", "kp*"}, {"\x1b[57412u", "kp-"},
		{"\x1b[57413u", "kp+"}, {"\x1b[57414u", "kpenter"}, {"\x1b[57415u", "kp="}, {"\x1b[57416u", "kpsep"},
		{"\x1b[57417u", "kpleft"}, {"\x1b[57426u", "kpdelete"}, {"\x1b[57428u", "play"},
		{"\x1b[57440u", "mute"}, {"\x1b[57441u", "leftshift"}, {"\x1b[57454u", "iso5"},
		{"\x1b[13~", "f3"}, {"\x1b[1P", "f1"}, {"\x1b[11~", "f1"}, {"\x1b[14~", "f4"},
		// kitty: modifiers (1 + bits), event types, alternates, text; its examples
		{"\x1b[97;5u", "ctrl+a"}, {"\x1b[99;5u", "ctrl+c"}, {"\x1b[97;3u", "alt+a"},
		{"\x1b[97;2;65u", "shift+a text=65"}, {"\x1b[105;6u", "shift+ctrl+i"}, {"\x1b[59;6u", "shift+ctrl+;"},
		{"\x1b[97;9u", "super+a"}, {"\x1b[97;17u", "hyper+a"}, {"\x1b[97;33u", "meta+a"},
		{"\x1b[97;65u", "caps+a"}, {"\x1b[97;129u", "num+a"}, {"\x1b[97;1:2u", "a repeat"},
		{"\x1b[97;1:3u", "a release"}, {"\x1b[97;5:1u", "ctrl+a"}, {"\x1b[27;1:3u", "esc release"},
		{"\x1b[1;1:3A", "up release"}, {"\x1b[3;1:2~", "delete repeat"},
		{"\x1b[97:65;2u", "shift+a shifted=A"}, {"\x1b[1089::99;5u", "ctrl+с base=c"},
		{"\x1b[97:65:97;2u", "shift+a shifted=A base=a"}, {"\x1b[0;;229u", "å text=229"},
		{"\x1b[97;;97u", "a text=97"},
		// replies
		{"\x1b[?62;22c", "da1 62;22"}, {"\x1b[?1;2c", "da1 1;2"}, {"\x1b[?2026;2$y", "mode 2026=2 private"},
		{"\x1b[?2027;0$y", "mode 2027=0 private"}, {"\x1b[4;1$y", "mode 4=1"}, {"\x1b[?1u", "kitty-flags 1"},
		{"\x1b[?0u", "kitty-flags 0"}, {"\x1bP1+r524742=382F382F38\x1b\\", "cap 1 524742=382F382F38"},
		{"\x1bP0+r524742\x1b\\", "cap 0 524742"}, {"\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\", "color 11 rgb:1e1e/1e1e/2e2e"},
		{"\x1b]11;rgb:ff/ff/ff\a", "color 11 rgb:ff/ff/ff"}, {"\x1b[?12;40R", "cursor 11,39"},
		{"\x1b[12;40R", "cursor 11,39"}, {"\x1b[48;50;120;1000;2400t", "resize 120x50"},
		// focus, mouse
		{"\x1b[I", "focus"}, {"\x1b[O", "blur"}, {"\x1b[<0;10;5M", "mouse 0 press 9,4"},
		{"\x1b[<0;10;5m", "mouse 0 release 9,4"}, {"\x1b[<2;1;1M", "mouse 2 press 0,0"},
		{"\x1b[<64;3;4M", "mouse 64 press 2,3"}, {"\x1b[<65;3;4M", "mouse 65 press 2,3"},
		{"\x1b[<16;3;4M", "mouse ctrl+0 press 2,3"}, {"\x1b[<35;7;8M", "mouse 3 motion 6,7"},
		{"\x1b[M !!", "mouse 0 press 0,0"}, {"\x1b[M#*+", "mouse 3 press 9,10"},
		// paste: its bytes are text, never keys
		{"\x1b[200~ab\x1b[A\r\x1b[201~", "paste-start|paste \"ab\\x1b[A\\r\"|paste-end"},
		{"\x1b[200~\x1b[201~x", "paste-start|paste-end|x"}, {"\x1b[201~", "paste-end"},
		// unknown, malformed, bounded
		{"\x1b[99X", "unknown \"\\x1b[99X\""}, {"\x1b[1;2;3;4A", "unknown \"\\x1b[1;2;3;4A\""},
		{"\x1b[1\x01", "unknown \"\\x1b[1\"|ctrl+a"}, {"\x1b]52;c;aGk=\a", "unknown \"\\x1b]52;c;aGk=\\a\""},
		{"\x1b]0;x\x1bq", "unknown \"\\x1b]0;x\"|alt+q"}, {"\x1b_Gx\x1b\\", "unknown \"\\x1b_Gx\\x1b\\\\\""},
		{"\x1bOZ", "unknown \"\""}, {"\x1b[99999999999u", "unknown \"\\x1b[99999999999u\""},
		{"\x1b[55296u", "unknown \"\\x1b[55296u\""},
		// SS3 with no final byte, a private marker's byte inside the parameters, a modifier past
		// eight bits, ESC ESC [ cut short
		{"\x1bO\x1b[A", "alt+O|up"}, {"\x1bOéx", "alt+O|é|x"},
		{"\x1b[1<5A", "unknown \"\\x1b[1<5A\""}, {"\x1b[1;4294967297A", "unknown \"\\x1b[1;4294967297A\""},
		{"\x1b[97;257u", "unknown \"\\x1b[97;257u\""}, {"\x1b[97;256u", "shift+alt+ctrl+super+hyper+meta+caps+num+a"},
		{"\x1b\x1b[", "esc|alt+["}, {"\x1b\x1bO", "esc|alt+O"},
		// an older terminal's modified SS3 keys
		{"\x1bO5P", "ctrl+f1"}, {"\x1bO2S", "shift+f4"}, {"\x1bO3A", "alt+up"}, {"\x1bO5x", "alt+O|5|x"},
		{"\x1bO5", "alt+O|5"},
	} {
		got := strings.Join(all([]byte(v.in)), "|")
		if got != v.want {
			t.Errorf("%q: %s, want %s", v.in, got, v.want)
		}
	}
}

func all2(d *Decoder, b []byte) []string {
	var out []string
	for len(b) > 0 {
		ev, n := d.Decode(b, true)
		if n == 0 {
			break
		}
		out = append(out, desc(ev))
		b = b[n:]
	}
	return out
}

// A sequence split anywhere: not final, the decoder waits (n == 0) and then reads it whole.
func TestDecodeSplit(t *testing.T) {
	for _, s := range []string{"\x1b[1;5A", "\x1b[97;5u", "\x1bOP", "€", "\x1b]11;rgb:1/2/3\x1b\\", "\x1b[M !!",
		"\x1bP1+r524742\x1b\\", "\x1b[<0;10;5M", "\x1b\x1b[A"} {
		for cut := 1; cut < len(s); cut++ {
			var d Decoder
			if ev, n := d.Decode([]byte(s[:cut]), false); n != 0 {
				t.Errorf("%q cut at %d: %s taken (%d bytes) before the rest came", s, cut, desc(ev), n)
			}
			ev, n := d.Decode([]byte(s), false)
			if n != len(s) {
				t.Errorf("%q: %d of %d bytes (%s)", s, n, len(s), desc(ev))
			}
		}
	}
	// a paste's end marker split across reads: the text before it given, the marker's start kept back
	var d Decoder
	d.Decode([]byte("\x1b[200~"), false)
	ev, n := d.Decode([]byte("abc\x1b[20"), false)
	if desc(ev) != `paste "abc"` || n != 3 {
		t.Fatalf("%s %d", desc(ev), n)
	}
	if _, n := d.Decode([]byte("\x1b[20"), false); n != 0 {
		t.Fatal("the marker's start given as text")
	}
	if ev, n := d.Decode([]byte("\x1b[201~"), false); ev.Kind != KindPasteEnd || n != 6 {
		t.Fatal(desc(ev))
	}
	// the end marker cut where a read ended and the input went quiet (final): its start is not taken for text, and
	// the keys after the paste are keys (Enter was once paste text for good)
	d = Decoder{}
	d.Decode([]byte("\x1b[200~"), true)
	if ev, n := d.Decode([]byte("abc\x1b[20"), true); desc(ev) != `paste "abc"` || n != 3 {
		t.Fatal(desc(ev), n)
	}
	if _, n := d.Decode([]byte("\x1b[20"), true); n != 0 {
		t.Fatal("the marker's start given as text")
	}
	if got := strings.Join(all2(&d, []byte("\x1b[201~\r")), "|"); got != "paste-end|enter" {
		t.Fatal(got)
	}
	d.Decode([]byte("\x1b[200~"), true)
	d.Reset()
	if ev, _ := d.Decode([]byte("\r"), true); ev.Key != KeyEnter {
		t.Fatal("Reset left the paste open")
	}
	// a long CSI is cut at its bound
	long := "\x1b[" + strings.Repeat("1;", 200) + "A"
	if ev, n := d.Decode([]byte(long), false); ev.Kind != KindUnknown || n != maxCSI {
		t.Fatal(desc(ev), n)
	}
}

func TestParseColor(t *testing.T) {
	for _, v := range []struct {
		in   string
		want [3]uint16
		ok   bool
	}{
		{"rgb:ffff/0000/8080", [3]uint16{0xffff, 0, 0x8080}, true},
		{"rgb:f/0/8", [3]uint16{0xffff, 0, 0x8888}, true},
		{"rgb:ff/00/80", [3]uint16{0xffff, 0, 0x8080}, true},
		{"rgb:fffff/0/0", [3]uint16{}, false}, {"rgb:/0/0", [3]uint16{}, false}, {"rgb:1/2", [3]uint16{}, false},
		{"rgb:1/2/3/", [3]uint16{}, false}, {"rgba:1/2/3", [3]uint16{}, false}, {"rgb:g/0/0", [3]uint16{}, false},
	} {
		got, ok := parseColor([]byte(v.in))
		if ok != v.ok || ok && got != v.want {
			t.Errorf("%s: %v %v", v.in, got, ok)
		}
	}
}
