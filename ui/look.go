package ui

import (
	"os"
	"strings"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
)

// Look is how widgets are drawn: the colours, the glyphs and whether anything moves. A widget names a token (Accent,
// Fail), never a colour, and no state is told by a colour alone: each has its glyph.
type Look struct {
	Theme  *Theme
	Glyphs *Glyphs
	Still  bool // reduced motion: words and elapsed time, no turning glyph
	// Motion: what changed glides, glows and settles. LookFor sets it, but not with Still. Without it each frame shows what is, as the
	// last frame in place always does.
	Motion bool
	// Ground is the terminal's background, 24-bit, where it is known and there are colours between it and others: 0 else.
	Ground draw.Color
}

// Theme is the colours by what they mean. Dark's and Light's words are at 4.5:1 or better, their marks at 3:1 (WCAG 2),
// on dark backgrounds from black to #2e3440 and light ones from white to #e0e0e0, not on every grey between: LookFor makes one for the
// background there is, and takes Sixteen where none is readable. The terminal's own 16 colours promise nothing, so Words is false there and
// only glyphs are coloured.
//
// A theme of a program's own may leave colours out, but these belong together: Panel, Band, Gap and Surface, the panes that are filled
// (without Panel there are lines); Button, Danger and Quiet, the buttons that are (without Quiet's background, brackets); and Embers and Glow,
// for what is recent (without them nothing cools). Embers and Glow want the panes, and 24 bits.
type Theme struct {
	Text     draw.Style // the terminal's own, or, where the background is known, as readable on it
	Muted    draw.Style // what may be skipped: hints, units, answers given
	Accent   draw.Style // the one place to look at: marks, rails and bars (3:1 or better); words take Focus
	OK       draw.Style
	Warn     draw.Style
	Fail     draw.Style
	Info     draw.Style
	Border   draw.Style // rails and dividers: decoration, no contrast promised, never a state's mark
	Focus    draw.Style // the accent for words
	Faint    draw.Style // quieter still, and yet read (4.5:1): a column's head, the word of a hint
	Panel    draw.Style // a pane, where a theme has colours to fill it with; none: lines between the panes
	Band     draw.Style // its title, where it has not the keys; else Surface
	Gap      draw.Color // the hairline between two panes
	Surface  draw.Style // a panel over the rest
	Selected draw.Style // the row chosen
	Button   draw.Style // the button Enter presses; without a colour to fill it, reversed
	Danger   draw.Style // the same where it does harm
	Quiet    draw.Style // a button beside it
	Soft     draw.Style // a mark that is no state (3:1): a meter, a sparkline's past. On the marked row it has the accent
	Veil     draw.Style // all that is under a dialog
	// Embers and Glow are what is recent, where a theme has the tones for it; none: flat.
	Embers [6]draw.Color // a sparkline's values, from the newest to the old
	Glow   [6]draw.Color // the marked row's background, from its edge to its other end
	Words  bool          // words may take these colours, not glyphs alone
}

// Word is st for words: without its colour where the theme cannot promise it is readable.
func (t *Theme) Word(st draw.Style) draw.Style {
	if t.Words {
		return st
	}
	return st.NoColor()
}

// rgb is draw.RGB as a constant: a theme is link-time data.
const rgb draw.Color = 1 << 24

// Dark is the theme on a dark background, in 24-bit colour: what is made for one of #1d1f21, for a terminal that does not tell its own.
var Dark = Theme{
	Text:     draw.Style{Fg: rgb | 0xe2e3e4},
	Muted:    draw.Style{Fg: rgb | 0xb0b3b5},
	Accent:   draw.Style{Fg: rgb | 0xff9044},
	OK:       draw.Style{Fg: rgb | 0x63d18f},
	Warn:     draw.Style{Fg: rgb | 0xefd551},
	Fail:     draw.Style{Fg: rgb | 0xff737d},
	Info:     draw.Style{Fg: rgb | 0x95b6fe},
	Border:   draw.Style{Fg: rgb | 0x646567},
	Focus:    draw.Style{Fg: rgb | 0xff9044, Attr: draw.Bold},
	Panel:    draw.Style{Fg: rgb | 0xe2e3e4, Bg: rgb | 0x242628},
	Surface:  draw.Style{Fg: rgb | 0xe2e3e4, Bg: rgb | 0x2e3133},
	Selected: draw.Style{Fg: rgb | 0xe2e3e4, Bg: rgb | 0x433428},
	Button:   draw.Style{Fg: rgb | 0x241206, Bg: rgb | 0xff9044, Attr: draw.Bold},
	Danger:   draw.Style{Fg: rgb | 0xffffff, Bg: rgb | 0xad4750, Attr: draw.Bold},
	Quiet:    draw.Style{Fg: rgb | 0xe2e3e4, Bg: rgb | 0x404244},
	Soft:     draw.Style{Fg: rgb | 0x7f8183},
	Veil:     draw.Style{Fg: rgb | 0x5c5d5f},
	Faint:    draw.Style{Fg: rgb | 0x9ea0a2},
	Band:     draw.Style{Fg: rgb | 0xe2e3e4, Bg: rgb | 0x282b2d},
	Gap:      rgb | 0x343639,
	Words:    true,
	Embers:   [6]draw.Color{rgb | 0xff9044, rgb | 0xdc8e5d, rgb | 0xbd8b6d, rgb | 0xa48777, rgb | 0x8f847e, rgb | 0x7f8183},
	Glow:     [6]draw.Color{rgb | 0x463324, rgb | 0x443427, rgb | 0x41352b, rgb | 0x3f352f, rgb | 0x3c3632, rgb | 0x393736},
}

