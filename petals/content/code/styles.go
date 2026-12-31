// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"image/color"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/tones"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Styles is how a [View] looks. Get one from [DefaultStyles].
type Styles struct {
	// Frame is the box around the view, and FrameFocused the box while it has focus.
	// By default there is none. The title goes on its top border and the scrollbar on
	// its right one, if it has those.
	Frame, FrameFocused lipgloss.Style
	Title, Info         lipgloss.Style

	// Text draws the text and what's behind it. Code are the styles of its keywords,
	// strings and so on. Where one can't be read on what it's drawn on, such as a
	// highlighted line, its color is changed until it can.
	Text lipgloss.Style
	Code syntax.Styles

	// Number is the style of the line numbers, and NumberCurrent that of the caret's
	// line. Line is what the caret's line is drawn on.
	Number, NumberCurrent, Line lipgloss.Style
	// Lines are what highlighted lines are drawn on, by tone.
	Lines []lipgloss.Style

	// Match is what the matches of a search are drawn in, and MatchCurrent the one
	// that was gone to. Bracket is that of the brackets that belong together, and Same
	// that of the other uses of the word at the caret.
	Match, MatchCurrent, Bracket, Same lipgloss.Style

	// Unprintable is the style of what's drawn for characters that can't be shown,
	// such as "^[". Whitespace is that of the glyphs for spaces, and Guide that of the
	// lines down from where blocks are indented. GuideCurrent is that of the caret's
	// block.
	Unprintable, Whitespace                 lipgloss.Style
	Guide, GuideCurrent                     lipgloss.Style
	Space, Tab, NoBreakSpace, LineEnd, Rule string

	// Blame is the style of what's said about the lines (see [View.Blame]).
	Blame lipgloss.Style
	// Sticky is what the first lines of blocks are drawn on that stay in sight (see
	// [View.Sticky]).
	Sticky lipgloss.Style
	// Bars are the glyphs of the bars beside the lines, and BarStyles their styles, by
	// [Bar].
	Bars      []string
	BarStyles []lipgloss.Style

	// Underlines are drawn under what a [Diagnostic] is about, by tone. Signs are the
	// glyphs beside its line, SignStyles their styles, and Messages the styles of the
	// messages after the line. MessageSign goes before a message.
	Underlines  []lipgloss.Style
	Signs       []string
	SignStyles  []lipgloss.Style
	Messages    []lipgloss.Style
	MessageSign string

	// FoldOpen and FoldClosed are the signs beside a block, in the styles Fold and
	// Folded. FoldMore stands for the lines that are folded away.
	FoldOpen, FoldClosed, FoldMore string
	Fold, Folded                   lipgloss.Style
	// Selection is what a part is drawn in that's selected with [View.Selected]. What's
	// selected with the mouse is drawn by bloom.
	Selection lipgloss.Style
	// Flash is what a part is drawn in for a moment (see [View.Flash]).
	Flash lipgloss.Style

	// Find is behind the find bar. FindSign and ReplaceSign go before its fields, in
	// FindLabel. FindOption is the style of its buttons, and FindOptionOn that of an
	// option that's on. FindCount is that of the number of matches, and FindError that
	// of the text when there are none.
	Find, FindLabel, FindOption, FindOptionOn, FindCount, FindError lipgloss.Style
	FindSign, ReplaceSign                                           string

	// Foot is the style of the line under the text (see [View.Foot]).
	Foot lipgloss.Style

	// Cursor is the caret of a view that has one.
	Cursor tea.Cursor

	// Scrollbar is the scrollbar, and ScrollbarHover replaces it under the pointer.
	// If its thumb has no color, it takes that of the border it's on.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// DefaultStyles returns the styles of a view, for drawing on sc.
func DefaultStyles(sc style.Scope) Styles {
	plain := lipgloss.NewStyle()
	depth := sc.Theme().Depth()
	st := Styles{
		Frame: plain, FrameFocused: plain,
		Title: sc.Heading(), Info: sc.Subtle(),
		Text: sc.Text(), Code: syntax.StylesFor(sc),
		Number: sc.Subtle(), NumberCurrent: sc.Text(), Line: sc.Row(style.Hover),
		Match:        sc.Tone(style.Warning, style.Soft, style.Idle),
		MatchCurrent: sc.Tone(style.Warning, style.Solid, style.Idle),
		Bracket:      sc.Row(style.Active).Bold(true).Underline(true),
		Same:         sc.Row(style.Active), Sticky: sc.Row(style.Hover),
		Unprintable: sc.ToneText(style.Warning), Whitespace: sc.Line(), Guide: sc.Line(), GuideCurrent: sc.LineStrong(),
		Space: "·", Tab: "→", NoBreakSpace: "⍽", LineEnd: "¬", Rule: "│",
		Blame:       sc.Subtle(),
		Bars:        []string{"", "┃", "┃", "┃", "┃", "┃", "▔"},
		MessageSign: "■ ",
		FoldOpen:    "▾", FoldClosed: "▸", FoldMore: "⋯", Fold: sc.Subtle(), Folded: sc.Muted(),
		Selection: sc.Tone(style.Primary, style.Soft, style.Idle), Flash: sc.Tone(style.Success, style.Soft, style.Idle),
		Find: sc.Text(), FindLabel: sc.ToneText(style.Primary), FindSign: "/", ReplaceSign: "→",
		FindOption: sc.Subtle(), FindOptionOn: sc.Tone(style.Primary, style.Soft, style.Idle).Bold(true),
		FindCount: sc.Muted(), FindError: sc.ToneText(style.Danger), Foot: sc.Muted(),
		Cursor:    tea.Cursor{Shape: tea.CursorBar, Blink: true, Color: sc.ToneText(style.Primary).GetForeground()},
		Scrollbar: bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.LineStrong()},
	}
	st.ScrollbarHover = bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.ToneText(style.Primary)}
	if background(&st.Line) == nil {
		st.Line = plain // the number shows which line it is, and attributes would be too loud
	}
	if depth == style.DepthNone {
		// Shapes stand in for the colors.
		st.Bars = []string{"", "│", "┆", "┃", "+", "~", "▔"}
		st.Match, st.MatchCurrent = plain.Underline(true), plain.Reverse(true)
		st.Unprintable = plain.Reverse(true)
		st.Whitespace, st.Guide, st.GuideCurrent = plain.Faint(true), plain.Faint(true), plain
		st.Same, st.Sticky = plain.Underline(true), plain.Bold(true)
		st.Selection, st.FindOptionOn, st.Flash = plain.Reverse(true), plain.Reverse(true), plain.Reverse(true)
		st.Number, st.NumberCurrent = plain.Faint(true), plain.Bold(true)
		st.Bracket = plain.Bold(true).Underline(true)
	}
	st.BarStyles = make([]lipgloss.Style, bars)
	for b := Covered; b < bars; b++ {
		tone := style.Danger
		switch b {
		case Covered, Added:
			tone = style.Success
		case Partial:
			tone = style.Warning
		case Modified:
			tone = style.Info
		case NoBar, Uncovered, Removed, bars:
		}
		st.BarStyles[b] = sc.ToneText(tone)
	}
	for _, t := range style.Tones() {
		text := sc.ToneText(t)
		under := plain.UnderlineStyle(lipgloss.UnderlineCurly)
		if c := text.GetForeground(); style.HasColor(c) {
			under = under.UnderlineColor(c)
		}
		if depth == style.Depth16 {
			// Few terminals with 16 colors can color the line alone.
			under = plain.Underline(true).Inherit(text)
		}
		st.Underlines = append(st.Underlines, under)
		st.Signs = append(st.Signs, tones.Glyph(t))
		st.SignStyles = append(st.SignStyles, text)
		st.Messages = append(st.Messages, text)
		line := sc.Tone(t, style.Soft, style.Idle)
		if t == style.Neutral {
			line = sc.Row(style.Active)
		}
		// The text keeps its own colors, so only what's behind it is wanted.
		mark := plain
		if c := line.GetBackground(); style.HasColor(c) {
			mark = mark.Background(c)
		} else {
			mark = mark.Bold(true)
		}
		st.Lines = append(st.Lines, mark)
	}
	return st
}

// at returns the style or glyph i of list, or none if there are fewer.
func at[T any](list []T, i int) (out T) {
	if i >= 0 && i < len(list) {
		out = list[i]
	}
	return out
}

// background returns the first of the backgrounds of sts that's a color.
func background(sts ...*lipgloss.Style) color.Color {
	for _, st := range sts {
		if c := st.GetBackground(); style.HasColor(c) {
			return c
		}
	}
	return nil
}
