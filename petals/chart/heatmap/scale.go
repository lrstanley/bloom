// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"image"
	"math"
	"slices"
)

// scaleKind is how a [Scale] turns values into colors.
type scaleKind uint8

const (
	continuous scaleKind = iota
	even
	quantiles
	fixed
)

// Scale says which color a value has. Make one with [Continuous], [Even], [Quantiles] or
// [Breaks].
//
// The methods that change a scale return the changed one, and leave the original as it
// is.
type Scale struct {
	kind   scaleKind
	n      int       // how many colors
	breaks []float64 // the least value of each color but the first
	lo, hi float64
	ranged bool      // Range set lo and hi
	keep   []float64 // values from Include
	mid    float64   // the value of the color in the middle
	halved bool      // Around set mid
	empty  bool      // it was fitted to no data at all
}

// Continuous returns a scale with a color for every value, from the lowest to the
// highest. It's the default of a [Matrix].
func Continuous() Scale { return Scale{} }

// Even returns a scale with n colors, each for an equal part of the way from the lowest
// value to the highest.
func Even(n int) Scale { return Scale{kind: even, n: max(n, 1)} }

// Quantiles returns a scale with n colors for counts. The first is for zero, and each of
// the others for about as many of the values above it. So a single day with a lot going
// on doesn't make all others look the same. With 5, it's the default of [Days].
func Quantiles(n int) Scale { return Scale{kind: quantiles, n: max(n, 2)} }

// Breaks returns a scale with a color for the values below the first of least, and one
// from each of them up to the next. This has four colors, for none, 1 to 4, 5 to 9, and
// 10 or more:
//
//	heatmap.Breaks(1, 5, 10)
func Breaks(least ...float64) Scale {
	return Scale{kind: fixed, n: len(least) + 1, breaks: slices.Sorted(slices.Values(least))}
}

// Range sets the values of the first color and the last, whatever the data are, such as 0
// and 100 for a percentage. Those outside have the color of the nearest end. It's for
// [Continuous] and [Even].
func (s Scale) Range(lo, hi float64) Scale {
	s.lo, s.hi, s.ranged = min(lo, hi), max(lo, hi), true
	return s
}

// Include adds values that are always between the lowest and the highest, such as zero.
// It's for [Continuous] and [Even].
func (s Scale) Include(vs ...float64) Scale {
	s.keep = append(slices.Clip(s.keep), vs...)
	return s
}

// Around gives v, such as zero, the color in the middle. It's for a ramp that goes two ways
// from there, such as [chart.Diverging], so that the color says which side of v a value is
// on:
//
//	m.Scale(heatmap.Continuous().Around(0)).Ramp(changes)
//
// The scale then goes as far on one side of v as on the other, so values that are as far
// from it are as strong. With a [Scale.Range], each side goes to its own end instead. With
// [Even], an odd number of colors has one for what's near v. It's for [Continuous] and [Even].
//
// [chart.Diverging]: https://pkg.go.dev/bloomfx.dev/petals/chart#Diverging
func (s Scale) Around(v float64) Scale {
	if finite(v) {
		s.mid, s.halved = v, true
	}
	return s
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// fit returns s for the values of d.
func (s Scale) fit(d Data) Scale {
	lo, hi := math.Inf(1), math.Inf(-1)
	var above []float64
	s.empty = true
	size := d.size()
	for y := range size.Y {
		for x := range size.X {
			v, ok := d.at(image.Pt(x, y))
			if !ok || math.IsNaN(v) {
				continue
			}
			s.empty = false
			if !finite(v) {
				continue
			}
			lo, hi = min(lo, v), max(hi, v)
			if v > 0 && s.kind == quantiles {
				above = append(above, v)
			}
		}
	}
	for _, v := range s.keep {
		if finite(v) {
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	if !s.ranged {
		if lo > hi {
			lo, hi = s.mid, s.mid
		}
		if s.halved {
			far := max(hi-s.mid, s.mid-lo)
			lo, hi = s.mid-far, s.mid+far
		}
		s.lo, s.hi = lo, hi
	}
	switch s.kind {
	case even:
		s.breaks = make([]float64, 0, s.n-1)
		for i := 1; i < s.n && s.hi > s.lo; i++ {
			s.breaks = append(s.breaks, s.value(float64(i)/float64(s.n)))
		}
	case quantiles:
		s.breaks = split(above, s.n-1)
	case continuous, fixed:
	}
	return s
}

// split returns the least of each of n parts of vs with about as many values. A value is
// never in two of them, so there may be parts without any, which start at infinity.
func split(vs []float64, n int) []float64 {
	if len(vs) == 0 {
		return nil
	}
	slices.Sort(vs)
	out := []float64{math.SmallestNonzeroFloat64}
	for i := 1; i < n; i++ {
		last := vs[(len(vs)*i+n-1)/n-1]
		next, _ := slices.BinarySearch(vs, math.Nextafter(last, math.Inf(1)))
		least := math.Inf(1)
		if next < len(vs) {
			least = vs[next]
		}
		out = append(out, least)
	}
	return out
}

// place returns where v is on the way from the first color to the last, from 0 to 1.
func (s Scale) place(v float64) float64 {
	if s.kind != continuous {
		n := 0
		for n < len(s.breaks) && s.breaks[n] <= v {
			n++
		}
		return float64(n) / float64(max(s.n-1, 1))
	}
	switch {
	case s.halved && v > s.mid:
		return 0.5 + part(v-s.mid, s.hi-s.mid)/2
	case s.halved:
		return 0.5 - part(s.mid-v, s.mid-s.lo)/2
	case s.hi > s.lo:
		return min(max((v-s.lo)/(s.hi-s.lo), 0), 1)
	case v > 0:
		return 1
	}
	return 0
}

// part returns v as a part of most, from 0 to 1.
func part(v, most float64) float64 {
	if v <= 0 || most <= 0 {
		return 0
	}
	return min(v/most, 1)
}

// value returns the value at t, which is from 0 to 1. It's the opposite of place.
func (s Scale) value(t float64) float64 {
	switch {
	case s.halved && t >= 0.5:
		return s.mid + max(s.hi-s.mid, 0)*(2*t-1)
	case s.halved:
		return s.mid - max(s.mid-s.lo, 0)*(1-2*t)
	}
	return s.lo + (s.hi-s.lo)*t
}
