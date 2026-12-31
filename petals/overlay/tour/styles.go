// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"charm.land/lipgloss/v2"
)

// Styles is how a [Tour] is drawn, and how it moves. Make them from a scope
// with [DefaultStyles] or [StylesFor].
//
// The buttons and the dots of the steps draw themselves, from the theme.
type Styles struct {
	// Box is the box around the callout. What [Tour.Title] sets, or else the
	// number of the step, is on its top border, and the scrollbar is in the
	// last column of its right padding.
	Box lipgloss.Style
	// Title draws the title of the whole tour, and Count the number of the
	// step, such as "2 / 5". CountSep goes between the two numbers.
	Title, Count lipgloss.Style
	CountSep     string
	// Heading draws the title of a step, and Text the rest of it.
	Heading, Text lipgloss.Style
	// Bullet goes before each of the step's items, in BulletStyle.
	Bullet      string
	BulletStyle lipgloss.Style
	// Arrow is what points from the callout at the target.
	Arrow bloom.Arrow

	// Next, Back and Skip are the labels of the buttons. Done takes the place
	// of Next at the last step.
	Next, Back, Skip, Done string
	// Seen and Later take the places of Next and Skip in a tour from
	// [NewBeacons].
	Seen, Later string

	// Ring is the line around the target, drawn in RingStyle. A target with a
	// border of its own has that drawn as the ring. The zero value draws none.
	Ring      lipgloss.Border
	RingStyle lipgloss.Style
	// Dim is how far the rest of the page moves toward the background, from 0
	// to 1. Soft is how many cells around the target that takes. Zero for Dim
	// leaves the colors as they are.
	Dim  float64
	Soft int
	// Faint makes the rest of the page faint, for a terminal with few colors or
	// none.
	Faint bool

	// Beacon is the dot of a step that hasn't been seen, for [NewBeacons].
	// BeaconFocus takes its place while it has the focus, in BeaconFocusStyle.
	Beacon           feedback.DotStyles
	BeaconFocus      string
	BeaconFocusStyle lipgloss.Style

	// Scrollbar is the style of the scrollbar, which shows while the step
	// doesn't all fit. ScrollbarHover is its style under the pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle

	// Open is how the tour appears, and Close is how it goes. Both only fade.
	// Move is how the light and the callout move from one target to the next. If
	// it can't move, they jump. The zero value of any is instant.
	Open, Close, Move style.Transition
}

// DefaultStyles returns the styles for a tour over sc in the [style.Primary]
// tone.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, style.Primary) }

// StylesFor returns the styles for a tour over sc in tone t. The callout is on
// the [style.Raised] layer of the theme.
func StylesFor(sc style.Scope, t style.Tone) Styles {
	th, page := sc.Theme(), sc
	sc = th.On(style.Raised)
	dim, faint := 0.6, false
	if th.Depth() > style.Depth256 { // too few colors to mix
		dim, faint = 0, true
	}
	return Styles{
		Box:         sc.Frame(t, style.Idle).Padding(0, 1),
		Title:       sc.ToneText(t).Bold(true),
		Count:       sc.Muted(),
		CountSep:    " / ",
		Heading:     sc.Heading(),
		Text:        sc.Text(),
		Bullet:      "•",
		BulletStyle: sc.ToneText(t),
		Arrow:       bloom.Arrow{Up: "▲", Down: "▼", Left: "◀", Right: "▶", Outside: true},

		Next:  "Next",
		Back:  "Back",
		Skip:  "Skip",
		Done:  "Done",
		Seen:  "Got it",
		Later: "Later",

		Ring:      lipgloss.ThickBorder(),
		RingStyle: page.ToneText(t),
		Dim:       dim,
		Soft:      3,
		Faint:     faint,

		Beacon:           feedback.DotStylesFor(page, t),
		BeaconFocus:      "◉",
		BeaconFocusStyle: style.Focused(page.ToneText(t).Bold(true)),

		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.Text()},

		Open:  th.Motion(style.MotionPopup),
		Close: th.Motion(style.MotionClose),
		Move:  th.Motion(style.MotionDialog),
	}
}
