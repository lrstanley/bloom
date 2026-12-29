// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// styles are the example's styles, all made from one bloom/style theme by
// newStyles, so that nothing is a package global. The model keeps them.
type styles struct {
	theme *style.Theme

	heading     lipgloss.Style
	headingWarn lipgloss.Style // the heading of the overwrite dialog
	dialog      lipgloss.Style
	danger      lipgloss.Style
	statusBar   lipgloss.Style
	backdrop    fx.Recolor
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, never a color, so the example reads on any theme, dark
// or light, and at any color depth.
func newStyles(t *style.Theme) styles {
	// The dialogs are framed in a heavy line, which always shows: the
	// primary tone's, or, for the dialog that warns, the danger tone's.
	thick := lipgloss.ThickBorder()
	p := t.Palette().Background // the backdrop recolors what's under it, so it takes colors
	return styles{
		theme: t,

		heading:     t.ToneText(style.Primary).Bold(true),
		headingWarn: t.ToneText(style.Danger).Bold(true),
		dialog:      t.Frame(style.Primary, style.Idle).Border(thick).Padding(1, 3),
		danger:      t.Frame(style.Danger, style.Idle).Border(thick).Padding(1, 3),
		statusBar:   t.Muted(),
		backdrop:    fx.Recolor{Fg: p.Line.Color, Bg: p.Inset.Color},
	}
}
