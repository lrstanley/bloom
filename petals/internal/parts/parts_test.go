// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package parts

import (
	"math"
	"slices"
	"testing"
)

func TestPercent(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		v, whole float64
		want     string
	}{
		{0.72, 1, "72%"},
		{0, 4, "0%"},
		{4, 4, "100%"},
		{3.999, 4, "99%"},
		{4.001, 4, "101%"},
		{0.001, 1, "<1%"},
		{1, 0, "–"},
		{math.NaN(), 1, "–"},
	} {
		if got := Percent(tt.v, tt.whole); got != tt.want {
			t.Errorf("Percent(%v, %v) = %q, want %q", tt.v, tt.whole, got, tt.want)
		}
	}
}

// Every part that isn't zero has the least room, which the largest one gives up, and
// the parts never take more than there is.
func TestEnds(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		fractions    []float64
		total, least int
		want         []int
	}{
		"thirds add up":        {[]float64{1. / 3, 1. / 3, 1. / 3}, 10, 1, []int{3, 7, 10}},
		"small ones show":      {[]float64{0.998, 0.001, 0.001}, 80, 8, []int{64, 72, 80}},
		"zero has no room":     {[]float64{0.5, 0, 0.5}, 80, 8, []int{40, 40, 80}},
		"not all of the whole": {[]float64{0.25, 0.25}, 80, 8, []int{20, 40}},
		"small ones around":    {[]float64{0.001, 0.998, 0.001}, 32, 8, []int{8, 24, 32}},
		"no room for all":      {[]float64{0.4, 0.3, 0.3}, 16, 8, []int{6, 11, 16}},
		"none":                 {nil, 80, 8, []int{}},
	} {
		if got := Ends(tt.fractions, tt.total, tt.least); !slices.Equal(got, tt.want) {
			t.Errorf("%s: Ends = %v, want %v", name, got, tt.want)
		}
	}
}
