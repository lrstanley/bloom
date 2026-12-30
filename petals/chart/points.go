// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import "image/color"

// Points is a [Mark] with a point for each value, that aren't joined, as in
// a scatter plot. Make one with [NewPoints]:
//
//	chart.NewPlot(
//		chart.NewSeries("cached", chart.NewPoints(durations...).At(sizes...)),
//	).X(chart.Log()).Y(chart.Log()).Reach(chart.ReachNear)
//
// The values can be in any order.
type Points struct {
	data  samples
	dots  bool
	color func(i int, v float64) color.Color
}

// NewPoints returns points for values, at 0, 1, 2 and so on. A value that isn't
// a number has no point.
func NewPoints(values ...float64) *Points { return new(Points).SetValues(values...) }

// SetValues replaces the values. They keep the places from [Points.At] or
// [Points.Push], so set those again if there are more values now, or fewer.
func (p *Points) SetValues(values ...float64) *Points { p.data.set(values); return p }

// At sets where the points are along the x-axis.
func (p *Points) At(at ...float64) *Points { p.data.place(at); return p }

// Push adds a point at x, y. With [Points.Keep], the oldest one makes way for it.
func (p *Points) Push(x, y float64) *Points { p.data.push(x, y); return p }

// Keep sets how many points there are at most, as [Line.Keep] does.
func (p *Points) Keep(n int) *Points { p.data.limit(n); return p }

// Dots draws each point as a single dot of the plot's [Marker], in place of the
// [Shape] of its series, which takes a cell. It suits thousands of points. Only
// their color then says which series they're in.
func (p *Points) Dots(dots bool) *Points { p.dots = dots; return p }

// Color sets fn to return the color of each point, for example red for those over
// a limit, in place of the color of the series. i is the index of its value, v.
func (p *Points) Color(fn func(i int, v float64) color.Color) *Points { p.color = fn; return p }

// Key implements [Keyed].
func (p *Points) Key(pen Pen) string {
	if p.dots {
		return "•"
	}
	return pen.Shape.Glyph()
}

// Extent implements [Mark].
func (p *Points) Extent(x, y *Extent) { p.data.extent(x, y) }

// Draw implements [Mark].
func (p *Points) Draw(a *Area) {
	s, pen := &p.data, a.Pen
	for i := range s.len() {
		index, v := s.gone+i, s.ys[i]
		a.Hit(index, s.x(i), v)
		if p.color != nil && !a.faded {
			pen.Color = p.color(index, v)
		}
		if h := &a.hits[len(a.hits)-1]; p.dots {
			a.Canvas.Dot(h.at[0], h.at[1], pen.Color)
		} else {
			a.Canvas.Point(h.at[0], h.at[1], pen)
		}
	}
}
