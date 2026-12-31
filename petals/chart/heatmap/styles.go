// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"image/color"
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// Look is what the cells of a [Model] are drawn with.
type Look uint8

const (
	// Squares draws a ■ for each cell, with a gap after it.
	Squares Look = iota
	// Filled fills the cells with their color, with nothing between them.
	Filled
	// Half is Filled with two rows to a row of the terminal, in cells half as wide. Four
	// times as many fit. Where colors can't be mixed, as with 16 colors, it's drawn as
	// Filled. The mouse can't tell which of the two rows it's on, so it takes the one
	// with the cursor, or else the upper one. The keys go to both.
	Half
)

var lookNames = [...]string{"squares", "filled", "half"}

// String returns the look's name, such as "squares".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Squares, Filled, Half} }

// Styles is how a [Model] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Look is what the cells are drawn with, and Square the glyph of [Squares], which is
	// one column wide.
	Look   Look
	Square string
	// Ramp is the colors of the values, from the lowest to the highest. If they can't be
	// mixed, as with 16 colors or none, the cells are in shades of ·░▒▓█ too.
	Ramp chart.Ramp
	// Glow is the color of the cell with the cursor with [Filled] and [Half]. The one
	// under the pointer is on its way there.
	Glow color.Color

	// Cursor draws the brackets around the cell with the cursor, and Hover those around
	// the one under the pointer, with [Squares]. With shades, they're in the cell.
	Cursor, Hover lipgloss.Style
	// Label draws the labels of the rows and the columns, and LabelPointed those of the
	// cell with the cursor or the pointer.
	Label, LabelPointed lipgloss.Style
	// More draws the arrows where there are more cells than fit.
	More lipgloss.Style

	// Legend draws the text at the ends of the legend. Name draws which cell the cursor or
	// the pointer is on, Value its value, and Caption what's there otherwise.
	Legend, Name, Value, Caption lipgloss.Style

	// Tip is the box beside a cell (see [Model.Tip]).
	Tip lipgloss.Style
	// Empty draws the text of a heatmap without data.
	Empty lipgloss.Style
}

// DefaultStyles returns the styles of a heatmap of [Squares], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Squares) }

// StylesFor returns the styles of a heatmap in look, for drawing on sc. Its ramp is
// [chart.Sequential], in the primary tone.
func StylesFor(sc style.Scope, look Look) Styles {
	glow := sc.Text().GetForeground()
	if page := blend.PageOf(sc); !style.HasColor(glow) && blend.Mixable(page) {
		// The terminal draws the text in a color of its own.
		glow = blend.Readable(page, color.Black, color.White)
	}
	return Styles{
		Look:         look,
		Square:       "■",
		Ramp:         chart.Sequential(sc, style.Primary),
		Glow:         glow,
		Cursor:       sc.Heading().Bold(true),
		Hover:        sc.Muted(),
		Label:        sc.Muted(),
		LabelPointed: sc.Heading(),
		More:         sc.Muted(),
		Legend:       sc.Muted(),
		Name:         sc.Heading(),
		Value:        sc.Text(),
		Caption:      sc.Subtle(),
		Tip:          sc.On(style.Overlay).Box(style.Idle).Padding(0, 1),
		Empty:        sc.Subtle(),
	}
}

// mixes reports whether the colors of st can be mixed, so that they show the values by
// themselves.
func (st *Styles) mixes() bool {
	return st.Ramp != nil && blend.Mixable(st.Ramp(0), st.Ramp(0.5), st.Ramp(1), st.Glow)
}

// look returns the look that the colors can show.
func (st *Styles) look() Look {
	if st.Look == Half && !st.mixes() {
		return Filled
	}
	return st.Look
}