// Light is the theme on a light background, in 24-bit colour: what is made for white.
var Light = Theme{
	Text:     draw.Style{Fg: rgb | 0x262626},
	Muted:    draw.Style{Fg: rgb | 0x595959},
	Accent:   draw.Style{Fg: rgb | 0xd2530a},
	OK:       draw.Style{Fg: rgb | 0x02703f},
	Warn:     draw.Style{Fg: rgb | 0x6f5c01},
	Fail:     draw.Style{Fg: rgb | 0xa51c34},
	Info:     draw.Style{Fg: rgb | 0x3c5aa1},
	Border:   draw.Style{Fg: rgb | 0x9a9a9a},
	Focus:    draw.Style{Fg: rgb | 0xa14206, Attr: draw.Bold},
	Panel:    draw.Style{Fg: rgb | 0x262626, Bg: rgb | 0xf7f7f7},
	Surface:  draw.Style{Fg: rgb | 0x262626, Bg: rgb | 0xe9e9e9},
	Selected: draw.Style{Fg: rgb | 0x262626, Bg: rgb | 0xf3e4d9},
	Button:   draw.Style{Fg: rgb | 0xffffff, Bg: rgb | 0xbf4a08, Attr: draw.Bold},
	Danger:   draw.Style{Fg: rgb | 0xffffff, Bg: rgb | 0xa51c34, Attr: draw.Bold},
	Quiet:    draw.Style{Fg: rgb | 0x262626, Bg: rgb | 0xd7d7d7},
	Soft:     draw.Style{Fg: rgb | 0x848484},
	Veil:     draw.Style{Fg: rgb | 0xa4a4a4},
	Faint:    draw.Style{Fg: rgb | 0x676767},
	Band:     draw.Style{Fg: rgb | 0x262626, Bg: rgb | 0xf0f0f0},
	Gap:      rgb | 0xdfdfdf,
	Words:    true,
	Embers:   [6]draw.Color{rgb | 0xd2530a, rgb | 0xbf6540, rgb | 0xad7259, rgb | 0x9d7a6c, rgb | 0x8f807a, rgb | 0x848484},
	Glow:     [6]draw.Color{rgb | 0xf6e3d6, rgb | 0xf3e4d9, rgb | 0xf1e5db, rgb | 0xefe5de, rgb | 0xece6e1, rgb | 0xeae6e4},
}

