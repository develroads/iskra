package term

import (
	"os"
	"time"
)

// Caps is what the terminal can do, as the probe learned it: one burst of queries, DA1 last
// as the sentinel (its reply means every earlier reply has come or never will), read for at most ProbeLimit.
type Caps struct {
	// Answered: DA1 came back within the limit (the replies below are all there are).
	Answered bool
	// Sync: synchronized output (mode 2026). Clusters: grapheme clusters (2027). Resize: in-band resize (2048).
	Sync, Clusters, Resize bool
	// Kitty: the kitty keyboard protocol (its flags reply came); KittyFlags the flags it reported.
	Kitty      bool
	KittyFlags int
	// TrueColor: 24-bit colour (XTGETTCAP RGB, COLORTERM, or Windows Terminal's WT_SESSION).
	TrueColor bool
	// Background is the background colour (OSC 11), 16 bits a channel, when HasBackground; Dark when it is dark.
	Background    [3]uint16
	HasBackground bool
	Dark          bool
	// Took is how long the probe took (0 when it was not sent).
	Took time.Duration
}

// ProbeLimit bounds the probe's wait.
const ProbeLimit = 100 * time.Millisecond

// The burst: DECRQM for 2026, 2027 and 2048, the kitty flags, XTGETTCAP for RGB, OSC 11, then DA1; inside a saved
// cursor (DECSC), and after it the cursor put back (DECRC) and the line erased from it: a terminal that shows a query
// it does not know (Terminal.app reached over ssh, where TERM_PROGRAM is not forwarded, prints DECRQM's final p and
// XTGETTCAP's payload: 11 columns, measured) is left as it was. The cursor is where the program's output ends, so
// nothing of the program's is to its right.
const probeBurst = "\x1b7\x1b[?2026$p\x1b[?2027$p\x1b[?2048$p\x1b[?u\x1bP+q524742\x1b\\\x1b]11;?\x1b\\\x1b[c" +
	"\x1b8\x1b[K"

// Probe learns the terminal's capabilities, once (later calls give the first answer). It sends nothing when the
// mode is Plain or Basic (Terminal.app, TERM=dumb, the app's Term variable "basic": a terminal that prints what it
// does not know), when In or Out is no terminal, and on Windows, where nothing reads the replies: the capabilities are then the environment's (COLORTERM,
// WT_SESSION). A key typed during the probe is kept for Read, and so is the start of a reply that the limit cut, until its
// rest comes.
func (t *Term) Probe() Caps {
	stopping.Lock()
	defer stopping.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.resumes%2 != 0 { // a stop under way: the terminal is the shell's until the fg
		t.mu.Unlock()
		time.Sleep(time.Millisecond)
		t.mu.Lock()
	}
	if t.caps.Took != 0 || t.caps.Answered || t.ended {
		return t.caps
	}
	if ct := os.Getenv("COLORTERM"); ct == "truecolor" || ct == "24bit" || os.Getenv("WT_SESSION") != "" {
		t.caps.TrueColor = true
	}
	if !probeReads || t.Mode.Rung != Rich || t.Mode.Basic || !t.tty || !t.Mode.Terminal || t.Out == nil {
		return t.caps
	}
	start := time.Now()
	p := polled(t.stateOf(t.level))
	if setState(t.in, t.out, &p) != nil {
		return t.caps
	}
	t.asked = start
	t.owed = 1 // DA1's reply, the sentinel
	t.guardLocked()
	if _, err := t.Out.WriteString(probeBurst); err != nil {
		t.endPollLocked()
		return t.caps
	}
	t.owed -= t.readReplies(start, false, 1)
	t.caps.Answered = t.owed == 0 // every reply is in: nothing late to drain
	t.silent = !t.caps.Answered
	t.caps.Took = time.Since(start)
	if t.caps.Took == 0 {
		t.caps.Took = 1
	}
	t.endPollLocked()
	if !t.changedLocked() {
		t.unguardLocked() // nothing of the program's own changed: the signals' own way again
	}
	return t.caps
}

