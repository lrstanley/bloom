// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/collection/tree"
	"bloomfx.dev/petals/nav"
	"charm.land/lipgloss/v2"
)

// Styles is how a browser looks. Build one from a theme with [DefaultStyles] or
// [StylesFor].
type Styles struct {
	// Rows is how the entries of the current directory look, with the line of
	// the filter above them. Parent and Child are for the panes beside them:
	// the directory that the current one is in, and the one under the cursor.
	Rows, Parent, Child tree.Styles
	// Jump is how the paths look that a jump finds.
	Jump list.Styles

	// Crumbs is how the breadcrumbs look. Chip is the style of what's beside
	// them, such as "★ bookmarks", ChipHover is for one under the pointer, and
	// ChipOn for the state of one that is on.
	Crumbs                  nav.BreadcrumbsStyles
	Chip, ChipHover, ChipOn lipgloss.Style

	// Divider goes between the panes, in DividerStyle.
	Divider      string
	DividerStyle lipgloss.Style

	// Text is the style of the text of a file, and LineNumber of the numbers
	// beside it. Note is for what there is to say about a file, such as that it
	// can't be previewed, and Hint for what to do about it.
	Text, LineNumber, Note, Hint lipgloss.Style

	// Status is the style of the line under the panes, and Marked is for how
	// many entries are marked in it. Problem is for why a directory couldn't be
	// read in full.
	Status, Marked, Problem lipgloss.Style

	// Frame is the box around the browser, and FrameFocused is the box while it
	// has the focus. By default there is none.
	Frame, FrameFocused lipgloss.Style
}

// DefaultStyles returns the styles of the [Miller] look, for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Miller) }

// StylesFor returns the styles of a browser with the given look, for drawing
// on sc.
func StylesFor(sc style.Scope, look Look) Styles {
	guides := tree.IndentOnly
	if look == Tree {
		guides = tree.Square
	}
	rows := tree.StylesFor(sc, guides, tree.Bar, tree.Compact)
	// Most rows aren't marked, and a box before each would only be noise.
	rows.Rows.Uncheck = " "

	parent := tree.StylesFor(sc, tree.IndentOnly, tree.Bar, tree.Compact)
	child := parent
	// What's in the directory under the cursor has no cursor of its own.
	child.Rows.CursorBlurred, child.Rows.CursorBlurredHover = child.Rows.Item, child.Rows.Hover
	child.Rows.Lead, child.Rows.LeadTail = " ", ""

	return Styles{
		Rows:         rows,
		Parent:       parent,
		Child:        child,
		Jump:         list.StylesFor(sc, list.Bar, collection.Compact),
		Crumbs:       nav.DefaultBreadcrumbsStyles(sc),
		Chip:         sc.Muted(),
		ChipHover:    sc.Tone(style.Primary, style.Link, style.Idle),
		ChipOn:       sc.ToneText(style.Primary),
		Divider:      "│",
		DividerStyle: sc.Line(),
		Text:         sc.Text(),
		LineNumber:   sc.Subtle(),
		Note:         sc.Muted(),
		Hint:         sc.Subtle(),
		Status:       sc.Muted(),
		Marked:       sc.ToneText(style.Primary).Bold(true),
		Problem:      sc.ToneText(style.Danger),
		Frame:        lipgloss.NewStyle(),
		FrameFocused: lipgloss.NewStyle(),
	}
}
