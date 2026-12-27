package ui

import (
	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/internal/oklab"
)

// luma is a colour's relative luminance, and apart the contrast of two (WCAG 2).
func luma(c uint32) float64 {
	return 0.2126*oklab.Linear(uint8(c>>16)) + 0.7152*oklab.Linear(uint8(c>>8)) + 0.0722*oklab.Linear(uint8(c))
}

//go:noinline
func apart(a, b uint32) float64 {
	x, y := luma(a), luma(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// hues are the colours of Dark and of Light that no background changes, or only in how light they are: accent, ok, warn, fail, info, focus,
// and of the button and the one that does harm the word and the ground.
var hues = [2][10]uint32{
	{0xff9044, 0x63d18f, 0xefd551, 0xff737d, 0x95b6fe, 0xff9044, 0x241206, 0xff9044, 0xffffff, 0xad4750},
	{0xd2530a, 0x02703f, 0x6f5c01, 0xa51c34, 0x3c5aa1, 0xa14206, 0xffffff, 0xbf4a08, 0xffffff, 0xa51c34},
}

// reach is c, moved to white (dark) or to black no further than it must be to stand at least at the contrast min from on.
func reach(c oklab.Lab, on uint32, min float64, dark bool) uint32 {
	min *= 1.001 // Linear is of 16 bits
	if v := c.RGB(); apart(v, on) >= min {
		return v
	}
	near, far := c[0], 0.0
	if dark {
		far = 1
	}
	for range 12 {
		c[0] = (near + far) / 2
		if apart(c.RGB(), on) >= min {
			far = c[0]
		} else {
			near = c[0]
		}
	}
	c[0] = far
	return c.RGB()
}

// themeOn is Dark, or Light, whichever has words that read better on bg, with its surfaces small steps from the terminal's own background, in its hue, and its words as far from
// them as they must be to be read: 4.5:1 on the surface that is nearest to them. On a background in the middle, where neither white nor
// black is that far from all its surfaces, it is nil.
func themeOn(bg uint32) *Theme {
	dark := apart(bg, 0xffffff) > apart(bg, 0)
	th, up, base, h := Theme{Words: true}, -1.0, oklab.Of(bg), &hues[1]
	if dark {
		up, h = 1, &hues[0]
		base[0] = max(base[0], 0.165) // near black a step is not seen
	}
	tone := func(step, warm float64) uint32 {
		c := oklab.Lab{base[0] + up*step, base[1], base[2]}
		for i := 1; i < 3; i++ { // where the terminal's own hue is a cold one it gives way: else the two are a grey
			c[i] -= min(c[i], 0) * min(warm/0.03, 1)
		}
		c[1] += 0.5 * warm
		c[2] += 0.85 * warm
		return c.RGB()
	}
	at, heat := [...]float64{0.028, 0.048, 0.072, 0.100, 0.140, 0.095}, 0.030
	if !dark {
		at, heat = [...]float64{0.024, 0.046, 0.066, 0.072, 0.120, 0.095}, 0.022
	}
	panel, band, surface, row, quiet := tone(at[0], 0), tone(at[1], 0), tone(at[2], 0), tone(at[3], heat), tone(at[4], 0)
	last := surface // the surface nearest to the words
	if apart(row, bg) > apart(last, bg) {
		last = row
	}
	n := float64(len(th.Glow) - 1)
	for i := range th.Glow { // as light as the row, from warmer than it to almost none of its warmth
		v := tone(at[3], heat*(1.25-float64(i)/n))
		if th.Glow[i] = rgb | draw.Color(v); apart(v, bg) > apart(last, bg) {
			last = v
		}
	}
	hue := func(l, part float64) oklab.Lab { return oklab.Lab{l, base[1] * part, base[2] * part} }
	st := func(fg, bg uint32) draw.Style {
		s := draw.Style{Fg: rgb | draw.Color(fg)}
		if bg != none {
			s.Bg = rgb | draw.Color(bg)
		}
		return s
	}
	word := hue(0.915, 0.35)
	if !dark {
		word = hue(0.27, 0.5)
	}
	ink := reach(word, quiet, 4.5, dark)
	th.Text = st(ink, none) // of its own, or a theme's quiet text (Solarized's) is under what is muted here
	th.Panel, th.Band, th.Surface = st(ink, panel), st(ink, band), st(ink, surface)
	th.Selected, th.Quiet = st(ink, row), st(ink, quiet)
	th.Gap = rgb | draw.Color(tone(at[5], 0))
	hot := oklab.Of(reach(oklab.Of(h[0]), last, 3, dark))
	th.Accent = st(hot.RGB(), none)
	for i, s := range [...]*draw.Style{&th.OK, &th.Warn, &th.Fail, &th.Info, &th.Focus} {
		c := reach(oklab.Of(h[1+i]), last, 4.5, dark)
		if *s = st(c, none); min(apart(c, last), apart(ink, quiet)) < 4.5 {
			return nil
		}
	}
	th.Button, th.Danger = st(h[6], h[7]), st(h[8], h[9])
	th.Focus.Attr, th.Button.Attr, th.Danger.Attr = draw.Bold, draw.Bold, draw.Bold
	from := hue(base[0], 0.8)
	th.Muted = st(reach(from, last, 5.6, dark), none)
	th.Faint = st(reach(from, last, 4.5, dark), none)
	th.Soft = st(reach(from, last, 3, dark), none)
	ash := oklab.Of(uint32(th.Soft.Fg) & 0xffffff)
	n = float64(len(th.Embers) - 1)
	for i := range th.Embers {
		k := float64(i) / n
		k *= 1.5 - k/2 // faster at first
		th.Embers[i] = rgb | draw.Color(reach(hot.Mix(ash, k), last, 3, dark))
	}
	th.Border = st(reach(from, panel, 2.6, dark), none)
	th.Veil = st(reach(from, panel, 2.3, dark), none)
	return &th
}

const none = 1 << 24