// Dark256 and Light256 are the two in the 256 colours: the nearest of the cube and the greys, which every terminal
// shows alike (the first 16 are the user's theme, never used here). On light the cube has no orange dark enough for
// words (the nearest that is reads as a failure's red): there glyphs alone are coloured.
var (
	Dark256 = Theme{
		Muted:    draw.Style{Fg: pal | 249},
		Accent:   draw.Style{Fg: pal | 208},
		OK:       draw.Style{Fg: pal | 78},
		Warn:     draw.Style{Fg: pal | 221},
		Fail:     draw.Style{Fg: pal | 210},
		Info:     draw.Style{Fg: pal | 111},
		Border:   draw.Style{Fg: pal | 243},
		Focus:    draw.Style{Fg: pal | 208, Attr: draw.Bold},
		Panel:    draw.Style{Fg: pal | 254, Bg: pal | 235},
		Surface:  draw.Style{Fg: pal | 254, Bg: pal | 237},
		Selected: draw.Style{Fg: pal | 254, Bg: pal | 237},
		Button:   draw.Style{Fg: pal | 233, Bg: pal | 208, Attr: draw.Bold},
		Danger:   draw.Style{Fg: pal | 231, Bg: pal | 131, Attr: draw.Bold},
		Quiet:    draw.Style{Fg: pal | 254, Bg: pal | 240},
		Soft:     draw.Style{Fg: pal | 245},
		Veil:     draw.Style{Fg: pal | 241},
		Faint:    draw.Style{Fg: pal | 248},
		Band:     draw.Style{Fg: pal | 254, Bg: pal | 236},
		Gap:      pal | 238,
		Words:    true,
	}
	Light256 = Theme{
		Muted:    draw.Style{Fg: pal | 239},
		Accent:   draw.Style{Fg: pal | 130},
		OK:       draw.Style{Fg: pal | 22},
		Warn:     draw.Style{Fg: pal | 58},
		Fail:     draw.Style{Fg: pal | 124},
		Info:     draw.Style{Fg: pal | 25},
		Border:   draw.Style{Fg: pal | 245},
		Focus:    draw.Style{Fg: pal | 94, Attr: draw.Bold},
		Panel:    draw.Style{Fg: pal | 235, Bg: pal | 255},
		Surface:  draw.Style{Fg: pal | 234, Bg: pal | 254},
		Selected: draw.Style{Fg: pal | 234, Bg: pal | 253},
		Button:   draw.Style{Fg: pal | 231, Bg: pal | 130, Attr: draw.Bold},
		Danger:   draw.Style{Fg: pal | 231, Bg: pal | 124, Attr: draw.Bold},
		Quiet:    draw.Style{Fg: pal | 234, Bg: pal | 251},
		Soft:     draw.Style{Fg: pal | 243},
		Veil:     draw.Style{Fg: pal | 248},
		Faint:    draw.Style{Fg: pal | 240},
		Band:     draw.Style{Fg: pal | 235, Bg: pal | 254},
		Gap:      pal | 251,
	}
)

const pal draw.Color = 1 << 25

// Sixteen is the theme where the background is unknown: the terminal's own colours, on glyphs alone. It has no orange,
// so the accent is its cyan; bright black, which some themes make the background itself, is not used.
var Sixteen = Theme{
	Muted:    draw.Style{Attr: draw.Dim},
	Accent:   draw.Style{Fg: draw.Cyan},
	OK:       draw.Style{Fg: draw.Green},
	Warn:     draw.Style{Fg: draw.Yellow},
	Fail:     draw.Style{Fg: draw.Red, Attr: draw.Bold},
	Info:     draw.Style{Fg: draw.Blue},
	Border:   draw.Style{Attr: draw.Dim},
	Focus:    draw.Style{Fg: draw.Cyan, Attr: draw.Bold},
	Surface:  draw.Style{},
	Selected: draw.Style{Attr: draw.Reverse},
	Button:   draw.Style{Attr: draw.Reverse | draw.Bold},
	Danger:   draw.Style{Attr: draw.Reverse | draw.Bold},
	Soft:     draw.Style{Attr: draw.Dim},
	Faint:    draw.Style{Attr: draw.Dim},
	Veil:     draw.Style{Attr: draw.Dim},
}

// Glyphs are the marks of the look, each one cell wide but the ASCII radios and checks (three).
type Glyphs struct {
	Active, Answered, Cancelled, Warn string // a step's mark on the rail
	Radio, RadioOff, Check, CheckOff  string // one of many; any of many
	OK, Fail, Wait                    string // a step's; one under way that does not turn is Active
	Send                              string // a transfer under way
	Rail, RailTop, RailEnd, Line      string // a rail's ends are a box's corners on the left
	TopRight, EndRight                string // and these on the right
	Edge                              string // down the side of what has the keys, where panes are filled; none: panes have lines, as in ASCII
	Scroll                            string // which part of all the rows is in view
	Tee, TeeUp                        string // a divider's ends on a line above and below it
	TeeRight, TeeLeft, Cross          string // where a line begins at a divider, ends at it, goes through it
	Pointer, Caret, Dot, More         string
	Full, Half, Empty                 string    // a bar's cells; Half ends the full part on a half cell
	Spark                             [8]string // a sparkline's heights, lowest first
	Asc, Desc                         string    // a sorted column's: least first, greatest first
	Arrows                            string    // the up and down keys, in a hint
	Spin                              []string  // none: Active, still
}

