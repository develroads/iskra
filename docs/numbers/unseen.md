# Characters that nobody sees

Apple M5 Pro, macOS 27.3, Go 1.27.5, 2026-12-27, one core, load 13 to 18 (the machine had other work: read the differences, not the times). The code before the rule and with it in one run,
in turns, each the median over six orders of the binary's functions. 0 allocations everywhere.

| | before | with the rule |
|---|---:|---:|
| `AppendSafe`, a log line in ASCII (a longer run of its own) | 44.3 ns | 44.7 ns |
| German and French, 70 characters | 100 | 86 |
| Russian, 54 characters | 535 | 147 |
| Chinese, 32 characters | 295 | 192 |
| emoji, 16 | 173 | 143 |
| a Hebrew number and a date with their marks, two Khmer words | 192 | 253 |
| joined emoji, Persian, a keycap: each joiner and selector is asked for | 177 | 268 |
| a log with two characters to replace in each of its 8 lines | 1,272 | 1,327 |
| `BenchmarkFrame` | 17.4 µs | 16.3 µs |
| `Screen.Text`: German; Chinese; Korean; joined emoji | 480; 1,255; 1,374; 630 ns | 478; 1,184; 1,417; 832 ns |
| `BenchmarkFault` | 98 ns | 122 ns |

What is shown as it is goes into the buffer a run at a time, no longer a character at a time, and the letters up to U+05FF are known by their first byte: that is the gain.

**Size**: all the questions and work together (`TestSize`: macOS on arm64) stay at 591,696 bytes more than a program that prints, of 600,000 allowed. A file there grows by pages of 16,384 bytes, so the
8,304 that are left are none: what counts is the room in the last page of the code, 1,262 bytes. The rule takes some 9 KB, and as many were found in small functions that the compiler had
written into each of their callers. The table of widths has 1,528 runs in place of 2,325: Hangul's syllables are one, and which have no last consonant is counted.

**What systems write**: 334 numbers, dates and names of CLDR 48 with such a character in them come out whole but for their marks of direction (`TestCLDR`). Of Unicode's variants, 1,008 beside
the ideographs', each is let through and no other (`TestVariants`).
