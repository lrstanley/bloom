// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"image/color"
	"math"
	"slices"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestParse(t *testing.T) {
	t.Parallel()

	for s, want := range map[string]RGB{
		"#ff6f91": pink, "FF6F91": pink, "f69": {0xff, 0x66, 0x99}, "#000": {},
	} {
		if got, err := Parse(s); got != want || err != nil {
			t.Errorf("%q is %v, %v", s, got, err)
		}
	}
	if got, err := Parse(" #ff6f91\n"); got != pink || err != nil {
		t.Errorf("with spaces around it, it's %v, %v", got, err)
	}
	for _, s := range []string{"", "#", "#ff6f9", "#ff6f911", "#gg0000", "red", "+12345", "é1"} {
		if got, err := Parse(s); err == nil {
			t.Errorf("%q is %v", s, got)
		}
	}
}

func TestOf(t *testing.T) {
	t.Parallel()

	if got := Of(lipgloss.Color("#ff6f91")); got != pink {
		t.Errorf("got %v", got)
	}
	// Alpha is left out, and doesn't darken the color.
	if got := Of(color.NRGBA{R: 0xff, G: 0x6f, B: 0x91, A: 0x80}); got.R != 0xff || got.B < 0x90 {
		t.Errorf("got %v", got)
	}
	if got := Of(pink); got != pink {
		t.Errorf("got %v", got)
	}
}

// Every color survives being kept as a hue, a saturation and a value, and written
// in HSL as floats.
func TestHSV(t *testing.T) {
	t.Parallel()

	for r := 0; r < 256; r += 5 {
		for g := 0; g < 256; g += 5 {
			for b := 0; b < 256; b += 5 {
				c := RGB{uint8(r), uint8(g), uint8(b)}
				x := c.hsv(hsv{})
				if got := x.rgb(); got != c {
					t.Fatalf("%v becomes %v by way of %v", c, got, x)
				}
				s, l := x.hsl()
				if got := fromHSL(x.h, s, l).rgb(); got != c {
					t.Fatalf("%v becomes %v in HSL (%v %v %v)", c, got, x.h, s, l)
				}
			}
		}
	}
	// A gray keeps the hue from before, and black the saturation too.
	was := hsv{200, 0.5, 0.5}
	if got := (RGB{9, 9, 9}).hsv(was); got.h != 200 || got.s != 0 {
		t.Errorf("gray is %v", got)
	}
	if got := (RGB{}).hsv(was); got != (hsv{200, 0.5, 0}) {
		t.Errorf("black is %v", got)
	}
}

func TestContrast(t *testing.T) {
	t.Parallel()

	white, black := RGB{255, 255, 255}, RGB{}
	if got := Contrast(black, white); math.Abs(got-21) > 0.001 {
		t.Errorf("black on white is %v", got)
	}
	if got := Contrast(pink, pink); got != 1 {
		t.Errorf("a color on itself is %v", got)
	}
	// WebAIM's checker gives #767676 on white 4.54.
	if got := Contrast(RGB{0x76, 0x76, 0x76}, white); math.Abs(got-4.54) > 0.005 {
		t.Errorf("gray on white is %v", got)
	}
	if pink.ink() != black || (RGB{0, 0, 0x80}).ink() != white {
		t.Error("the ink is hard to read")
	}
}

func TestDegrade(t *testing.T) {
	t.Parallel()

	if got := deltaE(RGB{}, RGB{255, 255, 255}); math.Abs(got-100) > 0.01 {
		t.Errorf("black and white are %v apart", got)
	}
	// A red and a gray are far apart, although not everyone sees that.
	if got := deltaE(RGB{159, 37, 66}, RGB{0x58, 0x58, 0x58}); got < 10 {
		t.Errorf("red and gray are %v apart", got)
	}
	d := RGB{255, 0, 0}.degrade()
	if d[0].name != "ansi 196 ΔE 0" || d[1].name != "bright red ΔE 0" {
		t.Errorf("red becomes %q and %q", d[0].name, d[1].name)
	}
}

func TestRecent(t *testing.T) {
	t.Parallel()

	a, b, c := RGB{R: 1}, RGB{R: 2}, RGB{R: 3}
	r := NewRecent(a, b, a)
	if got := r.Colors(); !slices.Equal(got, []RGB{a, b}) {
		t.Errorf("got %v", got)
	}
	r.Add(c)
	r.Add(b)
	if got := r.Colors(); !slices.Equal(got, []RGB{b, c, a}) {
		t.Errorf("got %v", got)
	}
	if got := r.Limit(2).Colors(); !slices.Equal(got, []RGB{b, c}) {
		t.Errorf("got %v", got)
	}
	r.Limit(0).Colors()[0] = a // a copy
	if got := r.Colors(); !slices.Equal(got, []RGB{b}) {
		t.Errorf("got %v", got)
	}
}
