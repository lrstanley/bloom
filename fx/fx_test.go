// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fx

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"bloomfx.dev/bloom/canvas"
	"github.com/charmbracelet/x/ansi"
)

var (
	red   = color.RGBA{R: 0xff, A: 0xff}
	blue  = color.RGBA{B: 0xff, A: 0xff}
	black = color.RGBA{A: 0xff}
	white = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	env   = canvas.Env{Fg: white, Bg: black}
)

// layer returns a 4×2 surface of red-on-blue text over an 8×4 frame with a
// white background, placed at 2,1.
func layer() *canvas.Surface {
	frame := canvas.Parse(strings.Repeat("\x1b[48;2;255;255;255m........\x1b[m\n", 3)+"\x1b[48;2;255;255;255m........\x1b[m", ansi.GraphemeWidth)
	cells := canvas.Parse("\x1b[38;2;255;0;0;48;2;0;0;255mabcd\nefgh\x1b[m", ansi.GraphemeWidth)
	return cells.Layer(image.Rect(2, 1, 6, 3), frame.Bounds(), frame, env, &canvas.Mixer{})
}

func hidden(s *canvas.Surface) int {
	n := 0
	for y := range s.Height() {
		for x := range s.Width() {
			if !s.Visible(x, y) {
				n++
			}
		}
	}
	return n
}

func rgba(c color.Color) color.RGBA {
	r, g, b, a := c.RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

func TestRevealEffects(t *testing.T) {
	t.Parallel()

	effects := map[string]Effect{
		"wipe":       Wipe{From: Left},
		"dissolve":   Dissolve{Seed: 7},
		"typewriter": Typewriter{},
	}
	for name, e := range effects {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := layer()
			e.Apply(s, 0)
			if n := hidden(s); n != 8 {
				t.Fatalf("t=0 hides %d of 8 cells", n)
			}
			s = layer()
			e.Apply(s, 0.5)
			if n := hidden(s); n == 0 || n == 8 {
				t.Fatalf("t=0.5 hides %d of 8 cells", n)
			}
			s = layer()
			e.Apply(s, 1)
			if n := hidden(s); n != 0 {
				t.Fatalf("t=1 hides %d cells", n)
			}
		})
	}
}

func TestSlide(t *testing.T) {
	t.Parallel()

	tests := []struct {
		from Direction
		want image.Point
	}{
		{Bottom, image.Pt(0, 3)}, // from frame bottom (4) to the layer's top (1)
		{Top, image.Pt(0, -3)},
		{Left, image.Pt(-6, 0)},
		{Right, image.Pt(6, 0)},
		{TopLeft, image.Pt(-6, -3)},
		{TopRight, image.Pt(6, -3)},
		{BottomLeft, image.Pt(-6, 3)},
		{BottomRight, image.Pt(6, 3)},
		{0, image.Pt(0, 3)}, // the default, Bottom.
	}
	for _, tt := range tests {
		s := layer()
		Slide{From: tt.from}.Apply(s, 0)
		if s.Offset != tt.want {
			t.Errorf("Slide from %d at t=0: offset %v, want %v", tt.from, s.Offset, tt.want)
		}
		s = layer()
		Slide{From: tt.from}.Apply(s, 1)
		if s.Offset != (image.Point{}) {
			t.Errorf("Slide from %d at t=1: offset %v", tt.from, s.Offset)
		}
	}

	// With Cells, the node comes from that many cells away on each axis it
	// moves along.
	for _, tt := range []struct {
		from Direction
		want image.Point
	}{
		{Right, image.Pt(3, 0)},
		{TopLeft, image.Pt(-3, -3)},
		{0, image.Pt(0, 3)},
	} {
		s := layer()
		Slide{From: tt.from, Cells: 3}.Apply(s, 0)
		if s.Offset != tt.want {
			t.Errorf("Slide 3 cells from %d at t=0: offset %v, want %v", tt.from, s.Offset, tt.want)
		}
		s = layer()
		Slide{From: tt.from, Cells: 3}.Apply(s, 0.5)
		if want := tt.want.Div(2); s.Offset != want && s.Offset != tt.want.Sub(want) {
			t.Errorf("Slide 3 cells from %d at t=0.5: offset %v", tt.from, s.Offset)
		}
	}
}

