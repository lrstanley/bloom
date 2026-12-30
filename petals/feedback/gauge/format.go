// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"math"
	"strconv"
)

// Format writes a value for a reader. most is the value of a full gauge, or
// the total of a [Split]. Use [Percent], [Amount], [AmountOf], or one of the
// program's own, such as for a temperature:
//
//	func(v, _ float64) string { return fmt.Sprintf("%.0f°C", v) }
type Format func(value, most float64) string

// Percent writes how much of most value is, such as "72%". It reads 100% only
// if value is all of it, more than that if value is more, and "<1%" if value is
// next to nothing. It's the default.
func Percent(value, most float64) string {
	f := value / most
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

// Amount writes the value itself with unit, such as [feedback.Bytes]: "9.4 GB".
//
// [feedback.Bytes]: https://pkg.go.dev/bloomfx.dev/petals/feedback#Bytes
func Amount(unit func(float64) string) Format {
	return func(value, _ float64) string { return unit(value) }
}

// AmountOf writes the value and what it's out of with unit, such as
// "9.4 GB/16 GB".
func AmountOf(unit func(float64) string) Format {
	return func(value, most float64) string { return unit(value) + "/" + unit(most) }
}
