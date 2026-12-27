// Package term is iskra's terminal layer: what the program's terminal is and how
// to talk to it, with the standard library alone (raw mode and the window's size through syscall, the Windows
// console's modes through kernel32), and nothing on a hot path allocating.
//
//	m := term.Detect(term.App{Plain: "APP_PLAIN", Term: "APP_TERM"}, plainFlag, os.Stdin, os.Stdout)
//	t := term.Open(os.Stdin, os.Stderr, m)
//	defer t.Restore()
//
// Detect decides the rung once a process: Plain (--plain, the app's variable, ACCESSIBLE, CI, TERM=dumb, an output
// that is no terminal: no escape byte at all) or Rich; NO_COLOR takes the colour away on every rung. Open reads the
// terminal's settings; NoEcho, Raw and Enable change them, and Restore, Exit, the signal guard (SIGINT, SIGTERM,
// SIGHUP, SIGQUIT: put back, then exit 128 + n) and Suspend (SIGTSTP or Ctrl-Z: put back, stop, and on fg apply
// again) put them back as they were, never to a default. Probe sends one burst of queries (DECRQM 2026, 2027,
// 2048, the kitty keyboard flags, XTGETTCAP RGB, OSC 11, DA1 last as the sentinel) and reads the replies for at most
// 100 ms; it is skipped in Plain, on Terminal.app, with TERM=dumb and the app's Term variable "basic", and replies
// that come late are drained before the exit: for a second after the burst they are waited for, 100 ms at most.
//
// The Decoder turns input bytes into events as values (keys with modifiers, paste, mouse, focus, resize, the probe's
// replies), its Data sub-slices of the input: 0 allocations an event. AppendSafe makes untrusted text harmless before
// it is shown: 0 allocations into a buffer with room. Both are fuzzed.
//
// Line prompts (Line, Secret, Confirm, Select) ask on a terminal in its own line editing: a question and a typed
// answer, a menu as a numbered list, the Plain rung's form (package ui's questions are drawn, on the Rich one). Without a terminal, or
// with NoInput, they refuse with a *NoInputError naming the flag to give instead.
package term
