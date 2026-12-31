// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// compactFrom is the number from which numbers are written like 12k.
const compactFrom = 10_000

var suffixes = [...]string{"", "k", "M", "G", "T", "P", "E"}

// Text returns v as the scale writes it for a reader, such as for the value
// under the pointer. It's as exact as it needs to be for the scale's range.
func (s Scale) Text(v float64) string {
	if s.mirror.down {
		v = math.Abs(v)
	}
	switch {
	case s.format != nil:
		return s.format(v)
	case !finite(v):
		return "–"
	case s.kind == categoryScale:
		if i := int(v); float64(i) == v && i >= 0 && i < len(s.names) {
			return s.names[i]
		}
		return numberText(v, -2, false)
	case s.kind == timeScale:
		return s.timeOf(v).Format(s.readout())
	case s.kind == durationScale:
		return durationText(v)
	case s.kind == logScale:
		return compactText(v, digitsFrom(v, 3), v)
	}
	return compactText(v, digitsFrom(s.hi-s.lo, 4), v)
}

// compactText returns v rounded to 10^exp. It's in thousands, millions and so
// on if most, the largest of the values it's shown with, is large. If the values
// need too many digits to tell them apart, all of the digits show instead.
func compactText(v, exp, most float64) string {
	most = math.Abs(most)
	return numberText(v, exp, most >= compactFrom && math.Log10(most)-exp < 4)
}

// digitsFrom returns the exponent of the last of n digits of v.
func digitsFrom(v float64, n int) float64 {
	if v = math.Abs(v); v == 0 || !finite(v) {
		return 0
	}
	return math.Floor(math.Log10(v)+slack) - float64(n-1)
}

// numberText returns v rounded to 10^exp. If compact is set, it's in
// thousands, millions and so on.
func numberText(v, exp float64, compact bool) string {
	unit := 0
	if compact {
		for math.Abs(v) >= 1000 && unit < len(suffixes)-1 {
			v /= 1000
			exp -= 3
			unit++
		}
	}
	places := int(max(-exp, 0))
	if places > 6 && math.Abs(v) < 1e-3 && v != 0 {
		return strconv.FormatFloat(v, 'g', 3, 64)
	}
	out := strconv.FormatFloat(v, 'f', min(places, 12), 64)
	if strings.Contains(out, ".") {
		out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
	}
	if out == "-0" {
		out = "0"
	}
	return out + suffixes[unit]
}

// durationText returns v seconds with its two largest units, such as 1h30m, or
// a number with one, such as 1.5s or 250ms.
func durationText(v float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	round := func(v float64, unit string) string {
		return sign + numberText(v, digitsFrom(v, 3), false) + unit
	}
	switch {
	case v == 0:
		return "0s"
	case v < 0.9995e-6:
		return round(v*1e9, "ns")
	case v < 0.9995e-3:
		return round(v*1e6, "µs")
	case v < 0.9995:
		return round(v*1e3, "ms")
	case v < 59.95:
		return round(v, "s")
	}
	two := func(big, small int64, bigUnit, smallUnit string) string {
		n := int64(math.Round(v / float64(small)))
		out := sign + strconv.FormatInt(n*small/big, 10) + bigUnit
		if rest := n % (big / small); rest != 0 {
			out += strconv.FormatInt(rest, 10) + smallUnit
		}
		return out
	}
	switch {
	case v < 3600-0.5:
		return two(60, 1, "m", "s")
	case v < day-30:
		return two(3600, 60, "h", "m")
	case v < 100*day:
		return two(day, 3600, "d", "h")
	}
	return sign + numberText(v/day, 0, v/day >= compactFrom) + "d"
}

// readout returns how the time under the pointer is written.
func (s Scale) readout() string {
	switch span := s.hi - s.lo; {
	case span < 10:
		return "15:04:05.000"
	case span < 6*3600:
		return time.TimeOnly
	case span < 60*day:
		return "Jan 2 15:04"
	}
	return "Jan 2, 2006"
}

// tickText returns the label of a tick in time, for ticks that are c apart. The
// first tick of a day, a month or a year says which one it is.
func (s Scale) tickText(v float64, c calendar) string {
	if s.format != nil {
		return s.format(v)
	}
	t := s.timeOf(v)
	midnight := t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0
	layout := "2006"
	switch {
	case c.sec > 0 && midnight:
		layout = "Jan 2"
	case c.sec > 0 && c.sec < 1:
		layout = "15:04:05.000"
		if places := int(math.Ceil(-math.Log10(c.sec) - slack)); places < 3 {
			layout = layout[:len(layout)-3+places]
		} else if places > 3 {
			layout += strings.Repeat("0", min(places, 6)-3)
		}
	case c.sec > 0 && c.sec < 60:
		layout = time.TimeOnly
	case c.sec > 0:
		layout = "15:04"
	case c.days > 0:
		layout = "Jan 2"
	case c.months > 0 && t.Month() != time.January:
		layout = "Jan"
	}
	return t.Format(layout)
}
