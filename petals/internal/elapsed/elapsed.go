// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package elapsed writes how long something takes on a ruler, where each label has to differ
// from the next.
package elapsed

import (
	"math"
	"strconv"
	"strings"
)

// Exact writes v seconds, such as 1h30m, 1m12.5s or 1.2203s. It's as exact as it has to be to
// tell it from v plus or minus step seconds.
func Exact(v, step float64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	// A value that's almost a unit, but for rounding, is one.
	near := min(step, 1e-9) / 2
	switch {
	case v <= near:
		return "0s"
	case v < 1e-6-near:
		return sign + number(v*1e9, step*1e9) + "ns"
	case v < 1e-3-near:
		return sign + number(v*1e6, step*1e6) + "µs"
	case v < 1-near:
		return sign + number(v*1e3, step*1e3) + "ms"
	case v < 60-near:
		return sign + number(v, step) + "s"
	}
	whole := math.Floor(v + near)
	n, rest := int64(whole), v-whole
	var out strings.Builder
	out.WriteString(sign)
	for _, u := range [...]struct {
		size int64
		name string
	}{{24 * 60 * 60, "d"}, {60 * 60, "h"}, {60, "m"}} {
		if k := n / u.size; k > 0 {
			out.WriteString(strconv.FormatInt(k, 10) + u.name)
			n %= u.size
		}
	}
	if sec := number(float64(n)+rest, step); sec != "0" {
		out.WriteString(sec + "s")
	}
	return out.String()
}

// number writes v with the digits that a step needs.
func number(v, step float64) string {
	places := 0
	// A step such as 0.25 needs more places than its size says.
	for s := step; places < 12 && math.Abs(s-math.Round(s)) > 1e-6*s; places++ {
		s *= 10
	}
	out := strconv.FormatFloat(v, 'f', places, 64)
	if strings.Contains(out, ".") {
		out = strings.TrimRight(strings.TrimRight(out, "0"), ".")
	}
	if out == "-0" {
		out = "0"
	}
	return out
}
