// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// SideStyles is how the lines look that were removed, or those that were added.
type SideStyles struct {
	// Line is what the lines are drawn on. If it has a text color, all of the line is in
	// it, and not in the colors of the code.
	Line lipgloss.Style
	// Word is what the words that differ are drawn in.
	Word lipgloss.Style
	// Number is the style of the numbers beside the lines.
	Number lipgloss.Style
	// Sign is what's between the number and the line, in SignStyle. If a line wraps, it's
	// beside its first row, or with SignRows set, beside all of them.
	Sign      string
	SignStyle lipgloss.Style
	SignRows  bool
	// Stat is the style of how many lines there are.
	Stat lipgloss.Style
}

// Styles is how a [View] looks. Get one from [StylesFor] or [DefaultStyles].
type Styles struct {
	// Frame is the box around the view, and FrameFocused the box while it has focus. By
	// default there is none. The title goes on its top border and the scrollbar on its
	// right one, if it has those.
	Frame, FrameFocused lipgloss.Style
	Title, Info         lipgloss.Style

	// Text draws the lines and what's behind them. Code are the styles of the keywords,
	// strings and so on. Where one can't be read on what it's drawn on, its color is
	// changed until it can.
	Text lipgloss.Style
	Code syntax.Styles
	// Number is the style of the numbers of the lines that didn't change.
	Number lipgloss.Style
	// Removed and Added are the lines that changed.
	Removed, Added SideStyles
	// Blank is what's beside a line that isn't on both sides. Hatch is repeated in it.
	Blank lipgloss.Style
	Hatch string
	// Divider is the line between the sides.
	Divider lipgloss.Style

	// Hunk is the header of a hunk, and HunkCurrent that of the one that the keys are
	// for. Range is the style of its numbers, and Section that of what the lines are in.
	Hunk, HunkCurrent, Range, Section lipgloss.Style
	// File is the header of a file, and FileCurrent that of the current one. Dir is the
	// style of the directories in its name, Name that of the rest, and Status that of
	// what happened to it.
	File, FileCurrent, Dir, Name, Status lipgloss.Style
	// Marker goes at the start of the header of the current hunk or file.
	Marker      string
	MarkerStyle lipgloss.Style
	// FoldOpen and FoldClosed are the signs before a header, in the style Fold.
	FoldOpen, FoldClosed string
	Fold                 lipgloss.Style
	// Gap is the row for lines that didn't change, and GapHover the same under the
	// pointer. GapSign goes before it while they aren't shown.
	Gap, GapHover lipgloss.Style
	GapSign       string
	// Note is what's said about a file without hunks, or a line without a newline.
	Note lipgloss.Style

	// Actions are the buttons in the headers, by tone, and ActionsCurrent those of the
	// current hunk.
	Actions, ActionsCurrent []control.ButtonStyles

	// Match is what the matches of a search are drawn in, and MatchCurrent the current one
	// (see [Flow.Mark]).
	Match, MatchCurrent lipgloss.Style

	// Unprintable is the style of what's drawn for characters that can't be shown, such
	// as "^[".
	Unprintable lipgloss.Style
	// Scrollbar is the scrollbar, and ScrollbarHover replaces it under the pointer. If its
	// thumb has no color, it takes that of the border it's on.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle
}

// DefaultStyles returns the styles of a view that looks like [Fills], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Fills) }

