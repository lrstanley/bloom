// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"slices"
	"time"
)

// scaleKind is how a [Scale] spaces its values.
type scaleKind uint8

const (
	linearScale scaleKind = iota
	logScale
	timeScale
	durationScale
	categoryScale
)

// Scale turns values into places along an axis. It also picks the values that
// get a tick, and writes them. Make one with [Linear], [Log], [Time],
// [Duration] or [Categories].
//
// A scale fits the data, unless [Scale.Range] sets where it starts and ends.
// The methods that change a scale return the changed one, and leave the
// original as it is.
type Scale struct {
	kind   scaleKind
	lo, hi float64
	fixed  bool      // Range or Fit set lo and hi
	empty  bool      // it was fitted to no data at all
	keep   []float64 // values from Include
	last   float64   // how much of the end it fits, or 0 for everything
	format func(v float64) string
	loc    *time.Location
	names  []string // of categories
	flip   bool     // it starts at the other end
}

// Linear returns a scale with even steps between numbers.
func Linear() Scale { return Scale{} }

// Log returns a scale on which every power of ten takes the same room. Use it
// for values of very different sizes, such as latencies. It has no place for
// zero or less.
func Log() Scale { return Scale{kind: logScale} }

// Time returns a scale of points in time, whose values are from [Unix]. Its
// ticks are at round times in the local time zone, or the one that
// [Scale.In] sets.
func Time() Scale { return Scale{kind: timeScale} }

// Duration returns a scale of lengths of time, whose values are in seconds, as
// [time.Duration.Seconds] gives them. Its ticks are at round durations, such
// as 30s and 1m.
func Duration() Scale { return Scale{kind: durationScale} }

// Categories returns a scale of things with a name, such as the bars of a chart.
// Their values are 0, 1, 2 and so on, in the order of names. Each takes the same
// room, with its name in the middle.
//
// On the y-axis, the first is at the top, and [Bars] go across from it.
func Categories(names ...string) Scale { return Scale{kind: categoryScale, names: names} }

// Unix returns t as a value for a [Time] scale, in seconds since 1970. It
// keeps t to about a microsecond.
func Unix(t time.Time) float64 { return float64(t.Unix()) + float64(t.Nanosecond())/1e9 }

// timeOf returns the time of a value from [Unix].
func (s Scale) timeOf(v float64) time.Time {
	sec := math.Floor(v)
	// Round off what the float64 doesn't hold, or 0.25s could become 0.249s.
	t := time.Unix(int64(sec), int64(math.Round((v-sec)*1e6))*1e3)
	if s.loc != nil {
		return t.In(s.loc)
	}
	return t
}

// Range sets where the scale starts and ends, whatever the data. What's
// outside isn't drawn. A log scale can't start at zero or less, so it then
// starts at a thousandth of its end.
func (s Scale) Range(lo, hi float64) Scale {
	if !finite(lo) || !finite(hi) {
		return s
	}
	if lo > hi {
		lo, hi = hi, lo
	}
	if s.kind == logScale {
		if hi <= 0 {
			lo, hi = 1, 10
		}
		if lo <= 0 {
			lo = hi / 1000
		}
	}
	// Keep to numbers that can be added up, and to years that have a date.
	limit := math.MaxFloat64 / 4
	if s.kind == timeScale {
		limit = 1e11
	}
	lo, hi = min(max(lo, -limit), limit), min(max(hi, -limit), limit)
	if hi-lo <= 1e-14*max(math.Abs(lo), math.Abs(hi), 1e-280) {
		lo, hi = s.around(lo)
	}
	s.lo, s.hi, s.fixed, s.empty = lo, hi, true, false
	return s
}

// around returns a range for data that's all at v.
func (s Scale) around(v float64) (lo, hi float64) {
	switch {
	case s.kind == logScale:
		return v / 2, v * 2
	case s.kind == timeScale:
		return v - 30, v + 30
	case v == 0:
		return 0, 1
	}
	return v - math.Abs(v)/10, v + math.Abs(v)/10
}

// Include makes the scale cover vs too when it fits the data. With zero, for
// example, the axis starts at zero even if all of the data is far above it.
func (s Scale) Include(vs ...float64) Scale {
	s.keep = slices.Concat(s.keep, vs)
	return s
}

// Last makes the scale fit only the last span of the data, such as ten minutes
// with [Time]:
//
//	chart.Time().Last((10 * time.Minute).Seconds())
//
// As new data come in at the end, the older data move on and out of sight. The
// scale is as long before there's enough to fill it, so they always move at the
// same pace. With [Plot.Zoom], the user can go back to what's out of sight.
// A span of 0 fits all of the data.
func (s Scale) Last(span float64) Scale {
	if s.last = 0; finite(span) {
		s.last = max(span, 0)
	}
	return s
}

// Format sets fn to write a value, for the ticks and for the value under the
// pointer. By default, numbers are written like 2.5 or 12k, times like 14:05
// or Mar 4, and durations like 250ms or 1h30m.
func (s Scale) Format(fn func(v float64) string) Scale { s.format = fn; return s }

