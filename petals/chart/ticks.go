// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"slices"
	"time"

	"bloomfx.dev/petals/internal/elapsed"
)

// Tick is a value marked on an axis, with its label.
type Tick struct {
	Value float64
	Label string
}

// maxTicks is the most ticks a scale returns.
const maxTicks = 1000

// slack is how far off a multiple of a step may be, in steps, and still count
// as one.
const slack = 1e-9

// step is the distance between ticks, which is n×10^exp.
type step struct{ n, exp int }

func (s step) size() float64 { return s.times(1) }

// times returns k steps. Dividing by a power of ten gives the float64 nearest
// to the decimal, such as 0.3, which multiplying by 0.1 wouldn't.
func (s step) times(k float64) float64 {
	if s.exp < 0 {
		return k * float64(s.n) / math.Pow10(-s.exp)
	}
	return k * float64(s.n) * math.Pow10(s.exp)
}

// multiples returns the multiples of size from lo to hi as the first and the last
// of them.
func multiples(lo, hi, size float64) (first, last float64) {
	return math.Ceil(lo/size - slack), math.Floor(hi/size + slack)
}

// decimalStep returns the smallest of 1, 2 and 5 times a power of ten that
// has at most n multiples from lo to hi.
func decimalStep(lo, hi float64, n int) step {
	exp := int(math.Floor(math.Log10((hi-lo)/float64(n)))) - 1
	for ; ; exp++ {
		for _, m := range [...]int{1, 2, 5} {
			s := step{m, exp}
			if first, last := multiples(lo, hi, s.size()); last-first < float64(n) {
				return s
			}
		}
	}
}

// durationSteps are the steps from a second up to a day, in seconds.
var durationSteps = [...]int{
	1, 2, 5, 10, 15, 30,
	60, 2 * 60, 5 * 60, 10 * 60, 15 * 60, 30 * 60,
	3600, 2 * 3600, 3 * 3600, 6 * 3600, 12 * 3600,
}

const (
	day      = 24 * 60 * 60
	yearDays = 365.2425
)

// durationStep returns the smallest round duration that has at most n multiples
// from lo to hi. From a day up, it's in days.
func durationStep(lo, hi float64, n int) (s step, unit float64) {
	if s = decimalStep(lo, hi, n); s.exp < 0 {
		return s, 1
	}
	for _, sec := range durationSteps {
		if first, last := multiples(lo, hi, float64(sec)); last-first < float64(n) {
			return step{sec, 0}, 1
		}
	}
	if s = decimalStep(lo/day, hi/day, n); s.exp < 0 {
		s = step{1, 0}
	}
	return s, day
}

// Nice returns the scale with its ends moved out to where there are ticks,
// if it can have n of them, or three if zero is between its ends. A scale of [Time]
// stays as it is.
func (s Scale) Nice(n int) Scale {
	if s.lo < 0 && s.hi > 0 && n == 2 {
		n = 3 // zero is always one, so with only two the ends would move out forever
	}
	n = min(n, maxTicks)
	if s.split && s.mirror.halves() && !s.empty && n > 2 {
		up, down := s.half(false).Nice((n+1)/2), s.half(true).Nice((n+1)/2)
		s.lo, s.hi = -down.hi, up.hi
		return s
	}
	if n < 2 || s.empty || !(s.lo < s.hi) { //nolint:staticcheck // false for NaN too
		return s
	}
	switch s.kind {
	case timeScale, categoryScale:
		return s
	case logScale:
		s.lo = math.Pow(10, math.Floor(math.Log10(s.lo)+slack))
		s.hi = max(math.Pow(10, math.Ceil(math.Log10(s.hi)-slack)), s.lo*10)
		return s
	case linearScale, durationScale:
	}
	// The wider range can need a larger step, whose multiples are elsewhere.
	from, to := s.lo, s.hi
	for range 10 {
		st, unit := s.stepFor(n)
		first, last := math.Floor(from/unit/st.size()+slack), math.Ceil(to/unit/st.size()-slack)
		lo, hi := st.times(first)*unit+0, st.times(last)*unit
		if lo == s.lo && hi == s.hi || !finite(lo) || !finite(hi) {
			break
		}
		s.lo, s.hi = lo, hi
	}
	return s
}

// half returns the scale of what goes up, or of what goes down, which has a scale of its
// own. It starts at zero.
func (s Scale) half(down bool) Scale {
	hi := s.hi
	if down {
		hi = -s.lo
	}
	s.split, s.times, s.mirror = false, 0, mirror{}
	if hi <= 0 { // nothing goes there, which still has a place
		hi = 1
	}
	s.lo, s.hi = 0, hi
	return s
}

