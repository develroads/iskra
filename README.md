# iskra

A toolkit for command-line programs in Go: questions and progress that are drawn in an ordinary command, programs on the full
screen, and the command table (flags, help, completion, JSON, MCP) under both. It imports the standard library alone, and in steady
state a frame allocates nothing.

## A question in a command

```go
package main

import (
	"fmt"
	"os"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func main() {
	t := term.Std(term.App{}, false)

	size := &ui.Select{Question: "Which size?", Flag: "--size", Options: []ui.Option{
		{Name: "small", Note: "2 GB"}, {Name: "medium", Note: "8 GB"}, {Name: "large", Note: "none left", Off: true},
	}}
	if err := ui.Ask(t, size); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Println("You chose", size.Options[size.Chosen()].Name)
}
```

```
◆  Which size?
│  ● small   2 GB
│  ○ medium  8 GB
│  – large   none left
│
╰  ↑↓ move · enter select · / filter · esc cancel
```

Answered, it takes two rows and stays above what the command prints next. Where its input is no terminal, as in most CI, nobody can
answer, and the program says so instead of waiting: `Which size?: no terminal to ask on: give --size`. Where a person can
answer and it may not draw, the menu is a numbered list. A program's own `--no-input` sets `Mode.NoInput`: then nothing is asked.

## A program on the full screen

```go
package main

import (
	"fmt"
	"os"

	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
)

func main() {
	files, _ := os.ReadDir(".")
	list := &ui.List{Count: len(files), Item: func(i int) (name, note string) {
		return files[i].Name(), files[i].Type().String()
	}}
	quit := []ui.Binding{{Keys: [4]ui.Stroke{{Key: 'q'}}, Hint: ui.Hint{Key: "q", Word: "quit"}}}

	t := term.Std(term.App{}, false)
	// the list has its keys first: a q in its filter is a letter
	u := ui.Run(t, &ui.Stack{Base: &ui.Bound{W: list, Bind: quit}, Hints: true})
	if u == nil {
		fmt.Fprintln(os.Stderr, "this needs a terminal")
		os.Exit(2)
	}
	code := <-u.Quit()
	u.Stop()
	os.Exit(code)
}
```

The arrows move, `/` filters. Moving through a million rows costs a frame what a hundred do; sorting, filtering and `Refresh` go over all rows.

[docs/guide.md](docs/guide.md) goes on from here, by task, with a section for who comes from Bubble Tea, and [docs/design.md](docs/design.md) says why things
are as they are. Bigger programs to read and
run: `go run ./ui/testdata/zestnew` (questions, then work), `./ui/testdata/procs --demo` (a process browser) and
`./ui/testdata/gallery` (every widget in every theme).

## Packages

| Package | What it is |
|---|---|
| `iskra` | the command table: one value that gives the parser, errors with a next step, help, shell completion, the man page, Markdown and JSON |
| `iskra/agent` | the same table for agents and scripts: `--json`, events, confirmations, an MCP server on stdio |
| `iskra/ui` | the widgets, and what runs them: `Ask`, `Inline`, `Run` |
| `iskra/layout` | rows, columns and grids, as functions over rectangles |
| `iskra/draw` | the renderer: cells, clusters and their widths, writing only what changed |
| `iskra/term` | the terminal: what it can do, raw mode and the way back, input as events, untrusted text made safe |
| `iskra/testkit` | runs a widget in a test: keys, the mouse, a clock moved by hand, golden files |

A program links only what it calls: each package is of use without those above it. `go doc` has them all.

## Beside Bubble Tea and ratatui

The same screens in each, on one machine: a table of 1,000 rows beside a log, questions, bars. Bubble Tea 2.4.1, ratatui 0.30.2.

| | iskra | Bubble Tea | ratatui (Rust) |
|---|---:|---:|---:|
| moving the selection, from key to written frame (median, p99) | **0.27**, **0.47** ms | 5.1, 8.2 ms | 0.64, 0.88 ms |
| the same: instructions a key | **2.5 M** | 33 M | 3.0 M |
| the same: allocations a key | **1.1** | 7,829 | 538 |
| the same: CPU time a key | 1.0 ms | 5.9 ms | **0.61 ms** |
| 10,000 log lines at once | **18 ms** | 73 ms in batches, 7,117 ms one by one | 19 ms |
| a question: instructions a key | 1.4 M | 1.6 M | **0.43 M** |
| start to first frame | 10.9 ms | 25.8 ms | **9.2 ms** |
| peak memory | 5.9 MiB | 14.3 MiB | **3.0 MiB** |
| the program's size, stripped | 2.2 MB | 4.5 MB | **0.7 MB** |
| lines of code | **145** | 375 | 414 |

iskra's 1.1 allocations are not its own: Go's runtime makes a record of 112 bytes now and then for a goroutine that waits.

ratatui is smaller, takes half the memory and, but where one cell changes, less CPU time: half of iskra's for a moved selection is the
light that cools after it. Both others have more widgets, years of use, and an ecosystem; iskra has neither. The screen compared is
in iskra's look, which costs the others lines. The machine was quiet; the start is level with ratatui's. All of it, how it was made
fair, and what was left out: [docs/numbers/compare.md](docs/numbers/compare.md); `tools/compare/run` does it again.

## What it does not do

- **Widgets**: no images, no editor of many lines, no tree, no charts beyond a sparkline.
- **Other systems**: it draws on macOS, Linux and Windows. On the BSDs it is always plain, and for illumos and Solaris it does not build.
- **Windows**: its tests pass, and its programs run in Windows' pseudoconsole, driven by a program and not by a person (arm64). Questions there are asked line by line, and
  the colours are the console's 16.
- **amd64**: the tests pass on Linux and Windows, on GitHub's machines, and nobody has used it there by hand. On macOS, where it is developed, it runs on arm64, and for
  amd64 it is built and vetted alone: [docs/numbers/platforms.md](docs/numbers/platforms.md).
- **Size**: a full screen is drawn up to 512 columns by 128 rows, a question or a board in place up to 48 rows, and commands nest 6 levels deep, the program's name counted.
- **Every end**: the terminal is put back after an answer, Ctrl-C, SIGTERM, Ctrl-Z and a panic in iskra's own goroutines. A goroutine of the program's needs `Guard` or
  `Restore` for its panics, and `os.Exit` cannot be caught: call `Stop` or `Restore` before it.
- **Promises**: none yet. This is v0: the API changes with the needs of the programs that use it.

## Using it

    go get github.com/develroads/iskra@latest

It needs Go 1.27, and nothing else. What changed from one version to the next is in [CHANGELOG.md](CHANGELOG.md).

## Working on it

The toolchain is pinned with [proto](https://moonrepo.dev/proto), the tasks run by [moon](https://moonrepo.dev):

    proto install                # the pinned toolchain
    moon run iskra:hooks         # once a clone: the git hooks
    moon run iskra:check         # before each commit
    moon run iskra:check-full    # before a merge: race, allocations, fuzzing too

[CONTRIBUTING.md](CONTRIBUTING.md) has the rules, [docs/design.md](docs/design.md) the reasons and what a change has to keep,
[docs/numbers](docs/numbers/) what was measured. Contributions are welcome, those made with AI tools too.

## Licence

MIT ([LICENSE](LICENSE)). The widths of characters are made from Unicode's data ([its licence](draw/LICENSE-UNICODE)) and the colours are mixed in
Björn Ottosson's OKLab ([MIT](internal/oklab/LICENSE-OKLAB)). What else iskra learnt from is in [docs/design.md](docs/design.md#sources).
