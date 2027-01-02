// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"slices"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
)

// Between is a [Mark] that fills what's between two lines, such as what was planned and
// what came of it, or the range that something is expected in. Make one with [NewBetween],
// and put it before the lines, which are marks of their own:
//
//	plan, actual := chart.NewLine(plans...), chart.NewLine(sales...)
//	chart.NewPlot(
//		chart.NewSeries("", chart.NewBetween(actual, plan).Tones(style.Success, style.Danger)),
//		chart.NewSeries("plan", plan).Tone(style.Neutral),
//		chart.NewSeries("actual", actual),
//	)
//
// It's behind the lines, in whole cells, which are in if most of them is. It only goes as far
// as both lines do, and only if the places of their values are in
// order. Nothing in it can be pointed at, as that's what the lines are for.
type Between struct {
	a, b        *Line
	over, under style.Tone
	toned       bool

	// These are for while it's drawn: where to go on from, and how much of each row it covers.
	aFrom, bFrom int
	parts        []float64
}

// NewBetween returns what's between a and b. It reads their values each time it's drawn.
func NewBetween(a, b *Line) *Between { return &Between{a: a, b: b} }

// Tones gives it a tone where the first line is over the second one, and another where it's
// under it. By default, it has the color of its series.
func (b *Between) Tones(over, under style.Tone) *Between {
	b.over, b.under, b.toned = over, under, true
	return b
}

// Key implements [Keyed].
func (b *Between) Key(Pen) string { return usual.textures[Dotted] + usual.textures[Dotted] }

// Extent implements [Mark].
func (b *Between) Extent(x, y *Extent) {
	b.a.Extent(x, y)
	b.b.Extent(x, y)
}

// Draw implements [Mark].
func (b *Between) Draw(a *Area) {
	if b.a.data.loose() || b.b.data.loose() {
		return
	}
	c := a.Canvas
	over, under := a.Pen, a.Pen
	if b.toned && !a.faded {
		over, under = a.pen(b.over), a.pen(b.under)
	}
	shades := [2]shading{shadingOf(over), shadingOf(under)}
	if b.toned && shades[1] != tinted && !blend.Apart(over.Color, under.Color) {
		shades[1] = darkShade
	}
	lo, _ := a.XScale.Domain()
	b.aFrom, b.bFrom = b.a.data.before(lo), b.b.data.before(lo)
	for col := range c.cols {
		// How much of each cell it covers, in dots.
		b.parts = slices.Grow(b.parts[:0], c.rows)[:c.rows]
		clear(b.parts)
		sum := 0.0
		for x := col * c.across; x < (col+1)*c.across; x++ {
			y0, ok := b.a.rowAt(a, float64(x), &b.aFrom)
			y1, ok2 := b.b.rowAt(a, float64(x), &b.bFrom)
			if !ok || !ok2 {
				continue
			}
			sum += y1 - y0
			// A dot covers half a dot on every side of its place.
			top, bottom := max(min(y0, y1)+0.5, 0), min(max(y0, y1)+0.5, float64(a.h))
			for row := int(top) / c.down; row < c.rows && float64(row*c.down) < bottom; row++ {
				b.parts[row] += min(bottom, float64((row+1)*c.down)) - max(top, float64(row*c.down))
			}
		}
		pen, shade := over, shades[0]
		if sum < 0 {
			pen, shade = under, shades[1]
		}
		for row, part := range b.parts {
			if part*2 >= float64(c.across*c.down) {
				c.tint(row*c.cols+col, pen, shade)
			}
		}
	}
}

// before returns the last value that isn't after x, or the first one.
func (s *samples) before(x float64) int {
	from, _ := s.between(x, math.Inf(1))
	return max(from-1, 0)
}

// rowAt returns the row of the line in a column, both in dots. It goes on from value i, and
// sets that for the next column. It reports false where there's no line.
func (l *Line) rowAt(a *Area, x float64, i *int) (row float64, ok bool) {
	s, n := &l.data, l.data.len()
	if n == 0 {
		return 0, false
	}
	// Half a dot, as the line covers the dots that its ends are in.
	const near = 0.5
	for *i < n-1 && a.X(s.x(*i+1)) <= x {
		*i++
	}
	x0, y0 := a.X(s.x(*i)), a.Y(s.ys[*i])
	switch {
	case !finite(x0) || !finite(y0) || x < x0-near:
		return 0, false
	case x <= x0:
		return y0, true
	case *i == n-1:
		return y0, x <= x0+near
	}
	x1, y1 := a.X(s.x(*i+1)), a.Y(s.ys[*i+1])
	switch {
	case !finite(x1) || !finite(y1):
		return 0, false
	case l.step:
		return y0, true
	}
	return y0 + (y1-y0)*(x-x0)/(x1-x0), true
}
