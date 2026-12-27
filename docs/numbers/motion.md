# Motion

Apple M5 Pro, 18 cores, macOS 27.0, Go 1.27.5, 2026-12-23, load average 1.7 to 5 (the machine shared). "Before" is the build without motion.

**Bytes of a transition**, all its frames together, 120 by 40 (in place 80 by 24), lists of short rows (`go test ./ui -run TestMotion -v`):

| | frames | over after | bytes | bound |
|---|---:|---:|---:|---:|
| the mark, one row on | 5 | 133 ms | 464 | 2,500 |
| the mark, to the end of 60 rows | 5 | 133 ms | 2,803 | 8,000 |
| a tab | 5 | 133 ms | 3,307 | 32,000 |
| the keys to another pane | 11 | 167 ms | 4,115 | 6,000 |
| a dialog, the screen under it stepping back | 5 | 133 ms | 4,353 | 32,000 |
| the other button | 5 | 133 ms | 172 | 1,500 |
| a message slides in | 16 | 250 ms | 704 | 3,000 |
| the first question | 11 | 167 ms | 1,474 | 4,000 |
| the next question | 11 | 167 ms | 2,751 | 6,000 |
| a choice moves | 5 | 133 ms | 106 | 2,000 |
| a check is set | 5 | 133 ms | 246 | 2,000 |

On full screens of real words (`procs --demo`, 110 by 34, recorded on a pseudo-terminal, all that was written in the 330 ms after the key): the mark
0.9 to 1.3 KB (0.5 to 0.7 before), a dialog 14 KB (1.4), its end 16 KB (1.3), the first frame 15 KB (3.5). At 1 Mbit/s 16 KB are 0.13 s:
over a slow ssh a dialog's light may come later than it was meant, the dialog itself is in the first of its frames.

**From key to the first written frame**, ms, and what a key costs with all the light after it (`tools/compare/harness measure`, 300 keys each, 5 rounds,
one after the other):

| | median, before | now | p99, before | now | CPU ms, before | now | bytes, before | now |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| the mark moves, 1,000 rows | 0.29 | 0.27 | 0.52 | 0.50 | 0.46 | 0.85 | 625 | 870 |
| the mark moves, 100,000 rows | 0.31 | 0.27 | 0.55 | 0.57 | 0.46 | 0.86 | 625 | 870 |
| one cell changes, 1,000 rows | 0.29 | 0.28 | 0.43 | 0.49 | 0.43 | 0.35 | 56 | 62 |
| the prompts | 0.16 | 0.16 | 0.27 | 0.27 | 0.43 | 0.60 | 76 | 98 |

The first build lost here: a key that came just after a frame of light waited for the next beat, 12 ms at p99. Such a key now takes that beat's time and
is drawn at once (`TestKeyInMotion`: 7 of 40 keys within 4 ms without it), and frames stay at 60 a second. The harness timed the last byte
of a key's frames until now; it times the first one since, in which the key's work is whole (`TestMotion`: the words of each frame are those of the last).

**A key and all its light, after fewer frames** (a fading colour 30 a second and over at 3 %; one harness for all three, which now waits 50 ms
before the next key; load 21 to 27, so the CPU time is only good to compare):

| the mark moves, 1,000 rows | CPU ms | M instructions | bytes |
|---|---:|---:|---:|
| no motion | 0.31 | 1.1 | 625 |
| an earlier build with motion | 1.1 | 4.5 | 835 |
| now | 0.73 | 3.0 | 785 |

**Idle for 30 s**: 0 frames, 0 bytes, 0 wake-ups, as before. **Allocations**: 0 a frame and a key (`TestMotionZeroAlloc`).

**A whole screen of 120 by 40 drawn and blended**: 28 µs, 0 allocations (`BenchmarkBlend`), against 73 µs in that earlier build, in the same minutes
(load 28). One mix of two colours is 109 ns; a screen has few, so the last four are kept.