// endPollLocked puts back the line discipline this program had before the probe.
func (t *Term) endPollLocked() {
	s := t.stateOf(t.level)
	setState(t.in, t.out, &s)
}

// probeSlice: the longest single wait for a reply.
const probeSlice = 10 * time.Millisecond

// lateLimit is how long after the probe was sent a reply may still come: over a link slower than that the replies are keys.
const lateLimit = time.Second

// maxHeld is the most of a cut sequence that is held: the answers are far shorter.
const maxHeld = 256

// lateLocked: an answer to the probe may still come.
func (t *Term) lateLocked() bool { return t.owed > 0 && time.Since(t.asked) < lateLimit }

// readReplies reads until want DA1 replies have come or the limit from start. What is no reply is kept for Read; in a drain
// not the reports of the mouse and the focus, whose modes are off. It waits on the terminal (select) no longer than the limit
// leaves, and gives how many DA1 replies it read.
func (t *Term) readReplies(start time.Time, drain bool, want int) (seen int) {
	var buf [1024]byte
	var d Decoder
	n := copy(buf[:], t.pend[t.npend-t.cut:t.npend]) // a reply's start, read before: its rest comes
	t.dropCut()
	for {
		left := ProbeLimit - time.Since(start)
		if left <= 0 {
			break
		}
		// in slices of 10 ms: a system's timer runs late by a share of its length (darwin's select: 6-8 ms on 100,
		// measured)
		ready, ok := readable(t.in, min(left, probeSlice))
		if !ok || !ready && want == 0 { // want 0: what is there, no more
			break
		}
		if !ready {
			continue
		}
		k, err := read(t.in, buf[n:])
		if err != nil || k == 0 {
			break
		}
		n += k
		i := 0
		for i < n {
			ev, m := d.Decode(buf[i:n], false)
			if m == 0 {
				break
			}
			switch {
			case ev.Kind == KindDA1:
				if seen++; seen == want {
					t.silent = false
					t.keep(buf[i+m : n])
					return seen
				}
			case drain && (ev.Kind == KindMouse || ev.Kind == KindFocus || ev.Kind == KindBlur):
			default:
				t.note(&ev, buf[i:i+m])
			}
			i += m
		}
		copy(buf[:], buf[i:n])
		n -= i
		if n == len(buf) { // a sequence longer than the buffer: dropped
			n = 0
		}
	}
	// what the limit cut: a lone ESC (the Escape key) or a rune's first bytes are Read's, and so is a longer sequence's
	// start, held until its rest comes
	if n == 1 || n > 0 && buf[0] != 0x1b {
		t.keep(buf[:n])
	} else if _, more := sequence(buf[:n]); more && !drain && n <= maxHeld {
		t.keep(buf[:n])
		t.cut = n
	}
	return seen
}

// dropCut forgets the reply's start that is held.
func (t *Term) dropCut() {
	clear(t.pend[t.npend-t.cut : t.npend])
	t.npend -= t.cut
	t.cut = 0
}

