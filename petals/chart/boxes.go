// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"slices"

	"bloomfx.dev/petals/internal/blend"
)

// Quartiles say how values are spread: the lowest and the highest one, and those that a
// quarter, half and three quarters of them are below.
type Quartiles struct{ Min, Q1, Median, Q3, Max float64 }

// QuartilesOf returns the quartiles of values. Those that aren't a number don't count. If
// there are none, neither are the quartiles numbers, and [Boxes] don't draw them.
func QuartilesOf(values ...float64) Quartiles {
	vs := slices.DeleteFunc(slices.Clone(values), func(v float64) bool { return !finite(v) })
	slices.Sort(vs)
	at := func(part float64) float64 {
		if len(vs) == 0 {
			return math.NaN()
		}
		i, k := math.Modf(part * float64(len(vs)-1))
		v := vs[int(i)]
		if k > 0 {
			v += (vs[int(i)+1] - v) * k
		}
		return v
	}
	return Quartiles{Min: at(0), Q1: at(0.25), Median: at(0.5), Q3: at(0.75), Max: at(1)}
}

// Boxes are a [Mark] with a box plot for each place, which compares how the values of
// several things are spread, such as the latency of some routes. Make them with [NewBoxes]:
//
//	chart.NewPlot(chart.NewSeries("", chart.NewBoxes(
//		chart.QuartilesOf(orders...), chart.QuartilesOf(search...),
//	))).X(chart.Categories("orders", "search"))
//
// The box has the half of the values that are in the middle, with a line at the one that's
// right in the middle. Thin lines go on to the lowest and the highest one. They're side by
// side, and across, when [Bars] would be, and [Plot.BarSize] sets how wide they are.
type Boxes struct {
	boxes []Quartiles
	at    []float64
}

// NewBoxes returns a box for each of qs, at 0, 1, 2 and so on, which are the places of
// [Categories].
func NewBoxes(qs ...Quartiles) *Boxes { return &Boxes{boxes: qs} }

// SetValues replaces the boxes.
func (b *Boxes) SetValues(qs ...Quartiles) *Boxes { b.boxes = qs; return b }

// At sets where the boxes are, for example at times from [Unix], in order.
func (b *Boxes) At(at ...float64) *Boxes { b.at = at; return b }

// Key implements [Keyed].
func (b *Boxes) Key(Pen) string { return Square.Glyph() }

// Details implements [Detailed].
func (b *Boxes) Details(index int) []Detail {
	if index < 0 || index >= len(b.boxes) {
		return nil
	}
	q := b.boxes[index]
	return []Detail{{"max", q.Max}, {"q3", q.Q3}, {"median", q.Median}, {"q1", q.Q1}, {"min", q.Min}}
}

// bars returns bars at the places of the boxes, without values. They're what the boxes
// share their room with.
func (b *Boxes) bars() *Bars {
	none := make([]float64, len(b.boxes))
	for i := range none {
		none[i] = math.NaN()
	}
	return &Bars{values: none, at: b.at}
}

// group returns the boxes as the only ones in a plot.
func (b *Boxes) group(series int, sideways bool) *barGroup {
	g := &barGroup{sideways: sideways}
	g.add(series, b.bars())
	g.arrange()
	return g
}

func (q *Quartiles) whole() bool {
	return finite(q.Min) && finite(q.Q1) && finite(q.Median) && finite(q.Q3) && finite(q.Max)
}

// Extent implements [Mark].
func (b *Boxes) Extent(x, y *Extent) {
	g := b.group(0, y.categories && !x.categories)
	if g.sideways {
		x, y = y, x
	}
	lo, hi := x.Within()
	for i, p := range g.pieces[0] {
		q := &b.boxes[i]
		if !q.whole() || !finite(p.at) {
			continue
		}
		from, to := p.at-g.step/2, p.at+g.step/2
		x.Add(from, to)
		if to > lo && from < hi {
			y.Add(q.Min, q.Q1, q.Q3, q.Max)
		}
	}
}

// Draw implements [Mark].
func (b *Boxes) Draw(a *Area) {
	g := a.bars
	if g == nil || g.lane(a.series) < 0 { // it's inside of another mark
		g = b.group(a.series, sideways(&a.XScale, &a.YScale))
	}
	c, lane := a.Canvas, g.lane(a.series)
	c.bars.sideways = g.sideways
	r := g.ruler(a)
	s := g.slot(r.cells(g.step))
	// The thin lines need a middle.
	width := s.width - (s.width+1)%2
	// In a box of its own color, the line in the middle is a gap.
	cut := !blend.Apart(a.Pen.Fill, a.Pen.Color)
	body := paint{color: a.Pen.Fill}
	if cut {
		body = paint{color: a.Pen.Color, dash: a.Pen.Dash}
	}
	for i, p := range g.pieces[lane] {
		q := &b.boxes[i]
		mid := r.mid(p.at)
		if !q.whole() || !finite(mid) {
			continue
		}
		first := s.start(mid, lane%s.n) + (s.width-width)/2
		// The box has whole cells, as no glyph has an end of it and the thin line there. It
		// has the one of the median, so that there always is one.
		at := min(r.end(q.Median, 1), r.long*eighths-1) / eighths * eighths
		from, to := min(r.end(q.Q1, eighths), at), max(r.end(q.Q3, eighths), at+eighths)
		g.hit(a, i, q.Median, p.at, mid, s, first, r.end(q.Min, 1), r.end(q.Max, 1))
		c.bar(first, width, from, to, body)
		c.whisker(first+width/2, r.end(q.Min, 1), from, a.Pen)
		c.whisker(first+width/2, to, r.end(q.Max, 1), a.Pen)
		c.median(first, width, r.end(q.Median, 1), a.Pen, cut)
	}
}

// whisker draws a thin line from one eighth to another, if that's farther.
func (c *Canvas) whisker(lane, from, to int, pen Pen) {
	const half = eighths / 2
	first, last := from/half, int(math.Round(float64(to)/half))-1
	if first > last {
		return
	}
	if !c.bars.sideways {
		first, last = c.rows*2-1-last, c.rows*2-1-first
	}
	c.stem(lane, first, last, c.bars.sideways, thinStem, pen.Color)
}

// median draws a line across a bar at an eighth, or cuts it out.
func (c *Canvas) median(lane, width, at int, pen Pen, cut bool) {
	long := c.rows
	if c.bars.sideways {
		long = c.cols
	}
	at = min(max(at, 0), long*eighths-1)
	for l := lane; l < lane+width; l++ {
		x, y, level := l, c.rows-1-at/eighths, 1+(eighths-1-at%eighths)*3/eighths
		if c.bars.sideways {
			x, y, level = at/eighths, l, 0
			c.stem(x, y*2, y*2+1, false, thickStem, pen.Color)
		} else {
			c.stem(y, x*2, x*2+1, true, thickStem, pen.Color)
		}
		if x >= 0 && x < c.cols && y >= 0 && y < c.rows {
			s := &c.stems[y*c.cols+x]
			s.level, s.cut = uint8(level), cut //nolint:gosec // from 0 to 3
		}
	}
}
