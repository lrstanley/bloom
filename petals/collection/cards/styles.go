// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/shell"
	"charm.land/lipgloss/v2"
)

// Look is how cards look.
type Look uint8

const (
	// Outlined draws a border around each card. It's brighter under the
	// pointer, and bold in the primary tone under the cursor, on a soft fill.
	Outlined Look = iota
	// Filled draws each card on a fill of its own, and a border only under the
	// cursor. Where shades can't show, as with 16 colors, each card has a
	// border.
	Filled
	// Compact draws only each card's title and badges, on one line in a border.
	Compact
)

var lookNames = [...]string{"outlined", "filled", "compact"}

// String returns the look's name, such as "filled".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Styles is how the cards look. Build one from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Card is the box around a card: its border, its padding and its fill.
	// Hover replaces it under the pointer, and Marked for a selected item.
	// Cursor is the box under the cursor while the cards have focus, and
	// CursorBlurred the box while they don't. All of them should be equally
	// wide and tall, so that nothing moves as the cursor does.
	Card, Hover, Marked, Cursor, CursorBlurred lipgloss.Style

	// Text is the styles of what's in a card. An item's title is drawn in
	// Text, and its meta in Muted. CursorText replaces it under the cursor
	// while the cards have focus. Both are drawn onto the card's fill.
	Text, CursorText collection.RowText
	// Badge returns the style of a badge in its tone. CursorBadge replaces it
	// under the cursor while the cards have focus. Both are drawn onto the
	// card's fill.
	Badge, CursorBadge func(tone style.Tone) lipgloss.Style

	// Actions is the style of the keys and labels of an item's actions, under
	// the cursor. Under the pointer elsewhere, the labels are in its Label.
	// ActionHover is the style of the one under the pointer. ActionGap is how
	// many cells go between them.
	Actions     feedback.Styles
	ActionHover lipgloss.Style
	ActionGap   int

	// These glyphs go on the top border of a card, at its right, to show
	// whether it's selected. In a multiple selection, Check goes on a selected
	// card, and Uncheck on one that isn't. In a single selection, Chosen goes
	// on the selected card. Check and Chosen are drawn in CheckStyle, and
	// Uncheck in UncheckStyle.
	Check, Uncheck, Chosen   string
	CheckStyle, UncheckStyle lipgloss.Style
	// Locked goes before the reason that an item is disabled.
	Locked string

	// TitleOnly leaves out an item's meta and actions, and puts its badges at
	// the end of the title's line.
	TitleOnly bool

	// Heading is the style of a group's heading. A separator is a line of
	// SeparatorChar in Separator.
	Heading, Separator lipgloss.Style
	SeparatorChar      string

	// Gap is how many cells go between cards side by side, and LineGap how
	// many blank lines go between lines of cards.
	Gap, LineGap int

	// Scrollbar is how the scrollbar looks.
	Scrollbar bloom.ScrollbarStyle

	// Filter is how the filter's line looks.
	Filter input.Styles

	// Frame is the box around all the cards, and FrameFocused is the box while
	// they have focus. By default there is none.
	//
	// If the box has a top border, the title and the count of selected items
	// go on it. Otherwise they go on a line above the cards, when there is a
	// title or a multiple selection. If the box has a right border, the
	// scrollbar goes on it. A thumb there with no color of its own takes the
	// border's color.
	Frame, FrameFocused lipgloss.Style
	// Title is the style of the title of the cards, and Count of how many
	// items are selected.
	Title, Count lipgloss.Style

	// Empty is the style of the text that says there are no items, or that
	// the filter matched none. Query is the style of the filter's query in
	// that text. Hint is the style of the line under it, which says what to
	// do about it.
	Empty, Query, Hint lipgloss.Style
}

// DefaultStyles returns the default styles for drawing on sc, which are the
// [Outlined] look.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Outlined) }

