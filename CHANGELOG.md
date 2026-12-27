# Changelog

All notable changes to `github.com/develroads/iskra`, in the shape of [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), versions by
[Semantic Versioning](https://semver.org/spec/v2.0.0.html); numbers are quoted from their `docs/numbers/` file. `v0.x.y` promises no
compatibility: what breaks is marked **Breaking** and raises the middle number. Only the root module is released; `tools` never is.

## [Unreleased]

What is not released yet is in [.changes](.changes), a file a change.

## [0.1.0] - 2026-12-27

The first release. iskra is a toolkit for command-line programs in Go: the commands of a program as one table, questions and progress drawn in an ordinary
command, and programs on the full screen. It imports the standard library alone, asks for Go 1.27, and in steady state a frame allocates nothing.

`docs/guide.md` shows it by task, `docs/design.md` says why it is as it is, and `docs/numbers/compare.md` measures it beside Bubble Tea and ratatui, also where it loses.
Begin with `go run github.com/develroads/iskra/examples/hello@v0.1.0`.

**This is v0**: the API changes with the needs of the programs that use it. What breaks raises the middle number, and is marked so here.

### Added

**Commands: `iskra` and `iskra/agent`**

- One table gives the parser, help, shell completion, the man page, Markdown and JSON, and a lint of itself.
- A refused line says what was meant ("did you mean `--host`?") and what is taken, and is one JSON object where the line asks for JSON.
- `iskra.AppendFault` and `iskra.AppendFindings` write a program's own errors and findings, as words or JSON, with text from outside made safe; `iskra.Object` writes other JSON.
- `iskra.ByPlace` is a second way to read a line: arguments by place, every flag a `--word`.
- For agents and scripts: events as JSON lines, confirmations, plan tokens that bind the line they were shown for, and an MCP server on standard input and output.

**Questions in an ordinary command: `iskra/ui`**

- `ui.Text`, `ui.Confirm`, `ui.Select` and `ui.MultiSelect`, asked with `ui.Ask`. Where nothing can be drawn they are asked line by line, and where nobody can answer the error names the
  flag to give.
- `ui.Flow`: several, with a way back. `ui.Inline` and `ui.Work`: questions, then work shown while it runs. `ui.Start`: spinners and bars alone.

**The full screen: `iskra/ui`**

- `ui.Run` runs any widget. `ui.Split`, `ui.Tabs`, `ui.Stack`, `ui.Dialog` and `ui.Toast` put widgets beside, behind and over each other; `ui.Bound` gives one keys of the program's own.
- `ui.List` and `ui.TableView` ask for the rows in view: moving through a million rows costs a frame what a hundred do; sorting, filtering and `Refresh` go over all rows.
- `ui.Viewport` and `ui.LogView` show text and lines that keep coming, `ui.Dash` tables under a line that says how things are, `ui.Spark` a sparkline.
- Colours are made for the terminal's own background where it is known, words at a contrast of 4.5:1 or better. Without colour or UTF-8 nothing is lost but the looks.
- No key waits for a movement, an idle screen writes nothing, and `REDUCED_MOTION` turns movement off.

**Below them**

- `iskra/layout`: rows, columns and grids, as functions over rectangles.
- `iskra/draw`: a screen of cells that writes only what changed, with the widths of Unicode 17.
- `iskra/term`: what the terminal can do, its input as events, untrusted text made safe, and the terminal put back after an answer, Ctrl-C, SIGTERM, Ctrl-Z and a panic in
  iskra's own goroutines. The program's own need `Guard` or `Restore`; `os.Exit` cannot be caught.
- `iskra/testkit`: a widget run in a test, without a terminal.

### Not there yet

- Tried only in part: in tmux on macOS, and in Windows' pseudoconsole on arm64, driven by a program and not by a person. On Windows questions are asked line by line. On amd64
  the tests pass on Linux and Windows, on GitHub's machines, and nobody has used it there by hand.
- It draws on macOS, Linux and Windows only. On the BSDs it is always plain, and for illumos and Solaris it does not build.
- A full screen has at most 512 columns by 128 rows, what is drawn in place 48 rows, and commands nest 6 levels deep, the program's name counted.
- No screen reader and no input method was tried by hand.
- No editor of many lines, no tree, no images, no charts beyond a sparkline.

[Unreleased]: https://github.com/develroads/iskra/compare/v0.1.0...trunk
[0.1.0]: https://github.com/develroads/iskra/releases/tag/v0.1.0
