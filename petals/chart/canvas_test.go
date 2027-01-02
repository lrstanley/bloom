// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	red  = lipgloss.Color("#ff0000")
	blue = lipgloss.Color("#0000ff")
)

// view returns c without its colors.
func view(c *Canvas) string { return ansi.Strip(c.View()) }

func TestCanvasLines(t *testing.T) {
	t.Parallel()
	for m, want := range map[Marker]string{
		Braille:   "  ⡠⠊\n⡠⠊  ",
		Octant:    "  \U0001cd51\U0001cd01\n\U0001cd51\U0001cd01  ",
		Sextant:   "  🬖🬅\n🬖🬅  ",
		Quadrant:  "  ▄▀\n▄▀  ",
		HalfBlock: "  ▄▀\n▄▀  ",
		Block:     "  ██\n██  ",
		Box:       "  ╭─\n──╯ ",
		ASCII:     "  //\n//  ",
	} {
		c := NewCanvas(4, 2, m)
		w, h := c.Size()
		c.Line(0, float64(h-1), float64(w-1), 0, Pen{})
		if got := view(c); got != want {
			t.Errorf("%v: got\n%s\nwant\n%s", m, got, want)
		}
	}
}

// TestGlyphs checks tables of glyphs, which have to be in the order of the dots.
func TestGlyphs(t *testing.T) {
	t.Parallel()
	for _, m := range Markers() {
		across, down := m.Dots()
		glyphs := m.glyphs()
		if len(glyphs) != 1<<(across*down) {
			t.Errorf("%v: %d glyphs for %d×%d dots", m, len(glyphs), across, down)
		}
		seen := map[string]int{}
		for set, glyph := range glyphs {
			if ansi.StringWidth(glyph) != 1 {
				t.Errorf("%v: %q isn't a cell wide", m, glyph)
			}
			if old, ok := seen[glyph]; ok && m != Octant && m != ASCII {
				t.Errorf("%v: %q is both %b and %b", m, glyph, old, set)
			}
			seen[glyph] = set
		}
	}
	// From the names in Unicode, such as BLOCK OCTANT-12357 for U+1CD24.
	for _, tt := range []struct {
		m    Marker
		set  int
		want rune
	}{
		{Sextant, 0b000001, 0x1fb00},
		{Sextant, 0b010110, 0x1fb14},
		{Sextant, 0b101011, 0x1fb28},
		{Sextant, 0b111110, 0x1fb3b},
		{Octant, 0b00000100, 0x1cd00},
		{Octant, 0b00010101, 0x1cd0d},
		{Octant, 0b00101010, 0x1cd21},
		{Octant, 0b11111110, 0x1cde5},
		{Octant, 0b00001111, '▀'},
		{Octant, 0b01011010, '▞'},
		// These have no glyph that every terminal with octants draws.
		{Octant, 0b00000001, '▘'},
		{Octant, 0b10000000, '▗'},
		{Octant, 0b00010100, 0x1cd0d},
		{Octant, 0b00101000, 0x1cd21},
	} {
		if got := tt.m.glyphs()[tt.set]; got != string(tt.want) {
			t.Errorf("%v %b: got %U, want %U", tt.m, tt.set, []rune(got), tt.want)
		}
	}
}

// TestCanvasClips draws lines that go far off the canvas. Drawing each of their
// dots would never end.
func TestCanvasClips(t *testing.T) {
	t.Parallel()
	c := NewCanvas(4, 1, HalfBlock)
	c.Line(-1e12, 0, 1e12, 0, Pen{})
	c.Line(-1e15, 5, 1e15, 5, Pen{})
	if got := view(c); got != "▀▀▀▀" {
		t.Errorf("got %q", got)
	}
	c.Reset(4, 1, HalfBlock)
	nan, inf := math.NaN(), math.Inf(1)
	c.Line(nan, 0, 3, 0, Pen{})
	c.Line(0, 0, inf, 0, Pen{})
	c.Dot(nan, 0, nil)
	c.Dot(-1, 0, nil)
	c.Rect(0, nan, 3, 1, nil)
	c.Rect(4, 0, 9, 1, nil)
	if got := strings.TrimSpace(view(c)); got != "" {
		t.Errorf("drew %q for what's off the canvas", got)
	}
	c.Rect(-inf, 1, inf, 1, nil)
	if got := view(c); got != "▄▄▄▄" {
		t.Errorf("got %q for a rect that's cut off", got)
	}
}

func TestCanvasColors(t *testing.T) {
	t.Parallel()
	// Two colors fit in a full cell, except in braille, where the last one has
	// all of it.
	c := NewCanvas(1, 1, HalfBlock)
	c.Dot(0, 0, blue)
	c.Dot(0, 1, red)
	if glyph, fg, bg := c.cell(0); glyph != "▄" || fg != red || bg != blue {
		t.Errorf("half block: got %q in %v on %v", glyph, fg, bg)
	}
	c = NewCanvas(1, 1, Braille)
	c.Rect(0, 0, 1, 3, blue)
	c.Dot(0, 0, red)
	if glyph, fg, bg := c.cell(0); glyph != "⣿" || fg != red || bg != nil {
		t.Errorf("braille: got %q in %v on %v", glyph, fg, bg)
	}
	if col, ok := c.At(1, 1); !ok || col != blue {
		t.Errorf("At: got %v, %v", col, ok)
	}
	if _, ok := c.At(2, 0); ok {
		t.Error("At: a dot off the canvas")
	}
}

