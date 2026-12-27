# Confirm, Select, MultiSelect

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 15 to 20.

- **Allocations**: a frame of any of 17 states allocates nothing, nor does a key that moves, marks or filters
  (`TestChooseZeroAlloc`). The options are taken once, before the first frame.
- **A frame** of a Select of 1,000 options, 80 by 24: 4.9 us (`BenchmarkSelect`: the widget's drawing into the screen,
  not the terminal's bytes).
- **A key in the filter** over 10,000 options: 0.24 ms (`BenchmarkFilter` is two of them, 0.48 ms).
- **Without colour**: the 17 states differ from one another without colour, in Unicode and in ASCII (`TestChooseStates`).
- **Golden frames**: answered, given up, open, filtered, refused: scenes of the gallery, held in six themes, two glyph sets and
  three widths.
- **Without a terminal to draw on**: each is asked by numbered lines where nothing is drawn (`TestChooseLines`). No screen reader was run by hand.
- **Fuzz**: `FuzzFilter`, 10 minutes at `-parallel 4`: 23 million runs, no failure (16.7 million before the filter had `edit`).
- **Memory**: a Select is 264 bytes, a MultiSelect 288, beside 4 bytes an option. The filter's editor (`edit`, 1,088 bytes) is made
  when `/` is first pressed, one allocation, and kept (`TestChooseSize`).
- **The bound on size is not met**, and was not before. Stripped, over a `main` that does nothing (1,195 KB), or that writes to
  `os.Stdout` (1,366 KB):

  | a program with | bytes | over nothing | over `os.Stdout` |
  |---|---|---|---|
  | `ui.Ask` and a prompt of its own | 1,586,322 | +391 KB | +221 KB |
  | these three asked | 1,719,906 | +525 KB | +354 KB |

  The bound was 250 KB over nothing; it is 600 KB over `os.Stdout` now ([flow.md](flow.md)). Before the filter had `edit` the three were +507 KB.
- Twenty parts taken out one at a time, before an independent review: each makes a test fail.

**The review** (independent) found eleven things, all but one fixed whole, each fix with a test that fails without it
(24 undone one at a time). The frame and the filter cost what they did: at load 52, one after the other, 10 to 19 us
and 1.3 to 1.6 ms, before 13 to 18 us and 1.2 to 1.7 ms. The one, a question that cannot
be answered but was drawn, ended with `ui.Opener`: nothing is drawn or read.

**In place, on `ui.Inline`**, the filter has the editor of `ui.Text`, and the terminal's own cursor stands in it. A paste's
spaces are kept as they come, its last line end is dropped. The three are asked on one `ui.Inline` with everything typed
ahead, with Esc, and through four resizes with a filter open (`TestChooseInline`). The fuzzer found one crash in a
second (a filter scrolled in a narrow window, then erased), fixed and kept as a seed.
