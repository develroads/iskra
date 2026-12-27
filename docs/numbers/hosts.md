# Widgets, their hosts, focus and overlays

Apple M5 Pro, macOS 27.0, Go 1.27.5, 2026-12-23, load 15 to 28.

- **Allocations**: a frame of a dashboard and a log view side by side with a dialog over them: 0 allocations
  (`TestHostsZeroAlloc`). A wait for input: 0 allocations.
- **Frame** (`scripts/bench-seeds ./draw 'Frame$'`): 16.4 17.1 17.2 17.5 17.8 22.2 us, median 17.3. The 20.9 of [layout.md](layout.md) was
  at another load, so this says only that places within places (`Enter`) cost nothing to be seen.
- **Idle**: a question nobody answers writes 0 bytes and has no timer (one select, without end).
- **Every way out**: `TestAskPaths`, on a pseudo-terminal: answered, Esc, Ctrl-C, SIGINT, SIGTERM, Ctrl-Z and SIGTSTP with fg, a panic
  in Draw: the settings as before, the cursor shown, wrapping on, no bracketed paste.
- Twelve parts of the change taken out one at a time: each makes a test fail.

Not covered: Windows asks line by line (its console's input is not waited on). In place there is no mouse yet.

**The review** (independent, before the merge) found ten things; nine are fixed, each with a test that fails without its
fix. Among them: a panic in a full screen's `Event` hung it; 4 of 80 stops and fgs left the question undrawn (now 0 of
75); a paste over 256 bytes typed ahead trapped the next question; `Ask` drew 260,000 frames a second when a widget asked
for them (now at most 60). The tenth is a rule and not a guard: a widget's own `Draw` and `Event` never call `Full.Do`.
