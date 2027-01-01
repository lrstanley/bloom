// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/nav"
	"charm.land/lipgloss/v2"
)

// Styles is how a finder looks. Build one from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Rows is how the results look: the row under the cursor, the letters that the query
	// matched, and the scrollbar. An item's text is drawn in Text, and its detail or
	// score in Muted.
	Rows collection.Styles
	// Mark goes before a marked item, in MarkStyle. Markable goes before the one under
	// the pointer if it isn't marked, in MarkableStyle. A click on either marks it, or
	// takes the mark off. Both should be as wide. CursorMarkStyle replaces MarkStyle on the
	// cursor's row while the finder has the focus.
	Mark, Markable                            string
	MarkStyle, CursorMarkStyle, MarkableStyle lipgloss.Style

	// Prompt goes before the query, in PromptStyle, and Input is how the query looks.
	Prompt      string
	PromptStyle lipgloss.Style
	Input       input.Styles
	// Count is the style of how many items match the query, and Marked of how many are
	// marked.
	Count, Marked lipgloss.Style
	// Scanning is how the spinner looks while items load. Failed is the style of the line
	// that says why some couldn't be.
	Scanning feedback.SpinnerStyles
	Failed   lipgloss.Style
	// Empty is the style of the text that shows when there are no results.
	Empty lipgloss.Style

	// Split is how the line between the results and the preview looks.
	Split nav.SplitStyles
	// PreviewTitle and PreviewDetail are the styles of the line above the preview,
	// PreviewText of its text, LineNumber of the numbers beside that, and Note of the
	// text that shows when there is no preview.
	PreviewTitle, PreviewDetail   lipgloss.Style
	PreviewText, LineNumber, Note lipgloss.Style

	// Frame is the box around the finder, and FrameFocused is the box while it has the
	// focus. By default there is none. If it has a top border, Title is the style of the
	// title there.
	Frame, FrameFocused, Title lipgloss.Style
}

// DefaultStyles returns the styles of the [collection.Bar] look, for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, collection.Bar) }

// StylesFor returns the styles of a finder with the given look, for drawing on sc.
func StylesFor(sc style.Scope, look collection.Look) Styles {
	rows := collection.StylesFor(sc, look, collection.Compact)
	rows.Text.Match = rows.Text.Match.Underline(true)

	cursorMark := sc.Theme().On(style.SelectedRow).ToneText(style.Warning)
	if look == collection.Inverted || rows.CursorText.Text.GetReverse() {
		// Only the text of the row can be read on its fill.
		cursorMark = rows.CursorCheckStyle
	}

	in := input.StylesFor(sc, input.Inline)
	in.Placeholder = sc.Subtle()
	// No other part of the finder is filled. Inline, it's on the terminal's own
	// background, where a fill would show as a box around the query.
	for _, st := range []*lipgloss.Style{&in.Field, &in.Focused, &in.Invalid, &in.InvalidFocused, &in.Disabled} {
		*st = st.UnsetBackground()
	}

	scanning := feedback.DefaultSpinnerStyles(sc)
	scanning.Label = sc.Subtle()

	return Styles{
		Rows:            rows,
		Mark:            "◆",
		Markable:        "◇",
		MarkStyle:       sc.ToneText(style.Warning),
		CursorMarkStyle: cursorMark,
		MarkableStyle:   sc.Subtle(),
		Prompt:          "❯",
		PromptStyle:     sc.ToneText(style.Primary).Bold(true),
		Input:           in,
		Count:           sc.Muted(),
		Marked:          sc.ToneText(style.Warning),
		Scanning:        scanning,
		Failed:          sc.ToneText(style.Danger),
		Empty:           sc.Subtle().Italic(true),
		Split:           nav.DefaultSplitStyles(sc),
		PreviewTitle:    sc.Text().Bold(true),
		PreviewDetail:   sc.Muted(),
		PreviewText:     sc.Text(),
		LineNumber:      sc.Subtle(),
		Note:            sc.Muted(),
		Frame:           lipgloss.NewStyle(),
		FrameFocused:    lipgloss.NewStyle(),
		Title:           sc.Heading(),
	}
}

// boxed returns s with a box around the finder, for drawing on sc. Its border is
// brighter while the finder has the focus.
func boxed(s Styles, sc style.Scope) Styles {
	s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
	return s
}
