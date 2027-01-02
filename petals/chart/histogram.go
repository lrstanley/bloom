// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import "math"

// Histogram counts how many values are in each of a number of bins, which are equally long
// on a scale. Make one with [NewHistogram]:
//
//	h := chart.NewHistogram(chart.Linear().Range(0, 100), 20, ages...)
//	chart.NewPlot(chart.NewSeries("people", chart.NewBars(h.Counts()...).At(h.Centers()...))).X(h.Scale())
//
// On a [Log] scale, the bins are equally long as they're drawn, so those of large values
// are wider. Show them by their names instead, since bars are all as wide:
//
//	h := chart.NewHistogram(chart.Duration().Range(0, 2), 10, latencies...)
//	chart.NewPlot(chart.NewSeries("", chart.NewBars(h.Counts()...))).X(chart.Categories(h.Labels()...))
//
// The ridges of a [bloomfx.dev/petals/chart/ridge.Model] are the counts of one for each
// moment, or for each of some things to compare.
type Histogram struct {
	scale        Scale
	counts       []float64
	below, above float64
}

// NewHistogram returns a histogram of values, with so many bins along s. If s has no
// [Scale.Range], it fits these values. Give it one to compare histograms, or if more values
// come later.
func NewHistogram(s Scale, bins int, values ...float64) *Histogram {
	e := s.Extent()
	e.Add(values...)
	s = s.Fit(e)
	s.flip = false
	h := &Histogram{scale: s, counts: make([]float64, max(bins, 1))}
	return h.Add(values...)
}

// Add counts more values. Those that aren't a number are left out, and those outside the
// scale are only in [Histogram.Outside].
func (h *Histogram) Add(values ...float64) *Histogram {
	n := len(h.counts)
	for _, v := range values {
		at := h.scale.at(v)
		switch {
		case math.IsNaN(v):
		case math.IsNaN(at), at < -slack: // a log scale has no place for zero or less
			h.below++
		case at > 1+slack:
			h.above++
		default:
			h.counts[min(max(int(at*float64(n)+slack), 0), n-1)]++
		}
	}
	return h
}

// Reset sets all counts to zero, to start over with the same bins.
func (h *Histogram) Reset() *Histogram {
	clear(h.counts)
	h.below, h.above = 0, 0
	return h
}

// Scale returns the scale of the bins, with the range they cover.
func (h *Histogram) Scale() Scale { return h.scale }

// Counts returns how many values are in each bin.
func (h *Histogram) Counts() []float64 { return append([]float64(nil), h.counts...) }

// Outside returns how many values were below the scale, and how many above it.
func (h *Histogram) Outside() (below, above int) { return int(h.below), int(h.above) }

// Smooth returns the counts with each spread over the bins around it, as in a density plot.
// width is how far, in bins: the standard deviation of the bell curve that a single value
// turns into. About 1 is enough to take out noise, and there are as many values as before.
func (h *Histogram) Smooth(width float64) []float64 {
	if width <= 0 || !finite(width) {
		return h.Counts()
	}
	n := len(h.counts)
	reach := int(min(math.Ceil(3*width), float64(n-1)))
	weights := make([]float64, reach+1)
	for i := range weights {
		d := float64(i) / width
		weights[i] = math.Exp(-d * d / 2)
	}
	out := make([]float64, n)
	for i, count := range h.counts {
		if count == 0 {
			continue
		}
		from, to := max(i-reach, 0), min(i+reach, n-1)
		sum := 0.0 // less at the ends, where there's nothing to spread to
		for j := from; j <= to; j++ {
			sum += weights[max(i-j, j-i)]
		}
		for j := from; j <= to; j++ {
			out[j] += count * weights[max(i-j, j-i)] / sum
		}
	}
	return out
}

// Centers returns the value in the middle of each bin, for [Bars.At].
func (h *Histogram) Centers() []float64 {
	out := make([]float64, len(h.counts))
	for i := range out {
		out[i] = h.scale.Value((float64(i) + 0.5) / float64(len(out)))
	}
	return out
}

// Edges returns where the bins start, and as the last one, where they end.
func (h *Histogram) Edges() []float64 {
	n := len(h.counts)
	out := make([]float64, n+1)
	for i := range out {
		out[i] = h.scale.Value(float64(i) / float64(n))
	}
	return out
}

// Labels returns what each bin covers, such as "10–20", for [Categories].
func (h *Histogram) Labels() []string {
	edges := h.Edges()
	out := make([]string, len(h.counts))
	for i := range out {
		out[i] = h.scale.Text(edges[i]) + "–" + h.scale.Text(edges[i+1])
	}
	return out
}

// Quantile returns the value that a part q of all values are below, such as the 99th
// percentile with 0.99. It's as exact as the bins are fine. If it's outside the scale, it's
// the nearest end of it. Without values, it's NaN.
func (h *Histogram) Quantile(q float64) float64 {
	total := h.below + h.above
	for _, c := range h.counts {
		total += c
	}
	if total == 0 || math.IsNaN(q) {
		return math.NaN()
	}
	left := min(max(q, 0), 1)*total - h.below
	if left < 0 {
		return h.scale.Value(0)
	}
	n := float64(len(h.counts))
	for i, c := range h.counts {
		if c > 0 && left <= c+slack*total {
			return h.scale.Value((float64(i) + min(left/c, 1)) / n)
		}
		left -= c
	}
	return h.scale.Value(1)
}