func (s Scale) stepFor(n int) (st step, unit float64) {
	if s.kind == durationScale {
		return durationStep(s.lo, s.hi, n)
	}
	return decimalStep(s.lo, s.hi, n), 1
}

// Ticks returns up to n round values along the scale, in order. There are none
// on a scale fitted to no data.
func (s Scale) Ticks(n int) []Tick {
	n = min(n, maxTicks)
	if n < 1 || s.empty || !(s.lo < s.hi) { //nolint:staticcheck // false for NaN too
		return nil
	}
	if s.times > 0 && s.lo < 0 && s.hi > 0 {
		// Each half has round values of its own.
		up, down := s.half(false).Ticks((n+1)/2), s.half(true).Ticks((n+1)/2)
		slices.Reverse(down)
		out := down[:max(len(down)-1, 0)] // zero is in both
		for i := range out {
			out[i].Value = -out[i].Value
		}
		return append(out, up...)
	}
	var out []Tick
	least := math.Inf(-1) // the smallest exponent of a step, for how many decimals to show
	switch s.kind {
	case timeScale:
		return s.timeTicks(n)
	case categoryScale:
		return s.categoryTicks(n)
	case logScale:
		out = s.decades(n)
	case linearScale, durationScale:
	}
	if out == nil {
		st, unit := s.stepFor(n)
		first, last := multiples(s.lo/unit, s.hi/unit, st.size())
		out = make([]Tick, 0, n)
		for i := 0; i < n && first+float64(i) <= last; i++ {
			out = append(out, Tick{Value: st.times(first+float64(i))*unit + 0}) // adding 0 turns -0 into 0
		}
		least = float64(st.exp)
	}
	s.label(out, least)
	return out
}

// label writes the labels of ticks that are numbers or durations.
func (s Scale) label(ts []Tick, exp float64) {
	most := 0.0
	for _, t := range ts {
		most = max(most, math.Abs(t.Value))
	}
	for i := range ts {
		v := ts[i].Value
		if s.mirror.down {
			v = math.Abs(v)
		}
		switch {
		case s.format != nil:
			ts[i].Label = s.format(v)
		case s.kind == durationScale:
			ts[i].Label = elapsed.Exact(v, math.Pow(10, exp))
		case s.kind == logScale && math.IsInf(exp, -1):
			ts[i].Label = numberText(v, math.Floor(math.Log10(v)+slack), most >= compactFrom)
		default:
			ts[i].Label = compactText(v, exp, most)
		}
	}
}

// categoryTicks returns up to n of the categories, evenly spaced from the first
// on.
func (s Scale) categoryTicks(n int) []Tick {
	first, last := max(int(math.Ceil(s.lo-slack)), 0), min(int(math.Floor(s.hi+slack)), len(s.names)-1)
	var out []Tick
	for i, every := first, max((last-first+n)/n, 1); i <= last; i += every {
		out = append(out, Tick{Value: float64(i), Label: s.Text(float64(i))})
	}
	return out
}

// decades returns the ticks of a log scale: powers of ten, with 2 and 5 times
// each if there's room. It returns nil if the scale covers so little that even steps
// suit it better.
func (s Scale) decades(n int) []Tick {
	from, to := multiples(math.Log10(s.lo), math.Log10(s.hi), 1)
	count := int(to-from) + 1
	if count < 2 {
		// Even steps would all be at the end of a scale that's zoomed in.
		if out := s.powers(from, to, 1, 1, 2, 5); len(out) >= 3 && len(out) <= n {
			return out
		}
		return nil
	}
	if count <= n/2 {
		if out := s.powers(from, to, 1, 1, 2, 5); len(out) <= n {
			return out
		}
	}
	return s.powers(from, to, (count+n-1)/n, 1)
}

// powers returns ticks at each of between times the powers of ten from from to
// to, or those on the scale. It leaves out those that aren't a multiple of
// every.
func (s Scale) powers(from, to float64, every int, between ...float64) []Tick {
	var out []Tick
	for e := int(from) - 1; e <= int(to); e++ {
		if e%every != 0 {
			continue
		}
		for _, m := range between {
			v := m * math.Pow10(e)
			if e < 0 {
				v = m / math.Pow10(-e)
			}
			if v >= s.lo*(1-slack) && v <= s.hi*(1+slack) {
				out = append(out, Tick{Value: v})
			}
		}
	}
	return out
}

