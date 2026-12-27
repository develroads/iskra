# Keys of one's own, and the probe a host sends

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 34 to 60 (the machine shared).

**Lines**, with a `ui.Bound` where a wrapper stood, `term.Std`, and no `Probe`:

| | before | now |
|---|---:|---:|
| README, the question | 22 | 22 |
| README, the full screen (its q is shown now) | 40 | 28 |
| the guide's services program | 120 | 95 |
| `ui/testdata/procs`: `panes.go`, `procs.go`, `main.go` | 709 | 678 |

**`Bound`**: a frame and a key 0 allocations (`TestBoundZeroAlloc`); a key that `List` ignores and the program has bound, 93 ns
(`BenchmarkBoundKey`).

**The probe in `Run`**: 61 bytes, once a `Term`. From the program's start to its first frame (`ui/testdata/full` on a pseudo-terminal that
answers at once, medians of 41, two runs; "not asked" is the build before with `NO_COLOR`, which
is asked too since):

| asked | not asked |
|---:|---:|
| 8.6, 9.3 ms | 8.8, 8.2 ms |

The difference is within the noise of this machine. A terminal that does not answer: 101 ms for the first `Run`, 13 for the second
(`TestHostsProbeUnanswered`). Keys typed before, during and after the answer arrive in order, and Ctrl-C, SIGINT and SIGTERM meanwhile
end the program with the terminal as it was (`TestHostsProbe*`).

**Leaving a terminal that never answered**: within a second of the probe `Restore` waits 100 ms for the answer, asking nothing; later it does not
wait (`TestSilentRestore`: under 50 ms, and `make test` typed before it is there for the shell; it was 116 ms, and gone).

**A stop as the program begins** (`TestStopAsItBegins`: SIGTSTP 85 to 109 ms after the terminal was asked, 40 at a time): the terminal left raw
in 7 of 120 before, in none of 200 now.

**`Start` does not probe**: with `make test` and Enter typed while the program began, the `read` after it had the line; with a probe before `Start` it
had nothing.

**Size**: `ui/testdata/zestnew` is 541,248 bytes over a program that prints (`TestSize`), bound 600,000.

**Fuzz**, 10 minutes each at `-parallel 4`, both at once: `FuzzLate` (answers and keys cut into reads anywhere) 90.2 million runs, `FuzzEdit`
(the line editor, which filters use now too) 23.0 million, no failure.