func TestFade(t *testing.T) {
	t.Parallel()

	s := layer()
	Fade{}.Apply(s, 0)
	if c := s.Cell(0, 0); c.Content != "." || rgba(c.Style.Fg) != white || rgba(c.Style.Bg) != white {
		t.Fatalf("t=0 shows %q in %v on %v, want the cell beneath", c.Content, c.Style.Fg, c.Style.Bg)
	}
	s = layer()
	Fade{}.Apply(s, 0.75)
	if c := s.Cell(0, 0); c.Content != "a" {
		t.Fatalf("t=0.75 shows %q, want the node's own glyph", c.Content)
	}
	s = layer()
	Fade{}.Apply(s, 1)
	if c := s.Cell(0, 0); rgba(c.Style.Fg) != red || rgba(c.Style.Bg) != blue {
		t.Fatalf("t=1 changed colors to %v on %v", c.Style.Fg, c.Style.Bg)
	}
}

// An emoji has its own colors, so it can't fade. It doesn't show before the glyphs
// around it do.
func TestFadeWide(t *testing.T) {
	t.Parallel()

	const on, off = "\x1b[48;2;0;0;255m", "\x1b[m"
	show := func(under, over string, at float64) string {
		frame := canvas.Parse("\x1b[38;2;0;0;0;48;2;255;255;255m"+under+off, ansi.GraphemeWidth)
		cells := canvas.Parse(on+over+off, ansi.GraphemeWidth)
		s := cells.Layer(cells.Bounds(), frame.Bounds(), frame, env, &canvas.Mixer{})
		Fade{}.Apply(s, at)
		var b strings.Builder
		bg := s.Cell(0, 0).Style.Bg
		for x := range s.Width() {
			c := s.Cell(x, 0)
			if c.Width == 0 {
				continue
			}
			if c.Width == 1 && c.Style.Fg != nil && rgba(c.Style.Fg) == rgba(c.Style.Bg) {
				b.WriteString(" ") // it can't be seen
			} else {
				b.WriteString(c.Content)
			}
			if rgba(c.Style.Bg) != rgba(bg) {
				t.Errorf("%q over %q at %v: cell %d is on %v, the first on %v", over, under, at, x, c.Style.Bg, bg)
			}
		}
		return b.String()
	}
	for _, tt := range []struct {
		name, under, over, early string
	}{
		{"over letters", "abcde", "😀 😀", "abcde"},
		{"over another", "😎cd", "😀yx", "😎cd"},
		{"over half of another", "a😎d", "😀yx", "a  d"},
		{"letters over one", "😎cd", "wxyz", "  cd"},
	} {
		for _, at := range []float64{0, 0.3, 0.45} {
			if got := show(tt.under, tt.over, at); got != tt.early {
				t.Errorf("%s at %v: %q, want %q", tt.name, at, got, tt.early)
			}
		}
		for _, at := range []float64{0.6, 0.8, 1} {
			if got := show(tt.under, tt.over, at); got != tt.over {
				t.Errorf("%s at %v: %q, want %q", tt.name, at, got, tt.over)
			}
		}
	}
}

func TestScramble(t *testing.T) {
	t.Parallel()

	s := layer()
	Scramble{Seed: 1}.Apply(s, 0)
	changed := 0
	for x, want := range "abcd" {
		c := s.Cell(x, 0)
		if c.Width != 1 {
			t.Fatalf("width changed to %d", c.Width)
		}
		if c.Content != string(want) {
			changed++
		}
	}
	if changed == 0 {
		t.Fatal("t=0 scrambled nothing")
	}

	// The glyphs settle one at a time, so half way some are the node's own.
	text := strings.Repeat("abcd", 10)
	own := func(at float64) int {
		f := canvas.Parse(text, ansi.GraphemeWidth)
		line := f.Region(f.Bounds(), env, &canvas.Mixer{})
		Scramble{Seed: 1}.Apply(line, at)
		n := 0
		for x := range len(text) {
			if line.Cell(x, 0).Content == text[x:x+1] {
				n++
			}
		}
		return n
	}
	if n := own(0.5); n < 10 || n > 30 {
		t.Errorf("t=0.5 settled %d of 40 glyphs, want about half", n)
	}
	if n := own(1); n != 40 {
		t.Errorf("t=1 settled %d of 40 glyphs, want all", n)
	}
}