func TestCanvasFill(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		m    Marker
		fill color.Color
		want string
	}{
		{"braille", Braille, blue, "⠉⠉⣿"},
		{"two colors", HalfBlock, blue, "▀▀█"},
		{"one color", HalfBlock, red, "▀▀░"},
		{"no color", HalfBlock, nil, "▀▀█"},
	} {
		// The order doesn't matter.
		for _, first := range []bool{true, false} {
			c := NewCanvas(3, 1, tt.m)
			w, h := c.Size()
			fill := func() { c.Fill(0, 0, float64(w-1), float64(h-1), tt.fill) }
			if first {
				fill()
			}
			c.Rect(0, 0, float64(w*2/3-1), 0, red)
			if !first {
				fill()
			}
			if got := view(c); got != tt.want {
				t.Errorf("%s, fill first %v: got %q, want %q", tt.name, first, got, tt.want)
			}
		}
	}
}

func TestCanvasPoints(t *testing.T) {
	t.Parallel()
	pen := Pen{Color: red, Shape: Diamond}
	for _, tt := range []struct {
		name  string
		draw  func(c *Canvas)
		glyph string
		bg    color.Color
	}{
		{"alone", func(c *Canvas) { c.Point(1, 1, pen) }, "◆", nil},
		{"the last one", func(c *Canvas) { c.Point(0, 0, Pen{}); c.Point(1, 1, pen) }, "◆", nil},
		{"over dots", func(c *Canvas) { c.Dot(0, 0, blue); c.Point(0, 0, pen) }, "◆", nil},
		{"over a full cell", func(c *Canvas) { c.Rect(0, 0, 1, 1, blue); c.Point(0, 0, pen) }, "◆", blue},
		{"in its own color", func(c *Canvas) { c.Rect(0, 0, 1, 1, red); c.Point(0, 0, pen) }, "◆", nil},
		{"over its line and a fill", func(c *Canvas) {
			c.Point(0, 0, pen)
			c.Line(0, 0, 1, 0, pen)
			c.Fill(0, 0, 1, 1, blue)
		}, "◆", blue},
		{"under another color", func(c *Canvas) { c.Point(0, 0, pen); c.Line(0, 0, 1, 0, Pen{Color: blue}) }, "▀", nil},
		{"off the canvas", func(c *Canvas) { c.Point(-1, 0, pen); c.Point(0, 2, pen); c.Point(math.NaN(), 0, pen) }, "", nil},
	} {
		c := NewCanvas(1, 1, Quadrant)
		tt.draw(c)
		if glyph, _, bg := c.cell(0); glyph != tt.glyph || bg != tt.bg {
			t.Errorf("%s: got %q on %v, want %q on %v", tt.name, glyph, bg, tt.glyph, tt.bg)
		}
		c.Reset(1, 1, Quadrant)
		if got := view(c); strings.TrimSpace(got) != "" {
			t.Errorf("%s: %q is left after Reset", tt.name, got)
		}
	}
	for s := range Shape(numShapes) {
		if ansi.StringWidth(s.Glyph()) != 1 {
			t.Errorf("%v: %q isn't a cell wide", s, s.Glyph())
		}
	}
}

func TestDashes(t *testing.T) {
	t.Parallel()
	for d, want := range map[Dash]string{
		Solid: "████████████", Dashed: "████  ████  ", Dotted: "█  █  █  █  ", DashDot: "████  █  ███",
	} {
		c := NewCanvas(12, 1, Block)
		// In two pieces, the pattern goes on.
		c.Line(0, 0, 5, 0, Pen{Dash: d})
		c.Line(6, 0, 11, 0, Pen{Dash: d})
		if got := view(c); got != want {
			t.Errorf("%v: got %q, want %q", d, got, want)
		}
		if ansi.StringWidth(d.Key()) != 2 {
			t.Errorf("%v: key %q isn't 2 cells", d, d.Key())
		}
	}
}

func TestSeriesPens(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		pens := SeriesPens(tm.theme.Scope)
		seen := map[Pen]bool{}
		colors := map[color.Color]bool{}
		for _, p := range pens {
			if seen[p] {
				t.Errorf("%s: %v comes twice", name, p)
			}
			seen[p] = true
			colors[p.Color] = true
		}
		for i := range colors {
			if i := slices.IndexFunc(pens, func(p Pen) bool { return p.Color == i }); i > 0 && pens[i].Shape == pens[i-1].Shape {
				t.Errorf("%s: series %d has the shape of the one before", name, i)
			}
		}
		if want := len(colors) * numDashes; len(pens) != want {
			t.Errorf("%s: %d pens for %d colors", name, len(pens), len(colors))
		}
		if name == "nocolor" && len(colors) != 1 {
			t.Errorf("%s: colors %v", name, colors)
		}
		if name != "nocolor" && len(colors) < 4 {
			t.Errorf("%s: only %d colors", name, len(colors))
		}
	}
}

func TestRamps(t *testing.T) {
	t.Parallel()
	sc := terminals()["truecolor"].theme.Scope
	steps := NewRamp(blue, red).Steps(3)
	if len(steps) != 3 || steps[0] == steps[1] || steps[1] == steps[2] {
		t.Errorf("steps: got %v", steps)
	}
	div := Diverging(sc, style.Info, style.Danger)
	if div(0) == div(1) || div(math.NaN()) != div(0) || div(-3) != div(0) || div(7) != div(1) {
		t.Error("diverging: wrong ends")
	}
	if got := len(Heat(sc).Steps(-1)); got != 0 {
		t.Errorf("got %d steps for -1", got)
	}
	if got := Heat(terminals()["nocolor"].theme.Scope)(0.5); style.HasColor(got) {
		t.Errorf("a color without colors: %v", got)
	}
}
