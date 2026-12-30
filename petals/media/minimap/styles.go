// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/tones"
	"charm.land/lipgloss/v2"
)

// Look is what a [Map] is drawn with.
type Look uint8

const (
	// Braille draws the text in dots, four rows of them to a cell.
	Braille Look = iota
	// HalfBlock draws it in half blocks, for fonts without braille.
	HalfBlock
	// MarksOnly leaves out the text. What's left is a scrollbar with the marks on it.
	MarksOnly
)

var lookNames = [...]string{"braille", "half-block", "marks"}

// String returns the look's name, such as "half-block".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Braille, HalfBlock, MarksOnly} }

// Styles is how a [Map] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Marker is what the text is drawn with. It can be any marker, for example
	// [chart.Quadrant]. With MarksOnly, the text isn't drawn.
	Marker    chart.Marker
	MarksOnly bool

	// Text draws the lines that are out of sight, and InSight those in sight. The
	// background of InSight fills all of the part in sight.
	Text, InSight lipgloss.Style

	// Bar is the line beside the part in sight, and its track the line beside the
	// rest. BarHover is for while the pointer is over the map, and BarFocused for
	// while the map has focus.
	Bar, BarHover, BarFocused bloom.ScrollbarStyle

	// Marks are the styles of the marks and Glyphs their glyphs, by tone. A group
	// can have a glyph of its own (see [Marks]).
	Marks  []lipgloss.Style
	Glyphs []string
}

// mark returns how the marks of g are drawn.
func (st *Styles) mark(g *Marks) (glyph string, look lipgloss.Style) {
	if i := int(g.Tone); i < len(st.Glyphs) {
		glyph = st.Glyphs[i]
	}
	if g.Glyph != "" {
		glyph = g.Glyph
	}
	if i := int(g.Tone); i < len(st.Marks) {
		look = st.Marks[i]
	}
	return glyph, look
}

// DefaultStyles returns the styles of a map in [Braille], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Braille) }

// StylesFor returns the styles of a map in look, for drawing on sc.
func StylesFor(sc style.Scope, look Look) Styles {
	st := Styles{
		MarksOnly:  look == MarksOnly,
		Text:       sc.Subtle(),
		InSight:    sc.Text().Inherit(sc.Row(style.Selected)),
		Bar:        bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.LineStrong()},
		BarHover:   bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.ToneText(style.Primary)},
		BarFocused: bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.ToneText(style.Primary)},
	}
	if sc.Theme().Depth() == style.DepthNone {
		st.BarFocused.Thumb = "█" // the color can't show the focus
	}
	if look == HalfBlock {
		st.Marker = chart.HalfBlock
	}
	for _, t := range style.Tones() {
		st.Marks = append(st.Marks, sc.ToneText(t))
		st.Glyphs = append(st.Glyphs, tones.Glyph(t))
	}
	return st
}