// sequence is how long the escape sequence at b's start is, 0 where it is not whole; more: what there is may be the start of
// one. A reply to the probe is only what a reply can be: a key typed behind its start is no part of it.
func sequence(b []byte) (n int, more bool) {
	if len(b) == 0 || b[0] != 0x1b {
		return 0, false
	}
	if len(b) == 1 {
		return 0, true
	}
	lit := func(i int, s string) int { // past s at i, len(b) where b ends within it, -1 where it is not there
		for k := 0; k < len(s) && i < len(b); i, k = i+1, k+1 {
			if b[i] != s[k] {
				return -1
			}
		}
		return i
	}
	i := 0
	switch {
	case b[1] == '[' && len(b) > 2 && b[2] == '?': // DECRPM, the kitty flags, DA1
		for i = 3; i < len(b) && (b[i] >= '0' && b[i] <= '9' || b[i] == ';'); i++ {
		}
		switch {
		case i == len(b):
			return 0, true
		case b[i] == '$':
			if i = lit(i, "$y"); i < 0 {
				return 0, false
			}
			if b[len(b)-1] == '$' && i == len(b) {
				return 0, true
			}
			return i, false
		case b[i] == 'u' || b[i] == 'c':
			return i + 1, false
		}
		return 0, false
	case b[1] == ']': // OSC 11
		if i = lit(2, "11;rgb"); i >= 0 && i < len(b) && b[i] == 'a' {
			i++
		}
		if i >= 0 {
			i = lit(i, ":")
		}
	case b[1] == 'P': // XTGETTCAP
		if i = 2; i < len(b) {
			if b[i] != '0' && b[i] != '1' {
				return 0, false
			}
			i = lit(3, "+r")
		}
	default: // a key's, a paste's: as the decoder has it
		var d Decoder
		_, n = d.Decode(b, false)
		return n, n == 0
	}
	if i < 0 {
		return 0, false
	}
	for ; i < len(b) && (hexVal(b[i]) >= 0 || b[i] == '/' || b[i] == '=' || b[i] == ';'); i++ {
	}
	switch {
	case i == len(b):
		return 0, true
	case b[i] == 0x07:
		return i + 1, false
	case b[i] == 0x1b && i+1 == len(b):
		return 0, true
	case b[i] == 0x1b && b[i+1] == '\\':
		return i + 2, false
	}
	return 0, false
}

// join puts b, just read, behind what is held. The start of a reply that b does not go on with, or whose rest is too late
// (not fresh), is dropped, never given as keys; one at b's own end is held.
func (t *Term) join(b []byte, fresh bool) {
	from := t.npend - t.cut
	if t.cut > 0 {
		was := t.cut
		t.keep(b)
		if n, more := sequence(t.pend[from:t.npend]); n == 0 && !(more && fresh && t.npend-from <= maxHeld) {
			if was > 2 { // (two bytes are a key with Alt)
				copy(t.pend[from:], t.pend[from+was:t.npend])
				clear(t.pend[t.npend-was : t.npend])
				t.npend -= was
			}
		}
	} else {
		t.keep(b)
	}
	if t.cut = 0; !fresh {
		return
	}
	var d Decoder
	for from < t.npend {
		if n, more := sequence(t.pend[from:t.npend]); n == 0 && more {
			if t.npend-from > 1 && t.npend-from <= maxHeld { // (a lone ESC is the Escape key)
				t.cut = t.npend - from
			}
			return
		}
		_, n := d.Decode(t.pend[from:t.npend], false)
		if n == 0 {
			return
		}
		from += n
	}
}

// note takes a reply into the capabilities, or keeps what is no reply (typed input) for Read.
func (t *Term) note(ev *Event, raw []byte) {
	c := &t.caps
	switch ev.Kind {
	case KindMode:
		on := ev.Y == 1 || ev.Y == 2 || ev.Y == 3
		switch ev.X {
		case 2026:
			c.Sync = on
		case 2027:
			c.Clusters = on
		case 2048:
			c.Resize = on
		}
	case KindKittyFlags:
		c.Kitty, c.KittyFlags = true, ev.X
	case KindCap:
		if ev.X == 1 && len(ev.Data) >= 6 && string(ev.Data[:6]) == "524742" {
			c.TrueColor = true
		}
	case KindColor:
		if ev.X == 11 {
			if rgb, ok := parseColor(ev.Data); ok {
				c.Background, c.HasBackground = rgb, true
				// relative luminance, roughly (Rec. 601 weights): dark below half
				l := 299*uint32(rgb[0]) + 587*uint32(rgb[1]) + 114*uint32(rgb[2])
				c.Dark = l < 1000*0x8000
			}
		}
	default:
		t.keep(raw)
	}
}

func (t *Term) keep(b []byte) {
	t.npend += copy(t.pend[t.npend:], b)
}

