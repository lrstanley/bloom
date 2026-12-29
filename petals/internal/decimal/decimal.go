// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package decimal rounds and writes numbers with a fixed count of digits
// after the decimal point, for petals that step a number.
package decimal

import (
	"math"
	"strconv"
	"strings"
)

// maxPlaces is the most digits after the decimal point that a float64 can
// hold for a number near 1.
const maxPlaces = 15

// Limit returns places brought within what a float64 can hold.
func Limit(places int) int { return min(max(places, 0), maxPlaces) }

// Places returns how many digits v has after the decimal point, for example
// 2 for 0.05.
func Places(v float64) int {
	_, frac, _ := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
	return Limit(len(frac))
}

// Text returns v with places digits after the decimal point.
func Text(v float64, places int) string { return strconv.FormatFloat(v, 'f', places, 64) }

// Round returns v rounded to places digits after the decimal point. It never
// returns a negative zero.
func Round(v float64, places int) float64 {
	if places == 0 {
		return math.Round(v) + 0 // adding 0 turns -0 into 0
	}
	// Round in decimal, as the number is shown. Multiplying by a power of ten
	// would add an error of its own.
	r, _ := strconv.ParseFloat(Text(v, places), 64) // Text always makes a number
	return r + 0
}

// Group returns s, a number that [Text] made, with sep between its thousands.
func Group(s, sep string) string {
	if sep == "" {
		return s
	}
	digits := strings.TrimPrefix(s, "-")
	whole, frac, point := strings.Cut(digits, ".")
	var b strings.Builder
	b.WriteString(s[:len(s)-len(digits)])
	for i := range len(whole) {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteByte(whole[i])
	}
	if point {
		b.WriteString("." + frac)
	}
	return b.String()
}
