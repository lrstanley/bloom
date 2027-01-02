// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestHistogram(t *testing.T) {
	t.Parallel()
	h := NewHistogram(Linear().Range(0, 10), 5, 0, 1, 2, 3.9, 10, 10.5, -1, -2, math.NaN())
	if got := h.Counts(); !slices.Equal(got, []float64{2, 2, 0, 0, 1}) {
		t.Errorf("the counts are %v", got)
	}
	if below, above := h.Outside(); below != 2 || above != 1 {
		t.Errorf("%d are below and %d above", below, above)
	}
	if got := h.Centers(); !slices.Equal(got, []float64{1, 3, 5, 7, 9}) {
		t.Errorf("the centers are %v", got)
	}
	if got := h.Edges(); !slices.Equal(got, []float64{0, 2, 4, 6, 8, 10}) {
		t.Errorf("the edges are %v", got)
	}
	if got := h.Labels(); got[0] != "0–2" || got[4] != "8–10" {
		t.Errorf("the labels are %q", got)
	}
	h.Counts()[0] = 99
	if h.Counts()[0] != 2 {
		t.Error("the counts can be changed from outside")
	}
	h.Reset().Add(5)
	if h.Counts()[2] != 1 {
		t.Errorf("after a reset, the counts are %v", h.Counts())
	}
	if below, above := h.Outside(); below+above != 0 {
		t.Error("after a reset, some are still outside")
	}

	// Values on an edge are in the bin that starts there, however it's rounded.
	h = NewHistogram(Linear().Range(0, 1), 10, 0.1, 0.2, 0.3, 0.6, 0.7)
	if got := h.Counts(); !slices.Equal(got, []float64{0, 1, 1, 1, 0, 0, 1, 1, 0, 0}) {
		t.Errorf("on the edges, the counts are %v", got)
	}

	// On a log scale, each bin is as many times larger.
	h = NewHistogram(Log().Range(1, 1000), 3, 1, 9, 11, 99, 101, 1000, 0, -4)
	if got := h.Counts(); !slices.Equal(got, []float64{2, 2, 2}) {
		t.Errorf("on a log scale, the counts are %v", got)
	}
	if below, _ := h.Outside(); below != 2 {
		t.Errorf("on a log scale, %d are below", below)
	}

	// Without a range, it fits the values.
	h = NewHistogram(Linear(), 2, 4, 5, 8)
	if got := h.Counts(); !slices.Equal(got, []float64{2, 1}) {
		t.Errorf("it fits as %v, on %v", got, h.Edges())
	}
	if got := NewHistogram(Linear(), 0).Counts(); len(got) != 1 {
		t.Errorf("with no bins, there are %d", len(got))
	}
}

func TestHistogramSmooth(t *testing.T) {
	t.Parallel()
	h := NewHistogram(Linear().Range(0, 10), 20, 0, 0.1, 5, 5, 5, 9.9)
	sum := func(vs []float64) (s float64) {
		for _, v := range vs {
			s += v
		}
		return s
	}
	for _, width := range []float64{0, 0.5, 1, 3, 100, 1e19, math.NaN(), math.Inf(1)} {
		if got := sum(h.Smooth(width)); math.Abs(got-6) > 1e-9 {
			t.Errorf("with a width of %v, there are %v values, want 6", width, got)
		}
	}
	got := h.Smooth(1)
	if got[10] >= 3 || got[9] <= 0 || math.Abs(got[9]-got[11]) > 1e-9 {
		t.Errorf("around the middle, it's %v", got[8:13])
	}
}

func TestHistogramQuantile(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // it's to be the same each time
	h := NewHistogram(Linear().Range(0, 1), 100)
	for range 20_000 {
		h.Add(r.Float64())
	}
	for _, q := range []float64{0.01, 0.5, 0.9, 0.99} {
		if got := h.Quantile(q); math.Abs(got-q) > 0.02 {
			t.Errorf("the quantile %v is %v", q, got)
		}
	}
	if got := h.Quantile(1); math.Abs(got-1) > 1e-9 {
		t.Errorf("the highest is %v", got)
	}
	if got := NewHistogram(Linear().Range(0, 1), 4).Quantile(0.5); !math.IsNaN(got) {
		t.Errorf("without values, it's %v", got)
	}
	out := NewHistogram(Linear().Range(0, 10), 10, -5, -5, -5, 20)
	if low, high := out.Quantile(0.5), out.Quantile(0.99); low != 0 || high != 10 {
		t.Errorf("outside the scale, they're %v and %v", low, high)
	}
}

func TestMarkerGlyph(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		m    Marker
		set  uint8
		want string
	}{
		{Braille, 0, " "},
		{Braille, 1, "⠁"},
		{Braille, 0b10000000, "⢀"},
		{Braille, 255, "⣿"},
		{Quadrant, 0b0110, "▞"},
		{HalfBlock, 0b10, "▄"},
		{Block, 1, "█"},
		{Block, 0b110, " "}, // those outside the cell don't count
	} {
		if got := tt.m.Glyph(tt.set); got != tt.want {
			t.Errorf("%s %b is %q, want %q", tt.m, tt.set, got, tt.want)
		}
	}
}
