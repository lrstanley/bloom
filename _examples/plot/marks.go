// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"

	"bloomfx.dev/petals/chart"
)

// The marks of the tour, besides the petal's own bars. A mark says which values
// it covers, so that the plot can fit its scales to them, and draws them. The
// plot does the rest.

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
