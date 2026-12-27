# The frame of a full-screen program

`ui.Tabs`, `ui.Split`, `ui.Dialog`, `ui.YesNo`, `ui.Toast`, and the hints and the help of `ui.Stack`.

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 23 (other work on the machine): times are for comparing only.

- **Frame** (`AppFrame`: 120 by 40, a dashboard, a log view and two small panes in a nested split, under tabs, a `Stack` with
  hints and a `Toast`; drawing the cells, not the bytes to the terminal), `scripts/bench-seeds`, six layouts: 11.0 to
  11.8 us, median 11.2 us. New: there is no earlier number.
- **Allocations** (`TestAppZeroAlloc`): 0 allocations over a round of 15 frames and the events between them: Tab, a line moved by keys
  and by the mouse, zoom, the help opened, scrolled and closed, another tab, a message, a dialog answered. The buffers
  of the hints and of the help are made the first time.
- **Size**, stripped, over an empty program (1195266 bytes): 543 KB with all of these and two log views; 492 KB with a `Stack` and
  a log view only. The frame is 51 KB of it.
- **Idle** (`TestToastLive`): 200 messages from 4 goroutines; after the last left, 0 bytes and 0 frames in 200 ms.
- **Splits** (`TestSplitRandom`): 1,500 random trees of panes in random windows (1 to 120 by 1 to 40), 6 steps each: no pane over
  another or outside, every line's arms met by its neighbour's, and moving a line never makes the panes give way to one.
- **Every way out** (`TestAppPaths`, the mouse on, a dialog and a message over panes): Ctrl-C and SIGINT (130), SIGTERM (143) and SIGHUP (129) in the
  dialog, q, a panic in `Event` and in `Draw`, Ctrl-Z or SIGTSTP and fg: the terminal as before.
- **Without colour** (`TestAppNoColor`): each pane with the keys, a zoomed one, the tabs, both buttons and four kinds of message differ
  without colour. Goldens: five scenes in every look and at 40, 80 and 120 columns (`ui/internal/scene`).
- 38 parts taken out one at a time: each makes a test fail (one did not at first: words under a dialog's buttons).

## After an independent review

- **Frame** (load 18, six layouts, medians, us): `AppFrame` 11.3 (was 11.2). Alone, beside trunk run after it: `LogViewFrame`
  35.8 and 37.9, `DashFrame` 13.6 and 14.5: not slower. 0 allocations.
- **Keys**: `TestPaneKeysAlone`, every key with every mix of Shift, Alt and Ctrl, does in a `LogView` and a `Dash` alone what it did on
  trunk: the same test passes there. The first program built on iskra passes its `Full|Logs|Dash` tests with this branch.
- **Mouse, mode 1002** (`TestMotionLive`): 8 motions in a dashboard and 8 in a log view, a button held: 0 bytes written.
- **Splits**: the random trees have titles now, wide ones too, and tracks with limits: every title that fits is whole, and
  a moved line stays within Min and Max.
- **Messages** (`TestToastCovers`): 3,000 random screens: none over what has the keys, or over a dialog.
- 37 parts taken out one at a time: each makes a test fail (five did not at first; their tests are sharper now).

Not done: tried by hand in a real terminal; on Windows only vetted; a fuzz run (nothing here parses untrusted bytes).
