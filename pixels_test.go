// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"image/color"
	"testing"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

var (
	pxRed   color.Color = color.RGBA{R: 0xff, A: 0xff}
	pxBlue  color.Color = color.RGBA{B: 0xff, A: 0xff}
	pxGreen color.Color = color.RGBA{G: 0xff, A: 0xff}
)

// drawnCells parses the cells of a rendered frame.
func drawnCells(s string) *canvas.Canvas { return canvas.Parse(s, ansi.GraphemeWidth) }

func wantCell(t *testing.T, c *uv.Cell, content string, fg, bg color.Color) {
	t.Helper()
	if c == nil {
		t.Fatal("no cell")
	}
	same := func(a, b color.Color) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		ar, ag, ab, aa := a.RGBA()
		br, bg, bb, ba := b.RGBA()
		return ar == br && ag == bg && ab == bb && aa == ba
	}
	if c.Content != content || !same(c.Style.Fg, fg) || !same(c.Style.Bg, bg) {
		t.Errorf("cell = %q %v on %v, want %q %v on %v", c.Content, c.Style.Fg, c.Style.Bg, content, fg, bg)
	}
}

// A cell shows the pixels that are there, and what's beneath the others.
func TestPixelsCells(t *testing.T) {
	t.Parallel()

	half := color.NRGBA{R: 0xff, A: 0x80}
	faint := color.NRGBA{R: 0xff, A: 0x40}
	hidden := color.NRGBA{R: 0xff}
	for _, tt := range []struct {
		name       string
		top, under color.Color
		beneath    color.Color // the background
		content    string
		fg, bg     color.Color
	}{
		{"both", pxRed, pxBlue, nil, "▀", pxRed, pxBlue},
		{"both on a background", pxRed, pxBlue, pxGreen, "▀", pxRed, pxBlue},
		{"top", pxRed, nil, nil, "▀", pxRed, nil},
		{"top on a background", pxRed, nil, pxGreen, "▀", pxRed, pxGreen},
		{"under", nil, pxBlue, nil, "▄", pxBlue, nil},
		{"under on a background", nil, pxBlue, pxGreen, "▄", pxBlue, pxGreen},
		{"none", nil, nil, nil, "x", nil, nil},
		{"none on a background", nil, nil, pxGreen, "x", nil, pxGreen},
		{"no color", lipgloss.NoColor{}, hidden, pxGreen, "x", nil, pxGreen},
		{"palette", ansi.Red, ansi.IndexedColor(99), nil, "▀", ansi.Red, ansi.IndexedColor(99)},
		{"blended", half, faint, pxBlue, "▀", color.RGBA{R: 0x80, B: 0x7f, A: 0xff}, color.RGBA{R: 0x40, B: 0xbf, A: 0xff}},
		{"blended with nothing", half, faint, nil, "▀", pxRed, nil},
		{"too faint for nothing", faint, faint, nil, "x", nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			at := func(_, y, _, _ int) color.Color { return []color.Color{tt.top, tt.under}[y] }
			st := lipgloss.NewStyle()
			if tt.beneath != nil {
				st = st.Background(tt.beneath)
			}
			out := New().ViewSize(1, 1, Overlay(Text("x").Style(st), Layer(Pixels(at)).Place(image.Rect(0, 0, 1, 1)).Transparent())).Content
			if tt.content != "x" { // the layer covers the text, whatever is in it
				wantCell(t, drawnCells(out).CellAt(0, 0), tt.content, tt.fg, tt.bg)
			}

			// On its own, it leaves cells without pixels alone, and works on any
			// screen.
			for _, scr := range []uv.Screen{canvas.New(1, 1, ansi.GraphemeWidth), uv.NewScreenBuffer(1, 1)} {
				scr.SetCell(0, 0, &uv.Cell{Content: "x", Width: 1, Style: uv.Style{Bg: tt.beneath}})
				Pixmap{At: at}.Draw(scr, scr.Bounds())
				wantCell(t, scr.CellAt(0, 0), tt.content, tt.fg, tt.bg)
			}
		})
	}
}

// Effects run on separate cells, which have no background yet. Pixels look the
// same in them as anywhere else once the effects are done.
func TestPixelsInEffects(t *testing.T) {
	t.Parallel()

	colors := []color.Color{color.NRGBA{R: 0xff, A: 0x40}, color.NRGBA{R: 0xff, A: 0xc0}, nil, pxRed}
	pixels := Pixels(func(x, y, _, _ int) color.Color { return colors[(x+y)%len(colors)] })
	in := func(c Child) string {
		return Render(8, 4, Box(lipgloss.NewStyle().Background(pxBlue).Padding(1), c))
	}
	want := in(pixels)
	if got := in(Transition(1, pixels, fx.Fade{})); got != want {
		t.Errorf("in a transition:\n%q\nwant\n%q", got, want)
	}
	if got := in(Transition(1, Transition(1, pixels, fx.Fade{}), fx.Fade{})); got != want {
		t.Errorf("in two transitions:\n%q\nwant\n%q", got, want)
	}
}

