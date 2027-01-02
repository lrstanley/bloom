// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/shell"
	"bloomfx.dev/petals/nav"
	"charm.land/lipgloss/v2"
)

// Look is how a picker looks.
type Look uint8

const (
	// Grid has only the glyphs in the grid. Under it are a preview of the one under the
	// cursor, its name, its code point, its bytes and its width, and what the keys do
	// with it.
	Grid Look = iota
	// Compact is the same grid with one line under it, with the name, the code point
	// and the width. It's for a popover.
	Compact
	// Named has the name beside each glyph, for icons that are known by their names.
	// It has the one line under it too.
	Named
)

var lookNames = [...]string{"grid", "compact", "named"}

// String returns the look's name, such as "compact".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, from [Grid] to [Named].
func Looks() []Look { return []Look{Grid, Compact, Named} }

// Styles is how a picker looks. Build one from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Names shows the name beside each glyph in the grid. Preview shows a preview of
	// the glyph under the cursor, with its details beside it. Without it, the details
	// are on one line.
	Names, Preview bool

	// Glyph is a glyph in the grid. Found replaces it for a glyph that a search
	// matches, and Dim for one that it doesn't. StandIn is what shows for a glyph that
	// can't be seen: Space for a space, and Hidden for any other. Each is one cell wide.
	// It's also the first character of an emoji that the terminal doesn't draw as one.
	Glyph, Found, Dim, StandIn lipgloss.Style
	Space, Hidden              string
	// Cursor is the glyph under the cursor while the picker has the focus, with the
	// cells around it, and CursorBlurred while it doesn't. Hover is the fill of the one
	// under the pointer.
	Cursor, CursorBlurred, Hover lipgloss.Style
	// Name is a name in the grid, and Letters the part of it that a search matched.
	// Under the cursor, both are in Cursor, and Letters are underlined.
	Name, Letters lipgloss.Style

	// PreviewBox is the box around the preview. The glyph in it has the
	// color of its border. FullName is the name in the details, and FullNameLetters the
	// part of it that a search matched. Detail is the code points and the bytes, with
	// Dot between them.
	PreviewBox                lipgloss.Style
	FullName, FullNameLetters lipgloss.Style
	Detail                    lipgloss.Style
	Dot                       string
	// Fits is the width of a glyph that takes one cell, or as many as most of its set,
	// and Wide of any other, which may not line up where it's put.
	Fits, Wide lipgloss.Style
	// Actions is the keys and labels of what can be done with the glyph, and
	// ActionHover the one under the pointer. Copied says that it was copied, in Done.
	Actions     feedback.Styles
	ActionHover lipgloss.Style
	Copied      string
	Done        lipgloss.Style

	// Heading is the name of a set over its glyphs.
	Heading lipgloss.Style
	// Tabs are the tabs of the sets. Only looks with one row of tabs fit.
	Tabs nav.TabsStyles
	// Filter is the line that a search is typed in.
	Filter input.Styles
	// Scrollbar is how the scrollbar looks.
	Scrollbar bloom.ScrollbarStyle

	// Frame is the box around the picker, and FrameFocused while it has the focus. By
	// default there is none. If the box has a top border, the title goes on it, and if
	// it has a right border, the scrollbar does.
	Frame, FrameFocused lipgloss.Style
	// Title is the title of the picker, and Info the text at the other end of its line.
	Title, Info lipgloss.Style
	// Empty is the text that says that there are no glyphs, or none that match. Query
	// is the search in it, and Hint what to do about it.
	Empty, Query, Hint lipgloss.Style
}

// DefaultStyles returns the styles of the [Grid] look for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Grid) }

// StylesFor returns the styles of a look for drawing on sc.
func StylesFor(sc style.Scope, look Look) Styles {
	fs := input.StylesFor(sc, input.Inline)
	fs.Prefix = sc.ToneText(style.Primary).Bold(true)
	fs.Suffix = sc.Subtle()
	fs.Placeholder = sc.Subtle()
	return Styles{
		Names:   look == Named,
		Preview: look == Grid,

		Glyph:   sc.Text(),
		Found:   sc.ToneText(style.Primary).Bold(true),
		Dim:     sc.Subtle(),
		StandIn: sc.Subtle(),
		Space:   "␣",
		Hidden:  "▯",

		// One cell among hundreds has to stand out, so the cursor is solid.
		Cursor:        sc.Tone(style.Primary, style.Solid, style.Idle).Bold(true),
		CursorBlurred: style.Onto(sc.Text(), sc.Row(style.Selected)),
		Hover:         sc.Row(style.Hover),
		Name:          sc.Muted(),
		Letters:       sc.ToneText(style.Primary).Bold(true),

		PreviewBox:      sc.Frame(style.Primary, style.Idle),
		FullName:        sc.Heading(),
		FullNameLetters: sc.ToneText(style.Primary).Bold(true).Underline(true),
		Detail:          sc.Muted(),
		Dot:             " · ",
		Fits:            sc.ToneText(style.Success),
		Wide:            sc.ToneText(style.Warning),
		Actions:         feedback.DefaultStyles(sc),
		ActionHover:     sc.Text().Underline(true),
		Copied:          "✓ copied",
		Done:            sc.ToneText(style.Success),

		Heading:      sc.Muted().Bold(true),
		Tabs:         nav.TabsStylesFor(sc, nav.CompactPill, style.Primary),
		Filter:       fs,
		Scrollbar:    bloom.ScrollbarStyle{ThumbStyle: sc.Line()},
		Frame:        lipgloss.NewStyle(),
		FrameFocused: lipgloss.NewStyle(),
		Title:        sc.Heading(),
		Info:         sc.Muted(),
		Empty:        sc.Muted(),
		Query:        sc.Text().Bold(true),
		Hint:         sc.Subtle(),
	}
}

// boxed returns s with the picker in a box drawn on sc.
func boxed(s Styles, sc style.Scope) Styles {
	s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
	s.Scrollbar.ThumbStyle = s.Scrollbar.ThumbStyle.UnsetForeground() // the border's color
	return s
}

// rows returns the styles of the collection under the glyphs. They have no fill,
// because the glyphs draw their own.
func (s *Styles) rows() collection.Styles {
	return collection.Styles{Heading: s.Heading, Scrollbar: s.Scrollbar, ScrollbarHover: s.Scrollbar}
}

// shell returns the styles that the shell around the glyphs is drawn with.
func (s *Styles) shell(rows *collection.Styles) shell.Styles {
	return shell.Styles{
		Rows: rows, Frame: s.Frame, FrameFocused: s.FrameFocused, Title: s.Title, Count: s.Info,
		Empty: s.Empty, Query: s.Query, Hint: s.Hint,
	}
}