// StylesFor returns the styles for drawing on sc with the given look.
func StylesFor(sc style.Scope, look Look) Styles {
	t := sc.Theme()
	card, hover, sel := sc, sc.Row(style.Hover), sc.Row(style.Selected|style.Focus)
	if look == Filled {
		card = above(sc)
		hover, sel = card.Row(style.Hover), card.Fill()
	}

	// The border keeps its place where it's hidden, so every box is as large as
	// the others.
	box := card.Frame(style.Neutral, style.Idle).Padding(0, 1)
	if look == Filled {
		box = card.Box(style.Idle).Padding(0, 1)
	}
	strong := onEdges(box, card.LineStrong())
	bold := box.BorderStyle(lipgloss.ThickBorder())

	// Under the cursor, text is drawn for the fill there. If that is reverse
	// video, as it can be with 16 colors, a whole card of it is too much, and
	// the bold border is enough.
	cursor, on := onEdges(bold, card.ToneText(style.Primary)), card
	if shaded(sel) && look != Filled {
		cursor, on = cursor.Background(sel.GetBackground()), t.On(style.SelectedRow)
	}
	if shaded(hover) {
		strong = strong.Background(hover.GetBackground())
		if look == Filled {
			strong = strong.BorderBackground(hover.GetBackground())
		}
	}

	text := collection.RowText{
		Text:     card.Text(),
		Muted:    card.Muted(),
		Disabled: card.Subtle(),
		Danger:   card.ToneText(style.Danger),
		Match:    card.ToneText(style.Primary).Bold(true),
	}
	fs := input.StylesFor(sc, input.Inline)
	fs.Prefix = sc.ToneText(style.Primary).Bold(true)
	fs.Suffix = sc.Subtle()
	fs.Placeholder = sc.Subtle()

	s := Styles{
		Card:          box,
		Hover:         strong,
		Marked:        onEdges(box, card.ToneText(style.Primary)),
		Cursor:        cursor,
		CursorBlurred: onEdges(bold, card.LineStrong()),
		Text:          text,
		CursorText: collection.RowText{
			Text:     on.ToneText(style.Primary).Bold(true),
			Muted:    on.Muted(),
			Disabled: on.Subtle(),
			Danger:   on.ToneText(style.Danger).Bold(true),
			Match:    on.ToneText(style.Primary).Bold(true).Underline(true),
		},
		Badge:         card.ToneText,
		CursorBadge:   on.ToneText,
		Actions:       feedback.DefaultStyles(on),
		ActionHover:   on.Text().Underline(true),
		ActionGap:     2,
		Check:         "[x]",
		Uncheck:       "[ ]",
		Chosen:        "✓",
		CheckStyle:    card.ToneText(style.Primary).Bold(true),
		UncheckStyle:  card.Subtle(),
		Locked:        "⊘ ",
		TitleOnly:     look == Compact,
		Heading:       sc.Muted().Bold(true),
		Separator:     sc.Line(),
		SeparatorChar: "─",
		Gap:           1,
		Scrollbar:     bloom.ScrollbarStyle{ThumbStyle: sc.Line()},
		Filter:        fs,
		Frame:         lipgloss.NewStyle(),
		FrameFocused:  lipgloss.NewStyle(),
		Title:         sc.Heading(),
		Count:         sc.ToneText(style.Primary),
		Empty:         sc.Muted(),
		Query:         sc.Text().Bold(true),
		Hint:          sc.Subtle(),
	}
	if look == Filled && card.Shaded() {
		// Fills need space between them to look apart.
		s.Gap, s.LineGap = 2, 1
	}
	return s
}

// above returns the scope for drawing on a fill that shows on sc.
func above(sc style.Scope) style.Scope {
	switch sc.Layer() {
	case style.Surface:
		return sc.On(style.Raised)
	case style.Raised:
		return sc.On(style.Overlay)
	case style.Background, style.Overlay, style.Inset, style.SelectedRow:
	}
	return sc.On(style.Surface)
}

// shaded reports whether fill is a color, rather than reverse video or an
// attribute that stands in for one.
func shaded(fill lipgloss.Style) bool {
	return style.HasColor(fill.GetBackground()) && !fill.GetReverse()
}

// onEdges returns box with its border in the color of line.
func onEdges(box, line lipgloss.Style) lipgloss.Style {
	return box.BorderForeground(line.GetForeground())
}

// boxed returns s with the cards in a box drawn on sc. The title and count go
// on the box's top border, and the scrollbar on its right border, in the
// border's color. The border is brighter while the cards have focus.
func boxed(s Styles, sc style.Scope) Styles {
	s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
	s.Scrollbar.ThumbStyle = s.Scrollbar.ThumbStyle.UnsetForeground()
	return s
}

// rows returns the styles of the collection under the cards. They have no fill
// and no marks, because the cards draw their own.
func (s *Styles) rows() collection.Styles {
	return collection.Styles{
		Text: s.Text, CursorText: s.CursorText,
		Heading: s.Heading, Separator: s.Separator, SeparatorChar: s.SeparatorChar,
		Gap: s.LineGap, Scrollbar: s.Scrollbar, ScrollbarHover: s.Scrollbar,
	}
}

// shell returns the styles of s that the shell around the cards is drawn with.
// rows are the styles from [Styles.rows].
func (s *Styles) shell(rows *collection.Styles) shell.Styles {
	return shell.Styles{
		Rows: rows, Frame: s.Frame, FrameFocused: s.FrameFocused, Title: s.Title, Count: s.Count,
		Empty: s.Empty, Query: s.Query, Hint: s.Hint,
	}
}
