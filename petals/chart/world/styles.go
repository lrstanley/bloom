// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"image/color"
	"strconv"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/camera"
	"charm.land/lipgloss/v2"
)

// Look is how the earth is drawn.
type Look uint8

const (
	// Flat is a map of all countries at once.
	Flat Look = iota
	// Globe is the earth from space, which can be turned. It shows half of it at a time.
	Globe
)

var lookNames = [...]string{"flat", "globe"}

// String returns the look's name, such as "flat".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Flat, Globe} }

// Styles is how a [Model] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Marker is the dots that the countries are drawn with, and LineMarker those of arcs and
	// pings. With [chart.ASCII], everything is.
	Marker, LineMarker chart.Marker

	// Ramp is the colors of the countries, from the lowest value to the highest. If some values
	// are below zero, it's Diverging instead, which has zero in the middle.
	Ramp, Diverging chart.Ramp
	// Land is the color of countries without a value, and Sea that of the water on a [Globe],
	// if the colors can be mixed.
	Land, Sea color.Color
	// Tone returns the color of a tone, for [Country.Tone], and for places and arcs.
	Tone func(style.Tone) color.Color
	// Page is the color that arcs, pings and the edge of a globe fade to. Glow is the one that
	// the country pointed at is mixed with, and Night that of where it's night. If colors can't
	// be mixed, as with 16 of them or none, countries are shaded by their value, from ░ to █.
	Page, Glow, Night color.Color

	// Label draws the names of places, and LabelPointed that of the one pointed at.
	Label, LabelPointed lipgloss.Style
	// Legend draws the values of the legend, and Caption the text before it.
	Legend, Caption lipgloss.Style
	// Tip is the box beside what's pointed at (see [Model.Tip]). TipTitle draws the name in
	// it, TipValue the value, and TipText what else there is.
	Tip, TipTitle, TipValue, TipText lipgloss.Style

	// Zoom is how it zooms and moves with the keys and the wheel, and Fly how it goes to
	// another place. Ping is how the ring of a [Model.Ping] grows, and Send how the light of
	// a [Model.Send] moves.
	Zoom, Fly, Ping, Send style.Transition
	// Coast has it go on for a while when a drag lets go of it.
	Coast bool
}

// DefaultStyles returns the styles of a map of quadrants, in the primary tone, for drawing
// on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, chart.Quadrant, style.Primary) }

// StylesFor returns the styles of a map with the dots of marker and the colors of tone, for
// drawing on sc.
func StylesFor(sc style.Scope, marker chart.Marker, tone style.Tone) Styles {
	over := sc.On(style.Overlay)
	page, line, text := blend.PageOf(sc), sc.Line().GetForeground(), sc.Text().GetForeground()
	c, low := sc.ToneText(tone).GetForeground(), sc.ToneText(style.Warning).GetForeground()
	if tone == style.Neutral {
		c = text
	}
	st := Styles{
		Marker: marker, LineMarker: chart.Braille,
		Ramp: chart.NewRamp(c), Diverging: chart.NewRamp(low, sc.Muted().GetForeground(), c),
		Land: line,
		Tone: func(t style.Tone) color.Color { return sc.ToneText(t).GetForeground() },
		Page: page, Glow: text, Night: page,

		Label:        sc.Text(),
		LabelPointed: sc.Heading().Bold(true),
		Legend:       sc.Muted(),
		Caption:      sc.Subtle(),
		Tip:          over.Box(style.Idle).Padding(0, 1),
		TipTitle:     over.Heading(),
		TipValue:     over.Text(),
		TipText:      over.Muted(),
	}
	if marker == chart.ASCII {
		st.LineMarker = chart.ASCII
		st.Tip = st.Tip.Border(lipgloss.ASCIIBorder())
	}
	if blend.Mixable(page, c) {
		if !blend.Mixable(text) { // the terminal draws it in a color of its own
			text = blend.Readable(page, color.Black, color.White)
			st.Glow = text
		}
		st.Ramp = chart.NewRamp(blend.Mix(page, c, 0.35), c, blend.Mix(c, text, 0.4))
		st.Diverging = chart.NewRamp(low, blend.Mix(page, text, 0.45), c)
		st.Sea = blend.Mix(page, c, 0.1)
		if blend.Readable(page, color.Black, color.White) == color.Black { // on a light page
			st.Night = blend.Mix(page, color.Black, 0.6)
		}
	}

	t := sc.Theme()
	st.Zoom, st.Fly, st.Coast = camera.Motions(t)
	longer := func(by int) style.Transition {
		tr := t.Motion(style.MotionDialog)
		if tr.Move {
			tr.Duration, tr.Ease = time.Duration(by)*tr.Duration, nil
		}
		return tr
	}
	st.Fly.Duration *= 2
	st.Ping, st.Send = longer(6), longer(8)
	return st
}

// mixes reports whether the colors of st can be mixed.
func (st *Styles) mixes() bool {
	return st.Ramp != nil && st.Marker != chart.ASCII && blend.Mixable(st.Page, st.Land, st.Ramp(0), st.Ramp(1), st.Glow, st.Night)
}