// Unicode is the look's own set. No glyph needs a patched font.
var Unicode = Glyphs{
	Active: "◆", Answered: "◇", Cancelled: "–", Warn: "▲",
	Radio: "●", RadioOff: "○", Check: "■", CheckOff: "□",
	OK: "✓", Fail: "✗", Wait: "·", Send: "↑",
	Rail: "│", RailTop: "╭", RailEnd: "╰", Line: "─",
	TopRight: "╮", EndRight: "╯", Scroll: "┃", Edge: "▎",
	Tee: "┬", TeeUp: "┴",
	TeeRight: "├", TeeLeft: "┤", Cross: "┼",
	Pointer: "›", Caret: "▏", Dot: "·", More: "…",
	Full: "━", Half: "╸", Empty: "─",
	Spark: [8]string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "▇"}, // never to the cell's top: two below each other stay two
	Asc:   "↑", Desc: "↓",
	Arrows: "↑↓",
	Spin:   []string{"⠃", "⠉", "⠘", "⠰", "⢠", "⣀", "⡄", "⠆"}, // a spark that goes round
}

// ASCII is its twin where the terminal's encoding is not UTF-8.
var ASCII = Glyphs{
	Active: "*", Answered: "o", Cancelled: "=", Warn: "!",
	Radio: "(*)", RadioOff: "( )", Check: "[x]", CheckOff: "[ ]",
	OK: "v", Fail: "x", Wait: ".", Send: ">",
	Rail: "|", RailTop: "+", RailEnd: "+", Line: "-",
	TopRight: "+", EndRight: "+", Scroll: "#",
	Tee: "+", TeeUp: "+",
	TeeRight: "+", TeeLeft: "+", Cross: "+",
	Pointer: ">", Caret: "_", Dot: "-", More: "~",
	Full: "#", Half: ".", Empty: ".",
	Spark: [8]string{"_", ".", "-", ":", "=", "+", "*", "#"},
	Asc:   "^", Desc: "v",
	Arrows: "up/down",
	Spin:   []string{"/", "-", "\\", "-"},
}

// defaultLook is a widget's that was given none.
var defaultLook = Look{Theme: &Sixteen, Glyphs: &Unicode}

// or is l, or the default look for what l leaves out.
func (l Look) or() Look {
	if l.Theme == nil {
		l.Theme = defaultLook.Theme
	}
	if l.Glyphs == nil {
		l.Glyphs = defaultLook.Glyphs
	}
	return l
}

// lookOn is the look k has on s: the default for what it leaves out (nil: all of it), and on a screen without colour the
// theme that tells everything by attributes, since the others' chosen row and muted words are colours alone.
func lookOn(s *draw.Screen, k *Look) Look {
	l := defaultLook
	if k != nil {
		l = k.or()
	}
	if !s.Color {
		l.Theme = &Sixteen
	}
	return l
}

// LookFor is the look for t as it is known now: the theme for its background where the probe learned it (term.Term.Probe),
// its surfaces small steps
// from that very colour in 24 bits, else the terminal's 16 colours. Run, Ask and Inline probe before their first widget, unless the program did; Start
// does not, as that takes what was typed for the shell: the program may, and gives the look to Multi.SetLook. Without colour
// (NO_COLOR) it is the 16 colours' too: its muted words and its chosen row are told by attributes, which remain.
func LookFor(t *term.Term) Look {
	l := lookFor(t.Caps(), t.Mode.Color, os.Getenv)
	l.Still, l.Motion = t.Mode.Still, !t.Mode.Still
	return l
}

// lookOf is LookFor for a host about to draw, the terminal asked first (once in its life: Probe). Without colour too: the
// answer also says whether frames can be shown whole (synchronized output).
func lookOf(t *term.Term) Look {
	t.Probe()
	return LookFor(t)
}

func lookFor(c term.Caps, color bool, env func(string) string) Look {
	l := defaultLook
	deep := strings.Contains(env("TERM"), "256color")
	b := c.Background
	bg := uint32(b[0]>>8)<<16 | uint32(b[1]>>8)<<8 | uint32(b[2]>>8)
	switch { // on a background in the middle the words are the terminal's own
	case !color || !c.HasBackground:
	case c.TrueColor:
		if th := themeOn(bg); th != nil {
			l.Theme, l.Ground = th, rgb|draw.Color(bg)
		}
	case deep && luma(bg) < 0.045:
		l.Theme = &Dark256
	case deep && luma(bg) > 0.7:
		l.Theme = &Light256
	}
	loc := env("LC_ALL")
	if loc == "" {
		loc = env("LC_CTYPE")
	}
	if loc == "" {
		loc = env("LANG")
	}
	if u := strings.ToLower(loc); u != "" && !strings.Contains(u, "utf-8") && !strings.Contains(u, "utf8") || env("TERM") == "linux" {
		l.Glyphs = &ASCII
	}
	return l
}
