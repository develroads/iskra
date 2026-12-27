# A process browser, the trial of the toolkit

`go run ./ui/testdata/procs [--demo] [--every SECONDS]`: a table read again every two seconds, details and a history, on
Linux's `/proc` or macOS's `ps`.

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, **load 37** (other work on the machine): times are upper bounds, for comparing
only. All new: there are no earlier numbers.

**30 seconds, a pty of 120 by 40, a reading every 2 s**, the three run side by side; CPU as `wait4` gives it for the program and
the children it waited for, so `ps` is in it:

| | CPU user + sys | bytes a refresh, median (min to max) | peak memory |
|---|---|---|---|
| procs, 950 real processes | 1.15 s (3.8 %) | 1,433 (1,152 to 1,776) | 14 MiB |
| procs `--demo`, 40 made up | 0.015 s (0.05 %) | 1,442 (1,158 to 1,721) | 7 MiB |
| `top -s 2` | 3.02 s (10 %) | 2,508 (2,109 to 4,312) | 11 MiB |

The two do not show the same: top counts threads, ports and more. The demo's row has no `ps` and few rows; the rest of the first
row is `ps`, which is run, read and sorted.

- **A frame**, nothing changed (`BenchmarkFrame`: 1,000 processes, 120 by 40, the cells, not the terminal's bytes): 50 to 54 us, 0
  allocations (`TestZeroAlloc`).
- **A refresh of 1,000** (`BenchmarkRefresh1000`: made-up ones read, their words made, sorted, compared with those before, the mark
  found again): 0.65 to 0.71 ms, 19 allocations, 82 KB. Of these the made-up data is a part.
- **Reading the system** (`BenchmarkReadSystem`, 950 processes): 86 to 88 ms, nearly all of it waiting for `ps`, on a goroutine
  of its own; `ps` alone took 40 ms at a lower load.
- **Idle** (`TestProcsPaths`): 0 bytes in 300 ms between two readings.
- **Size**, stripped: 2,216,514 bytes; an empty program 1,178,738, one that runs a program and parses a time and a number
  1,691,138, `ui/testdata/full` 1,960,242.
- **Every way out** (`TestProcsPaths`): q, q in another pane, Ctrl-C (130), Ctrl-C in the dialog, SIGTERM (143), SIGHUP (129), after refreshes,
  after sizes down to 1 by 1: the terminal as before.
- **Fuzz**: `FuzzParse`, the two parsers, 20 s, 1.8 M runs, no failure (ten minutes: below).

## With what `ui` learned from it

`ID`, `Wrap`, `Least` and `ShowFor` in place of the browser's own, and what an independent review found fixed. Load 16 to 19.

- **A frame** 13.9 to 14.0 us, 0 allocations; **a refresh of 1,000** 0.22 to 0.24 ms, 21 allocations. Both ran on a machine less
  busy than above, so the difference is not a gain that was measured.
- **Size**: 2,233,650 bytes (17 KB more). The table of 30 seconds above is from before, and was not run again.
- **A stop that was confirmed**: done though q follows (`TestQuitStops`), or told as not done after two seconds. With an hour between
  two readings its outcome is on the screen in under a second (`TestReadSoon`).
- **Every way out**: Ctrl-Z and fg, SIGTSTP and fg too: the screen whole again, the terminal as before.
- **Fuzz**, 10 minutes at `-parallel 4`: `FuzzParse` 112 million runs, no failure.

Not done: run on Linux (built and vetted; `/proc/N/stat`'s parser is tested on a line), and by hand on a terminal other than tmux.
