// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package list

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/shell"
	"charm.land/lipgloss/v2"
)

// Look is how a list marks the row under its cursor.
type Look = collection.Look

const (
	// Bar shades the cursor's row softly, with a bar at its left edge.
	Bar = collection.Bar
	// Inverted fills the cursor's row solidly in the primary tone.
	Inverted = collection.Inverted
	// Arrow points at the cursor's row, without shading it.
	Arrow = collection.Arrow
)

// Density is how much room a list's rows take.
type Density = collection.Density

const (
	// Compact puts rows one under the other.
	Compact = collection.Compact
	// Comfortable puts a blank line between rows, and more space on each
	// side of their content.
	Comfortable = collection.Comfortable
)

// Styles is how a list looks. Build one from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Rows is how the rows look: their fills, the cursor's lead, the
	// selection's checks, the headings and separators, and the scrollbar. Of
	// its text styles, an item's title is drawn in Text, and its detail and
	// hint in Muted.
	Rows collection.Styles

	// Badge returns the style of an item's badge in its tone. CursorBadge
	// replaces it on the cursor's row while the list has focus. Both are
	// drawn onto the row's fill.
	Badge, CursorBadge func(tone style.Tone) lipgloss.Style

	// Filter is how the filter's line looks.
	Filter input.Styles

	// Frame is the box around the list, and FrameFocused is the box while
	// the list has focus. By default there is none.
	//
	// If the box has a top border, the title and the count of selected items
	// go on it. Otherwise they go on a line above the rows, when the list
	// has a title or a multiple selection. If the box has a right border,
	// the scrollbar goes on it. A thumb there with no color of its own takes
	// the border's color.
	Frame, FrameFocused lipgloss.Style
	// Title is the style of the list's title, and Count of how many items
	// are selected.
	Title, Count lipgloss.Style

	// Empty is the style of the text that says there are no items, or that
	// the filter matched none. Query is the style of the filter's query in
	// that text. Hint is the style of the line under it, which says what to
	// do about it.
	Empty, Query, Hint lipgloss.Style
}

// DefaultStyles returns the default styles for drawing on sc, which are the
// [Bar] look and [Compact] density.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Bar, Compact) }

// StylesFor returns the styles for drawing on sc with the given look and
// density.
func StylesFor(sc style.Scope, look Look, density Density) Styles {
	rows := collection.StylesFor(sc, look, density)
	sel := sc.Theme().On(style.SelectedRow)
	badge := func(t style.Tone) lipgloss.Style {
		if t == style.Neutral {
			return sc.Muted()
		}
		return sc.ToneText(t)
	}
	cursor := func(t style.Tone) lipgloss.Style {
		if t == style.Neutral {
			return sel.Muted()
		}
		return sel.ToneText(t)
	}
	switch look {
	case Inverted:
		// Only the fill's own text color is readable on the solid fill.
		cursor = func(style.Tone) lipgloss.Style { return rows.CursorText.Muted }
	case Arrow:
		cursor = badge
	case Bar:
	}

	fs := input.StylesFor(sc, input.Inline)
	fs.Prefix = sc.ToneText(style.Primary).Bold(true)
	fs.Suffix = sc.Subtle()
	fs.Placeholder = sc.Subtle()

	return Styles{
		Rows:         rows,
		Badge:        badge,
		CursorBadge:  cursor,
		Filter:       fs,
		Frame:        lipgloss.NewStyle(),
		FrameFocused: lipgloss.NewStyle(),
		Title:        sc.Heading(),
		Count:        sc.ToneText(style.Primary),
		Empty:        sc.Muted(),
		Query:        sc.Text().Bold(true),
		Hint:         sc.Subtle(),
	}
}

// boxed returns s with the list in a box drawn on sc. The title and count go
// on the box's top border, and the scrollbar on its right border, in the
// border's color. The border is brighter while the list has focus.
func boxed(s Styles, sc style.Scope) Styles {
	s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
	s.Rows.Scrollbar.ThumbStyle = s.Rows.Scrollbar.ThumbStyle.UnsetForeground()
	return s
}

// shell returns the styles of s that the shell around the rows is drawn
// with.
func (s *Styles) shell() shell.Styles {
	return shell.Styles{
		Rows: &s.Rows, Frame: s.Frame, FrameFocused: s.FrameFocused, Title: s.Title, Count: s.Count,
		Empty: s.Empty, Query: s.Query, Hint: s.Hint,
	}
}
