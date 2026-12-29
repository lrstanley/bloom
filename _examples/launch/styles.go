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

	card    lipgloss.Style
	heading lipgloss.Style
	label   lipgloss.Style
	big     lipgloss.Style
	success lipgloss.Style
	tour    lipgloss.Style
	status  lipgloss.Style // the state, beside the key hints
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, and never for a color, so the example reads well on any
// theme, dark or light, and at any color depth.
func newStyles(t *style.Theme) styles {
	return styles{
		theme: t,

		card:    t.Box(style.Idle).Padding(0, 2),
		heading: t.ToneText(style.Primary).Bold(true),
		label:   t.Muted(),
		big:     t.Heading(),
		success: t.ToneText(style.Success),
		// The tour's note is a box in the primary tone, with a heavier line
		// than the cards have.
		tour:   t.Box(style.Focus).Border(lipgloss.ThickBorder()).Padding(0, 2),
		status: t.Muted(),
	}
}
