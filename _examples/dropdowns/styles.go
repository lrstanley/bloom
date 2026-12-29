// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// styles holds the styles the example draws with. newStyles makes them all
// from one bloom/style theme, so that no style is a package global. The
// model keeps them, and makes them again when the theme changes. The petals
// follow the root's theme instead.
type styles struct {
	theme *style.Theme

	heading lipgloss.Style
	text    lipgloss.Style
	label   lipgloss.Style
	panel   lipgloss.Style
	status  lipgloss.Style
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, never a color, so the example reads well on any theme,
// dark or light, and at any color depth.
func newStyles(t *style.Theme) styles {
	return styles{
		theme: t,

		heading: t.ToneText(style.Primary).Bold(true),
		text:    t.Text(),
		label:   t.Muted(),
		panel:   t.Box(style.Idle).Padding(1, 2),
		status:  t.Muted(),
	}
}