**Size**: `ui/testdata/zestnew` is 574,640 bytes over a program that prints (`TestSize`), 557,936 before (not 541,136, an older figure): 16,704
more, bound 600,000. The file grows by whole pages of 16 KB; what is in it grew by 17,064 bytes. Each part, taken out in turn (functions, their
tables and line numbers; to some 500 bytes):

| | bytes |
|---|---:|
| the blend, Oklab, its table of 256 lights, and the bars (their light alone: about 1,200) | 7,600 |
| `Ease`, the look's and the mode's switches, the last frame without motion, fields in the widgets | 5,600 |
| the light down the rail | 1,800 |
| the light behind a mark, and of a check | 1,600 |
| the light through the words of work | 500 |

Nothing of the full screen's (first frame, tabs, panes, messages, dialogs) is linked into it.

## On the look of [look.md](look.md), merged with it

The same machine and day, load average 11 to 14, before the fixes at the end of this page; "trunk" is the build without either. What moves now cools through the look's embers, over grounds in six tones, so a
row costs more bytes than it did in one.

**Bytes of a transition**, as above:

| | frames | over after | bytes | bound |
|---|---:|---:|---:|---:|
| the mark, one row on | 5 | 133 ms | 847 | 2,500 |
| the mark, to the end of 60 rows (5 rows cool, 8 before: 5,634) | 5 | 133 ms | 4,351 | 8,000 |
| a tab | 5 | 133 ms | 3,605 | 32,000 |
| the keys to another pane | 5 | 133 ms | 1,641 | 6,000 |
| a dialog | 5 | 133 ms | 9,084 | 32,000 |
| the other button, in a dialog and in place | 5 | 133 ms | 640, 641 | 1,500 |
| a message slides in | 16 | 250 ms | 722 | 3,000 |
| the first question | 11 | 167 ms | 1,779 | 4,000 |
| the next question | 11 | 167 ms | 3,542 | 6,000 |
| a choice moves | 5 | 133 ms | 570 | 2,000 |
| a check is set | 5 | 133 ms | 760 | 2,000 |

On `procs --demo` as recorded, the 330 ms after the key: the mark one row on 2.0 KB (0.6 on trunk), from row 15 to the top 7.0 KB, a dialog 9.1 KB (1.2), its end
10.5 KB (1.1), the first frame 15.8 KB. In `zestnew` an answer 1.6 to 5.6 KB.

**From key to the first written frame**, ms (300 keys, the prompts 65), and a key with all its light:

| | median, trunk | now | p99, trunk | now | CPU ms, trunk | now | M instructions, trunk | now | bytes, trunk | now |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| the mark moves, 1,000 rows | 0.18 | 0.17 | 0.27 | 0.27 | 0.47 | 0.80 | 1.4 | 2.8 | 625 | 1,000 |
| one cell changes, 1,000 rows | 0.17 | 0.15 | 0.31 | 0.24 | 0.43 | 0.19 | 1.3 | 0.61 | 56 | 56 |
| the prompts | 0.11 | 0.11 | 0.17 | 0.19 | 0.46 | 0.59 | 0.99 | 1.4 | 76 | 211 |

**Contrast**: every frame of every transition above, on 12 backgrounds: words at 4.5:1 and marks at 3:1, or as at rest where that is less
(`TestMotionRead`). It found the mark `◆` of a question that comes at 2.8:1: it comes in `Soft` now.

**Size**: 591,600 bytes over a program that prints, bound 600,000, 33,664 more than trunk for the look and its motion together. One maths for both
(`internal/oklab`), and its table of lights with the code in place of the data, save a page: the merge as it first built was 608,112. Free in the last
page of the code 2,578 bytes, of the data 608: past either the file has 16,384 more, and is over the bound.

**The answers on one row** (a later change of the flow, a trial merge without a conflict): the motion tests, the flow's and the size hold there too.

**After an independent review** (toast, near columns, narrow buttons, backgrounds in the middle, 256 colours, half characters): 591,600 bytes still. Free in the
last page of the code 1,969 bytes, of the data 608.
