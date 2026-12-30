// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blend

import (
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestMixable(t *testing.T) {
	t.Parallel()

	hex := lipgloss.Color("#ff6f91")
	for name, tt := range map[string]struct {
		colors []color.Color
		want   bool
	}{
		"true color":    {[]color.Color{hex}, true},
		"256":           {[]color.Color{hex, ansi.IndexedColor(200)}, true},
		"one of the 16": {[]color.Color{hex, ansi.Red}, false},
		"16, by index":  {[]color.Color{ansi.IndexedColor(3)}, false},
		"no color":      {[]color.Color{hex, lipgloss.NoColor{}}, false},
		"nil":           {[]color.Color{nil}, false},
		"none, so fine": {nil, true},
	} {
		if got := Mixable(tt.colors...); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}

func TestSame(t *testing.T) {
	t.Parallel()

	black := lipgloss.Color("#000000")
	for name, tt := range map[string]struct {
		a, b color.Color
		want bool
	}{
		"equal":              {black, color.Gray{}, true},
		"different":          {black, lipgloss.Color("#ff6f91"), false},
		"both nil":           {nil, nil, true},
		"nil and no color":   {nil, lipgloss.NoColor{}, true},
		"nil and black":      {nil, black, false},
		"no color and black": {lipgloss.NoColor{}, black, false},
	} {
		if Same(tt.a, tt.b) != tt.want || Same(tt.b, tt.a) != tt.want {
			t.Errorf("%s: want %v", name, tt.want)
		}
		if got, want := Apart(tt.a, tt.b), name == "different"; got != want {
			t.Errorf("%s: apart is %v, want %v", name, got, want)
		}
	}
}

func TestMix(t *testing.T) {
	t.Parallel()

	a, b := lipgloss.Color("#0000ff"), lipgloss.Color("#ffff00")
	if Mix(a, b, 0) != a || Mix(a, b, 1) != b {
		t.Error("the ends aren't the colors themselves")
	}
	if got := Mix(nil, b, 0.2); got != b {
		t.Errorf("mixed with no color it's %v, want %v", got, b)
	}
}

func TestAt(t *testing.T) {
	t.Parallel()

	stops := []color.Color{ansi.Red, ansi.Green, ansi.Blue}
	for pos, want := range map[float64]color.Color{0: ansi.Red, 0.4: ansi.Red, 0.6: ansi.Green, 2: ansi.Blue} {
		if got := At(stops, false, pos); got != want {
			t.Errorf("at %v it's %v, want %v", pos, got, want)
		}
	}
}

func TestInk(t *testing.T) {
	t.Parallel()

	gray := func(v uint8) color.Color { return color.RGBA{v, v, v, 0xff} }
	for name, tt := range map[string]struct{ a, b, mixed, bg, want uint8 }{
		"both lighter":             {120, 220, 170, 30, 170},
		"both darker":              {10, 60, 35, 200, 35},
		"light to dark, dark fill": {220, 20, 160, 60, 220},
		"light to dark, lit fill":  {220, 20, 80, 170, 20},
		"dark to light, dark fill": {20, 220, 120, 60, 220},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := Ink(gray(tt.a), gray(tt.b), gray(tt.mixed), gray(tt.bg)); got != gray(tt.want) {
				t.Errorf("Ink(%d, %d, %d, %d) = %v, want %d", tt.a, tt.b, tt.mixed, tt.bg, got, tt.want)
			}
		})
	}
}

func TestReadable(t *testing.T) {
	t.Parallel()
	black, white := lipgloss.Color("#101010"), lipgloss.Color("#f0f0f0")
	for bg, want := range map[string]color.Color{"#ffe060": black, "#303060": white} {
		for _, in := range [][]color.Color{{black, white}, {white, black}} {
			if got := Readable(lipgloss.Color(bg), in...); got != want {
				t.Errorf("on %s: got %v, want %v", bg, got, want)
			}
		}
	}
}

func TestLegible(t *testing.T) {
	t.Parallel()
	page, text := lipgloss.Color("#1a1b26"), lipgloss.Color("#c0caf5")
	red := lipgloss.Color("#f7768e")
	if got := Legible(page, red, text); !Same(got, red) {
		t.Errorf("a color that's easy to see became %v", got)
	}
	for _, c := range []color.Color{page, lipgloss.Color("#2f3549"), lipgloss.Color("#553340")} {
		if got := contrast(luminance(Legible(page, c, text)), luminance(page)); got < legible {
			t.Errorf("%v has a contrast of %.1f, want at least %d", c, got, legible)
		}
	}
	if got := Legible(page, page, page); !Same(got, page) {
		t.Errorf("without anything to see, got %v", got)
	}
}
