# Layout and clipping

Apple M5 Pro, macOS 27.0, Go 1.27.5, native, `-cpu 1`, 2026-12-22, load average 16 to 20. Frame times under the
machine's lock for timed runs (runlock), before clipping and after in turn, twice, three runs of 150 ms each: the range.

| Benchmark | Before | After | Allocs |
|---|---|---|---|
| `draw` Frame | 24.5-26.1 us | 18.5-19.0 us | 0 |
| `draw` FrameFull | 46.1-49.0 us | 45.2-47.5 us | 0 |
| `ui` LogViewFrame | 33.0-34.7 us | 30.6-33.9 us | 0 |
| `ui` DashFrame | 12.7-13.3 us | 11.7-16.2 us | 0 |
| `layout` App (header, 3 panes, footer) | - | 70 ns | 0 |
| `layout` Grid (12 x 4, one span; not under runlock) | - | 184 ns | 0 |

**The draw rows above say nothing about the change.** The linker's placement of a loop moves Frame by 20 % (once 22 us
against 29 us for code that does the same). Over six random orders of the functions (`scripts/bench-seeds`, load 17,
not under the lock) Frame's times are the same before and after clipping:

| | Frame, us, sorted | Median |
|---|---|---|
| before | 19.9 20.1 20.6 21.2 21.2 22.0 | 20.9 |
| after | 20.1 20.4 20.9 21.3 22.2 23.5 | 21.1 |

After an independent review (numbers bounded, products in 64 bits): App 96 ns, Grid 199 ns, 0 allocations.
