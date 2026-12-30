// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import "math"

// Line is a [Mark] that joins values with a line. Make one with [NewLine]:
//
//	chart.NewPlot(
//		chart.NewSeries("p99", chart.NewLine(p99...).At(times...)),
//		chart.NewSeries("p50", chart.NewLine(p50...).At(times...)),
//	).X(chart.Time())
//
// It can grow while it's shown, with [Line.Push].
type Line struct {
	data       samples
	step, area bool
}

// NewLine returns a line through values, at 0, 1, 2 and so on. A value that isn't
// a number, or has no place on the scale, leaves a gap.
func NewLine(values ...float64) *Line { return new(Line).SetValues(values...) }

// SetValues replaces the values. They keep the places from [Line.At] or
// [Line.Push], so set those again if there are more values now, or fewer.
func (l *Line) SetValues(values ...float64) *Line { l.data.set(values); return l }

// At sets where the values are, for example at times from [Unix]. The line joins
// them in the order they're given in. If their places are in order too, which
// they nearly always are, a line with a lot of values is much faster to draw.
func (l *Line) At(at ...float64) *Line { l.data.place(at); return l }

// Push adds value y at x to the end of the line. With [Line.Keep], the oldest one
// makes way for it.
func (l *Line) Push(x, y float64) *Line { l.data.push(x, y); return l }

// Keep sets how many values the line has at most. The first ones are dropped.
// They still count for a [Datum]'s Index, so that a value keeps its own. The
// default is 0, for no limit.
func (l *Line) Keep(n int) *Line { l.data.limit(n); return l }

// Step draws the line as steps: each value stays the same until the next. It suits
// what changes at once, such as a price or the size of a pool.
func (l *Line) Step(step bool) *Line { l.step = step; return l }

// Area fills what's between the line and zero, which the scale then covers too.
func (l *Line) Area(area bool) *Line { l.area = area; return l }

// Extent implements [Mark].
func (l *Line) Extent(x, y *Extent) {
	s := &l.data
	s.extent(x, y)
	if l.area && s.len() > 0 {
		y.Add(0)
	}
	lo, hi := x.Within()
	if s.loose() || lo > hi {
		return
	}
	// Where the line comes into sight, and where it leaves.
	from, to := s.between(lo, hi)
	if from > 0 && from < s.len() {
		y.Add(l.valueBetween(from-1, lo, x.positive, y.positive))
	}
	if to > 0 && to < s.len() {
		y.Add(l.valueBetween(to-1, hi, x.positive, y.positive))
	}
}

// valueBetween returns the value of the line at x, which is from value i to the next.
// A line is straight on the screen, so on a log scale it isn't in values.
func (l *Line) valueBetween(i int, x float64, logX, logY bool) float64 {
	x0, x1, y0, y1 := l.data.x(i), l.data.x(i+1), l.data.ys[i], l.data.ys[i+1]
	if l.step || x1 <= x0 {
		return y0
	}
	if logX {
		x, x0, x1 = math.Log10(x), math.Log10(x0), math.Log10(x1)
	}
	if logY {
		return math.Pow(10, math.Log10(y0)+(math.Log10(y1)-math.Log10(y0))*(x-x0)/(x1-x0))
	}
	return y0 + (y1-y0)*(x-x0)/(x1-x0)
}

// Draw implements [Mark].
func (l *Line) Draw(a *Area) {
	s := &l.data
	n := s.len()
	// The values just out of sight are joined to those in sight.
	from, to := s.between(a.XScale.Domain())
	from, to = max(from-1, 0), min(to+1, n)
	// The keys go to the nearest ones on each side, past a gap.
	for from > 0 && !finite(a.YScale.At(s.ys[from])) {
		from--
	}
	for to < n && !finite(a.YScale.At(s.ys[to-1])) {
		to++
	}
	// The first and the last that can be brought into sight, for the keys to go to.
	first, last := s.between(a.full.lo, a.full.hi)
	for first < last && !finite(a.YScale.At(s.ys[first])) {
		first++
	}
	for last > first && !finite(a.YScale.At(s.ys[last-1])) {
		last--
	}
	last--
	if first < from {
		a.Hit(s.gone+first, s.x(first), s.ys[first])
	}
	t := trace{area: a, line: l}
	for i := from; i < to; i++ {
		a.Hit(s.gone+i, s.x(i), s.ys[i])
		h := &a.hits[len(a.hits)-1]
		t.to(h.at[0], h.at[1])
	}
	t.end()
	if last >= to {
		a.Hit(s.gone+last, s.x(last), s.ys[last])
	}
}

// trace draws a line from one place to the next. Those in the same column of dots
// are drawn at once, since there can be thousands.
type trace struct {
	area *Area
	line *Line

	on     bool    // there's a place to go on from
	joined bool    // to the one before it
	x, y   float64 // the last place
	lo, hi float64 // the rows it covers in its column
}

func (t *trace) to(x, y float64) {
	switch {
	case !finite(x) || !finite(y):
		t.end()
		return
	case t.on && math.Round(x) == math.Round(t.x):
		t.lo, t.hi = min(t.lo, y), max(t.hi, y)
		t.x, t.y = x, y
		return
	case t.on:
		t.column()
		t.join(x, y)
	}
	t.joined = t.on
	t.on, t.x, t.y, t.lo, t.hi = true, x, y, y, y
}

// end ends the line, which starts again elsewhere.
func (t *trace) end() {
	if t.on {
		t.column()
		if pen := t.area.Pen; !t.joined && t.lo == t.hi {
			// It's all alone, so there's no line to see it by.
			t.area.Canvas.Dot(t.x, t.y, pen.Color)
		}
	}
	t.on, t.joined = false, false
}

// column draws what's in the column of the last place.
func (t *trace) column() {
	if t.lo < t.hi {
		t.area.Canvas.Line(t.x, t.lo, t.x, t.hi, t.area.Pen)
	}
	if t.line.area {
		base := t.area.Base()
		t.area.Canvas.Fill(t.x, min(t.lo, base), t.x, max(t.hi, base), t.area.Pen.Fill)
	}
}

// join draws the line from the last place to x, y.
func (t *trace) join(x, y float64) {
	c, pen := t.area.Canvas, t.area.Pen
	if t.line.step {
		c.Line(t.x, t.y, x, t.y, pen)
		c.Line(x, t.y, x, y, pen)
	} else {
		c.Line(t.x, t.y, x, y, pen)
	}
	if !t.line.area {
		return
	}
	base := t.area.Base()
	first, last := math.Round(min(t.x, x)), math.Round(max(t.x, x))
	for at := max(first, 0); at <= min(last, float64(t.area.w-1)); at++ {
		top := t.y
		if !t.line.step {
			top += (y - t.y) * min(max((at-t.x)/(x-t.x), 0), 1)
		}
		c.Fill(at, top, at, base, pen.Fill)
	}
}
