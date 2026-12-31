// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"github.com/charmbracelet/x/ansi"
)

// History is a [Mark] that fills what's under its values, for how something went
// lately, such as the load of a machine. Make one with [NewHistory], and give it new
// values with [History.Push]:
//
//	cpu := chart.NewHistory().Keep(600).Ramp(chart.Heat)
//	plot := chart.NewPlot(chart.NewSeries("cpu", cpu)).
//		X(chart.Time().Last(60)).Y(chart.Linear().Range(0, 100)).Axes(chart.NoAxes)
//
// Its colors go from faint at zero to the full color of the series at the top, unless
// there's a [History.Ramp]. With [History.Down], it hangs from zero instead, for two
// that belong together, such as what's received and what's sent.
//
// Each column of dots shows the value in it that's the farthest from zero, so no peak is
// lost. As the values move on, they keep their columns, so the shape doesn't flicker.
type History struct {
	data                samples
	down, solid, labels bool
	ramp                func(style.Scope) Ramp

	columns []column // used again for each frame
	inks    []uint16
}

// NewHistory returns a history of values, at 0, 1, 2 and so on. A value that isn't
// a number leaves a gap.
func NewHistory(values ...float64) *History { return new(History).SetValues(values...) }

// SetValues replaces the values. They keep the places from [History.At] or
// [History.Push], so set those again if there are more values now, or fewer.
func (h *History) SetValues(values ...float64) *History { h.data.set(values); return h }

// At sets where the values are, for example at times from [Unix], in order.
func (h *History) At(at ...float64) *History { h.data.place(at); return h }

// Push adds value y at x to the end. With [History.Keep], the oldest one makes way for
// it.
func (h *History) Push(x, y float64) *History { h.data.push(x, y); return h }

// Keep sets how many values there are at most, as [Line.Keep] does.
func (h *History) Keep(n int) *History { h.data.limit(n); return h }

// Down makes the history hang from zero, rather than stand on it. With another that goes
// up, the two are mirrored, and share a scale, so that their sizes can be compared:
//
//	chart.NewPlot(
//		chart.NewSeries("rx", rx),
//		chart.NewSeries("tx", tx.Down(true)),
//	)
//
// The values stay positive, and are shown like that everywhere. Only the y-axis has them
// below zero, for example for the [Part] at a place on it. A [Scale.Range] or
// [Scale.Include] that starts at zero or more counts in both directions. A [Log] scale
// has no room for them.
//
// A [ZeroLine] sets the two apart, and [Scale.Split] gives each a scale of its own.
func (h *History) Down(down bool) *History { h.down = down; return h }

// Solid draws all of the history in the color of the series, whatever the height.
func (h *History) Solid(solid bool) *History { h.solid = solid; return h }

// Ramp sets fn to return the colors from zero up to the end of the scale, such as
// [Heat]. A mirrored history has the same colors at the same values. If there's only one
// row, each cell has the color of its value instead.
//
// The scope passed to fn is for the theme and the layer the plot is drawn on. A nil fn
// goes back to the color of the series.
func (h *History) Ramp(fn func(sc style.Scope) Ramp) *History { h.ramp = fn; return h }

// Labels writes the last value in sight and the highest one in the corners of the plot,
// at the top, or at the bottom for one that goes [History.Down]. It suits a plot with
// [NoAxes]. There's room for one history in each direction.
func (h *History) Labels(show bool) *History { h.labels = show; return h }

// Last returns the last value, for example for a title. It reports false if there is
// none, or if it isn't a number.
func (h *History) Last() (v float64, ok bool) {
	n := h.data.len()
	if n == 0 {
		return 0, false
	}
	v = h.data.ys[n-1]
	return v, finite(v)
}

// Peak returns the highest value, also of those that are out of sight. [History.Keep]
// limits how far back that goes. It reports false if there is none.
func (h *History) Peak() (v float64, ok bool) { return peak(h.data.ys[:h.data.len()]) }

func peak(vs []float64) (v float64, ok bool) {
	var e Extent
	e.Add(vs...)
	_, v, ok = e.Range()
	return v, ok
}

// Key implements [Keyed].
func (h *History) Key(Pen) string {
	if h.down {
		return "▀▀"
	}
	return "▄▄"
}

