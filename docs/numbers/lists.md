# Viewport, List, TableView

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 17 to 43 (the machine shared), under `runlock`: the median of three.
"Before" is the build before this change, measured in the same run; its own numbers, at load 4 to 5, were 4.16, 4.18, 6.33 and 6.37 us.

A key and the frame after it, drawn into a screen of 120 by 40 (not the terminal's bytes):

| | 100 rows | 1,000,000 rows | before, 100 | before, 1,000,000 |
|---|---|---|---|---|
| `List`, a page on | 4.55 us | 4.31 us | 4.53 us | 5.51 us |
| `TableView`, three columns | 5.95 us | 6.04 us | 7.74 us | 7.66 us |

A row more before each frame of a `TableView` of 1,000,000, and the frame (`BenchmarkGrow1M*`):

| plain | filtered | sorted | sorted and filtered |
|---|---|---|---|
| 6.1 us | 5.9 us | 38 us | 68 us |

What sorting adds is moving the rows' numbers behind the new one. (Before, each went over all rows again.)

Cells far longer than the window, 1,000 characters each, all columns `Cut` (`BenchmarkTableViewLong*`):

| | now | before |
|---|---|---|
| four columns | 23 us | 387 us |
| eight | 25 us | 787 us |
| four, Chinese | 160 us | 7,760 us |

The profile before: 79 % in measuring whole cells, 8 to 11 % in cutting columns a cell at a time. Now a cell is measured to
twice the window at most, and not at all where it has no more bytes than its column has cells; columns are cut in steps.

- **Allocations**: 0 allocations a frame and an event, moving, sorting and filtering over 1,000,000 rows (`TestRowsZeroAlloc`), and a
  row more a frame (`TestRowsGrow`). Once each: 5 bytes a row at the first sort, 5 at the first filter (a quarter is room for
  more rows; new room is made when that is used up), and the filter's editor. Room is given back when `Count` falls below about a quarter of it.
- **Filter** of 1,000,000 rows: `/`, one letter (250,000 rows are left) and Esc, a frame after each, are 35 ms together
  (`BenchmarkListFilter1M`, 11.5 ms each of the three). Keys with no frame between them are one pass.
- **Sort** of 1,000,000 rows by a comparison of numbers: 119 ms (`BenchmarkTableViewSort1M`; before, 120). The order turned:
  3.2 ms, since it begins from the order there was. It is done in the frame: a slow `Compare` is felt.
- Columns are measured over the first 1,000 rows and those seen since, so a wider cell far down widens its column once. None
  gets narrower.
- `textCut`, which all of `ui` cuts words with, looks no further than its room: `Dash`, `LogView` and the board are as they were
  within the noise (medians of three in turn, before and now: DashFrame 9.56, 9.60 us; LogViewFrame 24.8, 25.5; BoardFrame 2.89, 2.91).
- **Without colour, and golden frames**: 14 states differ without colour, in ASCII too; goldens in six themes and without colour, Unicode and
  ASCII, at 40, 80 and 120 columns (`ui/testdata/rows-*.golden`).
- **Fuzz**, 10 minutes each at `-parallel 4`: `FuzzRows` 19.3 million runs, `FuzzViewport` 15.5 million, no failure. `FuzzRows`
  holds what is shown, the mark, the view and what a click hits to a plain model, through keys, the mouse, `Refresh`, `Mark`, `SortBy`,
  columns that go and rows that come and go, with and without a frame between. A run before it stopped on a flaw of
  the model (a page of no rows); that input is kept as a seed.
- **Size**, stripped, over a program that runs a `LogView` (1,653 KB): `Viewport` +17 KB, `List` +50 KB, `TableView` +51 KB (a
  file grows by pages of 16 KB).
- Thirty-five parts of the fixes taken out one at a time: each makes a test fail.

Not covered: a real terminal by hand, a screen reader, Windows (it builds and vets).

## Rows with an ID

Same machine, 2026-12-23, load 19 to 21, `runlock`; "before" is the build without IDs, its binary run in turn with the new one, medians of five.

- **The mark looked for** (`BenchmarkRowID1M`): a `Refresh` of 1,000,000 rows whose marked one is the last looked at, and the frame:
  2.29 ms, 0 allocations. Without IDs (`BenchmarkRefresh1M`) 14 us. Where the row is at its old index nothing is looked for.
  `TestRowIDZeroAlloc`: 0 allocations, a million rows each at another index.
- **Without IDs**, before and now: `List` 7.96, 7.91 us (100 rows) and 8.14, 7.92 (1,000,000); `TableView` 10.96, 11.08 and
  11.19, 11.14; a row more 11.19, 10.98, filtered 10.49, 10.96, sorted 67.0, 72.0, both 124, 129; the filter 20.7, 20.6 ms. The last
  but one, a row more, sorted or filtered, are 4 to 7 % more in this run; one build of each, which alone can move that much.
- **Fuzz**, 10 minutes each at `-parallel 4`: `FuzzRows` 19.9 million runs, `FuzzViewport` 19.1 million, no failure. (A `FuzzRows`
  before it stopped after 524 s on a flaw of the model, a filter kept that shows nothing; that input is a seed now.) `FuzzRows`' model has IDs now, rows turned round and
  about, and `Mark` in a filter.
- **`At` that names only what was seen** (measured after it, load 16 to 19): `RowID1M` 2.14 ms, `ListFrame1M` 7.12 us, `TableViewFrame1M` 9.90,
  `Grow1MSorted` 61.7: no slower than the above. `TestRowIDUnseen`: 14 cases of rows that change and keys before a frame.
- **Keys of one read** (`TestTypedAhead`): x and y typed together 200 times answered a question nobody had seen 50 times; now none,
  also where the test holds each key back for a frame's time.
- Twenty-six parts taken out one at a time, of the IDs, `Wrap`, `Least` and `ShowFor`: each makes a test fail (four did not at
  first; their tests are sharper now).
- The marked row's background goes to the right edge in every theme and scrolled sideways (`TestMarkedRowFull`). A picture where it
  ended early was tmux's: `capture-pane` without `-N` drops blanks at a row's end.

## Refresh, and all together again

Same machine, 2026-12-25, load 14 to 16, `runlock`; the median of three, 1,000,000 rows, a frame after each, 0 allocations.

| | |
|---|---:|
| moving, a list: 100 rows, 1,000,000 rows (`ListFrame`) | 6.5, 4.9 us |
| moving, a table (`TableViewFrame`) | 6.6, 8.2 us |
| `Refresh`, no order and no filter (`Refresh1M`) | 11 us |
| `Refresh` of a sorted table whose rows have not changed (`Refresh1MSorted`) | 4.2 ms |
| `Refresh` of a filtered table (`Refresh1MFiltered`) | 54 ms |
| `/`, a letter and Esc in a list, each (`ListFilter1M`) | 18 ms |
| the order turned (`TableViewTurn1M`) | 7.9 ms |
| sorted by another column (`TableViewSort1M`) | 160 ms |

Again on 2026-12-26, load 7.4 to 7.8 (it did not come under 4 in ten minutes), `runlock`, the least and the most of seven: `Refresh1M` 7.2 to 8.2 us,
`Refresh1MSorted` 3.2 to 3.3 ms, `Refresh1MFiltered` 43 to 47 ms, `ListFilter1M` 13.7 to 14.4 ms, `TableViewTurn1M` 5.4 to 6.3 ms, `TableViewSort1M`
136 to 157 ms. Another run on the same machine, its load not noted, had 11 to 16 ms sorted and 77 to 83 ms filtered. The guide gives
the whole range.
