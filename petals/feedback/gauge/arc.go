// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/limit"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Arc shows one value as a dial, with the value in the middle of it and a label
// under that. Make one with [NewArc].
//
//	  ⢀⣠⣴⣶⣶⣶⣦⣀
//	 ⣴⣿⠟⠋⠉⠉⠙⠻⢷⡄
//	⢸⣿⠃  72%  ⢹⡆
//	     cpu
//
// It's as large as the room it's given allows, so limit that with [Arc.Width]
// or with a slot. In too little room for an arc, only the value and the label
// are left.
//
// It takes no keys or focus. Keep it in the model, and pass it every message,
// for the frames of [Arc.To].
type Arc struct {
	styles styled.Styles[ArcStyles]
	marker chart.Marker
	tones  []style.Tone

	label      string
	value, max float64
	limits     limit.Limits
	format     Format
	sweep      float64 // in degrees
	width      int
	glide      glide
	canvas     chart.Canvas
}

// NewArc returns a half circle in the [style.Primary] tone at zero, with the
// percent in it. An empty label is left out.
func NewArc(label string) *Arc {
	a := &Arc{label: label, max: 1, format: Percent, sweep: 180, glide: newGlide()}
	a.styles = styled.New(func(sc style.Scope) ArcStyles {
		st := ArcStylesFor(sc, a.tones...)
		st.Marker = a.marker
		return st
	})
	return a.Set(0)
}

// Label sets the label, which says what the value is of.
func (a *Arc) Label(s string) *Arc { a.label = s; return a }

// Set sets the value, and the arc jumps to it.
func (a *Arc) Set(v float64) *Arc {
	a.value = v
	a.glide.set([]float64{a.fraction()})
	return a
}

// To sets the value, and the arc springs to it. Return the command, which moves
// it.
func (a *Arc) To(v float64) tea.Cmd {
	a.value = v
	st := a.styles.Get()
	return a.glide.move(a.glide.springs, []float64{a.fraction()}, [2]float64{st.Frequency, st.Damping}, st.Motion)
}

// Value returns the value.
func (a *Arc) Value() float64 { return a.value }

func (a *Arc) fraction() float64 { return fraction(a.value, a.max) }

// Max sets the value of a full arc, and the arc jumps to the fraction of it. The
// default is 1, so that values are fractions.
func (a *Arc) Max(n float64) *Arc {
	if n <= 0 {
		n = 1
	}
	a.max = n
	return a.Set(a.value)
}

// Sweep sets how much of a circle the arc is, in degrees from 180, the default,
// to 360. It's open at the bottom, such as a dial of 270.
func (a *Arc) Sweep(degrees float64) *Arc { a.sweep = min(max(degrees, 180), 360); return a }

// Width limits how wide the arc is, in cells. Zero, the default, fills the room
// it's given. Its height comes from its width: a half circle is a quarter as
// many cells high.
func (a *Arc) Width(cells int) *Arc { a.width = max(cells, 0); return a }

// Thresholds colors the arc by how full it is, as [Meters.Thresholds] does.
func (a *Arc) Thresholds(warn, danger float64) *Arc {
	a.limits = limit.Limits{Warn: warn, Danger: danger}
	return a
}

// Tone sets the tone of the arc. More than one makes a gradient along all of
// it, whose last tone only shows in a full one. The default is [style.Primary].
// An arc with thresholds has the colors of those instead.
func (a *Arc) Tone(tones ...style.Tone) *Arc {
	a.tones = tones
	a.styles.Reset()
	return a
}

// Marker sets what the arc is drawn with, for fonts without braille. The default
// is [chart.Braille].
//
// [chart.Braille]: https://pkg.go.dev/bloomfx.dev/petals/chart#Braille
func (a *Arc) Marker(m chart.Marker) *Arc {
	a.marker = m
	a.styles.Reset()
	return a
}

// Format sets how the value is written. The default is [Percent].
func (a *Arc) Format(f Format) *Arc {
	if f == nil {
		f = Percent
	}
	a.format = f
	return a
}

// Styles sets how the arc looks, whatever the theme. It replaces the styles of
// [Arc.Tone] and [Arc.Marker].
func (a *Arc) Styles(s ArcStyles) *Arc { a.styles.Set(s); return a }

// StylesFunc sets fn to return the styles, in place of those of [Arc.Tone] and
// [Arc.Marker]. fn runs each time the arc is drawn, with the scope of the theme
// and layer it's drawn on (see [bloom.Context.Theme]).
//
// [bloom.Context.Theme]: https://pkg.go.dev/bloomfx.dev/bloom#Context.Theme
func (a *Arc) StylesFunc(fn func(sc style.Scope) ArcStyles) *Arc {
	a.styles.Func(fn)
	return a
}

// Update handles the frames of the arc as it springs, and reports whether it
// used msg. Pass it every message.
func (a *Arc) Update(msg tea.Msg) (tea.Cmd, bool) { return a.glide.update(msg) }