// calendar is the distance between ticks in time. One of its fields is set.
type calendar struct {
	sec                 float64 // up to 12 hours
	days, months, years int
}

// length returns about how many seconds the step takes.
func (c calendar) length() float64 {
	return c.sec + day*(float64(c.days)+yearDays*(float64(c.months)/12+float64(c.years)))
}

var calendarSteps = func() (out []calendar) {
	for _, sec := range durationSteps {
		out = append(out, calendar{sec: float64(sec)})
	}
	return append(out, calendar{days: 1}, calendar{days: 2}, calendar{days: 7}, calendar{days: 14},
		calendar{months: 1}, calendar{months: 2}, calendar{months: 3}, calendar{months: 6}, calendar{years: 1})
}()

// timeTicks returns up to n round times along the scale.
func (s Scale) timeTicks(n int) []Tick {
	// Count from a whole second, because a float64 of all of the seconds since
	// 1970 has no room for steps much smaller than one.
	base := math.Floor(s.lo)
	if st := decimalStep(s.lo-base, s.hi-base, n); st.exp < 0 {
		first, last := multiples(s.lo-base, s.hi-base, st.size())
		var out []Tick
		for k := first; k <= last; k++ {
			v := base + st.times(k)
			out = append(out, Tick{Value: v, Label: s.tickText(v, calendar{sec: st.size()})})
		}
		return out
	}
	for _, c := range calendarSteps {
		if (s.hi-s.lo)/c.length() > float64(n)+1 {
			continue
		}
		if out, ok := s.walk(c, n); ok {
			return out
		}
	}
	years := decimalStep(0, (s.hi-s.lo)/(day*yearDays), n)
	for {
		c := calendar{years: max(int(years.size()), 1)}
		if out, ok := s.walk(c, n); ok {
			return out
		}
		years.exp++
	}
}

// walk returns the ticks that are c apart. It reports false if there are more
// than n.
func (s Scale) walk(c calendar, n int) ([]Tick, bool) {
	start := s.timeOf(s.lo)
	y, m, d := start.Date()
	loc := start.Location()
	at := func(k int) time.Time { return time.Date(y, m, d, 0, 0, k*int(c.sec), 0, loc) }
	switch {
	case c.years > 0:
		y -= ((y % c.years) + c.years) % c.years
		at = func(k int) time.Time { return midnight(y+k*c.years, 1, 1, loc) }
	case c.months > 0:
		m -= (m - 1) % time.Month(c.months)
		at = func(k int) time.Time { return midnight(y, m+time.Month(k*c.months), 1, loc) }
	case c.days > 0:
		// Count days from a Monday, so that weeks start on one, and the ticks
		// stay on the same days as the scale moves on.
		monday := time.Date(1970, 1, 5, 0, 0, 0, 0, time.UTC)
		days := int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Sub(monday).Hours() / 24)
		d -= ((days % c.days) + c.days) % c.days
		at = func(k int) time.Time { return midnight(y, m, d+k*c.days, loc) }
	case c.sec <= 3600:
		// On these, clocks agree around a change to or from summer time, but
		// counting from midnight would skip the hour that comes twice.
		_, offset := start.Zone()
		first := math.Ceil((s.lo+float64(offset))/c.sec-slack)*c.sec - float64(offset)
		at = func(k int) time.Time { return time.Unix(int64(first)+int64(k)*int64(c.sec), 0).In(loc) }
	}
	var out []Tick
	for k := 0; ; k++ {
		v := Unix(at(k))
		if v > s.hi {
			return out, true
		}
		// The hour skipped for summer time gives the same time twice.
		if v < s.lo || (len(out) > 0 && v <= out[len(out)-1].Value) {
			continue
		}
		if len(out) == n {
			return nil, false
		}
		out = append(out, Tick{Value: v, Label: s.tickText(v, c)})
	}
}

// midnight returns the start of a day. Where summer time skips midnight itself,
// that's an hour later, and [time.Date] can give an hour before.
func midnight(y int, m time.Month, d int, loc *time.Location) time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if t.Hour() == 23 {
		t = t.Add(time.Hour)
	}
	return t
}

// fitTicks returns as many of s's ticks as fit, up to about n, as fits says.
func fitTicks(s Scale, n int, fits func([]Tick) bool) []Tick {
	n = min(max(n, 1), maxTicks)
	for n > 0 {
		ts := s.Ticks(n)
		if fits(ts) {
			return ts
		}
		// Fewer ticks than asked for would come out the same.
		n = min(n, len(ts)) - 1
	}
	return nil
}
