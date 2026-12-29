// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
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

	// Styles for the screen's background.
	panel    lipgloss.Style
	focused  lipgloss.Style
	header   lipgloss.Style
	item     lipgloss.Style
	selected lipgloss.Style
	label    lipgloss.Style
	spark    lipgloss.Style
	logText  lipgloss.Style

	toast lipgloss.Style
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, and never for a color, so the example reads well on any
// theme, dark or light.
func newStyles(t *style.Theme) styles {
	raised := t.On(style.Raised) // for drawing on the toast

	return styles{
		theme: t,

		panel:    t.Box(style.Idle),
		focused:  t.Box(style.Focus),
		header:   t.Tone(style.Primary, style.Solid, style.Idle).Padding(0, 1),
		item:     t.Fill().Padding(0, 1),
		selected: t.Tone(style.Primary, style.Solid, style.Idle).Padding(0, 1),
		label:    t.Muted(),
		spark:    t.ToneText(style.Success),
		logText:  t.Text().AlignVertical(lipgloss.Bottom),

		toast: raised.Frame(style.Success, style.Idle).Padding(0, 1),
	}
}
