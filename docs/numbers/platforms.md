# Linux and Windows

2026-12-23, Go 1.27.5, both machines virtual, on the Apple M5 Pro. First runs on record: until now both were built and vetted only.

| | Linux | Windows |
|---|---|---|
| system | Ubuntu 24.04.4, arm64, 6 cores, 8 GB (colima) | Windows 11, 10.0.26300, arm64 (UTM) |
| `go vet ./...` | clean | clean |
| `go test ./...` | passes, but for `TestKeyInMotion` once, below | passes |
| `go test -race ./...` | passes | not run |
| the tests of 0 allocations | pass | pass, in the above |
| the held lists (`escape`, `bce`, `hotcheck`, `api`) | as committed, after the fix below | not run |
| `TestRealConsole` and its two others | do not apply | pass, on a console of its own |

**amd64, 2026-12-27**, on GitHub's own machines (`ubuntu-latest`, `windows-latest`), Go 1.27.5: on Linux `check-full` passes, with the race detector, 0 allocations and the held
lists as committed, in 23 minutes; on Windows `go vet` and `go test` pass, in 4. `macos-latest` is arm64: on amd64 macOS it is built and vetted alone.

**Found and fixed**

- `scripts/escape` sorted by the machine's language, so on Linux the list differed in its order alone. All that sort do it as `LC_ALL=C` now. CI would have failed on it.
- `TestKeyInMotion` wanted 30 of 40 keys drawn within 4 ms. It had 28 while Windows ran its tests on the same machine, and passed 8 of 8 alone. It wants 20 now;
  drawn at the beat instead of at once, about 10 would be.

**Programs in Windows' pseudoconsole** (`CreatePseudoConsole`), driven by a program and not by a person: it typed, and read back what was drawn:

- `zestnew`: asked line by line, a wrong answer asked again, the work after it, exit 0. `ã` whole.
- `procs --demo`: the full screen in 16 colours with lines for panels, wide letters in their columns, `q` without Enter ends it and the screen before is back, exit 0.
- `gallery`: all of it.

**Not covered**: a person at Windows Terminal or on a Linux desktop; amd64 on either by hand; the mouse on Windows. On Windows the terminal
is not asked for its background, so it has the 16 colours and none of the surfaces of [look.md](look.md).
