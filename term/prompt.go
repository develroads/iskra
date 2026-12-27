package term

import "strconv"

// Line prompts: a question on Out and a typed line from In, the terminal's own line editing (cooked
// mode). They are the Plain rung's form and serve Rich as well: nothing in them is drawn, coloured or redrawn, so a
// screen reader reads the question and the cursor waits at the answer. Every word shown is sanitized (a question
// may carry a name from a host, a menu a release's label). A prompt asks only where it can: a terminal at In and
// not NoInput, else it refuses with a *NoInputError naming the flag that answers it instead (the program exits
// 2 with it, nothing read).

// NoInputError: a prompt that could not ask. Flag is what the program takes instead (e.g. "--yes"); Question the
// question it would have asked.
type NoInputError struct {
	Question, Flag string
	NoInput        bool // the program was told not to ask (--no-input), as against: no terminal
}

func (e *NoInputError) Error() string {
	why := "no terminal to ask on"
	if e.NoInput {
		why = "--no-input"
	}
	if e.Flag == "" {
		return e.Question + ": " + why
	}
	return e.Question + ": " + why + ": give " + e.Flag
}

// ErrCancelled: the input ended (Ctrl-D) before an answer.
const ErrCancelled Error = "cancelled: the input ended"

// ErrTooLong: the line typed did not fit the buffer (it was read to its end and dropped).
const ErrTooLong Error = "the line is too long"

// ErrNoAnswer: three answers a prompt could not take.
const ErrNoAnswer Error = "no answer it could take"

const tries = 3

func (t *Term) canAsk(q, flag string) error {
	if t.Mode.NoInput || !t.Mode.Input || !t.tty {
		return &NoInputError{Question: q, Flag: flag, NoInput: t.Mode.NoInput}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return ErrEnded
	}
	return nil
}

// say writes words sanitized (no control byte kept, a line feed neither: a name a host sent cannot add a line to a
// menu), then raw (the prompt's own line ends).
func (t *Term) say(words string, raw string) {
	if t.Out == nil {
		return
	}
	var b [512]byte
	w := AppendSafeString(b[:0], words, 0)
	t.Out.Write(append(w, raw...))
}

// readLine reads one line into buf (cooked: the terminal edits it), the line end cut. A line longer than buf is read
// to its end into buf over and over, buf wiped, and ErrTooLong given. Nothing at all before the input ends:
// ErrCancelled. Keys the probe read first (raw, typed ahead) are taken first, edited as the terminal would have.
func (t *Term) readLine(buf []byte) (int, error) {
	n, over, any, done, err := t.pendingLine(buf)
	if err != nil {
		return 0, err
	}
	for !done {
		if n == len(buf) {
			over, n = true, 0
		}
		k, err := t.In.Read(buf[n:])
		if k > 0 {
			any = true
		}
		if i := indexByte(buf[n:n+k], '\n'); i >= 0 {
			n += i
			break
		}
		n += k
		if err != nil || k == 0 {
			if !any {
				return 0, ErrCancelled
			}
			break
		}
	}
	if over {
		clear(buf)
		return 0, ErrTooLong
	}
	if n > 0 && buf[n-1] == '\r' {
		n--
	}
	return n, nil
}

