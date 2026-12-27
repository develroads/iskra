# In place: the host of questions and work, and the cursor at a caret

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 22 to 38 (other work on the machine): times are for comparing only.

- **Frame** (`draw`, trunk and this branch in turn, 8 runs of 0.3 s, median): 31.6 us and 31.6 us.
- **Allocations**: a frame of `ui.Inline` with the caret: 0 allocations. A second question on one host carves no new grid (the first
  carves 48 rows of 512 cells twice: 0.8 MB).
- **Idle**: work whose widget does not move: 0 bytes in 300 ms. A caret that moves alone: under 20 bytes.
- **Resizing with a caret** on the test's terminal: widths 20 to 120 by 10, rewrapping and cutting, told at once and a frame
  late: no line above lost. A piece of the title stays only where the title was wider than the new window and the
  terminal rewraps.
- **tmux 3.8** (rewraps): 80 steps of 1 to 4 random sizes (20 to 120 by 8 to 30): 30 of 30 lines above, one title, the
  cursor on the caret, each time; after Ctrl-Z and fg too.
- **Every way out**: `TestInlinePaths`: two questions, work ended, cancelled by Ctrl-C and by Esc, left by a second Ctrl-C, SIGTERM, a
  panic in the work and in `Do`, Ctrl-Z and fg with the caret shown: the terminal as before.
- 12 parts taken out one at a time: each makes a test fail.

## The text input (`ui.Text`)

- **Allocations**: a frame in every state, a text ten times the window too: 0 allocations. A key costs one where `Suggest` or a
  refused answer's `Check` is asked (their string).
- **Without colour, and golden frames**: nine states by five looks by 40, 80 and 120 columns (`testdata/text-*.golden`): no two states of a look
  alike, also without colour.
- `FuzzEdit`, 10 minutes at `-parallel 4`: no failure (17723527 executions).
- 16 parts taken out one at a time: each makes a test fail.

## After an independent review

- **`Do` from the widget's own `Draw` and `Event`**: 0 allocations (it was 2). Elsewhere a `Do` that finds the lock free asks
  nobody who it is; naming a goroutine takes 1.8 us, 9.9 us under 20 more frames (load 19).
- 26 parts taken out one at a time: each makes a test fail.
- `FuzzEdit` on the final editor, long pastes and the scroll's place now in it, 10 minutes at `-parallel 4`: no failure (17028249 executions).

Not done: a click does not move the caret; undo; an input method tried by hand in a real terminal.
