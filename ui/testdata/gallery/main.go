// gallery prints how iskra looks: flows, errors, progress, a full screen, each token. It draws nothing in place and
// reads nothing but the probe's replies.
//
//	go run ./ui/testdata/gallery [-theme auto|dark|light|dark256|light256|16|none] [-ascii] [-cols 80]
package main

import (
	"flag"
	"os"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/term"
	"github.com/develroads/iskra/ui"
	"github.com/develroads/iskra/ui/internal/scene"
)

func main() {
	theme := flag.String("theme", "auto", "auto, dark, light, dark256, light256, 16 or none")
	ascii := flag.Bool("ascii", false, "the ASCII glyphs")
	cols := flag.Int("cols", 0, "the width (the window's, 100 at most)")
	flag.Parse()
	t := term.Std(term.App{Plain: "ISKRA_PLAIN", Term: "ISKRA_TERM"}, false)
	defer t.Restore()
	t.Probe()
	look, color := ui.LookFor(t), t.Mode.Color
	if *theme != "auto" {
		color = *theme != "none"
		switch *theme {
		case "dark":
			look.Theme = &ui.Dark
		case "light":
			look.Theme = &ui.Light
		case "dark256":
			look.Theme = &ui.Dark256
		case "light256":
			look.Theme = &ui.Light256
		case "16", "none":
			look.Theme = &ui.Sixteen
		default:
			os.Stderr.WriteString("gallery: no theme " + *theme + "\n")
			os.Exit(2)
		}
	}
	if *ascii {
		look.Glyphs = &ui.ASCII
	}
	w := *cols
	if w <= 0 {
		w = 80
		if c, _, err := t.Size(); err == nil && c > 0 {
			w = min(c, 100)
		}
	}
	w = max(w, 40)
	var b []byte
	for _, sc := range scene.All {
		s := draw.NewScreen(w, sc.Rows)
		s.Color = color
		sc.Draw(s, &look)
		b = append(b, '\n')
		for y := range scene.Rows(s) {
			b = append(s.AppendStyled(b, y), '\n')
		}
	}
	os.Stdout.Write(append(b, '\n'))
}