// parseColor reads X11's rgb:r/g/b (1 to 4 hex digits a channel) as 16 bits a channel.
func parseColor(b []byte) (rgb [3]uint16, ok bool) {
	if len(b) < 4 || string(b[:4]) != "rgb:" {
		return rgb, false
	}
	b = b[4:]
	for ch := 0; ch < 3; ch++ {
		var v, n uint32
		for len(b) > 0 && b[0] != '/' {
			h := hexVal(b[0])
			if h < 0 || n == 4 {
				return rgb, false
			}
			v = v<<4 | uint32(h)
			n++
			b = b[1:]
		}
		if n == 0 {
			return rgb, false
		}
		// scale n hex digits to 16 bits
		rgb[ch] = uint16(v * 0xffff / (1<<(4*n) - 1))
		if ch < 2 {
			if len(b) == 0 {
				return rgb, false
			}
			b = b[1:]
		}
	}
	return rgb, len(b) == 0
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// drainLocked: a reply to the probe that has not come may still, and reports whose modes were on (reports) may be on their
// way: they would reach the shell as typed text. The probe's reply is waited for while one may come (lateLimit), with no
// second question. For the reports DA1 is asked, and its reply awaited; a terminal that never gave one is not asked: what is
// there is read, no more. At most ProbeLimit. What is neither is kept for Read.
func (t *Term) drainLocked(reports bool) {
	late, owed := t.lateLocked(), t.owed
	if t.owed = 0; !t.tty || t.Out == nil || !probeReads || !late && !reports {
		t.dropCut()
		return
	}
	p := polled(t.stateOf(t.level))
	if setState(t.in, t.out, &p) != nil {
		t.dropCut()
		return
	}
	want := 0
	switch {
	case late:
		want = owed
	case !t.silent:
		t.Out.WriteString("\x1b[c")
		want = 1
	}
	t.readReplies(time.Now(), true, want)
	t.endPollLocked()
}

// Late takes ev if it is a reply to the probe that came after its limit (a slow link), and says so: it is no input of
// the program's. A program that reads events passes each through it first.
func (t *Term) Late(ev Event) bool {
	switch ev.Kind {
	case KindDA1:
		t.mu.Lock()
		if t.silent = false; t.owed > 0 {
			t.owed--
		}
		t.mu.Unlock()
	case KindMode, KindKittyFlags, KindCap, KindColor:
		t.mu.Lock()
		t.note(&ev, nil)
		t.mu.Unlock()
	default:
		return false
	}
	return true
}

// Unread gives back input that was read and not used (keys typed ahead of the next question): Read has it first. What
// does not fit the 1,024 bytes there are is dropped: read at most half as many at a time and it always fits.
func (t *Term) Unread(b []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := min(len(b), len(t.pend))
	k := min(t.npend, len(t.pend)-n)
	t.cut = max(t.cut-(t.npend-k), 0)
	copy(t.pend[n:], t.pend[:k])
	copy(t.pend[:], b[:n])
	t.npend = n + k
}

// Read reads input: first what the probe read that was no reply, then In. While an answer to the probe may still come, one
// that a read cut is held until its rest is there, so that it is never taken for keys: Read then gives 0 bytes and no error.
func (t *Term) Read(b []byte) (int, error) {
	t.mu.Lock()
	if t.npend > t.cut {
		defer t.mu.Unlock()
		return t.give(b), nil
	}
	hold := t.cut > 0 || t.lateLocked()
	t.mu.Unlock()
	if t.In == nil {
		return 0, ErrNotTerminal
	}
	if !hold {
		return t.In.Read(b)
	}
	n, err := t.In.Read(b[:min(len(b), len(t.pend)/2)])
	if n <= 0 {
		return n, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.join(b[:n], t.lateLocked())
	clear(b[:n])
	return t.give(b), err
}

// give moves what is pending to b, but for a reply's start.
func (t *Term) give(b []byte) int {
	n := copy(b, t.pend[:t.npend-t.cut])
	copy(t.pend[:], t.pend[n:t.npend])
	t.npend -= n
	clear(t.pend[t.npend:]) // nothing typed (a secret's start, say) stays behind
	return n
}
