// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package limit tells how serious it is how full something is, from two
// thresholds.
package limit

// Limits are the fractions from which something is in the warning and in the
// danger tone. Zero is for none.
type Limits struct{ Warn, Danger float64 }

// Level is how serious a fraction is.
type Level int

// Levels.
const (
	Calm Level = iota
	Warned
	Endangered
)

// Of returns the level of the fraction f. If Danger is less than Warn, less is
// worse.
func (l Limits) Of(f float64) Level {
	past := func(limit float64) bool { return limit > 0 && f >= limit }
	if l.Danger > 0 && l.Danger < l.Warn {
		past = func(limit float64) bool { return f <= limit }
	}
	switch {
	case past(l.Danger):
		return Endangered
	case past(l.Warn):
		return Warned
	}
	return Calm
}