// Each pixel shows the one beneath it, and not the one beside that.
func TestPixelsOverPixels(t *testing.T) {
	t.Parallel()

	pair := func(top, under color.Color) Child {
		return Pixels(func(_, y, _, _ int) color.Color { return []color.Color{top, under}[y] })
	}
	half := color.NRGBA{R: 0xff, A: 0x80}
	onGreen, onBlue := color.RGBA{R: 0x80, G: 0x7f, A: 0xff}, color.RGBA{R: 0x80, B: 0x7f, A: 0xff}
	for _, tt := range []struct {
		name    string
		base    Child
		over    Child
		content string
		fg, bg  color.Color
	}{
		{"top", pair(pxGreen, pxBlue), pair(pxRed, nil), "▀", pxRed, pxBlue},
		{"under", pair(pxGreen, pxBlue), pair(nil, pxRed), "▀", pxGreen, pxRed},
		{"both blended", pair(pxGreen, pxBlue), pair(half, half), "▀", onGreen, onBlue},
		{"one blended", pair(pxGreen, pxBlue), pair(half, nil), "▀", onGreen, pxBlue},
		{"none", pair(pxGreen, pxBlue), pair(nil, nil), "▀", pxGreen, pxBlue},
		{"over half a cell", pair(nil, pxBlue), pair(pxRed, nil), "▀", pxRed, pxBlue},
		{"beside half a cell", pair(nil, pxBlue), pair(nil, pxRed), "▄", pxRed, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for name, over := range map[string]Child{"plain": tt.over, "in effects": Transition(1, tt.over, fx.Fade{})} {
				out := Render(1, 1, Overlay(tt.base, Layer(over).Place(image.Rect(0, 0, 1, 1)).Transparent()))
				t.Log(name)
				wantCell(t, drawnCells(out).CellAt(0, 0), tt.content, tt.fg, tt.bg)
			}
		})
	}
}

// The function gets positions in the whole grid, and only those in sight.
func TestPixelsInSight(t *testing.T) {
	t.Parallel()

	seen := map[image.Point]int{}
	at := func(x, y, w, h int) color.Color {
		if w != 6 || h != 40 {
			t.Errorf("size = %d×%d, want 6×40", w, h)
		}
		seen[image.Pt(x, y)]++
		return pxRed
	}
	New().ViewSize(4, 3, Scroll(Fixed(20, Drawable(Pixmap{At: at, Size: Size{W: 6, H: 20}})), 5).X(1))
	in := image.Rect(1, 10, 5, 16)
	if len(seen) != in.Dx()*in.Dy() {
		t.Errorf("%d pixels were asked for, want %d", len(seen), in.Dx()*in.Dy())
	}
	for p, n := range seen {
		if !p.In(in) || n != 1 {
			t.Errorf("%v was asked for %d times", p, n)
		}
	}
}

func TestPixelsSize(t *testing.T) {
	t.Parallel()

	red := func(_, _, _, _ int) color.Color { return pxRed }
	sized := Drawable(Pixmap{At: red, Size: Size{W: 8, H: 3}})
	if got := Measure(20, 20, sized); got != (Size{W: 8, H: 3}) {
		t.Errorf("size = %v", got)
	}
	if got := Measure(5, 2, sized); got != (Size{W: 5, H: 2}) {
		t.Errorf("size in less room = %v", got)
	}
	if got := Measure(20, 20, Pixels(red)); got != (Size{}) {
		t.Errorf("size without one = %v", got)
	}
	// They fill a slot either way.
	for _, n := range []Child{sized, Pixels(red)} {
		c := drawnCells(Render(10, 5, Column(Fill(n))))
		wantCell(t, c.CellAt(9, 4), "▀", pxRed, pxRed)
	}
	if got := Render(2, 1, Pixels(nil)); got != "  " {
		t.Errorf("without a function: %q", got)
	}
}

// Without colors, nothing is drawn, as with half blocks of a picture.
func TestPixelsNoColor(t *testing.T) {
	t.Parallel()

	r := New()
	red := Pixels(func(_, _, _, _ int) color.Color { return pxRed })
	for _, tt := range []struct {
		profile colorprofile.Profile
		want    string
	}{{colorprofile.ASCII, " "}, {colorprofile.ANSI, "▀"}, {colorprofile.TrueColor, "▀"}} {
		r.Update(tea.ColorProfileMsg{Profile: tt.profile})
		if got := ansi.Strip(r.ViewSize(1, 1, red).Content); got != tt.want {
			t.Errorf("%v: %q, want %q", tt.profile, got, tt.want)
		}
	}
}

// A frame of which only some rows are drawn again looks the same as one that is
// drawn whole.
func TestPixelsChangedRows(t *testing.T) {
	t.Parallel()

	half := color.NRGBA{R: 0xff, A: 0x80}
	frame := func(i int) Child {
		pixels := Pixels(func(x, y, _, _ int) color.Color { return []color.Color{half, pxBlue, nil}[(x+y+i/2)%3] })
		fill := lipgloss.NewStyle().Background([]color.Color{pxGreen, pxBlue}[i/3%2])
		return Overlay(
			Column(Fill(Box(fill, Text("text"))), Fixed(1, Text(benchClock[i])), Fill(Pixels(func(_, y, _, _ int) color.Color {
				return []color.Color{pxGreen, pxRed}[(y+i/4)%2]
			}))),
			Layer(pixels).Place(image.Rect(1, 1, 7, 6)).Transparent(),
		)
	}
	r := New()
	for i := range 20 {
		if got, want := r.ViewSize(10, 9, frame(i)).Content, New().ViewSize(10, 9, frame(i)).Content; got != want {
			t.Fatalf("frame %d:\n%q\nwant\n%q", i, got, want)
		}
	}
}

// However many pixels there are, drawing them doesn't allocate for each. Only
// making a color does, in the function, or to blend one.
func TestPixelsAllocs(t *testing.T) {
	palette := []color.Color{pxRed, pxBlue, nil, ansi.Blue}
	tree := Box(lipgloss.NewStyle().Background(pxGreen), Pixels(func(x, y, _, _ int) color.Color { return palette[(x+y)%len(palette)] }))
	allocs := func(w, h int) float64 {
		r := New()
		return testing.AllocsPerRun(20, func() { r.ViewSize(w, h, tree) })
	}
	if small, large := allocs(4, 2), allocs(160, 50); large > small+2 {
		t.Errorf("%v allocations for a large grid, %v for a small one", large, small)
	}
}