// In sets the time zone of a [Time] scale. The default is the local one.
func (s Scale) In(loc *time.Location) Scale { s.loc = loc; return s }

// Extent returns an empty [Extent] that takes the values this scale has
// a place for.
func (s Scale) Extent() Extent {
	return Extent{positive: s.kind == logScale, categories: s.kind == categoryScale}
}

// Fit returns the scale with its range fitted to e. A scale that has a
// [Scale.Range] stays as it is.
func (s Scale) Fit(e Extent) Scale {
	if s.fixed {
		return s
	}
	e.Add(s.keep...)
	if n := len(s.names); n > 0 {
		e.Add(-0.5, float64(n)-0.5)
	}
	lo, hi, ok := e.Range()
	if !ok {
		s = s.Range(1, 10)
		s.empty = true
		return s
	}
	if s.last > 0 {
		lo = hi - s.last
	}
	return s.Range(lo, hi)
}

// Domain returns where the scale starts and ends. It's known once the scale is
// fitted, as those of an [Area] are.
func (s Scale) Domain() (lo, hi float64) { return s.lo, s.hi }

// At returns how far along the scale v is. It's 0 at the start and 1 at the
// end, and less or more for a value outside. For a value with no place, such as
// zero on a log scale, it's NaN.
func (s Scale) At(v float64) float64 {
	if s.kind == logScale {
		if v <= 0 {
			return math.NaN()
		}
		lo := math.Log10(s.lo)
		return (math.Log10(v) - lo) / (math.Log10(s.hi) - lo)
	}
	at := (v - s.lo) / (s.hi - s.lo)
	if s.flip {
		return 1 - at
	}
	return at
}

// Value returns the value at a place along the scale. It's the opposite of
// [Scale.At].
func (s Scale) Value(at float64) float64 {
	if s.kind == logScale {
		lo := math.Log10(s.lo)
		return math.Pow(10, lo+at*(math.Log10(s.hi)-lo))
	}
	if s.flip {
		at = 1 - at
	}
	return s.lo + at*(s.hi-s.lo)
}

// even returns a scale of categories with each of them n cells long, for an
// axis of cells, so that they're all drawn alike. What's left goes to the ends.
// If that's a lot, the scale stays as it is.
func (s Scale) even(cells int) Scale {
	count := s.hi - s.lo
	n := math.Floor(float64(cells)/count + slack)
	left := float64(cells) - n*count
	if s.kind != categoryScale || n < 1 || left > float64(cells)/6 {
		return s
	}
	before := math.Floor(left/2) / n
	s.lo, s.hi = s.lo-before, s.lo-before+float64(cells)/n
	return s
}

// room returns the scale with its end moved out, so that v is at least n of
// cells away from it. If v is below zero, it moves the start instead. Only
// scales of numbers and durations can.
func (s Scale) room(v float64, n, cells int) Scale {
	if (s.kind != linearScale && s.kind != durationScale) || n*2 > cells {
		return s
	}
	// How much longer the part up to v becomes with the room.
	grow := float64(cells) / float64(cells-n)
	if v < 0 {
		s.lo = min(s.lo, s.hi-(s.hi-v)*grow)
	} else {
		s.hi = max(s.hi, s.lo+(v-s.lo)*grow)
	}
	return s
}

// Extent is the range that some values cover. Marks add their data to one, to
// have the scales fit it. Get an empty one from [Scale.Extent].
type Extent struct {
	lo, hi   float64
	any      bool // it has a value
	positive bool
	// categories is whether its scale has names, so that bars know which way
	// they go.
	categories bool

	limited  bool // from and to are known
	from, to float64
}

// Within returns the part of the axis that's in sight, where that's known before
// the scales are fitted, as when the user has zoomed in. Otherwise it's from
// negative to positive infinity. A mark should add to the other extent only the
// values that are in this part, so that the other scale fits what's in sight.
//
// lo can be more than hi, which nothing is within. The plot then only wants to
// know what the mark covers along this axis.
func (e *Extent) Within() (lo, hi float64) {
	if !e.limited {
		return math.Inf(-1), math.Inf(1)
	}
	return e.from, e.to
}

// within limits what the marks add to the other extent.
func (e *Extent) within(lo, hi float64) { e.limited, e.from, e.to = true, lo, hi }

// Add widens the extent to cover vs. It skips infinite values, those that
// aren't a number, and those that its scale has no place for.
func (e *Extent) Add(vs ...float64) {
	for _, v := range vs {
		if !finite(v) || (e.positive && v <= 0) {
			continue
		}
		if !e.any {
			e.lo, e.hi, e.any = v, v, true
			continue
		}
		e.lo, e.hi = min(e.lo, v), max(e.hi, v)
	}
}

// Range returns the smallest and the largest value. It reports false if there
// was none.
func (e *Extent) Range() (lo, hi float64, ok bool) { return e.lo, e.hi, e.any }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
