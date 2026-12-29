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

	panel    lipgloss.Style // a rounded frame
	pane     lipgloss.Style // the frame of the reader and the details, padded
	bar      lipgloss.Style // the toolbar and the status bar
	title    lipgloss.Style // the toolbar's title
	action   lipgloss.Style // an action on the toolbar
	item     lipgloss.Style // an article in the list
	selected lipgloss.Style // the open article
	prose    lipgloss.Style // the reader's text
	bold     lipgloss.Style // the article's title, in the details
	note     lipgloss.Style // quieter text, in the details
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, never a color, so the example reads well on any theme,
// dark or light, and at any color depth.
func newStyles(t *style.Theme) styles {
	onBar := t.On(style.Surface) // for drawing on the toolbar and the status bar

	panel := t.Box(style.Idle)
	bar := onBar.Fill()
	return styles{
		theme:    t,
		panel:    panel,
		pane:     panel.Padding(0, 1),
		bar:      bar,
		title:    onBar.ToneText(style.Primary).Bold(true).Padding(0, 1),
		action:   bar.Padding(0, 1),
		item:     t.Text().Padding(0, 1),
		selected: t.Tone(style.Primary, style.Solid, style.Idle).Padding(0, 1),
		prose:    t.Text(),
		bold:     t.Heading(),
		note:     t.Muted(),
	}
}
