// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package halfblock

import (
	"image"
	"image/color"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var (
	red  = color.NRGBA{R: 255, A: 255}
	blue = color.NRGBA{B: 255, A: 255}
)

// halves returns a w×h image whose left half is red, and the right one blue. It
// doesn't start at 0.
func halves(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(3, 5, 3+w, 5+h))
	for y := range h {
		for x := range w {
			c := red
			if x >= w/2 {
				c = blue
			}
			img.SetNRGBA(3+x, 5+y, c)
		}
	}
	return img
}

// covered returns the pixels of img that aren't transparent.
func covered(img *image.NRGBA) image.Rectangle {
	var r image.Rectangle
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if img.NRGBAAt(x, y).A > 0 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

func TestScale(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name         string
		img          image.Image
		fit          tea.Fit
		cols, rows   int
		cellW, cellH int
		want         image.Rectangle
	}{
		{"contain wide", halves(40, 20), tea.FitContain, 8, 8, 10, 20, image.Rect(0, 6, 8, 10)},
		{"contain tall", halves(20, 40), tea.FitContain, 8, 4, 10, 20, image.Rect(2, 0, 6, 8)},
		{"contain enlarges", halves(2, 2), tea.FitContain, 8, 4, 10, 20, image.Rect(0, 0, 8, 8)},
		{"cover", halves(40, 20), tea.FitCover, 8, 8, 10, 20, image.Rect(0, 0, 8, 16)},
		{"stretch", halves(40, 20), tea.FitStretch, 8, 8, 10, 20, image.Rect(0, 0, 8, 16)},
		{"square cells", halves(20, 20), tea.FitContain, 8, 8, 20, 20, image.Rect(0, 0, 8, 16)},
		{"a line", halves(400, 1), tea.FitContain, 8, 3, 10, 20, image.Rect(0, 2, 8, 3)},
		{"no room", halves(4, 4), tea.FitContain, 0, 3, 10, 20, image.Rectangle{}},
		{"empty", image.NewNRGBA(image.Rectangle{}), tea.FitContain, 4, 3, 10, 20, image.Rectangle{}},
	} {
		out := Scale(tt.img, tt.fit, tt.cols, tt.rows, tt.cellW, tt.cellH)
		if got := covered(out); got != tt.want {
			t.Errorf("%s: covers %v, want %v", tt.name, got, tt.want)
		}
		if tt.want.Empty() {
			continue
		}
		l, r := out.NRGBAAt(tt.want.Min.X, tt.want.Min.Y), out.NRGBAAt(tt.want.Max.X-1, tt.want.Min.Y)
		if l != red || r != blue {
			t.Errorf("%s: from %v to %v, want red to blue", tt.name, l, r)
		}
	}
}

// Transparent pixels don't darken those beside them.
func TestScaleAlpha(t *testing.T) {
	t.Parallel()

	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, red)
	img.SetNRGBA(0, 1, red)
	got := Scale(img, tea.FitStretch, 1, 1, 10, 20).NRGBAAt(0, 0)
	if got.R != 255 || got.A < 126 || got.A > 128 {
		t.Errorf("half transparent red = %v", got)
	}
}

func TestCell(t *testing.T) {
	t.Parallel()

	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	img.SetNRGBA(0, 0, red)
	img.SetNRGBA(0, 1, blue)
	img.SetNRGBA(1, 0, red)
	img.SetNRGBA(2, 1, blue)
	white := color.White

	for _, tt := range []struct {
		x       int
		bg      color.Color
		content string
		fg, on  color.Color
	}{
		{0, nil, "▀", red, blue},
		{1, nil, "▀", red, nil},
		{2, nil, "▄", blue, nil},
		{3, nil, " ", nil, nil},
		{0, white, "▀", red, blue},
		{1, white, "▀", red, white},
		{2, white, "▀", white, blue},
		{3, white, " ", nil, white},
	} {
		c := Cell(img, tt.x, 0, tt.bg)
		if c.Content != tt.content || !same(c.Style.Fg, tt.fg) || !same(c.Style.Bg, tt.on) {
			t.Errorf("pixels %d on %v: %q %v on %v", tt.x, tt.bg, c.Content, c.Style.Fg, c.Style.Bg)
		}
	}
}

func same(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	return color.RGBAModel.Convert(a) == color.RGBAModel.Convert(b)
}
