# Boards, dashboards and log views, in the look

`Dash`, `LogView`, `Table`, `Spark` and the hints take their colours and marks from `ui.Look`; the
board's words stand at the rail's column.

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 41 to 47 (the machine shared): trunk's and the branch's binaries run in
turn, four rounds, the fastest of each; the three figures are three linker layouts. ns a frame.

| Benchmark | trunk | this |
|---|---|---|
| BoardFrame | 5662 5972 6235 | 5881 5945 6104 |
| DashFrame | 17334 17400 17555 | 17052 17943 18455 |
| LogViewFrame | 47175 47562 48269 | 46213 46660 47485 |
| LogViewRepaint | 96998 97605 99665 | 94369 95105 100344 |

The dashboard's median is 3 % up, inside its own spread between layouts (8 %): not shown to be slower, nor shown not to be. Its
hints are joined by dots now, and its header has a colour under it. 0 allocations a frame in all four. A label's width
is measured when it is set, not twice a frame.

Quiet, before the change (load 18, `scripts/bench-seeds`, medians): 4.7, 15.7, 42.6 and 87.0 us.

## After an independent review

Seven faults, each fixed with a test that fails without its fix (`TestBarsStay`, `TestBarEnded`, `TestWholeValues`,
`TestNoColour`, `TestNoLook`, `TestLogCut`). A bar keeps 8 cells before the rate, and the time beside it, get any. `web` (180 MiB) with
`layer 10/12` under it: bars of 9 cells with rate and time at 80 columns, 29 at 100, 13 with
neither at 60, none at 40 (as before the look).

Against trunk, `scripts/bench-seeds`, six layouts, load 34 to 41, one after the other; medians, ns a frame:

| Benchmark | trunk | this |
|---|---|---|
| BoardFrame | 6605 | 7060 |
| DashFrame | 23396 | 21378 |
| LogViewFrame | 45715 | 45209 |
| LogViewRepaint | 127049 | 125111 |

In turn (as above, load 39): BoardFrame 5192 6533 6704 before, 5410 5498 5744 now; DashFrame 16330 16801 19368 before, 16999
17349 18318 now. No slowdown shown past the noise, which is some 20 %. 0 allocations a frame.
