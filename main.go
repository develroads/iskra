package iskra

import "os"

// scratch is the buffer Main renders help, errors and completions into (Main is not reentrant: one line a process).
var scratch [16 << 10]byte

// Main is a binary's whole front: the completion lookup (a first word `__complete`), the parse, help, errors, the
// run. Exit codes: the command's own; 0 after help; 2 for a refused line (or what the nearest OnError says).
//
// A by-place root answers `__complete` only for a line its grammar refuses (every line it took runs as it ran), and
// help only for a line refused at a word that asks for it (`--help`, `-h`): neither is a flag of that grammar.
//
// A Ctx with no Out writes to os.Stdout, and then its errors to os.Stderr unless ErrOut is set; with Out and no
// ErrOut, errors go to Out, and the command finds Out in ErrOut while it runs. One with no In reads os.Stdin.
func Main(root *Cmd, args []string, c *Ctx) int {
	if c.In == nil {
		c.In = os.Stdin
	}
	if c.Out == nil {
		c.Out = os.Stdout
		if c.ErrOut == nil {
			c.ErrOut = os.Stderr
		}
	}
	if len(args) > 0 && args[0] == "__complete" && (root.Grammar == GNU || Parse(root, args, c) != OK) {
		c.Out.Write(Complete(scratch[:0], root, args[1:]))
		return 0
	}
	switch Parse(root, args, c) {
	case OK:
		if c.Cmd.Run == nil { // a table the lint refuses: a leaf that does not run
			return Answer(c)
		}
		return c.call(c.Cmd.Run)
	case Help:
		c.Out.Write(AppendHelp(scratch[:0], c))
		return 0
	}
	return Answer(c)
}

// call runs h with c.ErrOut set: to Out where it was nil, and nil again after (Answer tells the two apart).
func (c *Ctx) call(h func(*Ctx) int) int {
	if c.ErrOut != nil {
		return h(c)
	}
	c.ErrOut = c.Out
	code := h(c)
	c.ErrOut = nil
	return code
}

// Answer answers a line Parse refused, as Main does: the nearest OnError on the command's path, else the error (to
// ErrOut, or Out when it has none) and exit 2: AppendErrorJSON's where the line asks for JSON (a flag of RoleJSON,
// before or after what was refused), else AppendError's words. After an OnError of a by-place command (its old words, on Out,
// byte for byte), the nearest name and the next action go to ErrOut when it is set (AppendHint), never to Out,
// and not where the line asks for JSON.
func Answer(c *Ctx) int {
	for d := c.Depth - 1; d >= 0; d-- {
		if h := c.Path[d].OnError; h != nil {
			code := c.call(h)
			if c.ErrOut != nil && c.byPlace && c.Mode() != JSON {
				if b := AppendHint(scratch[:0], c); len(b) > 0 {
					c.ErrOut.Write(b)
				}
			}
			return code
		}
	}
	w := c.ErrOut
	if w == nil {
		w = c.Out
	}
	if c.Mode() == JSON {
		w.Write(AppendErrorJSON(scratch[:0], c))
	} else {
		w.Write(AppendError(scratch[:0], c))
	}
	return 2
}

// Lookup walks root's table by the command words (no flags) into c's path, binding nothing: true when every word
// named a command. For help and docs of a command a line does not run.
func Lookup(root *Cmd, words []string, c *Ctx) bool {
	c.Root, c.args, c.skip, c.skip2, c.from, c.picked = root, nil, -1, -1, 0, false
	c.Depth, c.NPos, c.Word, c.Err = 0, 0, "", Error{}
	c.Path[0], c.Depth, c.Cmd, c.given[0] = root, 1, root, [MaxFlags / 64]uint64{}
	c.byPlace = root.Grammar == ByPlace
	for _, w := range words {
		var next *Cmd
		for _, s := range c.Cmd.Subs {
			if s.Name == w {
				next = s
				break
			}
		}
		if next == nil || c.Depth == MaxDepth {
			return false
		}
		c.Path[c.Depth], c.given[c.Depth] = next, [MaxFlags / 64]uint64{}
		c.Depth++
		c.Cmd = next
		c.byPlace = c.byPlace || next.Grammar == ByPlace
	}
	return true
}
