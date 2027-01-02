// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"image/color"
	"strconv"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// Look is what the ridges of a [Model] are drawn with.
type Look uint8

const (
	// Lines draws the crest of each ridge as a line of dots, which hides the ridges behind
	// it.
	Lines Look = iota
	// Filled is Lines with the ridges filled in, in a color that fades out from their peaks
	// down. Where colors can't be mixed, as with 16 colors, it's drawn as Lines.
	Filled
	// Solid draws ridges of blocks without lines, like mountains one behind the other. Each
	// column has a height of its own, which makes it the coarsest. Where colors can't be
	// mixed, it's drawn as Lines.
	Solid
)

var lookNames = [...]string{"lines", "filled", "solid"}

// String returns the look's name, such as "lines".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Lines, Filled, Solid} }

// Coloring is what the colors of a [Model] say.
type Coloring uint8

const (
	// ByDepth has the ridges fade from the front to the back.
	ByDepth Coloring = iota
	// ByHeight colors each part by how high it is, so that the peaks stand out.
	ByHeight
	// ByValue colors each part by where it is on the axis, such as from fast to slow.
	ByValue
	// ByRidge gives each ridge a color of its own, in turn.
	ByRidge
)

var coloringNames = [...]string{"depth", "height", "value", "ridge"}

// String returns the coloring's name, such as "depth".
func (c Coloring) String() string {
	if int(c) < len(coloringNames) {
		return coloringNames[c]
	}
	return "coloring(" + strconv.Itoa(int(c)) + ")"
}

// Colorings returns every coloring, for example for a picker.
func Colorings() []Coloring { return []Coloring{ByDepth, ByHeight, ByValue, ByRidge} }

// Styles is how a [Model] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Look is what the ridges are drawn with, and Marker the dots of [Lines] and [Filled].
	Look   Look
	Marker chart.Marker

	// Depth is the colors of [ByDepth], from the back at 0 to the front at 1. Ramp is those
	// of [ByHeight] and [ByValue], and Series those of [ByRidge].
	Depth, Ramp chart.Ramp
	Series      []color.Color
	// Tone returns the color of a tone, for [Ridge.Tone] and [Model.Highlight].
	Tone func(style.Tone) color.Color
	// Page is the color that the ridges fade to. If it can't be mixed with theirs, as with
	// 16 colors or none, they don't fade, and what's highlighted is shaded.
	Page color.Color

	// Point draws the mark at the place that's pointed at.
	Point lipgloss.Style
	// Label draws the labels of the ridges, and LabelPointed that of the one pointed at.
	// Tick draws the values of the axis, and TickPointed the one pointed at.
	Label, LabelPointed, Tick, TickPointed lipgloss.Style

	// Tip is the box beside the point (see [Model.Tip]). TipTitle draws the ridge's label in
	// it, TipName what a value is, and TipValue the value.
	Tip, TipTitle, TipName, TipValue lipgloss.Style
	// Empty draws the text of a chart without ridges.
	Empty lipgloss.Style

	// Slide is how the ridges move back when one comes in, Glide how they turn into others
	// with [Model.To], Tilt how the view does with [Model.TiltTo], and Rise how all of them
	// come up with [Model.Rise]. Hover is how the one pointed at comes forward.
	Slide, Glide, Tilt, Rise, Hover style.Transition
}

// DefaultStyles returns the styles of a chart of [Lines] in braille, in the primary tone, for
// drawing on sc.
func DefaultStyles(sc style.Scope) Styles {
	return StylesFor(sc, Lines, chart.Braille, style.Primary)
}

// StylesFor returns the styles of a chart in look, with the dots of marker and the colors of
// tone, for drawing on sc.
func StylesFor(sc style.Scope, look Look, marker chart.Marker, tone style.Tone) Styles {
	over := sc.On(style.Overlay)
	st := Styles{
		Look: look, Marker: marker,
		Depth: depth(sc, tone),
		Ramp:  chart.NewRamp(blend.Tones(sc, []style.Tone{style.Primary, style.Danger, style.Warning})...),
		Tone:  func(t style.Tone) color.Color { return sc.ToneText(t).GetForeground() },
		Page:  blend.PageOf(sc),

		Point:        sc.Heading(),
		Label:        sc.Muted(),
		LabelPointed: sc.Heading(),
		Tick:         sc.Muted(),
		TickPointed:  sc.Heading(),
		Tip:          over.Box(style.Idle).Padding(0, 1),
		TipTitle:     over.Heading(),
		TipName:      over.Muted(),
		TipValue:     over.Text(),
		Empty:        sc.Subtle(),
	}
	for _, t := range chart.SeriesTones(sc) {
		st.Series = append(st.Series, st.Tone(t))
	}

	t := sc.Theme()
	longer := func(k style.Kind, by int, ease anim.Easing) style.Transition {
		tr := t.Motion(k)
		if tr.Move {
			tr.Duration, tr.Ease = time.Duration(by)*tr.Duration, ease
		}
		return tr
	}
	st.Slide = longer(style.MotionDialog, 2, anim.OutCubic)
	st.Glide = longer(style.MotionDialog, 3, anim.InOutCubic)
	st.Tilt = longer(style.MotionDialog, 4, anim.InOutCubic)
	st.Rise = longer(style.MotionDialog, 7, anim.Linear)
	st.Hover = t.Motion(style.MotionChange)
	return st
}

// depth returns the colors of ridges in tone, from the back to the front.
func depth(sc style.Scope, tone style.Tone) chart.Ramp {
	page, text, c := blend.PageOf(sc), sc.Text().GetForeground(), sc.ToneText(tone).GetForeground()
	if tone == style.Neutral {
		c = text
	}
	if !blend.Mixable(page, c) {
		return chart.NewRamp(sc.Muted().GetForeground(), c, c)
	}
	if !blend.Mixable(text) {
		text = blend.Readable(page, color.Black, color.White)
	}
	// The one at the front is the brightest, like what's nearest in a fog.
	return chart.NewRamp(blend.Mix(page, c, 0.3), blend.Mix(page, c, 0.65), c, blend.Mix(c, text, 0.45))
}

// mixes reports whether the colors of st can be mixed.
func (st *Styles) mixes() bool {
	return st.Depth != nil && blend.Mixable(st.Page, st.Depth(0), st.Depth(1))
}
