// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/nav"
	"charm.land/lipgloss/v2"
)

// Look is what sets a [Sheet] apart from the page.
type Look uint8

const (
	// Panel is a fill of another shade, with a line on the side that faces the page.
	Panel Look = iota
	// Boxed is a border all around, with the title on it.
	Boxed
)

var lookNames = [...]string{"panel", "boxed"}

// String returns the look's name, such as "panel".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, from [Panel] to [Boxed].
func Looks() []Look { return []Look{Panel, Boxed} }

// Styles is how a [Sheet] looks, and how it appears and goes. Make them with [StylesFor],
// from a [Look] and a tone.
type Styles struct {
	// Box is the fill, the border and the padding around the sheet. Its margins aren't
	// used. Edge is in place of the side that faces the page. If there's a line at the top,
	// the title is on that. A sheet at the top or the bottom has a row less of padding
	// above and below, and one that's short has none.
	Box lipgloss.Style
	// Margin is how many cells of the page show between the sheet and the edges of the
	// screen.
	Margin int

	// Title draws the title. Under draws that of a sheet below, before it, and UnderHover
	// the same under the pointer. Then is between the two, in ThenStyle.
	Title, Under, UnderHover lipgloss.Style
	Then                     string
	ThenStyle                lipgloss.Style

	// CloseGlyph is the button that closes the sheet, such as "×", and Close is how it
	// looks. Without a glyph there's no button. Hint draws the key that closes the sheet,
	// before the button.
	CloseGlyph string
	Close      control.ButtonStyles
	Hint       key.Kbd

	// Edge is the line that faces the page, which the user can drag. Its Beside is for a
	// sheet on the left or the right, and its Stacked for one at the top or the bottom.
	// First and Second aren't used. With a space for the line, the sheet has none, and only
	// the grip shows where to drag it.
	Edge nav.SplitStyles

	// Scrollbar shows with [Sheet.Scroll], while the content doesn't all fit.
	// ScrollbarHover is the same under the pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle

	// Backdrop is the effects drawn over what's under a modal sheet, such as [fx.Dim].
	// Empty leaves it as it is.
	Backdrop []fx.Effect
	// Open is how the sheet appears, and Hide is how it goes. One that can move slides from
	// its edge of the screen, or back to it, and any other fades. The zero value of either
	// is instant.
	Open, Hide style.Transition
}

// DefaultStyles returns the styles of a [Panel] in the [style.Primary] tone, for drawing
// over sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Panel, style.Primary) }

// StylesFor returns the styles of look for drawing over sc, with the title in tone t, and
// the edge while it's held. The sheet is on the [style.Raised] layer of the theme.
func StylesFor(sc style.Scope, look Look, t style.Tone) Styles {
	th := sc.Theme()
	sc = th.On(style.Raised)
	title := sc.Heading()
	if t != style.Neutral {
		title = sc.ToneText(t).Bold(true)
	}
	s := Styles{
		Box:            sc.Fill().Padding(1, 2),
		Title:          title,
		Under:          sc.Muted(),
		UnderHover:     sc.Text().Underline(true),
		Then:           "›",
		ThenStyle:      sc.Subtle(),
		CloseGlyph:     "×",
		Close:          control.ButtonStylesFor(sc, style.Neutral, style.Ghost),
		Hint:           key.Bare(sc, style.Idle),
		Edge:           nav.SplitStylesFor(sc, nav.SplitLine, t),
		Scrollbar:      bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
		ScrollbarHover: bloom.ScrollbarStyle{ThumbStyle: sc.Text()},
		Backdrop:       []fx.Effect{fx.Dim{Amount: 0.5}},
		Open:           th.Motion(style.MotionDialog),
		// It goes back to where it came from, so that it's clear where that is.
		Hide: th.Motion(style.MotionMenu),
	}
	if look == Boxed {
		s.Box = sc.Frame(style.Neutral, style.Idle).Padding(1, 2)
		b := s.Box.GetBorderStyle()
		s.Edge.Beside.Line, s.Edge.Stacked.Line = b.Left, b.Top
		s.Edge.Idle.Line = lipgloss.NewStyle().Foreground(s.Box.GetBorderLeftForeground())
	}
	return s
}