// StylesFor returns the styles of a look, for drawing on sc.
func StylesFor(sc style.Scope, l Look) Styles {
	plain := lipgloss.NewStyle()
	st := Styles{
		Frame: plain, FrameFocused: plain,
		Title: sc.Heading(), Info: sc.Subtle(),
		Text: sc.Text(), Code: syntax.StylesFor(sc), Number: sc.Subtle(),
		Removed: sideStyles(sc, l, style.Danger, "-"), Added: sideStyles(sc, l, style.Success, "+"),
		Blank: plain, Divider: sc.Line(),
		Hunk: sc.Row(style.Hover), HunkCurrent: sc.Row(style.Active), Range: sc.ToneText(style.Info), Section: sc.Muted(),
		File: sc.Row(style.Active), FileCurrent: sc.Row(style.Active), Dir: sc.Muted(), Name: sc.Heading(), Status: sc.Muted(),
		Marker: "▎", MarkerStyle: sc.ToneText(style.Primary),
		FoldOpen: "▾", FoldClosed: "▸", Fold: sc.Muted(),
		Gap: sc.Subtle(), GapHover: sc.ToneText(style.Info), GapSign: "⋯", Note: sc.Muted(),
		Match:        sc.Tone(style.Warning, style.Soft, style.Idle),
		MatchCurrent: sc.Tone(style.Warning, style.Solid, style.Idle),
		Unprintable:  sc.ToneText(style.Warning),
		Scrollbar:    bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.LineStrong()},
	}
	st.ScrollbarHover = bloom.ScrollbarStyle{Thumb: "┃", ThumbStyle: sc.ToneText(style.Primary)}
	if blend.Background(&st.Hunk) == nil {
		// Attributes on all of a row would be too loud. The marker shows which is current.
		st.Hunk, st.HunkCurrent, st.File, st.FileCurrent = plain, plain, plain, plain
	}
	if sc.Theme().Depth() == style.DepthNone {
		st.Number, st.Gap, st.Unprintable = plain.Faint(true), plain.Faint(true), plain.Reverse(true)
		st.Range, st.GapHover = plain, plain.Underline(true)
		st.Match, st.MatchCurrent = plain.Underline(true), plain.Reverse(true)
	}
	if hover := sc.Row(style.Hover); blend.Mixable(blend.Background(&hover), blend.PageOf(sc)) {
		st.Blank = plain.Background(blend.Mix(blend.PageOf(sc), blend.Background(&hover), 0.5))
	}
	quiet := control.ButtonStylesFor(sc, style.Neutral, style.Ghost)
	quiet.Idle.Face = quiet.Idle.Face.Foreground(sc.Muted().GetForeground())
	for _, t := range style.Tones() {
		st.Actions = append(st.Actions, quiet)
		st.ActionsCurrent = append(st.ActionsCurrent, control.ButtonStylesFor(sc, t, style.Soft))
	}
	return st
}

// sideStyles returns the styles of the lines of a side, which has a tone.
func sideStyles(sc style.Scope, l Look, t style.Tone, sign string) SideStyles {
	plain := lipgloss.NewStyle()
	text := sc.ToneText(t)
	s := SideStyles{Line: plain, Number: text, Sign: sign, SignStyle: text, Stat: text}
	if l == Bars {
		s.Sign, s.SignRows, s.Number = "▎", true, sc.Subtle()
	}
	soft := sc.Tone(t, style.Soft, style.Idle)
	fill, page := blend.Background(&soft), blend.PageOf(sc)
	switch depth := sc.Theme().Depth(); {
	case depth == style.DepthNone:
		s.Word, s.Number, s.SignStyle, s.Stat = plain.Underline(true), plain, plain, plain
		if l == Bars {
			s.Sign = map[string]string{"-": "┆", "+": "│"}[sign]
		}
	case depth == style.Depth16 || !blend.Mixable(fill, page):
		// There's no room for two fills, and the colors of the code would be hard to tell
		// from these.
		s.Word = plain.Bold(true).Underline(true)
		s.Line = plain.Foreground(text.GetForeground())
	default:
		s.Word = plain.Background(blend.Mix(fill, text.GetForeground(), wordFill))
		if l == Fills {
			s.Line = plain.Background(blend.Mix(page, fill, lineFill))
		}
	}
	return s
}

// lineFill is how far the fill of a line is from the background to the soft fill of its tone,
// and wordFill how far that of a word is from there to the tone's own color.
const lineFill, wordFill = 0.6, 0.2
