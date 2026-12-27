# Flow, Work, and the `zest new` trial

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 37 to 42.

- **Allocations**: a frame of a flow of eight steps allocates nothing, on its way, folded, ended, in 60, 20 and 9 rows, nor does
  one of `Work` (`TestFlowZeroAlloc`).
- **A frame** of eight steps, 80 by 24: 7.5 to 11.5 us at that load (`BenchmarkFlow`: the drawing into the screen, not the
  terminal's bytes).
- **Without colour**: the states of a flow and of its work differ without colour, in ASCII (`TestFlowStates`).
- **Golden frames**: seven scenes of the gallery, held in six themes, two glyph sets and three widths.
- **Keys and lines**: the same choices as keys and as lines are the same answers, three ways through (`TestFlowSame`). No screen reader
  was run by hand.
- **Room**: eight steps in every window of 2 to 60 rows, 60 and 24 columns wide: no question twice, no hole, and from 4
  rows on the open step can be answered. At the end, 60 columns wide, all eight answers are there from 10 rows on
  (`TestFlowRoom`). Answers never go above the frame while the flow is asked, since a step gone back to would then be there
  twice; they fold instead, the oldest first: the rows between, question and answer on one row, out of the frame and
  counted.
- **On a pseudo-terminal**: typed ahead across all steps, back, Esc, Ctrl-C at a question and at work (130), SIGTERM (143),
  Ctrl-Z and fg (`TestFlowPaths`).
- **Size**: the first bound was not met (250 KB over nothing). The bound since: 600 KB over `os.Stdout`, where it is 541 KB (`TestSize`); see the sizes below.

## After an independent review

- **A frame** of eight steps, 80 by 24, seven of them folded: 6.7 us (load 25 to 32).
- **Resizes in tmux 3.8** with the caret in the third question, a name of 60 characters above it, nine lines of output above that. Lines
  of the output lost, and titles too many (pieces left behind). "Counted" is the erase by a count of the rewrapped rows, tried and
  taken out (it lost lines where a resize fell into the instant of a frame, the last row below); "now" erases as before it, and waits until the size has held for 300 ms:

  | resizes | before | counted | now |
  |---|---|---|---|
  | one at a time, 20 to 100 by 14 to 32 | 0 lines, 25 titles in 60 | 0 lines, 2 titles in 168 | 0 lines, 31 titles in 72 |
  | a drag, 16 ms a step of 3 columns | 0 lines, 117 titles in 60 | not run | 0 lines, 57 titles in 60 |
  | narrow and wide again, 0 to 120 ms apart | not run | 0 lines, 0 titles in 4,900 | **0 lines**, 30 titles in 4,608 |
  | the same, aimed at the instant of the frame (290 to 360 ms apart) | not run | **9 lines lost** in 1,440 | **0 lines**, 0 titles in 1,440 |

  "Before" of the drag is this build without its wait. tmux tells sizes 250 ms apart, a terminal at each step: how much a drag
  gains there was not measured.
- 58 parts taken out one at a time over the reviews: each makes a test fail (some of them parts taken out for good since).

## After a second one

- A flow inside a flow is taken out: `ui/flow.go` 475 lines to 418, the symbols of `iskra/ui` in the trial 86.7 KB to 84.8 KB (the
  file 64 bytes less: it grows by whole pages).
- `TestFlowRandom`: 700 flows of 3 to 8 steps by chance, with conditions, shared prompts, back and forth in windows of any height:
  0.15 s.

## On the trunk with the app frame

- The trial: 1,906,418 bytes before the merge, 1,906,786 after it, 1,906,754 with `Keyed` and one filter table for two.
- The word of a filter is found by one function for the questions and for `List` and `TableView`. Three runs each, before and after, load
  average 14: `BenchmarkFilter` 375-445 us and 406-420 us, `BenchmarkListFilter1M` 16.0-17.1 ms and 15.6-16.5 ms, 0 allocs. The rest of the two
  filters stays apart: one wraps round, skips what is off and asks for each key whether it does something; the other sorts, and sifts a million rows.
- 14 parts taken out one at a time: each makes a test fail.
- `FuzzFilter` and `FuzzRows` again, 10 minutes each at `-parallel 4`: no failure.

## Sizes

Stripped (`-ldflags "-s -w"`), darwin/arm64:

| | bytes | over nothing | over `os.Stdout` |
|---|---|---|---|
| a `main` that does nothing | 1,195,250 | | |
| one that writes to `os.Stdout` | 1,365,618 | +170 KB | |
| the trial with `flag` | 2,162,514 | +967 KB | +797 KB |
| the same, `os.Args` read by hand | 1,906,722 | +711 KB | +541 KB |
| **the trial as it is now**, `os.Args` by hand, on the trunk with the app frame | 1,906,754 | +711 KB | +541 KB |
| the same with iskra's own parser (help, errors, checks) | 1,990,946 | +796 KB | +625 KB |

By package, the symbols of `go tool nm -size` beyond the `os.Stdout` program's, in KB (the file has padding and tables beside them):

| | with `flag` | without |
|---|---|---|
| `runtime.pclntab` (the line tables of all the code below) | 244 | 171 |
| `iskra/ui` | 87 | 87 |
| `iskra/term` | 48 | 48 |
| `iskra/draw` | 40 | 40 |
| the runtime | 72 | 54 |
| `fmt`, `reflect`, `flag`, `internal/fmtsort` | 77 | 0 |
| `slices` (sorting, for `flag`) | 17 | 0 |
| the trial's own `main` | 9 | 10 |
| `time`, `context`, `strings`, `strconv`, `os/signal`, `sync` and the rest | 87 | 62 |
| not told apart | 100 | 54 |
| **all** | 781 | 526 |

So `flag` is 256 KB of the trial, more than the bound itself; iskra's three packages are 174 KB before their line tables.
