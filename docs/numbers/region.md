# What is drawn in place, resized; the spinner's clock

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 17.

- **Resizing**: `TestRegionResize`: every pair of widths from 20 to 120 by 5 (441), on a terminal that rewraps and one that
  cuts, told of the new width before the next frame or two frames late: 1,764 cases, no line above lost, no stale row.
  Before: two of five lines lost on a terminal that cuts (80 columns or fewer to 30).
- **Cost**: Frame's median over six orders of the functions 21.1 us, as before (20.4 to 22.0 against 20.1 to 23.5);
  a region's frame reads the window's size once more, 0 allocations.
- **The spinner**: drawn at its own 80 ms, each frame once (`TestTick`); before, each 100 ms, one in five skipped.

- **Shorter windows** (the first fix lost lines there): tmux drops the rows below the cursor and tells
  the program later. `TestRegionDropped`: regions of 1 to 8 rows, 24 rows down to 5 by 1 to 6, told 0 to 3 frames late: no
  line lost. In tmux 3.8 itself, 24 to 10 rows in steps 30 ms apart under a running board: 0 of 31 lines lost in 10 runs
  (before: lines lost in 8 of 8), and 0 in 4 runs of one step.

Known limits: a rewrap may push the region's first rows into the history (tmux does so even with room below); their old
copy stays there, unreachable. Run by hand in tmux only; other terminals are still to be looked at, and Windows'
console had not been tried then ([platforms.md](platforms.md) has it).
