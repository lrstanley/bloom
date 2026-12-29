// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// styles holds the example's styles. newStyles makes them all from one
// bloom/style theme, so none of them is a package global.
//
// The model keeps the styles, and gives a copy to each component it keeps. A
// component that is built again for each frame takes a pointer to its
// builder's styles, which avoids copying them every frame.
type styles struct {
	theme *style.Theme

	panel     lipgloss.Style // a pane's frame, padded
	title     lipgloss.Style // a pane's title, on its frame
	label     lipgloss.Style // a field's name, a timestamp, and the gutter
	value     lipgloss.Style // a field's value, and the text of the log
	caret     lipgloss.Style // the character under the note's caret
	status    lipgloss.Style // the mouse hints, under the panes
	message   lipgloss.Style // the status line, above the hints
	selection lipgloss.Style // selected text, in any node

	dialogText lipgloss.Style // the dialog's note, inside it
	token      lipgloss.Style // the token in the dialog

	levels map[string]lipgloss.Style // the levels of the log, by name
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, and never for a color, so the example reads well on any
// theme, dark or light, and at any color depth.
func newStyles(t *style.Theme) styles {
	raised := t.On(style.Raised) // the styles for drawing on the dialog

	value := t.Text()
	return styles{
		theme:   t,
		panel:   t.Box(style.Idle).Padding(0, 1),
		title:   t.ToneText(style.Primary).Bold(true).Padding(0, 1),
		label:   t.Muted(),
		value:   value,
		caret:   value.Reverse(true),
		status:  t.Muted(),
		message: t.Text(),
		// Use only the selected row's fill, which keeps the colors of the
		// log's levels.
		selection:  t.Row(style.Selected | style.Focus),
		dialogText: raised.Muted(),
		token:      raised.ToneText(style.Success).Bold(true),
		levels: map[string]lipgloss.Style{
			info:  t.ToneText(style.Info),
			warn:  t.ToneText(style.Warning),
			fail:  t.ToneText(style.Danger),
			debug: t.Muted(),
		},
	}
}

// pane frames body, with title on the top edge of the frame.
func (st *styles) pane(title string, body bloom.Child) bloom.Child {
	return bloom.Box(st.panel, body).Edge(bloom.Top, bloom.Start, bloom.Text(title).Style(st.title))
}
