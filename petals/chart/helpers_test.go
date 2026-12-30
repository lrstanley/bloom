// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

type terminal struct {
	theme   *style.Theme
	profile colorprofile.Profile
}

// terminals returns a terminal with true color, one with 16 colors, and one
// without any.
func terminals() map[string]terminal {
	return map[string]terminal{
		"truecolor": {style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
			ANSI: [16]color.Color{
				style.Red: lipgloss.Color("#f7768e"), style.Green: lipgloss.Color("#9ece6a"),
				style.Yellow: lipgloss.Color("#e0af68"), style.Blue: lipgloss.Color("#7aa2f7"),
				style.Magenta: lipgloss.Color("#bb9af7"), style.Cyan: lipgloss.Color("#7dcfff"),
			},
		}, style.DepthTrue)), colorprofile.TrueColor},
		"16":      {style.New(style.Derive(style.Colors{}, style.Depth16)), colorprofile.ANSI},
		"nocolor": {style.New(style.Derive(style.Colors{}, style.DepthNone)), colorprofile.ASCII},
	}
}

func (tm terminal) render(w, h int, c bloom.Child) string {
	ui := bloom.New(bloom.WithTheme(tm.theme))
	ui.Update(tea.ColorProfileMsg{Profile: tm.profile})
	return ui.Render(w, h, c)
}

// line is a line through values at 0, 1, 2 and so on, filled down to zero if
// area is set.
type line struct {
	ys   []float64
	area bool
}

func (l line) Extent(x, y *Extent) {
	if len(l.ys) == 0 {
		return
	}
	x.Add(0, float64(len(l.ys)-1))
	y.Add(l.ys...)
}

func (l line) Draw(a *Area) {
	for i, v := range l.ys {
		x, y := a.X(float64(i)), a.Y(v)
		if i > 0 {
			px, py := a.X(float64(i-1)), a.Y(l.ys[i-1])
			for at := math.Ceil(px); l.area && at <= x; at++ {
				a.Canvas.Fill(at, py+(y-py)*(at-px)/(x-px), at, a.Base(), a.Pen.Fill)
			}
			a.Canvas.Line(px, py, x, y, a.Pen)
		}
		a.Hit(i, float64(i), v)
	}
}

// bars is a bar for each value, with the value over it.
type bars []float64

func (b bars) Extent(x, y *Extent) {
	x.Add(-0.5, float64(len(b))-0.5)
	y.Add(0)
	y.Add(b...)
}

func (b bars) Draw(a *Area) {
	for i, v := range b {
		x0, x1 := a.X(float64(i)-0.3), a.X(float64(i)+0.3)
		a.Canvas.Rect(x0, a.Y(v), x1, a.Base(), a.Pen.Color)
		a.HitRect(i, float64(i), v, x0, a.Y(v), x1, a.Base())
		a.Label(a.X(float64(i)), a.Y(v), bloom.Center, a.YScale.Text(v), lipgloss.NewStyle())
	}
}

// dots is a dot for each pair of values.
type dots [][2]float64

func (d dots) Extent(x, y *Extent) {
	for _, p := range d {
		x.Add(p[0])
		y.Add(p[1])
	}
}

func (d dots) Draw(a *Area) {
	for i, p := range d {
		a.Canvas.Point(a.X(p[0]), a.Y(p[1]), a.Pen)
		a.Hit(i, p[0], p[1])
	}
}

func (d dots) Key(pen Pen) string { return pen.Shape.Glyph() }

// cloud returns n pairs of values around x, y.
func cloud(n int, x, y float64) dots {
	d := make(dots, n)
	for i := range d {
		at := float64(i) * 2.4
		d[i] = [2]float64{x + 3*float64(i)/float64(n)*math.Cos(at), y + 2*float64(i)/float64(n)*math.Sin(at)}
	}
	return d
}

// wave returns n values of a wave from 0 to size.
func wave(n int, size, phase float64) line {
	ys := make([]float64, n)
	for i := range ys {
		ys[i] = math.Round(size * (0.5 + 0.5*math.Sin(float64(i)/6+phase)))
	}
	return line{ys: ys}
}

// plain draws c without styles, and without the spaces at the ends of lines.
func plain(c bloom.Child, w, h int) string { return plainText(bloom.Render(w, h, c)) }

func plainText(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func mustContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func mustNotContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if strings.Contains(got, want) {
			t.Errorf("%q in:\n%s", want, got)
		}
	}
}
