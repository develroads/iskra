# The look, and the rounds it took

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 4 to 6. Before is the look as it was first. Medians, the two in turns (6 runs of 200 ms; the process browser 5
or more), ns a frame, all 0 allocations:

| frame | before | now |
|---|---:|---:|
| `BenchmarkAppFrame` | 6,193 | 6,278 |
| `BenchmarkFrame`, the process browser | 8,120 | 8,173 |
| `BenchmarkListFrame100` | 3,932 | 4,258 |
| `BenchmarkTableViewFrame100` | 5,552 | 5,813 |
| `BenchmarkLogViewFrame` | 20,021 | 20,153 |
| `BenchmarkFlow` | 3,122 | 3,162 |
| `BenchmarkSelect` | 2,660 | 2,681 |
| `BenchmarkBoardFrame` | 2,364 | 2,350 |

A list's and a table's frame have the thumb now.

**Bytes**, the process browser at 110 x 36, truecolor:

| | before | now |
|---|---:|---:|
| the first frame | 3,484 | 3,483 |
| one row down | 512 | 602 |
| the dialog opens | 1,382 | 5,071 |
| Tab between its buttons | 98 | 105 |
| the dialog closes | 1,271 | 5,418 |
| nothing changed | 0 | 0 |

A dialog that opens or closes paints the whole window in other colours, once: that is what stepping back costs.

**Size**: `zest new` is 558,272 bytes over a program that prints (`TestSize`), 541,136 before, bound 600,000.

## The bolder look

The same machine, load 4. All 0 allocations.

| | refined | bolder |
|---|---:|---:|
| `BenchmarkAppFrame`, ns | 6,278 | 8,757 |
| `BenchmarkFrame`, the process browser, ns | 8,173 | 10,838 |
| `BenchmarkFlow`, ns | 3,162 | 3,339 |
| `BenchmarkSelect`, ns | 2,681 | 2,965 |
| the first frame, bytes | 3,483 | 5,600 |
| one row down, bytes | 602 | 663 |
| the dialog opens, bytes | 5,071 | 4,745 |
| the dialog closes, bytes | 5,418 | 5,450 |

`zest new`: 558,304 bytes over a program that prints.

Chosen, 2026-12-23, with one more round.

## The round after

The same machine, load 4, all 0 allocations a frame.

| | refined | bolder, as chosen | now |
|---|---:|---:|---:|
| `BenchmarkAppFrame`, ns | 6,278 | 8,757 | 6,490 |
| `BenchmarkFrame`, the process browser, ns | 8,173 | 10,838 | 12,200 |
| the same, its columns as they were, ns | | 10,838 | 8,730 |
| `BenchmarkFlow`, ns | 3,162 | 3,339 | 3,290 |
| `BenchmarkSelect`, ns | 2,681 | 2,965 | 2,810 |
| the first frame, bytes | 3,483 | 5,600 | 6,192 |
| one row down, bytes | 602 | 663 | 830 |
| the dialog opens, bytes | 5,071 | 4,745 | 5,250 |
| Tab between its buttons, bytes | 105 | | 305 |
| the dialog closes, bytes | 5,418 | 5,450 | 5,878 |

The process browser draws two columns more, a meter and a dot. What was won: a fill copies its cells, doubling, and asks once what its cluster is;
lines and blocks (U+2500 to U+259F) are not looked up in the width tables. A theme for a background is made once: 10.5 us, one allocation of 256 B.
`zest new`: 574,880 bytes over a program that prints (558,304 as chosen).

What each round changed, judged from pictures and from the same pictures blurred:

1. Surfaces from the background, the hairline, one accent, half rows for buttons and dialogs, a dot for a state, a meter, a quiet block at the end.
2. Panels further from the window, a marked row less brown, `Col.Near`, a row between a dialog's text and its buttons, numbers aligned.
3. Text in a colour of its own (Solarized's was under what is muted), checks in the text's colour.
4. The marked row stronger and a sparkline's newest value quieter: blurred, the row is what remains. Smaller dots.
5. `Dark` and `Light` made by the same steps; the process browser of the tests has it all.
6. Seen again at the end: buttons of one row, without the half rows; `▀ ▄` are drawn nowhere else.

**Glyphs at risk:** `▕ ▎` meet only where a terminal draws them itself and to the whole height of its row. Where the font draws them and the
line spacing is over 1, the hairline and the edge are dashed.
All stays readable, and nothing is told by them alone. Not seen on real terminals here: the pictures are of a browser's drawing.

## Embers

The round after that: warmer. Another program had 9 of the machine's cores (load 25), so the times
are not those above: the least of 8 runs, the four versions in turns.

| | refined | bolder, as chosen | the round before | now |
|---|---:|---:|---:|---:|
| `BenchmarkFrame`, the process browser, ns | 15,782 | 20,988 | 23,183 | 19,520 |
| `BenchmarkAppFrame`, ns | 11,918 | 16,467 | 12,474 | 10,695 |
| `BenchmarkTableViewFrame100`, ns | 11,446 | 11,072 | 11,442 | 8,276 |
| `BenchmarkFlow`, ns | 6,215 | 6,489 | 6,128 | 5,242 |
| `BenchmarkSelect`, ns | 5,153 | 5,822 | 5,400 | 4,557 |

**Bytes**, the process browser at 110 x 36, truecolor:

| | the round before | now | now, no glow |
|---|---:|---:|---:|
| the first frame | 6,192 | 6,323 | 6,175 |
| one row down | 830 | 965 | 817 |
| the dialog opens | 5,250 | 4,952 | 4,952 |
| Tab between its buttons | 305 | 307 | 307 |
| the dialog closes | 5,878 | 5,988 | 5,840 |

The glow's six tones are 148 bytes of a row moved to; the embers 18 of a first frame, whose sparklines have 4 values here.

What was won: a text of no more bytes than its room has cells is not measured, and a plain character goes into its cell without a call.

**Size**: `zest new` is 574,880 bytes over a program that prints, and 591,584 with the motion of [motion.md](motion.md) as it was then merged (a trial merge, never
kept). A program grows by pages of 16 KB, so what counts is how full the last ones are. Of the bytes over trunk, before the pages: tones 4.0 KB,
buttons 2.0, `draw` 1.7, the other widgets 1.7, themes and glyphs 1.5, the board and the flow's end 1.3, types 0.3, the line tables of it all 3.1.

What each round changed:

1. The marked row warm, titles and checks in the accent, embers and glow, whole rows for a dialog, `›` in a button, light surfaces further apart, times
   in a column. The glow ended in a grey that looked blue.
2. The glow ends in a trace of its warmth; embers cool faster at first, so that a sparkline is seen and not noticed.
3. Words are held at 4.5:1 on each of the glow's tones too: the warmest had been 4.45.
