// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package qr

import (
	"image/color"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

const link = "https://bloomfx.dev" // 25 modules at L, and 29 at H

// The expected frames are steep snapshots in testdata. To write them again,
// run the tests with UPDATE_SNAPSHOTS=true.

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

func terminals() map[string]terminal {
	page := func(bg, fg string, d style.Depth) *style.Theme {
		return style.New(style.Derive(style.Colors{Bg: lipgloss.Color(bg), Fg: lipgloss.Color(fg), Paint: true}, d))
	}
	return map[string]terminal{
		"truecolor":     {page("#1a1b26", "#c0caf5", style.DepthTrue), colorprofile.TrueColor},
		"light":         {page("#fafafa", "#202020", style.DepthTrue), colorprofile.TrueColor},
		"16":            {style.New(style.Derive(style.Colors{}, style.Depth16)), colorprofile.ANSI},
		"nocolor":       {style.New(style.Derive(style.Colors{}, style.DepthNone)), colorprofile.ASCII},
		"nocolor-light": {page("#fafafa", "#202020", style.DepthNone), colorprofile.ASCII},
	}
}

func (tm terminal) render(w, h int, c bloom.Child) string {
	ui := bloom.New(bloom.WithTheme(tm.theme))
	ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	return ui.Render(w, h, c)
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, tm.render(110, 46, bloom.Column(
				bloom.Fixed(17, bloom.Row(
					bloom.Fill(New(link)),
					bloom.Fill(New(link).Inverted(true)),
					bloom.Fill(bloom.Column(
						bloom.Fixed(5, New(link)),
						bloom.Fixed(1, New(link)),
						bloom.Fixed(5, New(strings.Repeat(link, 200))),
					)),
				)),
				bloom.Fill(New("BLOOM").Look(Full)),
			)), snapshot.WithSpinners(true))
		})
	}
}

// transparent returns a code with only a foreground, in the color of text.
func transparent(text string) *Code {
	return New(text).StylesFunc(func(sc style.Scope) Styles {
		st := DefaultStyles(sc)
		st.Code = sc.Text()
		return st
	})
}

// scan reads the modules back from what's on screen, as a camera would: from how
// light each half of a cell is, on a page of the given background. A module is step
// cells wide, and as many halves of one high.
func scan(s string, w, h int, bg color.Color, step int) [][]bool {
	fg := color.Color(color.White)
	if light(bg) {
		fg = color.Black
	}
	scr := uv.NewScreenBuffer(w, h)
	uv.NewStyledString(s).Draw(scr, scr.Bounds())
	at := func(x, half int) bool {
		c := scr.CellAt(x, half/2)
		ink, ground := c.Style.Fg, c.Style.Bg
		if ink == nil {
			ink = fg
		}
		if ground == nil {
			ground = bg
		}
		upper := half%2 == 0
		if c.Content == "█" || c.Content == "▀" && upper || c.Content == "▄" && !upper {
			return !light(ink)
		}
		return !light(ground)
	}
	var out [][]bool
	for y := 0; y < 2*h; y += step {
		var row []bool
		for x := 0; x < w; x += step {
			row = append(row, at(x, y))
		}
		out = append(out, row)
	}
	return out
}

func light(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r+g+b > 3*0x8000
}

// The code on screen has the modules it should, dark on light, in every terminal, or
// light on dark if it's inverted. That's also so for one with only a foreground.
func TestScans(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		bg := color.Color(color.Black)
		if strings.Contains(name, "light") {
			bg = color.White
		}
		for kind, code := range map[string]func(string) *Code{"default": New, "transparent": transparent} {
			for _, look := range Looks() {
				for _, inverted := range []bool{false, true} {
					c := code(link).Look(look).Inverted(inverted)
					size := c.Measure(bloom.Size{W: 200, H: 100})
					step := 1
					if look == Full {
						step = 2
					}
					for y, row := range scan(tm.render(size.W, size.H, c), size.W, size.H, bg, step) {
						for x, dark := range row {
							if want := c.Matrix().Dark(x-quiet, y-quiet) != inverted; dark != want {
								t.Fatalf("%s, %s, %s, inverted %v: the module at %d,%d is dark: %v, want %v",
									name, kind, look, inverted, x, y, dark, want)
							}
						}
					}
				}
			}
		}
	}
}

func TestTransparentSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, tm.render(70, 17, bloom.Row(
				bloom.Fill(transparent(link)), bloom.Fill(transparent(link).Inverted(true)),
			)), snapshot.WithSpinners(true))
		})
	}
}

func TestSize(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		look       Look
		room, want bloom.Size
	}{
		{Half, bloom.Size{W: 100, H: 50}, bloom.Size{W: 33, H: 17}},
		{Half, bloom.Size{W: 33, H: 17}, bloom.Size{W: 33, H: 17}},
		{Half, bloom.Size{W: 32, H: 17}, bloom.Size{W: 31, H: 16}}, // the quiet zone narrows
		{Half, bloom.Size{W: 100, H: 15}, bloom.Size{W: 29, H: 15}},
		{Half, bloom.Size{W: 28, H: 50}, bloom.Size{W: 25, H: 2}}, // the message
		{Half, bloom.Size{W: 100, H: 14}, bloom.Size{W: 25, H: 2}},
		{Half, bloom.Size{W: 1 << 20, H: 1 << 20}, bloom.Size{W: 33, H: 17}},
		{Full, bloom.Size{W: 100, H: 50}, bloom.Size{W: 66, H: 33}},
		{Full, bloom.Size{W: 60, H: 50}, bloom.Size{W: 58, H: 29}},
		{Full, bloom.Size{W: 57, H: 50}, bloom.Size{W: 33, H: 17}}, // as Half
	} {
		c := New(link).Look(tt.look)
		if got := c.Measure(tt.room); got != tt.want {
			t.Errorf("%s in %v: %v, want %v", tt.look, tt.room, got, tt.want)
		}
		// Laid out in the size it asked for, it takes all of it.
		if tt.want.H > 2 {
			f := bloom.Solve(tt.want.W, tt.want.H, c)
			if r, ok := f.Rect(c.ID()); !ok || r.Dx() != tt.want.W || r.Dy() != tt.want.H {
				t.Errorf("%s in %v: drawn at %v", tt.look, tt.want, r)
			}
		}
	}
}

func TestMessages(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		c    *Code
		w, h int
		want string
	}{
		{New(link), 28, 3, "Too small for the QR code\nIt needs 29×15"},
		{New(link), 28, 1, "Too small for the QR code"},
		{New(link), 12, 3, "Too small\n29×15"},
		{New(link), 5, 1, "Too …"},
		{New(strings.Repeat(link, 200)), 60, 40, "Too long for a QR code"},
		{New(strings.Repeat(link, 200)), 10, 40, "Too long"},
	} {
		var lines []string
		for l := range strings.Lines(ansi.Strip(bloom.Render(tt.w, tt.h, tt.c))) {
			if l = strings.TrimSpace(l); l != "" {
				lines = append(lines, l)
			}
		}
		if got := strings.Join(lines, "\n"); got != tt.want {
			t.Errorf("in %d×%d: %q, want %q", tt.w, tt.h, got, tt.want)
		}
	}
}

func TestChange(t *testing.T) {
	t.Parallel()
	c := New(link)
	if c.Text() != link || c.Matrix().Size() != 25 {
		t.Fatalf("%q has %d modules", c.Text(), c.Matrix().Size())
	}
	c.Level(H)
	if c.Matrix().Size() != 29 || c.Matrix().Level() != H {
		t.Errorf("at H, it has %d modules at %s", c.Matrix().Size(), c.Matrix().Level())
	}
	c.SetText(strings.Repeat("a", 1274))
	if c.Err() == nil || c.Matrix() != nil {
		t.Error("1274 letters fit at H")
	}
	c.Level(L)
	if c.Err() != nil || c.Matrix() == nil {
		t.Errorf("1274 letters at L: %v", c.Err())
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()
	for got, want := range map[string]string{
		L.String(): "L", H.String(): "H", (H + 1).String(): "level(4)",
		Half.String(): "half", Full.String(): "full", (Full + 1).String(): "look(2)",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func BenchmarkDraw(b *testing.B) {
	c, ui := New(link), bloom.New()
	b.ReportAllocs()
	for b.Loop() {
		ui.Render(80, 24, c)
	}
}
