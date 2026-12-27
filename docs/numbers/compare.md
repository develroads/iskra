# Beside Bubble Tea and ratatui

`tools/compare/run` does all of this again in about seven minutes.

iskra as it was that day, with its [look](look.md) and its [motion](motion.md); Go 1.27.5; Bubble Tea 2.4.1 with lipgloss 2.1.1 and bubbles 2.2.2; ratatui 0.30.2 with
crossterm 0.29.0, Rust 1.99.1. Apple M5 Pro, 18 cores, on its charger, macOS 27.0, 2026-12-23 23:10, on a quiet machine: load average 1.6 to 2.7. This is
the run that counts; the busy ones before it are under "How sure".

## Where iskra loses

- **ratatui takes less CPU time** where the selection moves: 0.6 ms a key, iskra 1.0. That is the price of the light behind the mark, which cools for some frames after
  each key: before it iskra took 0.46. In the prompts 0.21 and 0.66, the bars 19 and 22, the lines in 2 s 73 and 85, the lines at once 4 and 10.
- **ratatui is smaller**: a third of the binary (0.70 MB, 2.20 MB) and half the memory (3.0 MiB, 5.9 MiB) at 1,000 rows.
- **10,000 lines at once** take ratatui a quarter of the instructions (23 M, 91 M). The last frame is out at the same time, 18 and 19 ms.
- **The prompts** take ratatui a third of the instructions (0.43 M, 1.4 M).
- **Both write less** for a moved selection: Bubble Tea 595 bytes, ratatui 777, iskra 1,002 (625 before the light). In the prompts Bubble Tea 62 a
  key, ratatui 104, iskra 225 (76).

## Where iskra wins

- **From key to frame, in every scene**: on the full screen the median is 0.27 to 0.28 ms, ratatui's 0.61 to 0.64, Bubble Tea's 5.0 to 5.2; p99 0.41 to 0.47,
  0.82 to 0.88 and 6.6 to 9.9. In the prompts 0.16, 0.24 and 0.41. The light cost nothing here: it comes in the frames after.
- **One cell changes**: 0.4 ms of CPU a key, ratatui 0.55, Bubble Tea 5.7 to 6.5.
- **Bubble Tea** needs 13 to 38 times the instructions for a key on the full screen, 10 times for the lines at once and
  162 times for those one at a time, both in batches (a message a line, as its example has it: 2,360 and 780 times), 6 times for the
  bars, 1.1 times for the prompts.
- **Allocations**: 0 to 1.1 a key on the full screen, against 3,900 to 7,800 and 540. None of the 1.1 is iskra's code: in a profile of every allocation over 300 keys, on
  2026-12-25, there were 28, all of them Go's runtime's record of a goroutine that waits in a `select` (`sudog`, 112 bytes). The lines' 3 each are the program's own
  `fmt.Appendf`.
- **Start** to first frame: 11 ms (4 to 13) and ratatui's 9 (4 to 11) are level, Bubble Tea's is 26. The run before it had iskra at 4.4: it spreads.
- **Code**: 145 lines for the four files, against 375 and 414. Part of it is that the screen is iskra's own: see "Not like for like".

Idle, all three do nothing at all for 30 s: no instruction, no wake-up, no byte.

## Found and fixed by this

Each key asked for two frames (`Full.event`, then `Full.read`). The second wrote nothing, and a key that came soon after waited behind it. Fixed since,
and held by `TestOneFrameAKey`. iskra before (load 2 to 13) and now:

| | median, ms | p99, ms | M instructions | allocations |
|---|---:|---:|---:|---:|
| the selection moves, 1,000 rows | 3.4 → 0.15 | 13.8 → 0.43 | 2.0 → 1.3 | 1.2 → 0.15 |
| the selection moves, 100,000 rows | 3.7 → 0.14 | 13.8 → 0.46 | 1.9 → 1.3 | 1.0 → 0.08 |
| one cell changes, 1,000 rows | 4.7 → 0.09 | 13.5 → 0.19 | 1.7 → 1.2 | 0.58 → 0 |
| one cell changes, 100,000 rows | 3.1 → 0.09 | 13.7 → 0.24 | 1.8 → 1.1 | 0.75 → 0.08 |

Before, a key came 20 to 37 ms after the last frame, which is where the fault showed most.

**A rare slow key is left, and is the machine's.** The run for the tables has none; the second run has one of 12.4 ms (one cell, 1,000 rows, p99 4.2),
the third one of 10.1 and one of 5.7. Looked for with a scratch build that kept Go's execution trace, three at once:

