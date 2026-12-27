// Package ui is iskra's widgets, for two places: below the output of an ordinary command, and on the full screen. The same
// widget runs in both.
//
// # In place
//
// Ask asks one question (Confirm, Text, Select, MultiSelect) or a Flow of them, and returns with the answer in the
// widget. Inline is for more: questions one after another, and work shown while it runs (While, with a Work around a Multi's
// spinners and bars). Start draws a Multi alone.
//
//	name := &ui.Text{Question: "Project name", Flag: "--name"}
//	if err := ui.Ask(t, name); err != nil { ... }
//	use(name.Value())
//
// # On the full screen
//
// Run starts a widget there and returns; Quit tells when it has ended, and Stop puts the terminal back. Split, Tabs and Group put widgets beside each other, Stack puts a Dialog over them, Toast
// a message, Bound gives one keys of the program's own; List, TableView, Viewport, LogView and Dash are what goes inside.
//
// # How it works
//
// A Widget is a struct the program owns, with three methods: Height, Draw and Event. Draw draws all of it, each frame; the
// screen writes only the cells that changed. The program changes a widget that is shown from another goroutine in Do. In steady
// state a frame allocates nothing.
//
// # The way back
//
// The terminal is put back after an answer, Ctrl-C, SIGTERM, Ctrl-Z and a panic in iskra's own goroutines, which run Draw, Event and
// While's work. A goroutine of the program's needs Guard, or its Term's Restore, for a panic of its own. os.Exit cannot be caught: Stop,
// Close or Restore comes before it.
//
// A full screen is at most 512 columns by 128 rows, what is in place 48 rows; of a larger window the rest stays blank.
//
// # Where nothing is drawn
//
// Without a terminal, in CI, with TERM=dumb or --plain (term.Mode says which) nothing here writes an escape byte. Ask
// then asks line by line, or, where nobody can answer, returns a *term.NoInputError that names the flag to give; While
// only runs the work; Run and Start answer nil, and a nil *Full or *Live does nothing.
//
// # Rates
//
// A bar's rate is the amount done over the last 5 s, not an average since the start nor a smoothed guess; it is shown once
// there is 1 s of samples, and the time left is the amount left over that rate, rounded up to the second. No progress in the
// whole 5 s shows "stalled", not a time. A bar that ends shows its average over its whole run.
package ui
