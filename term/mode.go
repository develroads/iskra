package term

import "os"

// Rung is how a program talks to its user: as linear text, or drawn on a terminal. (For programs there is
// JSON beside them: iskra.Mode.)
type Rung uint8

const (
	// Plain: linear text. No byte 0x1B at all, nothing redrawn, no colour; a progress is a line now and then; a
	// prompt is a question and a typed answer, a menu a numbered list. A screen reader's form of every widget.
	Plain Rung = iota
	// Rich: a terminal. Colour (unless NO_COLOR), things redrawn in place, the probe's capabilities.
	Rich
)

// App names a program's own environment variables, beside --plain.
type App struct {
	Plain string // e.g. APP_PLAIN: set (not "", "0" or "false") makes the program plain
	Term  string // e.g. APP_TERM: "basic" skips the probe, "rows" repaints changed rows whole, "basic,rows" both
}

// Mode is decided once a process, from its flags, its environment and its file descriptors (a command never asks
// "is this a terminal"); see Detect.
type Mode struct {
	Rung Rung
	// Color: colour may be used (Rich and NO_COLOR unset). Plain has none in any case.
	Color bool
	// Terminal: the output is a terminal. Input: the input is one (a prompt can ask there).
	Terminal, Input bool
	// NoInput: the program was told not to ask (`--no-input`): every prompt refuses.
	NoInput bool
	// Still: reduced motion: nothing slides, glows or turns, a change is there at once (REDUCED_MOTION is set; and always
	// where the rung is Plain). A program with a flag for it sets it after Detect.
	Still bool
	// Basic: the probe is not sent (the app's Term variable says "basic", TERM_PROGRAM is Apple_Terminal, TERM is
	// dumb, or the rung is Plain).
	Basic bool
	// Rows: a frame repaints each changed row whole, never a cell run addressed inside a row (Windows'
	// ConPTY re-encodes the output and may reorder positioned writes, microsoft/terminal#19016). On by
	// default on Windows, and where the app's Term variable says "rows" (tmux, an ssh hop that reorders);
	// Rich only.
	Rows bool
	// Why says what made the rung Plain (a flag's or a variable's name, "not a terminal"), for a program's
	// diagnostics; "" when Rich.
	Why string
}

// Detect decides the mode, once for the process. Plain when, in this order: plain (the caller's --plain), the app's Plain
// variable, ACCESSIBLE, CI, TERM=dumb, or out not a terminal. A variable counts as set unless it is empty, "0" or
// "false"; NO_COLOR counts when not empty (no-color.org). NO_COLOR keeps the Rich rung, without colour.
func Detect(a App, plain bool, in, out *os.File) Mode {
	return detect(a, plain, in != nil && IsTerminal(in), out != nil && IsTerminal(out), reorders, os.Getenv)
}

func detect(a App, plain, inTTY, outTTY, reorders bool, env func(string) string) Mode {
	m := Mode{Rung: Rich, Terminal: outTTY, Input: inTTY}
	switch {
	case plain:
		m.Why = "--plain"
	case a.Plain != "" && set(env(a.Plain)):
		m.Why = a.Plain
	case set(env("ACCESSIBLE")):
		m.Why = "ACCESSIBLE"
	case set(env("CI")):
		m.Why = "CI"
	case env("TERM") == "dumb":
		m.Why = "TERM=dumb"
	case !outTTY:
		m.Why = "not a terminal"
	}
	if m.Why != "" {
		m.Rung = Plain
	}
	m.Still = m.Rung == Plain || set(env("REDUCED_MOTION"))
	m.Color = m.Rung == Rich && env("NO_COLOR") == ""
	m.Basic = m.Rung == Plain || env("TERM_PROGRAM") == "Apple_Terminal" || env("TERM") == "dumb" ||
		(a.Term != "" && word(env(a.Term), "basic"))
	m.Rows = m.Rung == Rich && (reorders || (a.Term != "" && word(env(a.Term), "rows")))
	return m
}

func set(v string) bool { return v != "" && v != "0" && v != "false" }

// word says whether w is one of v's comma-separated words ("basic,rows").
func word(v, w string) bool {
	for v != "" {
		i := 0
		for i < len(v) && v[i] != ',' {
			i++
		}
		if v[:i] == w {
			return true
		}
		if i == len(v) {
			break
		}
		v = v[i+1:]
	}
	return false
}

// IsTerminal says whether f is a terminal (a console on Windows).
func IsTerminal(f *os.File) bool { return isTerminal(f.Fd()) }
