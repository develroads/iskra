package oklab

import (
	"math"
	"testing"
)

// TestEven: equal steps are equally lighter, and there and back is the same colour.
func TestEven(t *testing.T) {
	dark, white, last := uint32(0x282828), uint32(0xffffff), -1.0
	from := Of(dark)[0]
	for i := range 21 { // lighter by even steps
		l := Of(Mix(dark, white, float64(i)/20))[0]
		if d := l - from - (1-from)*float64(i)/20; l <= last || d > 0.01 || d < -0.01 {
			t.Errorf("step %d: %.3f", i, l)
		}
		last = l
	}
	for _, c := range []uint32{0, 0xffffff, 0x010203, 0x0000ff, 0xff9044, 0x16181d} {
		if got := Of(c).RGB(); got != c {
			t.Errorf("%06x became %06x", c, got)
		}
	}
}

// TestLinear: the light of each of the 256 values is that of the standard's formula, and leads back to it.
func TestLinear(t *testing.T) {
	for i := range 256 {
		c := float64(i) / 255
		want := c / 12.92
		if c > 0.04045 {
			want = math.Pow((c+0.055)/1.055, 2.4)
		}
		got := Linear(uint8(i))
		if math.Abs(got-want) > 1e-5 || encoded(got) != uint8(i) {
			t.Errorf("%d: %g, not %g, and back %d", i, got, want, encoded(got))
		}
	}
}