// Extent implements [Mark].
func (h *History) Extent(x, y *Extent) {
	if h.data.len() == 0 {
		return
	}
	if h.down {
		y.mirror.down = true
	} else {
		y.mirror.up = true
	}
	in := Extent{positive: y.positive}
	h.data.extent(x, &in)
	h.data.edges(x, &in, false)
	if lo, hi, ok := in.Range(); ok {
		y.Add(0, h.signed(lo), h.signed(hi))
	}
}

// signed returns where v is on the y-axis.
func (h *History) signed(v float64) float64 {
	if h.down {
		return -v
	}
	return v
}

// faintest is how far the color at zero is from the fill of the series to its color.
const faintest = 0.4

// column is what's in a column of dots.
type column struct {
	any         bool
	top, bottom float64 // the rows it covers, besides that of zero
	far         float64 // how far its value is from zero, as [History.heights] says
	index       int     // which value that is, or -1 if it's between two
}

func (c *column) add(y, far float64, index int) {
	if !c.any {
		*c = column{any: true, top: y, bottom: y, far: far, index: index}
		return
	}
	c.top, c.bottom = min(c.top, y), max(c.bottom, y)
	if far > c.far || c.index < 0 {
		c.far, c.index = far, index
	}
}

// columnsOf returns a function that gives the place of a value among the columns of a.
// Its whole part is the column.
//
// The columns are at multiples of what one of them stands for. When the scale moves on
// with new values, the older ones therefore move by whole columns, all at once.
func columnsOf(a *Area) func(x float64) float64 {
	lo, hi := a.XScale.Domain()
	per := (hi - lo) / float64(max(a.w-1, 1))
	if a.XScale.kind == logScale || !(per > 0) { //nolint:staticcheck // false for NaN too
		return func(x float64) float64 { return a.X(x) + 0.5 }
	}
	// The ends of a scale of times are so large that their distance isn't quite the same
	// each time. Without the last digits it is.
	unit := math.Pow(10, math.Floor(math.Log10(per))-4)
	per = math.Round(per/unit) * unit
	// Values are often right where a column starts, which rounding must not change.
	const slack = 1e-3
	end := math.Floor(hi/per + slack)
	return func(x float64) float64 { return x/per + slack - end + float64(a.w-1) }
}

// Draw implements [Mark].
func (h *History) Draw(a *Area) {
	s := &h.data
	if s.len() == 0 || a.w == 0 || a.h == 0 {
		return
	}
	first, from, to, last := s.reach(a)
	if first < from {
		h.hit(a, first, a.X(s.x(first)))
	}
	h.fill(a, from, to)
	h.paint(a)
	for i := range h.columns {
		if c := &h.columns[i]; c.any && c.index >= 0 {
			h.hit(a, c.index, float64(i))
		}
	}
	// Those just out of sight, for the keys to go on to.
	lo, hi := a.XScale.Domain()
	if from < to && s.x(from) < lo {
		h.hit(a, from, a.X(s.x(from)))
	}
	if from < to && s.x(to-1) > hi {
		h.hit(a, to-1, a.X(s.x(to-1)))
	}
	if last >= to {
		h.hit(a, last, a.X(s.x(last)))
	}
	if h.labels {
		h.label(a)
	}
}

// heights returns a function that says how far a value is from zero, where 1 is the
// farthest end of the scale.
func (h *History) heights(a *Area) func(v float64) float64 {
	zero := a.YScale.at(0)
	if math.IsNaN(zero) {
		zero = 0
	}
	zero = min(max(zero, 0), 1)
	most := max(zero, 1-zero)
	return func(v float64) float64 { return math.Abs(a.YScale.at(h.signed(v))-zero) / most }
}

// fill puts the values from one to the one before to in their columns.
func (h *History) fill(a *Area, from, to int) {
	s, place, height := &h.data, columnsOf(a), h.heights(a)
	h.columns = append(h.columns[:0], make([]column, a.w)...)
	on, px, py, pfar := false, 0.0, 0.0, 0.0 // the value before
	for i := from; i < to; i++ {
		x, y := place(s.x(i)), a.Y(h.signed(s.ys[i]))
		if !finite(x) || !finite(y) {
			on = false
			continue
		}
		far := height(s.ys[i])
		if c := math.Floor(x); c >= 0 && c < float64(a.w) {
			h.columns[int(c)].add(y, far, i)
		}
		if on && !s.loose() {
			// Those with no value of their own have what's between their neighbors'.
			for c := max(math.Floor(px)+1, 0); c < min(math.Floor(x), float64(a.w)); c++ {
				t := (c + 0.5 - px) / (x - px)
				h.columns[int(c)].add(py+(y-py)*t, pfar+(far-pfar)*t, -1)
			}
		}
		on, px, py, pfar = true, x, y, far
	}
}

