// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package parts holds what petals that show the parts of a whole have in common.
package parts

import (
	"math"
	"strconv"
)

// Percent writes how much of whole v is, such as "72%". It reads 100% only if v is
// all of it, more than that if v is more, and "<1%" if v is next to nothing.
func Percent(v, whole float64) string {
	f := v / whole
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "–"
	}
	pct := math.Round(f * 100)
	switch {
	case f > 0 && f < 0.005:
		return "<1%"
	case f < 1:
		pct = min(pct, 99)
	case f > 1:
		pct = max(pct, 101)
	}
	return strconv.FormatFloat(pct, 'f', 0, 64) + "%"
}

// Match returns the index of the item that is, or -1 if there's none. The one at
// i comes first, because labels can be the same.
func Match[T any](items []T, i int, is func(*T) bool) int {
	if i < len(items) && is(&items[i]) {
		return i
	}
	for j := range items {
		if is(&items[j]) {
			return j
		}
	}
	return -1
}

// Ends returns where each of the fractions of a whole ends, if they're laid out one
// after the other over total units. As long as there's room, one that isn't zero takes
// at least least units, which the largest ones make room for.
func Ends(fractions []float64, total, least int) []int {
	sizes := make([]int, len(fractions))
	ends := make([]int, len(fractions))
	some, sum, upTo := 0, 0, 0.0
	for i, f := range fractions {
		// Rounding where each ends, rather than its size, adds up to the total.
		upTo += f
		end := min(int(math.Round(upTo*float64(total))), total)
		sizes[i] = max(end-sum, 0)
		sum = max(end, sum)
		if f > 0 {
			some++
		}
	}
	if some*least <= total {
		sum = 0
		for i, f := range fractions {
			if f > 0 {
				sizes[i] = max(sizes[i], least)
			}
			sum += sizes[i]
		}
		for ; sum > total; sum-- {
			largest := 0
			for i := range sizes {
				if sizes[i] > sizes[largest] {
					largest = i
				}
			}
			sizes[largest]--
		}
	}
	at := 0
	for i, n := range sizes {
		at += n
		ends[i] = at
	}
	return ends
}
