# Guide

By task, each on its own. The code here is built by a test, and the whole programs are run by it. In the pieces, `t` is the
terminal, as every program opens it:

```go
t := term.Std(term.App{}, false)
defer t.Restore()
```

`term.App` names the program's own variables (`MYAPP_PLAIN`), and the second argument is its `--plain` flag. `term.Open` is for other
files than standard input and output.

1. [Ask a question in place](#ask-a-question-in-place)
2. [Ask several, with a way back](#ask-several-with-a-way-back)
3. [Show work](#show-work)
4. [A program on the full screen](#a-program-on-the-full-screen)
5. [Lists and tables](#lists-and-tables)
6. [Layout](#layout)
7. [The look](#the-look)
8. [Pipes, scripts and screen readers](#pipes-scripts-and-screen-readers)
9. [Commands, and what they refuse](#commands-and-what-they-refuse)
10. [Tests](#tests)
11. [A widget of your own](#a-widget-of-your-own)
12. [Coming from Bubble Tea](#coming-from-bubble-tea)

## Ask a question in place

A question is a struct. `ui.Ask` draws it below the command's output, and returns once it is answered; the answer is in the struct.

```go
name := &ui.Text{Question: "Project name", Flag: "--name", Hint: "lowercase, dashes", Check: func(s string) error {
	if s == "" || strings.Contains(s, " ") {
		return errors.New("A name without spaces.")
	}
	return nil
}}
switch err := ui.Ask(t, name); err {
case nil:
	fmt.Println(name.Value())
case ui.ErrGivenUp: // Esc
case ui.ErrInterrupted: // Ctrl-C
	t.Exit(130)
default: // nobody can answer: the error names the flag
	fmt.Fprintln(os.Stderr, err)
	t.Exit(2)
}
```

| Question | Its answer |
|---|---|
| `ui.Text` | `Value()`; with `Secret` read `Bytes()` and wipe it with `Clear()` |
| `ui.Confirm` | `Yes()`; y and n answer at once; `Danger` where yes does harm |
| `ui.Select` | `Chosen()`, an index in `Options`; `/` filters |
| `ui.MultiSelect` | `Chosen()`, the indices; Space marks, a marks all |

`Flag` is what the program takes instead, for the message where nobody can answer.

`ui.Confirm` answers on one key, y or n, without Enter. Keys typed before the question was shown count: a y typed ahead answers it.

`ui.Text` takes one line of at most 1,024 bytes, fewer with `Max`. Marks that turn the writing's direction and spaces of no width are left out of what is typed or pasted. For
longer text open the person's `$EDITOR`.

## Ask several, with a way back

A `ui.Flow` is a question made of others. Shift-Tab goes back, with the earlier answer still marked; `If` leaves a step out, by the
answers before it.

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func main() {
	t := term.Std(term.App{}, false)

	name := &ui.Text{Question: "Project name", Flag: "--name", Default: "my-app"}
	db := &ui.Select{Question: "Database", Flag: "--db", Options: []ui.Option{{Name: "Postgres"}, {Name: "SQLite"}, {Name: "None"}}}
	password := &ui.Text{Question: "Database password", Flag: "DB_PASSWORD", Secret: true}
	flow := &ui.Flow{Title: "new project", Steps: []ui.Step{
		{Ask: name},
		{Ask: db},
		{Ask: password, If: func() bool { return db.Chosen() == 0 }},
	}}

	h := ui.NewInline(t) // more than one thing in place: questions, then work
	if err := h.Ask(flow); err != nil {
		t.Restore()
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if flow.Answered(password) {
		// connect with password.Bytes()
		password.Clear()
	}
	err := create(h, name.Value())
	h.Close()
	t.Restore()
	if errors.Is(err, ui.ErrInterrupted) {
		os.Exit(130)
	} else if err != nil {
		os.Exit(1)
	}
}

// create pretends to work, on the same rail as the questions.
func create(h *ui.Inline, name string) error {
	work := &ui.Work{Board: ui.NewMulti()}
	return h.While(work, func(ctx context.Context) error {
		install := work.Board.Spin("Install packages", 0, ui.Now())
		bar := work.Board.Bar("runtime", 40<<20, ui.Bytes, 1, ui.Now())
		for range 40 {
			select {
			case <-ctx.Done(): // Esc or Ctrl-C
				work.Board.End(install, ui.Failed, "stopped", ui.Now())
				return ctx.Err()
			case <-time.After(10 * time.Millisecond):
				bar.Cur.Add(1 << 20)
			}
		}
		work.Board.Finish(bar, ui.Done, "", ui.Now())
		work.Board.End(install, ui.Done, "", ui.Now())
		work.End(ui.Done, "Created "+name, "cd "+name)
		return nil
	})
}
```

Ask `flow.Answered(password)` and not whether there is text in it: a person who went back and chose another database has been past it.

A flow is no step of another flow: list the steps in one, and let `If` make the branches.

## Show work

`Inline.While`, above, runs a function on a goroutine of its own and shows a widget meanwhile. For a command that only shows work,
`ui.Start` draws a board alone:

```go
board := ui.NewMulti()
live := ui.Start(t, board) // nil where nothing is drawn; its methods then do nothing
build := board.Spin("Build", 0, ui.Now())
upload := board.Bar("api.tar", 12<<20, ui.Bytes, 1, ui.Now())
live.Kick()

upload.Cur.Add(12 << 20) // from any goroutine
live.Print([]byte("a line above the board"))

board.Finish(upload, ui.Done, "", ui.Now())
board.End(build, ui.Done, "", ui.Now())
live.Stop(true) // the last frame stays
```

A line has a state (`Running`, `Done`, `Failed`, `Waiting`). A bar's rate is that of the last five seconds, and where nothing moves it
says "stalled". While a board is shown, print through `Print`: a plain `fmt.Println` lands in the middle of it.

## A program on the full screen

`ui.Run` starts a widget on the alternate screen and returns. `Quit` tells when the person has ended it, `Stop` puts the terminal back.
What a program is made of:

- `ui.Split` puts widgets beside each other in panes, `ui.Tabs` behind each other.
- `ui.Stack` puts a `ui.Dialog` over them. With `Hints` its last row shows the keys that work now, and `?` lists all.
- `ui.Toast` shows a message in a corner, which leaves by itself.
- `ui.Bound` gives a widget keys of the program's own: those the widget itself has no use for at the moment. A letter typed into a
  filter is text.

```go
package main

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/layout"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

type service struct {
	id          uint64
	name, state string
}

type app struct {
	rows  []service
	table ui.TableView
	logs  *ui.LogView
	stack ui.Stack
	toast ui.Toast
}

func main() {
	a := &app{logs: ui.NewLogView(1000, 256<<10), rows: []service{{1, "api", "up"}, {2, "worker", "up"}, {3, "mail", "down"}}}
	a.table = ui.TableView{
		Cols:  []ui.Col{{Head: "NAME", Cut: true}, {Head: "STATE"}},
		Count: len(a.rows),
		Cell: func(row, col int) (string, draw.Style) {
			if col == 0 {
				return a.rows[row].name, draw.Style{}
			}
			return a.rows[row].state, draw.Style{}
		},
		ID: func(row int) uint64 { return a.rows[row].id },
	}
	a.stack.Hints = true
	panes := ui.NewSplit(ui.Pane{Panes: []ui.Pane{
		{Title: "Services", W: &ui.Bound{W: &a.table, Bind: key('x', "stop it"), Do: a.stop}, Size: layout.Track{Basis: 30}},
		{Title: "Logs", W: a.logs},
	}})
	a.stack.Base = &ui.Bound{W: panes, Bind: key('q', "quit")} // no Do: it quits
	a.toast.W = &a.stack

	t := term.Std(term.App{}, false)
	u := ui.Run(t, &a.toast)
	if u == nil {
		fmt.Fprintln(os.Stderr, "this needs a terminal")
		os.Exit(2)
	}
	t.Enable(term.Mouse) // clicks, the wheel, lines that are dragged
	go a.watch(u)
	code := <-u.Quit()
	u.Stop()
	os.Exit(code)
}

// watch changes what is shown, from a goroutine of its own.
func (a *app) watch(u *ui.Full) {
	defer u.Guard() // a panic here puts the terminal back too
	for n := 1; ; n++ {
		time.Sleep(time.Second)
		u.Do(func() {
			a.logs.Add(nil, fmt.Appendf(nil, "poll %d", n), false)
		})
	}
}

func key(k term.Key, word string) []ui.Binding {
	return []ui.Binding{{Keys: [4]ui.Stroke{{Key: k}}, Hint: ui.Hint{Key: string(rune(k)), Word: word}}}
}

// stop asks before it stops the service that is marked.
func (a *app) stop(int) ui.Result {
	at := a.table.At()
	if at < 0 { // the one marked has gone, and nobody has seen which is marked now
		return ui.Used
	}
	s := a.rows[at]
	a.stack.Push(&ui.Dialog{Title: "Stop " + s.name + "?", W: &ui.YesNo{Text: "Its requests are lost.", Yes: "Stop", No: "Keep", Danger: true}},
		func(r ui.Result) {
			if r != ui.Finished { // Keep, or Esc
				return
			}
			a.rows = slices.DeleteFunc(a.rows, func(o service) bool { return o.id == s.id })
			a.table.Count = len(a.rows)
			a.table.Refresh()
			a.toast.Show(ui.Done, s.name+" is stopped")
		})
	return ui.Used
}
```

The mouse is off until the program asks for it, after `Run`: while it is on, the terminal no longer selects text by itself. In place there is no mouse.

The terminal is put back after an answer, Ctrl-C, SIGTERM, Ctrl-Z and a panic in iskra's own goroutines. A goroutine of yours needs `defer u.Guard()`, or
`defer t.Restore()` where nothing is on the full screen. `os.Exit` cannot be caught: call `Stop` or `Restore` first, as above.

Frames are drawn when something happened, at most 60 a second: an idle program does nothing. A key typed before a dialog was seen does
not answer it.

## A page of tables

`ui.Dash` is a page that is made anew at each poll, a `status --watch`: tables one below the other, scrolled where they are taller than
the window, under a line with a title, how things are and a sparkline. `Reset` takes the tables away and keeps their memory.

```go
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func main() {
	d := &ui.Dash{Title: "fleet", State: ui.Waiting, Word: "asking"}
	u := ui.Run(term.Std(term.App{}, false), d)
	if u == nil {
		fmt.Fprintln(os.Stderr, "this needs a terminal")
		os.Exit(2)
	}
	go func() {
		defer u.Guard()
		for n := int64(0); ; n++ {
			ms := 10 + n%5 // ask here, before Do: nothing is drawn while it runs
			u.Do(func() { fill(d, ms) })
			time.Sleep(time.Second)
		}
	}()
	code := <-u.Quit()
	u.Stop()
	os.Exit(code)
}

// fill makes the page anew.
func fill(d *ui.Dash, ms int64) {
	d.State, d.Word = ui.Done, "answering"
	d.Value = fmt.Sprint(ms, " ms")
	d.Spark.Add(ms)
	d.Reset()
	for i, host := range []string{"fra-1", "nyc-2"} {
		t := d.Add([]ui.Col{{Head: host}, {Head: "STATE"}, {Head: "MEMORY", Right: true}}, i > 0)
		for _, name := range []string{"api", "worker"} {
			t.Row()
			t.Set(0, name)
			t.SetStyled(1, "up", draw.Style{Fg: draw.Green})
			t.Set(2, "120 MiB")
		}
	}
}
```

It has its own keys: the arrows and pages, `?` for all of them, q to quit. Rows that are marked, sorted or filtered are the next part's.

## Lists and tables

`ui.List` and `ui.TableView` hold no rows. They ask for the words of those in view, so the data stays the program's, and moving
through a million rows costs a frame what a hundred do. Sorting, filtering and `Refresh` go over all rows (on an Apple M5 Pro at work on other things too: a sort 0.14 to 0.16 s, a filter 14 to 55 ms, `Refresh` of sorted rows 3 to 16 ms, of filtered ones 43 to 83 ms). `/` filters; a table with `Compare` is sorted with s and S, and by a click on its header.

```go
table := &ui.TableView{
	Cols:  []ui.Col{{Head: "NAME", Cut: true, Min: 12}, {Head: "SIZE", Right: true}},
	Count: len(files),
	Cell: func(row, col int) (string, draw.Style) {
		if col == 0 {
			return files[row].Name, draw.Style{}
		}
		return sizes[row], draw.Style{} // made when the rows were read: Cell runs in every frame
	},
	Compare: func(col, a, b int) int {
		if col == 0 {
			return cmp.Compare(files[a].Name, files[b].Name)
		}
		return cmp.Compare(files[a].Size, files[b].Size)
	},
	ID: func(row int) uint64 { return files[row].id },
}
table.SortBy(1, true)
```

**When the rows change**, do it in `Full.Do`. If they only grew at the end, set `Count`. After anything else call `Refresh`.

**Give a table an `ID` when a key does something to the marked row.** Rows move and end while a person looks at them. Without an `ID` the mark is an
index: after a `Refresh` it may be on a row nobody has seen marked, and x deletes that one. With an `ID` the mark follows its row, and
once that is gone `At` is -1 until a frame has shown where the mark went. No two rows may have the same.

## Layout

Rows, columns and grids are functions: a rectangle and some tracks go in, rectangles come out, into a buffer of yours. There is no tree
to keep.

```go
type page struct {
	head, side, main ui.Widget
	rects            [3]layout.Rect // the buffer
}

func (p *page) Draw(f *ui.Frame) {
	all := layout.Rect{W: f.W, H: f.H}
	rows := layout.Column(p.rects[:0], all, 0, []layout.Track{layout.Cells(1), layout.Fr(1)})
	head, body := rows[0], rows[1]
	cols := layout.Row(p.rects[:0], body, 1, []layout.Track{
		{Basis: 24, Min: 12}, // 24 cells, down to 12 where there is no room
		layout.Fr(1),         // the rest
	})
	f.Draw(p.head, head, false)
	f.Draw(p.side, cols[0], false)
	f.Draw(p.main, cols[1], true)
}
```

A `Track` is flexbox's basis, minimum, maximum and grow. `layout.Flex` has justify and align. A grid is solved once a frame and
then asked for places, over several columns or rows too:

```go
var g layout.Grid // keep it: its buffers are used again
g.GapX = 1
g.Solve(layout.Rect{W: 80, H: 24}, []layout.Track{layout.Fr(1), layout.Fr(1), layout.Fr(1)}, []layout.Track{layout.Cells(3), layout.Fr(1)})
title := g.Cell(0, 0, 3, 1) // three columns wide
left := g.Cell(0, 1, 1, 1)
fmt.Println(title.W, left.W)
```

For panes that a person moves, use `ui.Split`; for keys shared between widgets that you place, `ui.Group`.

## The look

A widget names what a colour means (`Accent`, `Fail`, `Muted`), never the colour, and says nothing by colour alone: each state has a mark.
The hosts choose the theme:

| The terminal | What is drawn |
|---|---|
| its background is known | the theme for dark or for light, in 24-bit or 256 colours |
| its background is not known | its own 16 colours, on marks alone |
| `NO_COLOR` is set | no colour; bold, dim and reverse remain |
| not UTF-8 | ASCII marks |

`Run`, `Ask` and `Inline` ask the terminal for its background before their first widget, once. A terminal that does not answer costs
100 ms there, and 100 ms more where the program ends within a second of it: an answer still on its way would be typed into the shell.
`ui.Start` does not: a board reads no keys, and the answer cannot be read without taking what was typed for the shell. Where that does not
matter, call `t.Probe()` before it, then `board.SetLook(ui.LookFor(t))`.
In a widget of your own the look is in the frame:

```go
type status struct{ err error }

func (w *status) Draw(f *ui.Frame) {
	th, g := f.Look.Theme, f.Look.Glyphs
	if w.err != nil {
		x := f.S.Text(0, 0, g.Fail, th.Fail)
		f.Text(x+1, 0, f.W-x-1, w.err.Error(), th.Text)
		return
	}
	x := f.S.Text(0, 0, g.OK, th.OK)
	f.Text(x+1, 0, f.W-x-1, "healthy", th.Word(th.Muted))
}
```

Keep `Accent` for the one place to look at, where the keys go, and the other colours for what is out of the ordinary; [design.md](design.md#colour) says why.
`th.Word` is for colours on words: it leaves the colour out in a theme that cannot promise it is readable. `go run ./ui/testdata/gallery`
shows every widget in every theme.

## Motion

What a key does is on the screen in the next frame, whole; only light follows it. So nothing waits: a key in the middle of a
movement ends it, and the last frame in place is never one between. An idle screen writes nothing. Lights need 24-bit colours and a background that is
known; elsewhere only what has a place moves. `REDUCED_MOTION=1` in the environment turns all of it off, and so does your own flag:

```go
t := term.Std(term.App{}, false)
t.Mode.Still = true // --reduced-motion
```

In a widget of your own an `Ease` goes to a value, and `Tint` lays a colour over what is drawn, a `Spark` is hot at a value that came:

```go
type gauge struct {
	level int // of 100
	shown ui.Ease
}

func (g *gauge) Draw(f *ui.Frame) {
	x := int(f.Ease(&g.shown, float64(g.level), ui.Soft)) * f.W / 100
	f.S.Fill(0, 0, x, f.Look.Glyphs.Full, f.Look.Theme.Accent)
	if x > 0 && x < g.level*f.W/100 { // the head glows on its way
		f.Tint(layout.Rect{X: x - 1, W: 1, H: 1}, f.Look.Theme.Warn, 0.5)
	}
}
```

`Quick`, `Soft` and `Slow` are the times to choose from. Never tell anything by motion alone. In a test `testkit.Stage` has no motion unless its
`Look.Motion` is set; `Now` is then the clock, and `Next` says when the next frame is due.

## Pipes, scripts and screen readers

`term.Detect` decides once how the program talks. It is plain, with no escape byte at all, when it is told to (`--plain`, its own variable,
`ACCESSIBLE`), in CI, with `TERM=dumb`, and when the output is no terminal.

| | A terminal | Plain, with a person | Nobody there, or `--no-input` |
|---|---|---|---|
| `Ask` | drawn | a line typed; a menu is a numbered list | a `*term.NoInputError` that names the flag |
| `While` | drawn | only the work runs | only the work runs |
| `Run`, `Start` | drawn | nil | nil, and with `--no-input` alone drawn |

```go
t := term.Std(term.App{Plain: "MYAPP_PLAIN"}, false)
t.Mode.NoInput = true // --no-input
h := ui.NewInline(t)
if !h.Drawn() {
	h.Print([]byte("Installed 12 packages.")) // what the widget would have shown
}
```

Take each answer from a flag as well, and leave out the steps it answers with `Step.If`: then every flow can be run by a script.
`Run` returns nil where it draws nothing. Print then what it would have shown: `ui.Table` writes the same columns as lines, by `Append`.

## Commands, and what they refuse

A program's commands are one table, bound to its variables. `iskra.Main` reads the line by it, and its help, completion and errors come from it.

```go
var (
	asJSON bool
	check  = struct {
		kind  string
		files []string
	}{files: []string{255: ""}} // the list's room: 256
)

var root = iskra.Cmd{
	Name: "papers", Help: "holds papers to their form",
	Flags: []iskra.Flag{{Name: "json", Bool: &asJSON, Inherit: true, Role: iskra.RoleJSON, Help: "one JSON value"}},
	Subs: []*iskra.Cmd{{
		Name: "check", Help: "say what is wrong with papers", Effect: iskra.Read, Run: runCheck,
		Args: []iskra.Arg{
			{Name: "kind", Str: &check.kind, Enum: []string{"spec", "note"}, Help: "what they are"},
			{Name: "file", List: &check.files, Help: "the papers, - for standard input"},
		},
	}},
}

func main() {
	var line iskra.Ctx
	os.Exit(iskra.Main(&root, os.Args[1:], &line))
}

func runCheck(c *iskra.Ctx) int {
	var found []iskra.Finding
	for _, name := range check.files {
		var text []byte
		var err error
		if name == "-" {
			text, err = io.ReadAll(c.In)
		} else {
			text, err = os.ReadFile(name)
		}
		if err != nil {
			c.ErrOut.Write(iskra.AppendFault(nil, c, iskra.Why{Code: "input", Message: err.Error(), Fix: "papers check <kind> <file>"}))
			return 1
		}
		if !strings.HasPrefix(string(text), "# ") {
			found = append(found, iskra.Finding{File: name, Line: 1, What: "no title", Fix: "# What it is about"})
		}
	}
	c.Out.Write(iskra.AppendFindings(nil, c, found))
	if len(found) > 0 {
		return 1
	}
	return 0
}
```

A line that is refused says what was meant, and ends with 2:

    papers check: <kind>: refused: spce
      did you mean spec?
      wants: one of spec, note
      try: papers check --help

- **With `--json` it is one JSON object**, before or after what was wrong. That is the flag's `Role`; its name is yours.
- **`AppendFault` and `AppendFindings` write words or JSON**, as the line asks. Their texts may come from outside: a file's name cannot move the cursor,
  nor look like another by a character that nobody sees: in words a `?` stands there, in JSON its number.
- **The root's `Faults` list a program's error codes**, and which of them may be retried: `AppendFault` reads that there. A code that is not listed may not be; let a test compare them.
- **`c.In`, `c.Out` and `c.ErrOut` are the command's streams**, never nil under `Main`. A test gives a `Ctx` its own. Under the MCP server `c.In` is empty.
- **A plan token binds the line, not what the line names.** With `-` the text comes from standard input, which can be another one when the token is used.
  A destructive command that reads it must bind it itself, by a flag with the text's digest, or not take `-`. The same goes for a file.

For JSON of another shape there is `iskra.Object`. It sees to the commas, and `Findings` puts what was found beside the rest:

```go
o := iskra.NewObject(nil)
o.Bool("ok", false).Str("kind", "spec").Array("files")
for _, f := range files {
	o.Object("").Str("name", f.Name).Int("size", f.Size).End() // "": an array's element has no key
}
o.End().End()
os.Stdout.Write(o.B)
```

## Tests

`testkit` runs a widget without a terminal. What a person would see comes out as text, and `Golden` holds it, with its colours, to a file.

```go
func TestSize(t *testing.T) {
	w := &ui.Select{Question: "Which size?", Options: []ui.Option{{Name: "small"}, {Name: "large"}}}
	s := testkit.InPlace(w, 60, 20)
	s.Key(term.KeyDown)
	s.Key(term.KeyEnter)
	if s.Result != ui.Finished || w.Chosen() != 1 {
		t.Errorf("chose %d:\n%s", w.Chosen(), s.Text())
	}
	s.Golden(t, "testdata/size.golden") // GOLDEN=update go test writes it, into a testdata that is there
}
```

`testkit.Full` is the same for the full screen; `Click`, `Paste` and `Now`, the clock, are there for the rest.

## A widget of your own

Three methods. `Height` says how many rows it needs and would like, `Draw` draws all of it from (0, 0), `Event` says what it made of a key.

```go
type counter struct {
	n   int
	buf [20]byte
}

func (c *counter) Height(width int) (least, want int) { return 1, 1 }

func (c *counter) Draw(f *ui.Frame) {
	x := f.Text(0, 0, f.W, "count ", f.Look.Theme.Muted)
	f.S.TextBytes(x, 0, ui.AppendCount(c.buf[:0], int64(c.n)), f.Look.Theme.Text)
}

func (c *counter) Event(ev term.Event) ui.Result {
	if ev.Kind == term.KindKey && ev.Key == '+' {
		c.n++
		return ui.Used
	}
	return ui.Ignored // whoever holds it may use the key
}
```

`Finished` ends the host with an answer, `GaveUp` without one. `Quit` is for a key like q: `Run` ends with 0, and in place it is given up. With a method `Keys` too (`ui.Keyed`) its keys are in a `Stack`'s hints and help. With `Line` it is
a `ui.Prompt`, which `Ask` takes. What moves asks for its next frame with `f.Again`.

**No allocation in a frame.** `Draw` runs up to 60 times a second, and iskra's own widgets allocate nothing there:

- Keep a buffer in the struct and append into it (`strconv.AppendInt`, `ui.AppendBytes`), not `fmt.Sprintf`.
- Make strings when the data changes, not when it is drawn.
- Hold it with a test:

```go
func TestFrameAllocates(t *testing.T) {
	w := &ui.List{Count: 1000, Item: func(i int) (name, note string) { return "a row", "" }} // or yours
	s := testkit.Full(w, 80, 24)
	frame := s.Frames()
	// one run of 1,000 frames, not 1,000 runs: a mean over runs hides what not every frame does
	if n := testing.AllocsPerRun(1, func() {
		for range 1000 {
			frame()
		}
	}); n != 0 {
		t.Errorf("%v allocations in 1,000 frames", n)
	}
}
```

The count is of the whole program, so one or two now and then can be Go's own: a fault of the widget's is there each time.

## Coming from Bubble Tea

| Bubble Tea | iskra |
|---|---|
| `Model`, a value | `Widget`, a pointer to a struct |
| `Update(msg) (Model, Cmd)` | `Event(ev) Result`: change the struct, say `Used` |
| `View()` gives a string | `Draw(f)` draws cells at places |
| a `Cmd` that does I/O, a `Msg` that brings the result | a goroutine, and `u.Do(func() { ... })` to change the widget |
| `tea.Tick` | `f.Again(at)` in `Draw`, for what moves |
| `tea.Quit` | `return ui.Quit` |
| `Update` of a child, called by hand | the holder (`Split`, `Tabs`, `Stack`) gives it the event; `Ignored` comes back |
| lipgloss joins strings side by side | `layout` divides a rectangle, `f.Draw(w, r, focus)` draws in it |
| bubbles' `key.Binding` and `help` | `ui.Binding` in a `ui.Bound`, and `Stack.Hints` |
| a program without the alternate screen | `ui.Ask` and `ui.Inline`, made for it |

What is different to work with:

- There are no messages. State changes in place: in `Event`, or in `Do`, never both at once, so no lock is needed.
- `Draw` is not asked for a string, so nothing is joined, padded or measured, and nothing is allocated.
- The widgets look alike without styling. There is no style sheet a program sets for each of them.
- What Bubble Tea has and iskra has not: images, a text area of many lines, a file picker, a tree, and other people's widgets.
