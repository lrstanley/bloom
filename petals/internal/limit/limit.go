// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package limit tells how serious a value is, such as how full something is, from
// two thresholds.
package limit

// Limits are the values from which something is in the warning and in the
// danger tone. Zero is for none.
type Limits struct{ Warn, Danger float64 }

// Level is how serious a value is.
type Level int

// Levels.
const (
	Calm Level = iota
	Warned
	Endangered
)

// Of returns the level of v. If Danger is less than Warn, less is
// worse.
func (l Limits) Of(v float64) Level {
	past := func(limit float64) bool { return limit != 0 && v >= limit }
	if l.Warn != 0 && l.Danger != 0 && l.Danger < l.Warn {
		past = func(limit float64) bool { return v <= limit }
	}
	switch {
	case past(l.Danger):
		return Endangered
	case past(l.Warn):
		return Warned
	}
	return Calm
}
