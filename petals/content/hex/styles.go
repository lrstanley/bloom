// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Styles is how a [View] looks. Get one from [StylesFor] or [DefaultStyles].
type Styles struct {
	// Frame is the box around the view, and FrameFocused the box while it has focus. By
	// default there is none. The title goes on its top border and the scrollbar on its
	// right one, if it has those.
	Frame, FrameFocused lipgloss.Style
	Title, Info         lipgloss.Style

	// Offset is the style of the offsets beside the rows, and OffsetCurrent that of the
	// cursor's row. They're also those of the ruler.
	Offset, OffsetCurrent lipgloss.Style
	// Zero, Printable, Space, Control and High are the styles of the kinds of bytes: zeros,
	// letters and signs, spaces, other control characters, and those that aren't ASCII.
	Zero, Printable, Space, Control, High lipgloss.Style
	// Dot stands for a byte that isn't a character that can be shown. It must be one column
	// wide. It's in DotStyle, or if that has no color, in the style of the kind of byte.
	Dot      string
	DotStyle lipgloss.Style
	// Rule is the line between the panes.
	Rule      string
	RuleStyle lipgloss.Style

	// Cursor is the byte with the cursor, in the pane that it's in, and CursorOther the same
	// byte in the other. CursorBlurred is both while the view has no focus.
	Cursor, CursorOther, CursorBlurred lipgloss.Style
	// Selection is what's selected.
	Selection lipgloss.Style
	// Match is what the matches of a search are drawn in, and MatchCurrent the one that was
	// gone to.
	Match, MatchCurrent lipgloss.Style
	// Ranges are the styles of each [Range], by tone.
	Ranges []lipgloss.Style

	// Find is behind the find bar. FindSign goes before its field, in FindLabel. FindOption
	// is the style of its buttons, and FindOptionOn that of an option that's on. FindCount
	// is that of the number of matches, and FindError that of the text when there are none.
	Find, FindLabel, FindOption, FindOptionOn, FindCount, FindError lipgloss.Style
	FindSign                                                        string

	// Heading is the title of the inspector. Order is the style of its button for the order
	// of the bytes, and OrderHover the same under the pointer.
	Heading, Order, OrderHover lipgloss.Style
	// Empty is the style of the text that's shown without data.
	Empty lipgloss.Style

	// Scrollbar is the scrollbar, and ScrollbarHover replaces it under the pointer. If its
	// thumb has no color, it takes that of the border it's on.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// DefaultStyles returns the styles of a view that looks like [Plain], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Plain) }

// StylesFor returns the styles of a look, for drawing on sc.
func StylesFor(sc style.Scope, l Look) Styles {
	plain := lipgloss.NewStyle()
	soft := func(t style.Tone) lipgloss.Style { return sc.Tone(t, style.Soft, style.Idle) }
	st := Styles{
		Frame: plain, FrameFocused: plain,
		Title: sc.Heading(), Info: sc.Subtle(),
		Offset: sc.Subtle(), OffsetCurrent: sc.Text(),
		Zero: sc.Subtle(), Printable: sc.Text(), Space: sc.Text(), Control: sc.Text(), High: sc.Text(),
		Dot: "·", DotStyle: sc.Subtle(), Rule: "│", RuleStyle: sc.Line(),
		Cursor:      sc.Tone(style.Primary, style.Solid, style.Idle),
		CursorOther: soft(style.Primary).Bold(true).Underline(true), CursorBlurred: sc.Row(style.Active).Underline(true),
		Selection: soft(style.Primary),
		// A match can be in a range of the same tone.
		Match: soft(style.Warning).Underline(true), MatchCurrent: sc.Tone(style.Warning, style.Solid, style.Idle),
		Find: sc.Text(), FindLabel: sc.ToneText(style.Primary), FindSign: "/",
		FindOption: sc.Subtle(), FindOptionOn: soft(style.Primary).Bold(true),
		FindCount: sc.Muted(), FindError: sc.ToneText(style.Danger),
		Heading: sc.Heading(), Order: sc.Muted(), OrderHover: sc.ToneText(style.Primary), Empty: sc.Muted(),
		Scrollbar: bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.LineStrong()},
	}
	st.ScrollbarHover = bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.ToneText(style.Primary)}
	if l == Colored {
		st.Printable, st.Space = sc.ToneText(style.Info), sc.ToneText(style.Success)
		st.Control, st.High = sc.ToneText(style.Secondary), sc.ToneText(style.Warning)
	}
	for _, t := range style.Tones() {
		s := soft(t)
		if t == style.Neutral && style.HasColor(s.GetBackground()) {
			s = sc.Row(style.Active)
		}
		st.Ranges = append(st.Ranges, s)
	}
	switch sc.Theme().Depth() {
	case style.Depth16:
		// Without fills, what's selected or found is in reverse, and the ranges aren't.
		st.Selection = sc.ToneText(style.Primary).Reverse(true)
		st.Cursor = st.Cursor.Bold(true).Underline(true)
		for i, t := range style.Tones() {
			st.Ranges[i] = sc.ToneText(t).Underline(true)
		}
		st.Match = sc.ToneText(style.Warning).Reverse(true)
		st.MatchCurrent = st.Match.Bold(true).Underline(true)
	case style.DepthNone:
		st.Offset, st.Zero, st.DotStyle = plain.Faint(true), plain.Faint(true), plain.Faint(true)
		st.OffsetCurrent = plain.Bold(true)
		st.Cursor, st.CursorOther = plain.Reverse(true).Bold(true).Underline(true), plain.Bold(true).Underline(true)
		st.CursorBlurred = plain.Underline(true)
		st.Selection, st.FindOptionOn = plain.Reverse(true), plain.Reverse(true)
		st.Match, st.MatchCurrent = plain.Bold(true).Italic(true), plain.Reverse(true).Italic(true)
		for i := range st.Ranges {
			st.Ranges[i] = plain.Underline(true)
		}
	case style.DepthTrue, style.Depth256:
	}
	if l == Colored {
		st.DotStyle = plain
	}
	return st
}
