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

	statusBar lipgloss.Style
	backdrop  fx.Recolor
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, never a color, so the example reads on any theme, dark
// or light, and at any color depth.
func newStyles(t *style.Theme) styles {
	p := t.Palette().Background // the backdrop recolors what's under it, so it takes colors
	return styles{
		theme: t,

		statusBar: t.Muted(),
		backdrop:  fx.Recolor{Fg: p.Line.Color, Bg: p.Inset.Color},
	}
}
