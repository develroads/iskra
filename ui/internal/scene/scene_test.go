package scene

import (
	"bytes"
	"flag"
	"os"
	"strconv"
	"testing"

	"github.com/develroads/iskra/draw"
	"github.com/develroads/iskra/ui"
)

var update = flag.Bool("update", false, "write the golden frames")

// TestGolden: every scene in 24-bit colour, 256, 16 and none, in both glyph sets, at 40, 80 and 120 columns. A change
// of the look is seen in the diff of these files (go test ./ui/internal/scene -update).
func TestGolden(t *testing.T) {
	for _, th := range []struct {
		name  string
		t     *ui.Theme
		color bool
	}{{"dark", &ui.Dark, true}, {"light", &ui.Light, true}, {"dark256", &ui.Dark256, true}, {"light256", &ui.Light256, true}, {"16", &ui.Sixteen, true}, {"none", &ui.Sixteen, false}} {
		for gn, g := range map[string]*ui.Glyphs{"unicode": &ui.Unicode, "ascii": &ui.ASCII} {
			var b []byte
			for _, w := range []int{40, 80, 120} {
				for _, sc := range All {
					b = append(append(append(append(b, "== "...), sc.Name...), ", "...), strconv.Itoa(w)+"\n"...)
					s := draw.NewScreen(w, sc.Rows)
					s.Color = th.color
					sc.Draw(s, &ui.Look{Theme: th.t, Glyphs: g})
					for y := range Rows(s) {
						if row := s.AppendRow(nil, y); gn == "ascii" && bytes.ContainsFunc(row, func(r rune) bool { return r > 126 }) {
							t.Errorf("%s, row %d: not ASCII: %q", sc.Name, y, row)
						}
						b = append(s.AppendStyled(b, y), '\n')
					}
				}
			}
			if !th.color && (bytes.Contains(b, []byte("[3")) || bytes.Contains(b, []byte(";3"))) {
				t.Errorf("a colour without colour, %s", gn)
			}
			p := "testdata/" + th.name + "-" + gn + ".golden"
			if *update {
				if err := os.WriteFile(p, b, 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(b, want) {
				t.Errorf("%s differs (%v): look at the gallery, then -update", p, err)
			}
		}
	}
}