func TestBackdrops(t *testing.T) {
	t.Parallel()

	region := func() *canvas.Surface {
		f := canvas.Parse("\x1b[38;2;255;0;0;48;2;0;0;255mab\x1b[mcd", ansi.GraphemeWidth)
		return f.Region(f.Bounds(), env, &canvas.Mixer{})
	}

	t.Run("recolor", func(t *testing.T) {
		t.Parallel()
		s := region()
		Recolor{Fg: white, Bg: black}.Apply(s, 1)
		for x := range 4 {
			if c := s.Cell(x, 0); rgba(c.Style.Fg) != white || rgba(c.Style.Bg) != black {
				t.Fatalf("cell %d is %v on %v", x, c.Style.Fg, c.Style.Bg)
			}
		}
	})

	t.Run("recolor by an amount", func(t *testing.T) {
		t.Parallel()
		s := region()
		// Red moves halfway toward white, at full strength.
		Recolor{Fg: white, Bg: white, Amount: 0.5}.Apply(s, 1)
		if c := rgba(s.Cell(0, 0).Style.Fg); c.R != 0xff || c.G < 0x70 || c.G > 0x90 {
			t.Fatalf("foreground is %v, want halfway from red to white", c)
		}
	})

	t.Run("dim keeps unset backgrounds", func(t *testing.T) {
		t.Parallel()
		s := region()
		Dim{Amount: 0.5}.Apply(s, 1)
		if c := s.Cell(2, 0); c.Style.Bg != nil {
			t.Fatalf("unset background became %v", c.Style.Bg)
		}
		if c := s.Cell(0, 0); rgba(c.Style.Fg).R == 0xff || rgba(c.Style.Bg).B == 0xff {
			t.Fatalf("colors not dimmed: %v on %v", c.Style.Fg, c.Style.Bg)
		}
	})

	t.Run("strength follows t", func(t *testing.T) {
		t.Parallel()
		// At t=0, each effect leaves every cell of a fresh region as it was.
		for _, e := range []Effect{
			Dim{Amount: 1},
			Desaturate{Amount: 1},
			Recolor{Fg: white, Bg: white, Amount: 1},
			Recolor{Fg: white},
			Braille{},
			Spotlight{Rect: image.Rect(1, 0, 2, 1)},
		} {
			s, fresh := region(), region()
			e.Apply(s, 0)
			for y := range s.Height() {
				for x := range s.Width() {
					c, f := s.Cell(x, y), fresh.Cell(x, y)
					if c.Content != f.Content || !sameColor(c.Style.Fg, f.Style.Fg) || !sameColor(c.Style.Bg, f.Style.Bg) {
						t.Fatalf("%T at t=0 changed cell %d,%d from %+v to %+v", e, x, y, f, c)
					}
				}
			}
		}
	})

	t.Run("desaturate", func(t *testing.T) {
		t.Parallel()
		s := region()
		Desaturate{Amount: 1}.Apply(s, 1)
		if c := rgba(s.Cell(0, 0).Style.Fg); c.R != c.G || c.G != c.B {
			t.Fatalf("not gray: %v", c)
		}
	})
}

func BenchmarkDimFullScreen(b *testing.B) {
	var sb strings.Builder
	for y := range 60 {
		for x := range 20 {
			sb.WriteString("\x1b[38;5;")
			sb.WriteString([]string{"33", "160", "70", "220"}[(x+y)%4])
			sb.WriteString("m0123456789\x1b[m")
		}
		if y < 59 {
			sb.WriteByte('\n')
		}
	}
	frame := canvas.Parse(sb.String(), ansi.GraphemeWidth)
	mixer := &canvas.Mixer{}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		Dim{Amount: 0.6}.Apply(frame.Region(frame.Bounds(), env, mixer), float64(i%30)/30)
	}
}

// sameColor reports whether a and b are both unset, or the same color.
func sameColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	return rgba(a) == rgba(b)
}
