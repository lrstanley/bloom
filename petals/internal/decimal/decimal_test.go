// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package decimal

import (
	"math"
	"testing"
)

func TestPlaces(t *testing.T) {
	t.Parallel()

	for v, want := range map[float64]int{1: 0, 50: 0, 0.5: 1, -0.05: 2, 1e-20: maxPlaces} {
		if got := Places(v); got != want {
			t.Errorf("Places(%v) = %d, want %d", v, got, want)
		}
	}
}

func TestRound(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		v      float64
		places int
		want   float64
	}{
		{2.5, 0, 3},
		{0.1 + 0.2, 1, 0.3},
		{1.005, 1, 1},
		{-0.2, 0, 0},
		{-0.01, 1, 0},
	} {
		got := Round(tt.v, tt.places)
		if got != tt.want || math.Signbit(got) {
			t.Errorf("Round(%v, %d) = %v, want %v", tt.v, tt.places, got, tt.want)
		}
	}
}
