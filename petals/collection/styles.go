// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Styles is how a collection's rows look, around the content that
// [Model.Render] draws in them. Build one from a theme with [DefaultStyles]
// or [StylesFor].
type Styles struct {
	// Item is the fill of a row, and Hover the fill of a row under the
	// pointer. Cursor is the fill of the cursor's row while the collection
	// has focus, and CursorBlurred its fill while it doesn't. CursorHover
	// and CursorBlurredHover replace those two while the pointer is over the
	// cursor's row.
	Item, Hover                       lipgloss.Style
	Cursor, CursorHover               lipgloss.Style
	CursorBlurred, CursorBlurredHover lipgloss.Style

	// Glide is how the highlight of the cursor's row, which is its fill, its
	// lead and the colors of its text, moves to the row the cursor moves to.
	// The zero value, the default, moves it at once. To have it glide, use
	// the theme's [style.MotionChange]:
	//
	//	st := collection.DefaultStyles(sc)
	//	st.Glide = sc.Theme().Motion(style.MotionChange)
	//
	// Between two rows, each has part of the highlight, mixed into its own
	// colors. Where colors can't be mixed, as with 16 colors, the highlight
	// goes from row to row instead, and a move of one row is at once.
	//
	// The highlight also moves at once if the rows scroll, on a move of more
	// than half the rows in sight, during a drag, and with motion reduced or
	// off.
	Glide style.Transition

	// Text is the styles of a row's text. CursorText replaces it on the
	// cursor's row while the collection has focus. A row shown only as the
	// ancestor of a filter's match is drawn in Muted.
	//
	// A row's text is drawn onto its fill (see [style.Onto]). If the fill is
	// only an attribute, for example reverse video with no color, the text
	// gets it too.
	Text, CursorText RowText

	// Lead goes at the left edge of the cursor's row, and other rows have as
	// many spaces there. If it's empty, there's no lead. It's drawn in
	// LeadStyle, or in LeadBlurred while the collection doesn't have focus.
	//
	// LeadTail goes under Lead, down the other lines of a row taller than
	// one line. It should be as wide as Lead. Set it for a lead that
	// continues down the row, for example a bar, and leave it empty for one
	// that doesn't, for example an arrow.
	Lead, LeadTail         string
	LeadStyle, LeadBlurred lipgloss.Style

	// These glyphs go before a row to show whether it's selected. In a
	// multiple selection, Check goes before a marked row, and Uncheck before
	// a row that isn't. Partial goes before a branch with only some of
	// what's inside it marked. In a single selection, Chosen goes before the
	// selected row, and the others have as many spaces. If the glyphs of a
	// mode are all empty, it has no column for them.
	//
	// Uncheck is drawn in UncheckStyle, and the others in CheckStyle. On the
	// cursor's row while the collection has focus, they're all drawn in
	// CursorCheckStyle.
	Check, Partial, Uncheck, Chosen            string
	CheckStyle, UncheckStyle, CursorCheckStyle lipgloss.Style

	// Indent sets the width of each level of a tree's indent. Its text isn't
	// drawn. Expanded goes before a branch that shows its children, and
	// Collapsed before one that doesn't. A leaf has as many spaces there.
	//
	// Both are drawn in BranchStyle, or in CursorBranchStyle on the cursor's
	// row while the collection has focus.
	Indent, Expanded, Collapsed    string
	BranchStyle, CursorBranchStyle lipgloss.Style
	// Guide draws a tree's lines in the indent, from each row to its parent,
	// in GuideStyle. [GuideLines] is an example. An empty Guide draws no
	// lines and leaves only the indent.
	Guide      Guide
	GuideStyle lipgloss.Style

	// Locked goes before the reason that an item is disabled.
	Locked string

	// Heading is the style of an inert row with text, for example a
	// section's title. Separator is the style of an inert row without text,
	// which is drawn as a line of SeparatorChar across the row.
	Heading, Separator lipgloss.Style
	SeparatorChar      string

	// Gap is how many blank lines go between rows. Pad is how many cells of
	// space go on each side of a row's content.
	Gap, Pad int

	// Note is the style of the text shown when there are no rows.
	Note lipgloss.Style

	// Drop is the style of the line that shows where the items dragged would
	// go. The line is made of SeparatorChar. DropInto is the fill of a
	// branch that they would go into (see [Model.Movable]).
	Drop, DropInto lipgloss.Style

	// Scrollbar is how the scrollbar looks, and ScrollbarHover is how it
	// looks under the pointer.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// Guide is the glyphs that draw a tree's lines in the indent. Pipe, Tee and
// Elbow should each be as wide as [Styles] Indent.
type Guide struct {
	// Pipe goes on a row where the line of one of its ancestors passes by,
	// because that ancestor has siblings after it. Tee goes before a row
	// with siblings after it, and Elbow before the last sibling.
	Pipe, Tee, Elbow string
	// Leaf goes before a leaf below the top level, in the place where a
	// branch has its arrow. It carries the line of Tee or Elbow on to the
	// leaf's text.
	Leaf string
}

var (
	// GuideLines draws a tree's lines square: │ ├─ └─.
	GuideLines = Guide{Pipe: "│ ", Tee: "├─", Elbow: "└─", Leaf: "─"}
	// GuideRounded draws a tree's lines with a rounded last corner: │ ├─ ╰─.
	GuideRounded = Guide{Pipe: "│ ", Tee: "├─", Elbow: "╰─", Leaf: "─"}
)

// Indent returns the lines in the indent of row r, up to its arrow. It is as
// wide as Pipe for each of the row's ancestors. It is empty at the top level,
// and for a Guide that draws no lines. Pipe is measured with [ansi.GraphemeWidth].
func (g Guide) Indent(r Row) string { return g.IndentBy(r, ansi.GraphemeWidth) }

// IndentBy is [Guide.Indent], with Pipe measured with method. In a component,
// that's the [bloom.Context.WidthMethod].
func (g Guide) IndentBy(r Row, method ansi.Method) string {
	if r.Depth == 0 || (g.Tee == "" && g.Elbow == "") {
		return ""
	}
	var b strings.Builder
	for d := 1; d < r.Depth; d++ {
		if r.Continues(d) {
			b.WriteString(g.Pipe)
		} else {
			b.WriteString(strings.Repeat(" ", method.StringWidth(g.Pipe)))
		}
	}
	b.WriteString(pick(r.Last(), g.Elbow, g.Tee))
	return b.String()
}

// RowText is the styles of the text drawn on a row.
type RowText struct {
	// Text is for an item's text, and Muted for text beside it, for example
	// a detail.
	Text, Muted lipgloss.Style
	// Disabled is for the text of a disabled item, and Danger for the text
	// of an item that does something destructive.
	Disabled, Danger lipgloss.Style
	// Match is for the letters that a filter matched.
	Match lipgloss.Style
}

// Onto returns t with each of its styles drawn onto fill (see [style.Onto]).
func (t RowText) Onto(fill lipgloss.Style) RowText {
	return RowText{
		Text:     style.Onto(t.Text, fill),
		Muted:    style.Onto(t.Muted, fill),
		Disabled: style.Onto(t.Disabled, fill),
		Danger:   style.Onto(t.Danger, fill),
		Match:    style.Onto(t.Match, fill),
	}
}

// Look is how a collection marks the row under its cursor.
type Look uint8

const (
	// Bar shades the cursor's row softly, with a bar at its left edge.
	Bar Look = iota
	// Inverted fills the cursor's row solidly in the primary tone, like
	// reverse video.
	Inverted
	// Arrow points at the cursor's row, without shading it.
	Arrow
)

var lookNames = [...]string{"bar", "inverted", "arrow"}

// String returns the look's name, such as "inverted".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Density is how much room a collection's rows take.
type Density uint8

const (
	// Compact puts rows one under the other.
	Compact Density = iota
	// Comfortable puts a blank line between rows, and more space on each
	// side of their content.
	Comfortable
)

var densityNames = [...]string{"compact", "comfortable"}

// String returns the density's name, such as "compact".
func (d Density) String() string {
	if int(d) < len(densityNames) {
		return densityNames[d]
	}
	return "density(" + strconv.Itoa(int(d)) + ")"
}

// DefaultStyles returns the default styles for drawing on sc, which are the
// [Bar] look and [Compact] density.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Bar, Compact) }

// StylesFor returns the styles for drawing on sc with the given look and
// density.
func StylesFor(sc style.Scope, look Look, density Density) Styles {
	t := sc.Theme()
	text := RowText{
		Text:     sc.Text(),
		Muted:    sc.Muted(),
		Disabled: sc.Subtle(),
		Danger:   sc.ToneText(style.Danger),
		Match:    sc.ToneText(style.Primary).Bold(true),
	}
	sel := t.On(style.SelectedRow)
	cursorText := RowText{
		Text:     sel.Text(),
		Muted:    sel.Muted(),
		Disabled: sel.Subtle(),
		Danger:   sel.ToneText(style.Danger),
		Match:    sel.ToneText(style.Primary).Bold(true).Underline(true),
	}
	cursorCheck := sel.ToneText(style.Primary)
	if cursorText.Text.GetReverse() {
		// With 16 colors, the row can be drawn in reverse video. A glyph
		// with its own color would then fill its cell. The check and the
		// matched letters use the row's text style instead, and stand out by
		// weight.
		cursorText.Match = cursorText.Text.Bold(true).Underline(true)
		cursorCheck = cursorText.Text.Bold(true)
	}
	s := Styles{
		Item:               lipgloss.NewStyle(),
		Hover:              sc.Row(style.Hover),
		Cursor:             sc.Row(style.Selected | style.Focus),
		CursorHover:        sc.Row(style.Selected | style.Focus | style.Hover),
		CursorBlurred:      sc.Row(style.Selected),
		CursorBlurredHover: sc.Row(style.Selected | style.Hover),
		Text:               text,
		CursorText:         cursorText,
		Lead:               "▎",
		LeadTail:           "▎",
		LeadStyle:          sc.ToneText(style.Primary),
		LeadBlurred:        sc.Subtle(),
		Check:              "[x]",
		Partial:            "[-]",
		Uncheck:            "[ ]",
		Chosen:             "✓",
		CheckStyle:         sc.ToneText(style.Primary),
		UncheckStyle:       sc.Subtle(),
		CursorCheckStyle:   cursorCheck,
		Indent:             "  ",
		Expanded:           "▾",
		Collapsed:          "▸",
		BranchStyle:        sc.Muted(),
		CursorBranchStyle:  sel.Muted(),
		Locked:             "⊘ ",
		Heading:            sc.Muted().Bold(true),
		Separator:          sc.Line(),
		SeparatorChar:      "─",
		Pad:                1,
		Note:               sc.Subtle().Italic(true),
		GuideStyle:         sc.Line(),
		Drop:               sc.ToneText(style.Primary),
		DropInto:           sc.Tone(style.Primary, style.Soft, style.Idle),
		Scrollbar:          bloom.ScrollbarStyle{ThumbStyle: sc.Line()},
		ScrollbarHover:     bloom.ScrollbarStyle{ThumbStyle: sc.LineStrong()},
	}

	switch look {
	case Inverted:
		// The cursor's row is a solid fill. Everything on it is drawn in the
		// fill's own text color, which is readable on it at any color depth.
		fill := sc.Tone(style.Primary, style.Solid, style.Idle)
		s.Cursor, s.CursorHover = fill, sc.Tone(style.Primary, style.Solid, style.Hover)
		on := lipgloss.NewStyle().Foreground(fill.GetForeground())
		s.CursorText = RowText{
			Text:     on.Bold(true),
			Muted:    on,
			Disabled: on.Faint(true),
			Danger:   on.Bold(true),
			Match:    on.Bold(true).Underline(true),
		}
		s.CursorCheckStyle, s.CursorBranchStyle = on, on
		s.Lead, s.LeadTail = "", ""
	case Arrow:
		// Only the arrow and the weight of the text mark the cursor's row.
		// The pointer still shades the row it's over.
		s.Cursor, s.CursorBlurred = s.Item, s.Item
		s.CursorHover, s.CursorBlurredHover = s.Hover, s.Hover
		s.CursorText = text
		s.CursorText.Text = text.Text.Bold(true)
		s.CursorCheckStyle, s.CursorBranchStyle = s.CheckStyle, s.BranchStyle
		s.Lead, s.LeadTail = "›", ""
		s.LeadStyle = s.LeadStyle.Bold(true)
	case Bar:
	}

	if density == Comfortable {
		s.Gap, s.Pad = 1, 2
	}
	return s
}
