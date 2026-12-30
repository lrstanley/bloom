// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/chart"
	"charm.land/lipgloss/v2"
)

// The marks of the tour. A mark says which values it covers, so that the plot
// can fit its scales to them, and draws them. The plot does the rest.

// line is a line through points, that are also filled down to zero if area is
// set.
type line struct {
	xs, ys []float64
	area   bool
}

// Extent implements [chart.Mark].
func (l *line) Extent(x, y *chart.Extent) {
	x.Add(l.xs...)
	y.Add(l.ys...)
	if l.area {
		y.Add(0)
	}
}

// Draw implements [chart.Mark].
func (l *line) Draw(a *chart.Area) {
	for i := range l.xs {
		x, y := a.X(l.xs[i]), a.Y(l.ys[i])
		if i > 0 {
			px, py := a.X(l.xs[i-1]), a.Y(l.ys[i-1])
			if l.area {
				for at := math.Ceil(px); at <= x; at++ {
					a.Canvas.Fill(at, py+(y-py)*(at-px)/(x-px), at, a.Base(), a.Pen.Fill)
				}
			}
			a.Canvas.Line(px, py, x, y, a.Pen)
		}
		a.Hit(i, l.xs[i], l.ys[i])
	}
}

// bars is a bar for each value, with the value over it.
type bars struct {
	values []float64
	label  lipgloss.Style
}

// Extent implements [chart.Mark].
func (b *bars) Extent(x, y *chart.Extent) {
	x.Add(-0.5, float64(len(b.values))-0.5)
	y.Add(0)
	y.Add(b.values...)
}

// Draw implements [chart.Mark].
func (b *bars) Draw(a *chart.Area) {
	across, down := a.Canvas.Marker().Dots()
	// Whole cells, so that the sides are straight and the bars equally wide.
	cells := func(dots float64) float64 { return math.Round(dots/float64(across)) * float64(across) }
	width := max(cells(a.X(0.6)-a.X(0)), float64(across))
	for i, v := range b.values {
		x := float64(i)
		x0, y := cells(a.X(x)-width/2), a.Y(v)
		x1 := x0 + width - 1
		a.Canvas.Rect(x0, y, x1, a.Base(), a.Pen.Color)
		a.HitRect(i, x, v, x0, y, x1, a.Base())
		a.Label(a.X(x), y-float64(down), bloom.Center, strconv.FormatFloat(v, 'f', -1, 64), b.label)
	}
}

// points is a point for each pair of values.
type points struct{ xs, ys []float64 }

// Extent implements [chart.Mark].
func (p *points) Extent(x, y *chart.Extent) {
	x.Add(p.xs...)
	y.Add(p.ys...)
}

// Draw implements [chart.Mark].
func (p *points) Draw(a *chart.Area) {
	for i := range p.xs {
		a.Canvas.Point(a.X(p.xs[i]), a.Y(p.ys[i]), a.Pen)
		a.Hit(i, p.xs[i], p.ys[i])
	}
}

// Key implements [chart.Keyed]. The legend shows the shape of the points.
func (p *points) Key(pen chart.Pen) string { return pen.Shape.Glyph() }