- Of 7,500 keys at a load of 14, 2 took over 2.5 ms (2.8 and 4.7). In both one frame was drawn, 0.03 to 0.05 ms after the key reached the
  program. In the trace of the longer the reading goroutine sat in the system's `select` until 4.5 ms after the key was sent: the wait is before iskra
  has the key. No second frame, no `Do`, no late reply.
- In an earlier 7,500, 57 were slow, and of the longest (10 to 14 ms) several came in two or three of the separate programs at once, ending within
  a millisecond: the machine held them all up. (Writing the traces may have been part of its load.)

**The wake-ups were the harness's.** The first version of this said the two Go programs wake twice a second when idle. They do not: reading the
allocations stops and starts all of Go's threads, which woke iskra 60 times, and that was counted into the 30 s. In the 10 s after a reading both Go
programs woke 0 times. The harness now counts from after the reading.

## How it was made fair

- One screen, iskra's, in all three. `tools/compare/run screens` gives what each wrote to tmux and compares the cells: 9 states, 120 by 40, **no
  cell differs in text** (in the bars' last frame any digit counts for any other: they are times). On the table 7 cells differ in style: iskra
  draws the marked row's first column bold and its mark in the accent. That is of iskra before its look and motion. The others still draw that screen:
  iskra's of now has panels, lights and other hints besides, so it does more than they do, not less.
- One harness for all: the same pseudo-terminal and reader, the same answers to what a program asks its terminal, the contenders in
  turn, the first one another each round. Bars and idle run all at once, since they mostly sleep.
- Release builds: Go with `-trimpath -ldflags='-s -w'`, Rust with `lto`, one codegen unit, `strip`.
- Each by its own way: Bubble Tea's models, `table`, `viewport`, `spinner`, `progress`, `textinput` and the real cursor; ratatui's widgets drawn whole each
  frame, an input thread and a channel, inline viewports.
- **Better than the first way shown**, where that is slow. Bubble Tea takes a line a message, as its realtime example does; it calls
  `Update` and `View` for each, so it needs 8 s or more for the 2 s of lines. "In batches" is what one who knows it would write. ratatui's `Table` takes all rows each
  frame; the program gives it those seen, and "every row a frame" is the plain way.
- ratatui has no frame limit; the program has one of 60 a second, as the other two have.

## Not like for like

- The screen has iskra's look, whose parts iskra has ready; the others build its rules, headers and footers by hand. A screen in
  lipgloss's own look would cost Bubble Tea fewer lines, and perhaps less time.
- iskra's table also sorts and filters, its log also searches, wraps and pauses, its select filters. In the others those hints
  are only words. iskra also cleans each log line of escape sequences.
- While a bar runs, iskra fills it by half cells, the others by whole ones; the times are rounded a little differently.
- ratatui drew 114 frames where the others drew 120, its sleeps being longer than asked; and it writes without synchronized updates.
- iskra asks the terminal for its colours before the first frame and waits for the answer. Here that comes at once; a real
  terminal, or ssh, adds its round trip. The other two do not wait.
- Rust's allocations are counted by a counting allocator, Go's by the runtime. Go's peak memory has its collector's room in it.

## How sure

The same evening iskra as it was before its look and motion was run just before the tables' run, at load 1.3 to 3.0; and three runs were made on a busy
machine with an earlier iskra, at load 7 to 23.

| medians | the tables' | before the look, quiet | busy | busy | busy |
|---|---:|---:|---:|---:|---:|
| the selection, 1,000 rows, key to frame, ms: iskra | 0.27 | 0.29 | 0.15 | 0.21 | 0.22 |
| Bubble Tea | 5.1 | 4.9 | 1.8 | 2.3 | 2.5 |
| ratatui | 0.64 | 0.61 | 0.21 | 0.40 | 0.35 |
| the same, CPU ms: iskra | 1.0 | 0.46 | 0.28 | 0.30 | 0.27 |
| Bubble Tea | 5.9 | 5.9 | 2.4 | 3.0 | 2.8 |
| ratatui | 0.61 | 0.57 | 0.16 | 0.33 | 0.31 |
| the same, M instructions: iskra | 2.5 | 1.2 | 1.3 | 1.3 | 1.2 |
| Bubble Tea | 32.7 | 32.8 | 33.1 | 32.8 | 32.8 |
| ratatui | 3.0 | 3.0 | 3.0 | 3.0 | 3.0 |
| 10,000 lines a message each, ms: Bubble Tea | 7,117 | 7,113 | 8,134 | 11,100 | 10,530 |
| start, ms: iskra | 10.9 | 4.4 | 4.2 | 5.2 | 5.2 |
| ratatui | 9.2 | 9.7 | 3.3 | 5.6 | 5.3 |

- **The quiet runs' milliseconds are higher, for all three**, at the same instructions. Most likely the cores run slower where there is little to do; that was
  not measured. So a time is to be compared within its own run only.
- **Sure**: instructions, allocations, bytes and size, mostly within a tenth from run to run (Bubble Tea's lines in batches: a fifth).
- **Rough**: CPU milliseconds, up to four times apart between runs, for the reason above. Their order held in the two quiet runs, but for the light's own cost.
- **Latency**: 300 keys a scene; p99 is the third worst or so, and one slow moment of the machine moves it. The medians' order held in every run.
- macOS on Apple silicon only; no real terminal was drawn on, so what a terminal spends on the bytes is not here.

## Where the others are better

- **Widgets**: ratatui has charts, bar charts, a canvas, a calendar, a scrollbar; bubbles has a text area of many lines, a file picker, a tree, a
  paginator, a timer; lipgloss has borders of many kinds, blended colours and layers. iskra has none of these as such.
- **Terminal features**: Bubble Tea has images, the clipboard, the window's title and the terminal's own progress bar in its `View`.
- **Ecosystem**: crates.io finds some 4,400 crates for "ratatui". Both have years of programs in use, and third-party widgets.
  iskra is new and has hardly any users.
- **Platforms**: both are used on Windows. iskra's tests pass there and its programs draw on its console
  (`platforms.md`), but a question is asked line by line and the colours are the console's 16.
- **Docs**: both have a site or guides, examples and answers to be found. iskra has its package docs, a guide and four example programs.
- **Stability**: Bubble Tea's API is at version 2; iskra's is v0 and promises nothing.
- iskra's own side of it: no dependencies, against 21 modules and some 80 crates in these programs.

## All the numbers

The median of 5 rounds, the least and the most in brackets. "A key and its frame" is a mean over 60 keys (13 in the prompts), of
35 without scrolling and 25 with it where the selection moves. "M instructions" are millions the kernel counted for the process. "Peak memory" is its own
(`phys_footprint`). Lines are neither blank nor only a comment, without the meter the harness reads.

### The selection moves, 1,000 rows: a key and its frame

|  | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written |
|---|---:|---:|---:|---:|---:|---:|---:|
| iskra | 1.0 (0.91–1.1) | 0.70 (0.59–0.71) | 0.34 (0.32–0.36) | 2.5 (2.5–2.6) | 1.1 (0.93–1.8) | 271 (180–282) | 1,002 (1,002–1,004) |
| Bubble Tea | 5.9 (5.8–6.2) | 5.4 (5.3–5.7) | 0.50 (0.48–0.53) | 32.7 (32.5–32.8) | 7,829 (7,828–7,829) | 439,341 (430,891–441,578) | 595 |
| ratatui | 0.61 (0.56–0.66) | 0.43 (0.40–0.47) | 0.17 (0.14–0.19) | 3.0 | 538 | 101,146 | 777 |

### The selection moves, 100,000 rows: a key and its frame

|  | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written |
|---|---:|---:|---:|---:|---:|---:|---:|
| iskra | 1.0 (0.90–1.1) | 0.71 (0.59–0.75) | 0.34 (0.31–0.37) | 2.5 (2.5–2.7) | 0.78 (0.48–1.6) | 84.5 (52.5–176) | 1,002 (999–1,003) |
| Bubble Tea | 6.9 (6.8–7.1) | 6.4 (6.2–6.5) | 0.55 (0.48–0.59) | 41.6 (40.0–41.8) | 7,826 (7,826–7,827) | 2,004,423 (2,004,239–2,009,027) | 595 |
| ratatui | 0.60 (0.59–0.63) | 0.44 (0.42–0.45) | 0.17 (0.14–0.18) | 3.0 | 538 | 101,156 | 777 |
| ratatui, every row a frame | 24.1 (23.9–24.4) | 23.5 (23.4–23.8) | 0.54 (0.45–0.58) | 556 | 1,100,142 | 216,823,108 | 777 |

### One cell changes, 1,000 rows: a key and its frame

|  | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written |
|---|---:|---:|---:|---:|---:|---:|---:|
| iskra | 0.39 (0.33–0.41) | 0.23 (0.20–0.24) | 0.16 (0.13–0.17) | 0.88 (0.77–0.90) | 0 | 0 | 56.1 |
| Bubble Tea | 5.7 (5.5–6.0) | 5.2 (5.0–5.5) | 0.48 (0.46–0.49) | 29.7 (29.6–29.8) | 3,904 | 387,278 (382,591–393,061) | 56.1 |
| ratatui | 0.55 (0.53–0.57) | 0.40 (0.39–0.41) | 0.16 (0.12–0.17) | 2.8 | 539 | 101,149 | 67.0 |

### One cell changes, 100,000 rows: a key and its frame

|  | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written |
|---|---:|---:|---:|---:|---:|---:|---:|
| iskra | 0.43 (0.31–0.46) | 0.25 (0.20–0.25) | 0.19 (0.12–0.20) | 0.97 (0.76–1.0) | 0 | 0 | 56.1 |
| Bubble Tea | 6.5 (6.4–6.6) | 6.0 (6.0–6.1) | 0.42 (0.39–0.46) | 37.1 (37.1–37.2) | 3,901 | 1,951,981 (1,951,877–1,954,305) | 56.1 |
| ratatui | 0.56 (0.54–0.57) | 0.40 (0.39–0.41) | 0.16 (0.13–0.17) | 2.8 | 539 | 101,159 | 67.0 |
| ratatui, every row a frame | 23.3 (23.1–24.2) | 23.1 (23.0–24.0) | 0.17 (0.12–0.18) | 554 | 1,100,143 | 216,823,111 | 67.0 |

### Idle for 30 s: all of it

|  | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written | wake-ups |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| iskra | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| Bubble Tea | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| ratatui | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

### 10,000 log lines, as fast as they are taken: all of it

|  | to the last frame, ms | frames | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| iskra | 18.4 (17.8–18.6) | 2.0 | 9.8 (7.2–12.0) | 8.9 (6.3–11.0) | 0.92 (0.86–1.0) | 91.4 (91.3–91.7) | 29,600 (29,599–29,605) | 634,976 (634,680–640,280) | 2,157 (2,047–2,204) |
| Bubble Tea | 7,117 (7,101–7,128) | 424 (423–425) | 8,250 (8,226–8,263) | 7,819 (7,789–7,827) | 437 (430–441) | 215,419 (215,331–215,491) | 8,575,629 (8,569,380–8,578,126) | 2,570,742,816 (2,567,116,488–2,572,413,952) | 475,760 (475,090–476,895) |
| Bubble Tea, lines in batches | 72.8 (71.6–74.2) | 5.0 | 82.5 (75.7–85.7) | 74.6 (68.2–77.1) | 7.9 (6.5–8.6) | 957 (945–963) | 71,792 (69,635–72,585) | 12,581,360 (12,265,456–12,604,632) | 5,839 (5,780–5,851) |
| ratatui | 19.4 (18.9–22.0) | 2.0 | 4.1 (2.4–4.1) | 3.3 (1.8–3.4) | 0.74 (0.58–0.81) | 22.8 (22.8–22.9) | 11,412 | 1,117,530 | 1,236 |

### 10,000 log lines in 2 s, one at a time: all of it

|  | frames | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| iskra | 120 (120–121) | 84.9 (81.4–86.8) | 48.1 (46.0–49.0) | 36.0 (35.4–38.4) | 277 (273–283) | 29,715 (29,711–29,722) | 693,912 (689,600–694,632) | 123,989 (123,807–124,746) |
| Bubble Tea | 424 (423–425) | 8,245 (8,220–8,257) | 7,815 (7,786–7,822) | 432 (428–434) | 215,373 (215,361–215,482) | 8,569,056 (8,565,364–8,573,965) | 2,569,956,608 (2,568,086,664–2,570,471,488) | 476,181 (474,996–476,986) |
| Bubble Tea, lines in batches | 121 | 1,881 (1,878–1,940) | 1,738 (1,737–1,791) | 143 (140–154) | 44,897 (44,873–45,151) | 1,842,611 (1,836,775–1,849,899) | 579,085,368 (573,049,968–580,748,248) | 137,081 (136,873–137,173) |
| ratatui | 105 (104–106) | 73.1 (71.1–77.8) | 49.1 (47.8–50.5) | 23.7 (22.6–28.3) | 384 (381–387) | 67,380 (66,836–67,929) | 11,538,923 (11,437,736–11,640,181) | 137,718 (135,821–138,853) |

### A spinner and two bars in place, 4.5 s: all of it

|  | frames | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| iskra | 149 (149–151) | 21.6 (19.9–23.7) | 10.7 (9.8–12.0) | 10.9 (10.0–11.8) | 30.0 (28.2–30.8) | 54.0 (25.0–73.0) | 7,240 (0–12,552) | 8,759 (8,419–8,829) |
| Bubble Tea | 149 (149–150) | 64.0 (61.6–64.9) | 42.9 (41.5–43.8) | 20.9 (20.1–21.1) | 178 (177–181) | 37,998 (35,063–40,968) | 1,348,368 (1,253,704–1,363,296) | 10,731 (10,291–11,413) |
| ratatui | 138 (137–139) | 18.7 (15.4–20.5) | 7.2 (6.7–7.7) | 11.5 (8.8–12.8) | 42.8 (42.6–42.9) | 5,932 (5,820–5,979) | 187,022 (165,298–188,415) | 12,677 (12,563–13,114) |

### A select, then a text, in place: a key and its frame

|  | CPU ms | user | system | M instructions | allocations | bytes allocated | bytes written |
|---|---:|---:|---:|---:|---:|---:|---:|
| iskra | 0.66 (0.57–0.74) | 0.25 (0.19–0.28) | 0.41 (0.37–0.45) | 1.4 (1.4–1.5) | 0.92 (0.77–1.0) | 88.6 (51.7–106) | 225 (211–225) |
| Bubble Tea | 0.82 (0.71–0.96) | 0.46 (0.42–0.55) | 0.36 (0.29–0.41) | 1.6 (1.5–1.7) | 180 (180–181) | 28,000 (17,206–28,060) | 62.1 |
| ratatui | 0.21 (0.20–0.25) | 0.07 (0.07–0.08) | 0.14 (0.13–0.17) | 0.43 | 15.4 | 5,047 | 104 |

### From key to the first written frame, ms

|  |  | median | p99 | the most | keys |
|---|---|---:|---:|---:|---:|
| move 1000 | iskra | 0.27 | 0.47 | 1.8 | 300 |
| move 1000 | Bubble Tea | 5.1 | 8.2 | 8.5 | 300 |
| move 1000 | ratatui | 0.64 | 0.88 | 0.93 | 300 |
| move 100000 | iskra | 0.28 | 0.45 | 0.60 | 300 |
| move 100000 | Bubble Tea | 5.1 | 9.9 | 15.2 | 300 |
| move 100000 | ratatui | 0.64 | 0.83 | 0.89 | 300 |
| move 100000 | ratatui, every row a frame | 23.2 | 63.7 | 65.8 | 300 |
| cell 1000 | iskra | 0.27 | 0.41 | 0.41 | 300 |
| cell 1000 | Bubble Tea | 5.0 | 6.6 | 6.8 | 300 |
| cell 1000 | ratatui | 0.62 | 0.82 | 0.83 | 300 |
| cell 100000 | iskra | 0.28 | 0.46 | 0.62 | 300 |
| cell 100000 | Bubble Tea | 5.2 | 8.2 | 8.7 | 300 |
| cell 100000 | ratatui | 0.61 | 0.83 | 0.94 | 300 |
| cell 100000 | ratatui, every row a frame | 23.3 | 34.5 | 42.5 | 300 |
| prompts | iskra | 0.16 | 0.30 | 0.30 | 65 |
| prompts | Bubble Tea | 0.41 | 0.59 | 0.59 | 65 |
| prompts | ratatui | 0.24 | 0.39 | 0.39 | 65 |

### Start and memory

|  | start to first frame, ms | peak memory, MiB: 1,000 rows | 100,000 rows | after 10,000 lines |
|---|---:|---:|---:|---:|
| iskra | 10.9 (4.3–13.1) | 5.9 (5.8–5.9) | 19.3 (19.2–19.8) | 6.5 (6.4–6.6) |
| Bubble Tea | 25.8 (21.7–33.0) | 14.3 (14.1–14.7) | 51.0 (50.2–54.3) | 16.3 (15.8–16.8) |
| ratatui | 9.2 (3.9–10.9) | 3.0 (2.9–3.1) | 21.9 (21.8–21.9) | 3.5 (3.5–3.7) |

### Size

|  | stripped binary, bytes | table and log, lines | bars | prompts | the rest |
|---|---:|---:|---:|---:|---:|
| iskra | 2195170 | 75 | 25 | 16 | 29 |
| Bubble Tea | 4544146 | 161 | 85 | 78 | 51 |
| ratatui | 703408 | 194 | 91 | 92 | 37 |
