// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/tones"
	"charm.land/lipgloss/v2"
)

// Styles is how a [View] looks. Get one from [StylesFor] or [DefaultStyles].
type Styles struct {
	// Frame is the box around the view, and FrameFocused the box while it has focus. By
	// default there is none. The title goes on its top border, the status on its bottom one and the
	// scrollbar on its right one, if it has those.
	Frame, FrameFocused lipgloss.Style
	Title, Info         lipgloss.Style

	// Name is the name of the cell in the formula bar, Sign what's after it, and Bar what the cell
	// holds. Arrow goes before what a formula comes to while it's typed, in Result.
	Name, Sign, Bar, Result lipgloss.Style
	SignText, Arrow         string

	// Pad is how many spaces are on either side of what's in a cell.
	Pad int
	// Header is the style of the letters of the columns, and Number that of the numbers of the rows. The
	// current ones are those that the selection is in.
	Header, HeaderCurrent, Number, NumberCurrent lipgloss.Style
	// Separator goes between the columns, and FrozenSeparator after those that are frozen. Either can be
	// "" for none.
	Separator, FrozenSeparator           string
	SeparatorStyle, FrozenSeparatorStyle lipgloss.Style
	// Rule is repeated under the letters, with RuleCross where it meets a separator. With "", there's none.
	Rule, RuleCross string
	RuleStyle       lipgloss.Style
	// Handle shows on the edge of a column while the pointer is on it or drags it.
	Handle      string
	HandleStyle lipgloss.Style
	// MoreLeft and MoreRight are beside the letters if cells that hold something are scrolled off that side.
	MoreLeft, MoreRight string
	MoreStyle           lipgloss.Style

	// Cell is the text in a cell, Frozen that in a frozen row or column, Negative a number below zero, and
	// Failed a formula without a result. Tones are the styles for [View.Tone], by tone.
	Cell, Frozen, Negative, Failed lipgloss.Style
	Tones                          []lipgloss.Style
	// Stripe is the fill of every other row.
	Stripe lipgloss.Style

	// Cursor is the cell with the cursor, CursorBlurred the same while the view has no focus, and
	// Selection the other cells that are selected.
	Cursor, CursorBlurred, Selection lipgloss.Style
	// Refs are for what the formula refers to that's being edited, one after the other.
	Refs []RefStyle
	// Edit is the field in the cell that's edited.
	Edit input.Styles

	// Status is the status, StatusRange the range in it, StatusSum its sum, and StatusError what's wrong with a
	// formula.
	Status, StatusRange, StatusSum, StatusError lipgloss.Style

	// Scrollbar is the scrollbar, and ScrollbarHover replaces it under the pointer. If its
	// thumb has no color, it takes that of the border it's on.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// RefStyle is how one of the cells or ranges is shown that a formula refers to. Text is its name in the
// formula, and Fill the cells.
type RefStyle struct{ Text, Fill lipgloss.Style }

// DefaultStyles returns the styles of a view that looks like [Ruled], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Ruled) }

// StylesFor returns the styles of a look, for drawing on sc.
func StylesFor(sc style.Scope, l Look) Styles {
	plain := lipgloss.NewStyle()
	fill := func(st lipgloss.Style) lipgloss.Style { return plain.Background(st.GetBackground()) }
	soft := func(t style.Tone) lipgloss.Style { return fill(sc.Tone(t, style.Soft, style.Idle)) }
	head := fill(tones.Stripe(sc))
	primary := sc.ToneText(style.Primary)
	st := Styles{
		Frame: plain, FrameFocused: plain, Title: sc.Heading(), Info: sc.Subtle(),
		Name: style.Onto(sc.Text().Bold(true), head), Sign: sc.Subtle().Italic(true), SignText: "fx",
		Bar: sc.Text(), Result: sc.Muted(), Arrow: "→",
		Pad: 1, Header: style.Onto(sc.Muted(), head), HeaderCurrent: style.Onto(primary.Bold(true), head),
		SeparatorStyle: sc.Line(), FrozenSeparator: "│", FrozenSeparatorStyle: sc.LineStrong(), RuleStyle: sc.LineStrong(),
		Handle: "┃", HandleStyle: primary,
		MoreLeft: "◂", MoreRight: "▸", MoreStyle: style.Onto(primary.Bold(true), head),
		Cell: sc.Text(), Frozen: sc.Muted().Bold(true), Negative: sc.ToneText(style.Danger),
		Failed: sc.ToneText(style.Danger).Italic(true),
		Cursor: sc.Tone(style.Primary, style.Solid, style.Idle).Bold(true), CursorBlurred: fill(sc.Row(style.Active)).Underline(true),
		Selection: soft(style.Primary), Edit: input.StylesFor(sc, input.Inset),
		Status: sc.Muted(), StatusRange: sc.Text(), StatusSum: sc.Text().Bold(true), StatusError: sc.ToneText(style.Danger),
		Scrollbar: bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.LineStrong()},
	}
	st.ScrollbarHover = bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: primary}
	st.Number, st.NumberCurrent = st.Header, st.HeaderCurrent
	switch l {
	case Ruled:
		st.Separator, st.Rule, st.RuleCross = "│", "─", "┼"
	case Zebra:
		st.Stripe = tones.Stripe(sc)
	case Borderless:
		st.Number, st.NumberCurrent = sc.Muted(), primary.Bold(true)
		st.Header, st.HeaderCurrent = st.Number.Underline(true), st.NumberCurrent.Underline(true)
		st.MoreStyle = primary.Bold(true)
	}
	for _, t := range style.Tones() {
		text := sc.ToneText(t)
		if t == style.Neutral {
			text = sc.Text()
		}
		st.Tones = append(st.Tones, text)
	}
	for _, t := range []style.Tone{style.Info, style.Success, style.Warning, style.Secondary} {
		st.Refs = append(st.Refs, RefStyle{Text: sc.ToneText(t).Bold(true), Fill: soft(t)})
	}
	switch sc.Theme().Depth() {
	case style.Depth16:
		// Without soft fills, what's selected is in reverse.
		st.Selection = plain.Reverse(true)
		st.Cursor = st.Cursor.Underline(true)
		for i := range st.Refs {
			st.Refs[i].Fill = st.Refs[i].Text.Bold(false).Underline(true)
		}
	case style.DepthNone:
		st.Header, st.Number, st.Sign = st.Header.Faint(true), st.Number.Faint(true), plain.Faint(true)
		st.Selection, st.Cursor = plain.Reverse(true), plain.Reverse(true).Bold(true).Underline(true)
		st.CursorBlurred, st.Failed = plain.Underline(true), plain.Italic(true)
		for i := range st.Refs {
			st.Refs[i] = RefStyle{Text: plain.Bold(true).Underline(true), Fill: plain.Underline(true)}
		}
	case style.DepthTrue, style.Depth256:
	}
	return st
}