// paint draws the columns.
func (h *History) paint(a *Area) {
	c, base := a.Canvas, a.Base()
	// Zero between two dots has the one above for what goes up, and the one below for
	// what goes down.
	up, down := int(math.Round(base-0.25)), int(math.Round(base+0.25))
	ramp := h.colors(a)
	_, rows := c.Cells()
	upRow, downRow := up/c.down, down/c.down
	longest := max(upRow, rows-1-downRow)
	if longest > 0 {
		h.inks = h.inks[:0]
		for row := range rows {
			far := max(upRow-row, row-downRow, 0)
			h.inks = append(h.inks, c.ink(ramp(float64(far)/float64(longest)))|behind)
		}
	}
	for x := range h.columns {
		col := &h.columns[x]
		if longest == 0 && x%c.across == 0 {
			far := 0.0
			for _, o := range h.columns[x:min(x+c.across, len(h.columns))] {
				far = max(far, o.far)
			}
			h.inks = h.inks[:0]
			for range rows { // one, or one for each direction
				h.inks = append(h.inks, c.ink(ramp(far))|behind)
			}
		}
		if !col.any {
			continue
		}
		if col.top < base || col.bottom <= base && !h.down {
			h.draw(c, a.zero, x, min(int(math.Round(max(col.top, 0))), up), up)
		}
		if col.bottom > base || col.top >= base && h.down {
			h.draw(c, a.zero, x, down, max(int(math.Round(min(col.bottom, float64(a.h-1)))), down))
		}
	}
}

// draw draws the dots of a column from one row to another.
func (h *History) draw(c *Canvas, zero, x, from, to int) {
	for y := from; y <= to; y++ {
		row := y / c.down
		if row == zero {
			continue // the line is there
		}
		c.set(x, y, h.inks[row])
		c.claim(row*c.cols + x/c.across)
	}
}

// colors returns the color at a height, which is from 0 to 1.
func (h *History) colors(a *Area) Ramp {
	switch {
	case h.solid || a.faded:
		return func(float64) color.Color { return a.Pen.Color }
	case h.ramp != nil:
		if r := h.ramp(a.scope); r != nil {
			return r
		}
	}
	// From where it still looks like the series, however low it is.
	from := a.Pen.Fill
	if blend.Mixable(from, a.Pen.Color) {
		from = blend.Mix(from, a.Pen.Color, faintest)
	}
	return NewRamp(from, a.Pen.Color)
}

// hit makes value i something to point at, in a column of dots.
func (h *History) hit(a *Area, i int, x float64) {
	v := h.signed(h.data.ys[i])
	a.HitRect(h.data.gone+i, h.data.x(i), v, x, a.Y(v), x, a.Base())
	p := &a.hits[len(a.hits)-1]
	p.at[0], p.dotted, p.down = x, true, h.down
}

// label writes the last value in sight and the highest one.
func (h *History) label(a *Area) {
	s := &h.data
	from, to := s.between(a.XScale.Domain())
	if from >= to {
		return
	}
	y := 0.0
	if h.down {
		y = float64(a.h - 1)
	}
	cols, _ := a.Canvas.Cells()
	if v := s.ys[to-1]; finite(v) {
		st, text := a.styles.Value, " "+a.YScale.Text(v)
		if h.ramp != nil && !h.solid && !a.faded {
			// In the color of its height, which says how it's doing.
			if c := h.colors(a)(h.heights(a)(v)); style.HasColor(c) {
				st = st.Foreground(c)
			}
		}
		a.Label(float64(a.w-1), y, bloom.End, text, st)
		cols -= ansi.StringWidth(text)
	}
	if v, ok := peak(s.ys[from:to]); ok {
		if text := "peak " + a.YScale.Text(v) + " "; ansi.StringWidth(text) <= cols {
			a.Label(0, y, bloom.Start, text, a.styles.Label)
		}
	}
}
