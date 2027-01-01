// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/cards"
	"bloomfx.dev/petals/internal/tones"
	"charm.land/lipgloss/v2"
)

// Look is how the cards of a board look.
type Look uint8

const (
	// Outlined draws a border around each card. It's brighter under the pointer, and
	// bold in the primary tone under the cursor, on a soft fill.
	Outlined Look = iota
	// Filled draws each card flat, on a fill of its own. Where shades can't show, as
	// with 16 colors, each card has a border.
	Filled
	// Compact draws each card on one line.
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

// Styles is how a board looks. Build one from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Card is the box around a card: its border, its padding and its fill. Hover
	// replaces it under the pointer. Cursor is the box under the cursor while the board
	// has focus, and CursorBlurred the box while it doesn't. Dragged is the box of the
	// card that's dragged. All of them should be equally wide and tall, so that nothing
	// moves as the cursor does.
	Card, Hover, Cursor, CursorBlurred, Dragged lipgloss.Style
	// Text is the styles of what's in a card. A title is drawn in Text. CursorText
	// replaces it under the cursor while the board has focus, and for the card that's
	// dragged. Both are drawn onto the card's fill.
	Text, CursorText collection.RowText
	// Label returns the style of a label in its tone, and of an assignee in theirs.
	// CursorLabel replaces it where CursorText replaces Text.
	Label, CursorLabel func(tone style.Tone) lipgloss.Style
	// LabelMark goes before each label. AssigneeOpen and AssigneeClose go around the
	// initials of an assignee. Locked goes before the reason that an item is disabled.
	LabelMark, AssigneeOpen, AssigneeClose, Locked string
	// OneLine puts what's under a card's title at the end of its line instead.
	OneLine bool
	// Gap is how many blank lines go between the cards of a column, and ColumnGap how
	// many cells between columns. The scrollbar of a column is in the gap after it, so
	// it takes at least one cell to show.
	Gap, ColumnGap int
	// HeaderGap is how many blank lines go between the headers and the cards. There are
	// none on a board with lanes, where the heading of a lane is between them.
	HeaderGap int

	// Header is the box of a column's header, which is one line. HeaderHover replaces
	// it under the pointer. Title is the style of the column's title, and TitleCursor
	// that of the column under the cursor while the board has focus. Count is the style
	// of how many cards there are, after CountSep. Over replaces it once there are more
	// than the column's limit, with OverMark after it.
	Header, HeaderHover      lipgloss.Style
	Title, TitleCursor       lipgloss.Style
	Count, Over              lipgloss.Style
	CountSep, OverMark       string
	Spine, SpineHover        lipgloss.Style // of a collapsed column, under its header
	SpineCursor              lipgloss.Style // under the cursor, while the board has focus
	Empty, EmptyCursor       lipgloss.Style // of the text in a column with no cards
	Lane, LaneHover          lipgloss.Style // of a lane's heading, which is one line
	LaneCursor               lipgloss.Style // of a folded lane under the cursor, with its title in SpineCursor
	LaneTitle                lipgloss.Style
	Arrow                    lipgloss.Style // of the arrows below
	Expanded, Collapsed      string         // on a column's header and a lane's heading
	MoreBefore, MoreAfter    string         // where there are more columns than fit
	Scrollbar, ScrollbarOver bloom.ScrollbarStyle

	// Glide is how a card slides into its new place when a key moves it.
	Glide style.Transition
}

// DefaultStyles returns the default styles for drawing on sc, which are the [Outlined]
// look.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Outlined) }

// StylesFor returns the styles for drawing on sc with the given look.
func StylesFor(sc style.Scope, look Look) Styles {
	t := sc.Theme()
	// A card is that of the cards petal. On one line it has no border around it.
	of := cards.Outlined
	if look == Filled {
		of = cards.Filled
	}
	c := cards.StylesFor(sc, of)
	head, on := tones.Above(sc), t.On(style.SelectedRow)
	selected := sc.Row(style.Selected | style.Focus)
	hover := sc.Row(style.Hover)

	s := Styles{
		Card:          c.Card,
		Hover:         c.Hover,
		Cursor:        c.Cursor,
		CursorBlurred: c.CursorBlurred,
		Dragged:       c.Cursor.BorderStyle(lipgloss.DoubleBorder()),
		Text:          c.Text,
		CursorText:    c.CursorText,
		Label:         c.Badge,
		CursorLabel:   c.CursorBadge,
		LabelMark:     "◆ ",
		AssigneeOpen:  "(",
		AssigneeClose: ")",
		Locked:        c.Locked,
		Gap:           c.LineGap,
		ColumnGap:     1,

		Header:      head.Fill().Padding(0, 1),
		HeaderHover: head.Row(style.Hover).Padding(0, 1),
		Title:       head.Text().Bold(true),
		TitleCursor: head.ToneText(style.Primary).Bold(true),
		Count:       head.Muted(),
		Over:        head.ToneText(style.Danger).Bold(true),
		CountSep:    " · ",
		OverMark:    " ▲",
		Spine:       sc.Muted(),
		SpineHover:  style.Onto(sc.Text(), hover),
		SpineCursor: style.Onto(on.ToneText(style.Primary).Bold(true), selected),
		Empty:       sc.Subtle().Italic(true),
		EmptyCursor: style.Onto(on.ToneText(style.Primary), selected),
		Lane:        lipgloss.NewStyle(),
		LaneHover:   hover,
		LaneCursor:  selected,
		LaneTitle:   sc.Text().Bold(true),
		Arrow:       sc.Muted(),
		Expanded:    "▾",
		Collapsed:   "▸",
		MoreBefore:  "‹",
		MoreAfter:   "›",
		Scrollbar:   bloom.ScrollbarStyle{ThumbStyle: sc.Line()},
		ScrollbarOver: bloom.ScrollbarStyle{
			Thumb: "█", ThumbStyle: sc.LineStrong(),
		},
		Glide: t.Motion(style.MotionChange),
	}
	if look == Filled {
		s.HeaderGap = s.Gap // the fill of a card would go on from that of the header
	}
	if look == Compact {
		// The border at the left is the mark of the cursor.
		line := func(glyph string, box lipgloss.Style) lipgloss.Style {
			return lipgloss.NewStyle().Inherit(box).
				Border(lipgloss.Border{Left: glyph}, false, false, false, true).
				BorderForeground(sc.ToneText(style.Primary).GetForeground()).
				BorderBackground(box.GetBackground()).PaddingRight(1)
		}
		s.Card, s.Hover = line(" ", lipgloss.NewStyle()), line(" ", hover)
		s.Cursor, s.Dragged = line("▎", selected), line("║", selected)
		s.CursorBlurred = line("▎", sc.Row(style.Selected))
		s.CursorText.Text = on.ToneText(style.Primary).Bold(true)
		s.CursorLabel = on.ToneText
		s.Gap, s.OneLine = 0, true
	}
	return s
}
