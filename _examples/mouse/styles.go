// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// styles holds the styles the example draws with. newStyles makes them all
// from one bloom/style theme, so that no style is a package global.
//
// The model keeps a styles value, and gives a copy to each component it
// keeps. A component built anew each frame instead takes a pointer to the
// styles of whatever builds it, which avoids copying them every frame.
type styles struct {
	theme *style.Theme

	panel    lipgloss.Style // a frame
	item     lipgloss.Style // a file in the list
	hovered  lipgloss.Style // a file under the pointer
	selected lipgloss.Style // the selected file
	selHover lipgloss.Style // the selected file, under the pointer
	heading  lipgloss.Style // the name of the opened file, padded
	page     lipgloss.Style // the padding around the file's text
	code     lipgloss.Style // the file's text
	status   lipgloss.Style // the status line
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, such as the selected file or the row under the pointer,
// never a color. The example therefore reads well on any theme, dark or
// light, and at any color depth.
func newStyles(t *style.Theme) styles {
	// Only the list has a selected row, so that row is always drawn as
	// focused. Its text comes from the theme's scope for a selected row.
	sel, onSel := style.Selected|style.Focus, t.On(style.SelectedRow).Text()
	return styles{
		theme:    t,
		panel:    t.Frame(style.Neutral, style.Idle),
		item:     t.Text().Padding(0, 1),
		hovered:  style.Onto(t.Text(), t.Row(style.Hover)).Padding(0, 1),
		selected: style.Onto(onSel, t.Row(sel)).Bold(true).Padding(0, 1),
		selHover: style.Onto(onSel, t.Row(sel|style.Hover)).Bold(true).Padding(0, 1),
		heading:  t.ToneText(style.Primary).Bold(true).Padding(0, 1),
		page:     lipgloss.NewStyle().Padding(0, 1),
		code:     t.Text(),
		status:   t.Muted(),
	}
}
