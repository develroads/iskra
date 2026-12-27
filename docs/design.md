# Design

Why iskra is as it is: what it was decided on, what is left out on purpose, and what a change has to keep. How to use it is in the
[guide](guide.md), what it costs in [numbers](numbers/). A number here without a link is held by the test named beside it.

1. [Shape](#shape)
2. [Colour](#colour)
3. [Marks and space](#marks-and-space)
4. [Motion](#motion)
5. [In place](#in-place)
6. [Questions](#questions)
7. [Rows](#rows)
8. [Left out](#left-out)
9. [What a change has to keep](#what-a-change-has-to-keep)
10. [Sources](#sources)

## Shape

- **One widget, two places.** A widget draws into a rectangle from (0, 0) and takes events. It does not know whether it is below a command's output or on
  the full screen, so each is written, tested and learnt once.
- **State changes in place.** There is no message loop and no tree that is built anew: a host calls one method of one interface for a frame, and the rest are
  plain calls. That is what lets a frame allocate nothing.
- **Layout is functions**: a rectangle and tracks in, rectangles out, into the caller's buffer. No solver and no style sheet. An app's frame (a header, three
  panes, a footer) takes 96 ns, a grid of 12 by 4 takes 199 ns ([how measured](numbers/layout.md)). Sizes add up to the room exactly; what does not fit is cut at the
  end and never drawn over a neighbour.
- **The wait is the caller's.** In place no goroutine of iskra's reads the terminal behind your back: it would take the first key meant for the next program. Nothing
  wakes while nobody types.
- **Two locks have one order.** A widget's lock is taken before the screen's, always. `Do` called from a widget's own `Draw` or `Event` runs at once, so a widget
  cannot wait for itself; one `Do` inside another's function is a mistake.

## Colour

- **A widget names a meaning, never a colour**, and a state is never told by colour alone: with colour taken away any two states of a widget still differ. Tests of
  each widget's states hold it, in ASCII too.
- **Words are at 4.5:1 or better, marks at 3:1** (WCAG 2's contrast), on every surface a word can stand on. `TestContrast` computes it for the fixed themes, on dark backgrounds from
  black to #2e3440 and light ones from white to #eff1f5; `TestThemeOn` for the theme that is made from a terminal's own background, over every grey and 4,096 colours.
- **The terminal's 16 colours cannot promise that**: green in xterm's palette is 2.16:1 on white (computed from #00cd00), and bright black is the background itself in Solarized
  Dark. So where only these are to be had, or the background is not known, marks alone are coloured and words keep the terminal's colour. The same goes for
  greys in the middle, about #44 to #98, on which neither white nor black is far enough from every surface.
- **On white there are two oranges.** Words take #a14206; a mark or a bar in it reads as brown, so those take the brighter #d2530a, 4.2:1 on white, which is enough for a mark.
- **Accent and fail are the closest pair** of the meanings: 0.08 apart in OKLab on a light background, 0.10 on a dark one (computed from `ui.Light` and `ui.Dark`; black and white are 1 apart). A theme
  of your own should not bring them closer. `Warn` is yellow so that it stays apart from the orange.
- **The accent says "you are here"** and nothing else: the pane with the keys, the marked row, the open question, the button Enter presses, a check that is set. Used for anything
  else it stops being the place to look at.
- **Colour is the exception.** A state is a coloured dot beside a quiet word. Green is for work that is done. What is recent is warm and cools with age: a sparkline's newest value, the row
  the mark has just left.
- **Panes are filled where there are colours to fill them with**, and have lines where not: 16 colours, no colour, ASCII. The tones are small steps in OKLab from the
  terminal's own background.

## Marks and space

- **No mark needs a Nerd Font**, and each has a twin in ASCII. Of ten fonts looked into for this, three or more had no `◆ ◇ ✓ ✗`: a terminal then takes them from another
  font, so a mark never carries the meaning alone where a word can stand beside it.
- `–` is for cancelled: `■` is a check that is set, and `x` a failure.
- Bars go by half cells, `━━━╸───`. Shaded cells were tried and were noise beside the rail.
- The rail is in column 0 and what belongs to it from column 3; one row between steps; prose at most 80 columns, however wide the window.
- Hints that have no room are left out whole. What stays longest, whatever the order they are given in: Enter, Esc, the key that answers (Space, y), the arrows, the way back.
- A button is one row high, filled where there are colours, with `›` in the marked one. Two rows were tried and were too much beside all else.

## Motion

- **What a key does is there in the next frame, whole; only light follows it.** No key, answer or exit waits for a movement, and what is asked can be read from its first
  frame. That is why dialogs do not unfold and the end of a flow does not move.
- Three times, `Quick` 80 ms, `Soft` 160 ms, `Slow` 240 ms, and one easing: fast, then slower, and over once 3 % is left. What slides has up to 60 frames a second, a colour that
  goes 30, since at that speed the eye sees no difference and it costs half.
- **Nothing flashes more than three times a second** (WCAG 2's limit): `TestSparkPulse` for the one thing that could.
- No colour on its way is harder to read than at rest, or than 4.5:1 and 3:1: `TestMotionRead`, every frame on 12 backgrounds.
- `TestMotion` holds each movement on a screen of 120 by 40 to its time and its bytes, at most 32,000 for a change of the whole screen and 8,000 for any other, and to
  silence after it ([the numbers](numbers/motion.md)).
- Left out: a glow on every value that changed. In a table that is read again every two seconds it would be noise.

## In place

What is above the widget is the person's, and is never erased. That decides the rest:

- **A resize is not calculated.** No terminal says whether it broke long rows anew or cut them, and a count that is wrong erases output. So the cursor stands on the widget's
  first row between frames, and a resize erases from there down.
- **With the cursor in a text input, a piece of an old title may stay above** after the window was made narrower. Counting the broken rows was built and taken out: in tmux 3.8
  it left 2 titles too many in 168 resizes where there had been 25 in 60, but it lost 9 lines of output in 1,440 resizes aimed at the instant of a frame. A second title is ugly; a lost line is lost.
  Instead a frame waits until the size has held for 300 ms, so that a drag leaves one piece and not many ([the numbers](numbers/flow.md)).
- The region grows by line feeds at the bottom. It never clears the screen or the history, and never scrolls by an escape sequence.
- **No mouse.** It would take the wheel and the selection of text from the terminal, in a window that is mostly the person's own output. On the full screen it is off too until the program asks,
  `t.Enable(term.Mouse)`.
- **A question takes at most two rows in five of the window**, a flow all it has a use for.
- Answered, a question becomes itself and its answer, and stays above as ordinary output.

## Questions

- **On the full screen a key typed before a question was seen does not answer it** (`TestTypedAhead`, `TestQuestionAhead`): there a question comes in the middle of other work, and a y may have been meant for that.
  In place the questions are what the person is there for, so what is typed ahead is kept and answers them in turn.
- **A flow is no step of a flow.** It was built, brought faults, and no program needed it. A condition on a step (`Step.If`) gives branches and groups.
- **A flow's answers are not left above while it is asked.** Gone back to, they would be there twice. In a low window they fold instead, the oldest first; the open step gets 12 rows before that.
- **A secret** is drawn as `*`, answered as eight of them whatever its length, has no words to jump by, and is wiped when the question is given up.
- **`ui.Text` takes one line of 1,024 bytes.** What does not fit is left out by whole characters, and it says so. Marks that turn the writing's direction and spaces of no width are left out: with them a
  text reads as another than it is. Joiners, selectors and a flag's tags stay, since emoji and several scripts need them; where nothing does, a `?` is drawn.
- **`Quit`, `Finished` and `GaveUp` are three things.** `Finished` is an answer. `Quit` is q in a program: the person is done, and it ends with 0. `GaveUp` is Esc: no answer, and
  130 on the full screen. In place `Ask` returns an error for both, and the program chooses the code.

## Rows

- **Nobody means a row they have not seen marked.** When the marked row goes, `At` is -1 until a frame has shown where the mark went. A key that deletes is then safe, given an `ID`.
- The mark belongs to a row and not to a place: it stays through a sort, a filter and new rows, and the view stays unless the mark would leave it.
- Esc in a filter goes back to the row there was before; it undoes what the person did, not what the program did with `Mark` meanwhile.
- In a list the arrows stop at the ends, where a person wants to know that it is the end. In a question of a few options they go round.

## Left out

Not missing by oversight. A real need in a real program changes any of these but the first:

- **Dependencies**, `golang.org/x` among them. Who uses iskra has one module to trust.
- A constraint solver, style sheets, grids sized by what is in them, and text that is laid out in several passes: each makes the cost of a frame hard to know.
- Images, drawings in sixths of a cell, marks that need a Nerd Font.
- An editor of many lines. `$EDITOR` is on the person's machine, and is the one they know.
- A flag answered by an environment variable. What speaks against it is in [numbers/command-line.md](numbers/command-line.md).

## What a change has to keep

| What | The bound | Held by |
|---|---|---|
| a frame, a key, a parsed line | 0 allocations in steady state, but for the string of a text's answer; one in 1,500 frames is found, a rarer one may not be | the `Alloc` and `Zero` tests, `moon run iskra:allocs` |
| a frame in which nothing changed | 0 bytes | the hosts' tests |
| starting | at most 0.3 M instructions over an empty Go program, for a line of 12 words; no allocation in `Main`; no init code | by hand with `hyperfine`, [numbers](numbers/command-line.md); `TestZeroAlloc`, `TestNoInit` |
| drawing a screen (`draw`, `BenchmarkFrame`) | 20 µs on an Apple M5 Pro at rest, the median of `scripts/bench-seeds` | by hand, [numbers](numbers/hosts.md) |
| size | all the questions and work together add at most 600,000 bytes to a program that prints, both stripped, macOS on arm64 | `TestSize` |
| a resize in place | no line above lost: widths 20 to 120 by 5, each to each, on a terminal that breaks rows anew and one that cuts, told at once and two frames late | `TestRegionResize` |
| every way out that can be caught | the terminal as it was: an answer, Esc, Ctrl-C, SIGTERM, Ctrl-Z and `fg`, a panic in iskra's own goroutines (the program's need `Guard` or `Restore`; `os.Exit` cannot be caught) | the `Paths` tests, on a pseudo-terminal |
| text from outside, shown by any package | no byte of it moves the cursor, and a character that nobody sees is a `?` or stands where it is needed: [below](#characters-that-nobody-sees) | `internal/unseen`; `TestPlain`, `TestCLDR`, `FuzzSanitize`, `FuzzFault`, `FuzzWidth`, `FuzzLogView` |
| plain output | every question can be answered line by line, with no escape byte | the `Lines` and `Same` tests |
| how it looks | widgets, themes, both sets of marks, 40, 80 and 120 columns | golden files; `GOLDEN=update` writes them, and the change is read |

A bound is a ceiling and not a goal. An example of why `bench-seeds` is there: where the linker puts a loop moves `BenchmarkFrame` by 20 %, for code that does the same
([measured](numbers/layout.md)), so one build of each side says nothing.

## Characters that nobody sees

With one in it a name looks like another, a search does not find the word, and a text can carry a second one for a language model. In text from outside each is shown as a `?`
(in JSON escaped, so that nothing is lost): Unicode's `Default_Ignorable_Code_Point`, U+2028, U+2029, U+FFF9 to U+FFFB, and the controls that lay out hieroglyphs. The numbers, dates and
names that systems write come through whole, since these are needed:

- **Marks of direction** (U+200E, U+200F, U+061C) are dropped, as Arabic and Hebrew numbers begin with one. Between two letters or digits written from left to right one is a `?`.
- **Joiners** (U+200C, U+200D) stay beside a letter of a script that is written with them, U+200D after an emoji too.
- **A break between words** (U+200B) stays beside a letter of Thai, Lao, Khmer or Burmese. On a screen nothing is drawn for it.
- **One variation selector** stays after a character that Unicode has that variant of, an ideograph or a Mongolian letter; the tags stay in the flags of England, Scotland and Wales.

**What still passes**, and is not seen:

- a mark of direction that was dropped: the text shown is clean, but nothing says that it was another;
- a joiner or a break that changes nothing where it may stand, such as one between two Arabic letters that do not join, or two in a row;
- a selector after an ideograph: U+E0100 to U+E01EF are 240, so a byte a character still fits there, and U+FE00 to U+FE02. After anything else it is what Unicode lists: mostly one of two, after an emoji
  or a sign that has both looks;
- characters that Unicode does not call ignorable though little or nothing is drawn: spaces of other widths, the blank Braille pattern (U+2800), a musical note without a head (U+1D159), the Khitan filler (U+16FE4);
- long stacks of combining marks on one letter, and letters that look alike.

**What is a `?` though it may be meant**: the blank that old Hangul is written with, a soft hyphen, and U+FE0F after an emoji that has one look only (some programs write it there).

## Sources

**In the code**, under their own licences:

- **The Unicode Character Database**, version 17.0.0: `draw/tables.go` and `internal/unseen/tables.go` are made from it by `draw/gentables.go`, and `draw/testdata/GraphemeBreakTest.txt` is its test file as published.
  © Unicode, Inc., [Unicode License V3](../draw/LICENSE-UNICODE). One of the tables is in every program that uses iskra, so the notice belongs with that program's own.
- **The Unicode CLDR**, version 48: `internal/unseen/testdata/cldr.txt` has numbers, dates and names of it, for tests. The same licence.
- **OKLab**, the colour space, by [Björn Ottosson](https://bottosson.github.io/posts/oklab/): its matrices are in `internal/oklab`. [MIT](../internal/oklab/LICENSE-OKLAB).

**Written from their published descriptions**: Unicode's text segmentation (UAX #29) and East Asian width (UAX #11); xterm's control sequences and the
[kitty keyboard protocol](https://sw.kovidgoyal.net/kitty/keyboard-protocol/); the [Model Context Protocol](https://modelcontextprotocol.io); the [usage](https://usage.jdx.dev/spec/) format; WCAG 2's contrast.

**Read for their design, no code taken**: [ratatui](https://github.com/ratatui/ratatui), [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss),
[huh](https://github.com/charmbracelet/huh), [Textual](https://github.com/Textualize/textual), [OpenTUI](https://github.com/anomalyco/opentui), [FTXUI](https://github.com/ArthurSonzogni/FTXUI),
[fzf](https://github.com/junegunn/fzf), [clack](https://github.com/bombshell-dev/clack), [cliclack](https://github.com/fadeevab/cliclack) (all MIT) and [Clay](https://github.com/nicbarker/clay) (zlib).
The rail beside the questions is as clack made it familiar, the filled Yes and No as huh has them. What others had learnt about resizing in place, in Bubble Tea's issues 1867 and 1883, saved us from learning it again.

**In the comparisons only**, never linked into iskra: the programs in `tools/compare` and `tools/beauty` are built with Bubble Tea, huh, clack, Textual and ratatui, and follow those projects' own examples and guides.