// pendingLine takes what the probe kept into buf, as the line discipline would have taken it had it been typed
// after: Enter (\r or \n) ends the line (done), Backspace erases a character, Ctrl-U the line, Ctrl-C or Ctrl-D on
// an empty line cancel. What follows the line stays for the next read. The bytes taken are wiped.
func (t *Term) pendingLine(buf []byte) (n int, over, any, done bool, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := 0
	for ; i < t.npend && !done; i++ {
		any = true
		switch c := t.pend[i]; c {
		case '\r', '\n':
			done = true
		case 0x7f, 0x08:
			for n > 0 && buf[n-1]&0xc0 == 0x80 { // a rune's continuation bytes, then its first
				n--
			}
			if n > 0 {
				n--
			}
		case 0x15:
			clear(buf[:n])
			n = 0
		case 0x03:
			err = ErrCancelled
			done = true
		case 0x04:
			if n == 0 {
				err = ErrCancelled
				done = true
			}
		default:
			if n == len(buf) {
				over, n = true, 0
			}
			buf[n] = c
			n++
		}
	}
	copy(t.pend[:], t.pend[i:t.npend])
	t.npend -= i
	clear(t.pend[t.npend:])
	if err != nil {
		clear(buf[:n]) // a cancelled answer stays nowhere (a secret's start)
		n = 0
	}
	return n, over, any, done, err
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

// Line asks q and reads the answer into buf (the bytes typed, the line end cut).
func (t *Term) Line(q string, buf []byte, flag string) (int, error) {
	was, err := t.ask(q, flag)
	if err != nil {
		return 0, err
	}
	defer t.apply(was)
	t.say(q, "")
	return t.readLine(buf)
}

// Secret asks q and reads the answer into buf with the echo off (the terminal's settings put back after, and on a
// signal before the exit), then ends the line the answer was typed on. buf is wiped when the answer does not fit.
func (t *Term) Secret(q string, buf []byte, flag string) (int, error) {
	if err := t.canAsk(q, flag); err != nil {
		return 0, err
	}
	was, err := t.lineMode(quiet)
	if err != nil {
		return 0, err
	}
	t.say(q, "")
	n, err := t.readLine(buf)
	t.apply(was)
	t.say("", "\n")
	return n, err
}

// lineMode puts the terminal in l for a prompt's line (cooked, or with the echo off) and says what it was.
func (t *Term) lineMode(l level) (level, error) {
	t.mu.Lock()
	was := t.level
	if t.owed > 0 {
		// the probe's replies still on their way (a slow link): read and dropped now, else they would begin the answer
		t.drainLocked(false)
	}
	t.mu.Unlock()
	if was == l {
		return was, nil
	}
	return was, t.apply(l)
}

// ask is a prompt's preamble: may it ask, and the line discipline cooked for it (put back by the returned level).
func (t *Term) ask(q, flag string) (level, error) {
	if err := t.canAsk(q, flag); err != nil {
		return cooked, err
	}
	return t.lineMode(cooked)
}

// Confirm asks q with [y/N] (or [Y/n]) and takes y, yes, n or no in any case; an empty line is def.
func (t *Term) Confirm(q string, def bool, flag string) (bool, error) {
	was, err := t.ask(q, flag)
	if err != nil {
		return false, err
	}
	defer t.apply(was)
	hint := " [y/N]: "
	if def {
		hint = " [Y/n]: "
	}
	var buf [16]byte
	for try := 0; try < tries; try++ {
		t.say(q, hint)
		n, err := t.readLine(buf[:])
		if err == ErrTooLong {
			t.say("", "  answer y or n\n")
			continue
		}
		if err != nil {
			return false, err
		}
		switch lower(buf[:n]) {
		case "":
			return def, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		t.say("", "  answer y or n\n")
	}
	return false, ErrNoAnswer
}

// lower is ASCII b in lower case, spaces around it cut (b is changed in place).
func lower(b []byte) string {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t') {
		b = b[:len(b)-1]
	}
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// Select lists items numbered from 1 and asks q; the answer is a number or an item's name typed whole. An empty
// line is def (an index; -1: none, the question asked again). It gives the index chosen.
func (t *Term) Select(q string, items []string, def int, flag string) (int, error) {
	if len(items) == 0 {
		return -1, ErrNoAnswer
	}
	was, err := t.ask(q, flag)
	if err != nil {
		return -1, err
	}
	defer t.apply(was)
	var num [24]byte
	for i, it := range items {
		t.say("", "  ")
		t.say(string(strconv.AppendInt(num[:0], int64(i+1), 10)), ") ")
		t.say(it, "\n")
	}
	var buf [256]byte
	for try := 0; try < tries; try++ {
		t.say(q, "")
		if def >= 0 && def < len(items) {
			t.say(" [", "")
			t.say(items[def], "]: ")
		} else {
			t.say("", ": ")
		}
		n, err := t.readLine(buf[:])
		if err != nil && err != ErrTooLong {
			return -1, err
		}
		a := buf[:n]
		for len(a) > 0 && a[0] == ' ' {
			a = a[1:]
		}
		for len(a) > 0 && a[len(a)-1] == ' ' {
			a = a[:len(a)-1]
		}
		if err == nil && len(a) == 0 && def >= 0 && def < len(items) {
			return def, nil
		}
		if k, e := strconv.Atoi(string(a)); e == nil && k >= 1 && k <= len(items) {
			return k - 1, nil
		}
		for i, it := range items {
			if it == string(a) {
				return i, nil
			}
		}
		t.say("", "  answer 1 to ")
		t.say(string(strconv.AppendInt(num[:0], int64(len(items)), 10)), ", or a name above\n")
	}
	return -1, ErrNoAnswer
}
