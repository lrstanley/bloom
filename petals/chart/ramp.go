// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image/color"
	"math"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
)

// Ramp is a range of colors, for values from 0 to 1. Where there are
// no colors, it returns none (see [style.HasColor]), so whatever it colors has
// to show its value in some other way too, for example by its height.
type Ramp func(t float64) color.Color

// NewRamp returns a ramp through colors, evenly spaced. Take them from a
// [style.Scope], so that they suit the theme. Where colors can't be mixed, for
// example with the terminal's 16, each value takes the nearest of them.
func NewRamp(colors ...color.Color) Ramp {
	along := blend.Along(colors)
	return func(t float64) color.Color {
		if math.IsNaN(t) {
			t = 0
		}
		return along(t)
	}
}

// Sequential returns a ramp for how much there is of something, from faint to
// the full color of tone.
func Sequential(sc style.Scope, tone style.Tone) Ramp {
	return NewRamp(sc.Line().GetForeground(), sc.ToneText(tone).GetForeground())
}

// Heat returns a ramp from calm to alarming, such as for the load of
// a machine. It goes through the success, warning and danger tones.
func Heat(sc style.Scope) Ramp {
	return NewRamp(blend.Tones(sc, []style.Tone{style.Success, style.Warning, style.Danger})...)
}

// Diverging returns a ramp for values on either side of a middle, such as
// a change. It goes from low, through a faint gray at 0.5, to high.
func Diverging(sc style.Scope, low, high style.Tone) Ramp {
	return NewRamp(sc.ToneText(low).GetForeground(), sc.Line().GetForeground(), sc.ToneText(high).GetForeground())
}

// Steps returns n colors of the ramp, from its start to its end, for example
// for the key of a heatmap.
func (r Ramp) Steps(n int) []color.Color {
	out := make([]color.Color, max(n, 0))
	for i := range out {
		out[i] = r(float64(i) / float64(max(n-1, 1)))
	}
	return out
}
