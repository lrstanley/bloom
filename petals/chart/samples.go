// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"slices"
	"sort"
)

// samples are the values of a [Line], a [History], a [Sparkline] or of [Points], and where each of them is.
type samples struct {
	xs, ys []float64 // xs is nil if the values are at 0, 1, 2 and so on
	keep   int       // the most values, or 0 for no limit
	gone   int       // how many were dropped
	late   int       // xs are in order once this many are dropped
}

// loose reports whether xs aren't in order.
func (s *samples) loose() bool { return s.gone < s.late }

// check notes whether place i of xs breaks their order.
func (s *samples) check(i int) {
	switch {
	case !finite(s.xs[i]):
		s.late = s.gone + i + 1
	case i > 0 && s.xs[i] < s.xs[i-1]:
		s.late = s.gone + i
	}
}

// set replaces the values. It copies them, because push and trim change them.
func (s *samples) set(ys []float64) {
	s.ys, s.gone, s.late = append(s.ys[:0], ys...), 0, max(s.late-s.gone, 0)
	s.trim()
}

func (s *samples) place(xs []float64) {
	s.late = 0
	if xs == nil {
		s.xs = nil
		return
	}
	if len(xs) == len(s.ys)+s.gone {
		xs = xs[s.gone:] // the others are those of values that were dropped
	}
	s.xs = slices.Clone(xs)
	for i := range s.xs {
		s.check(i)
	}
	s.trim()
}

func (s *samples) push(x, y float64) {
	n := s.len()
	if s.xs == nil {
		s.xs = make([]float64, n, n+1)
		for i := range s.xs {
			s.xs[i] = float64(s.gone + i)
		}
	}
	s.xs, s.ys = append(s.xs[:n], x), append(s.ys[:n], y)
	s.check(n)
	s.trim()
}

// add adds a value after the last one, if they're at 0, 1, 2 and so on.
func (s *samples) add(y float64) {
	s.ys = append(s.ys, y)
	s.trim()
}

// last returns the last value. It reports false if there is none, or if it isn't a number.
func (s *samples) last() (v float64, ok bool) {
	n := s.len()
	if n == 0 {
		return 0, false
	}
	v = s.ys[n-1]
	return v, finite(v)
}

func (s *samples) limit(n int) {
	s.keep = max(n, 0)
	s.trim()
}

// trim drops the first values if there are more than the limit.
func (s *samples) trim() {
	n := s.len()
	if s.keep == 0 || n <= s.keep || s.xs != nil && len(s.xs) != len(s.ys) { // which are still being set
		return
	}
	// An append to what's left copies only that once it needs more memory.
	drop := n - s.keep
	s.ys, s.gone = s.ys[drop:], s.gone+drop
	if s.xs != nil {
		s.xs = s.xs[drop:]
	}
}

func (s *samples) len() int {
	if s.xs == nil {
		return len(s.ys)
	}
	return min(len(s.xs), len(s.ys))
}

func (s *samples) x(i int) float64 {
	if s.xs == nil {
		return float64(s.gone + i)
	}
	return s.xs[i]
}

// between returns the values from lo to hi, as the index of the first and of the
// one after the last. If the values aren't in order, that's all of them.
func (s *samples) between(lo, hi float64) (from, to int) {
	n := s.len()
	if s.loose() {
		return 0, n
	}
	from = sort.Search(n, func(i int) bool { return s.x(i) >= lo })
	return from, from + sort.Search(n-from, func(i int) bool { return s.x(from+i) > hi })
}

// extent adds the values to x, and to y those that x has in sight.
func (s *samples) extent(x, y *Extent) {
	n := s.len()
	if n == 0 {
		return
	}
	if s.loose() || x.positive {
		for i := range n {
			x.Add(s.x(i))
		}
	} else {
		x.Add(s.x(0), s.x(n-1))
	}
	lo, hi := x.Within()
	if lo > hi {
		return
	}
	from, to := s.between(lo, hi)
	for i := from; i < to; i++ {
		if at := s.x(i); !s.loose() || lo <= at && at <= hi {
			y.Add(s.ys[i])
		}
	}
}

// edges adds to y where the line through the values comes into sight, and where it
// leaves. With step, each value stays the same until the next.
func (s *samples) edges(x, y *Extent, step bool) {
	lo, hi := x.Within()
	if s.loose() || lo > hi {
		return
	}
	from, to := s.between(lo, hi)
	if from > 0 && from < s.len() {
		y.Add(s.valueBetween(from-1, lo, step, x.positive, y.positive))
	}
	if to > 0 && to < s.len() {
		y.Add(s.valueBetween(to-1, hi, step, x.positive, y.positive))
	}
}

// valueBetween returns the value of the line at x, which is from value i to the next.
// A line is straight on the screen, so on a log scale it isn't in values.
func (s *samples) valueBetween(i int, x float64, step, logX, logY bool) float64 {
	x0, x1, y0, y1 := s.x(i), s.x(i+1), s.ys[i], s.ys[i+1]
	if step || x1 <= x0 {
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

// reach returns the values to draw, from one to the one before to, which are those in
// sight and the nearest on each side. first and last are the ends of what can be
// brought into sight, for the keys to go to.
func (s *samples) reach(a *Area) (first, from, to, last int) {
	n := s.len()
	from, to = s.between(a.XScale.Domain())
	from, to = max(from-1, 0), min(to+1, n)
	// Past a gap.
	for from > 0 && !finite(a.YScale.At(s.ys[from])) {
		from--
	}
	for to < n && !finite(a.YScale.At(s.ys[to-1])) {
		to++
	}
	first, last = s.between(a.full.lo, a.full.hi)
	for first < last && !finite(a.YScale.At(s.ys[first])) {
		first++
	}
	for last > first && !finite(a.YScale.At(s.ys[last-1])) {
		last--
	}
	return first, from, to, last - 1
}
