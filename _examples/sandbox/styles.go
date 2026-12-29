// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// styles holds the example's styles. newStyles makes them all from one
// bloom/style theme, and the model keeps them, so none of them is a package
// global.
type styles struct {
	theme *style.Theme

	panel   lipgloss.Style // the frame around the world and the sidebar
	title   lipgloss.Style // the sidebar's title
	heading lipgloss.Style // a heading in the sidebar
	item    lipgloss.Style // a material to pick
	picked  lipgloss.Style // the material picked
	hovered lipgloss.Style // a material under the pointer
	label   lipgloss.Style // the eraser's sample, and blank lines
	muted   lipgloss.Style // notes in the sidebar
	status  lipgloss.Style // the status line
	ghost   color.Color    // the brush's outline over the world
	ramp    []color.Color  // the frame time graph's gradient, fast to slow

	// swatches holds samples of each material's color: one for each of sand's
	// hues, and one for each shade of every other material.
	swatches [steam + 1][]lipgloss.Style
}

// swatch returns a sample of material m's color. hue picks which one, and
// wraps around. The eraser's material, empty, has no colors, so it gets the
// label style.
func (st *styles) swatch(m material, hue int) lipgloss.Style {
	s := st.swatches[m]
	if len(s) == 0 {
		return st.label
	}
	return s[hue%len(s)]
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, and never for a color, so the example reads well on any
// theme, dark or light. The brush's outline and the graph need plain colors,
// so they take them from the theme's palette. The materials keep their own
// colors, from palette.
func newStyles(t *style.Theme) styles {
	var swatches [steam + 1][]lipgloss.Style
	for m, colors := range palette {
		step := 1
		if material(m) == sand {
			step = sandShades // the middle shade of each hue
		}
		for i := step / 2; i < len(colors); i += step {
			swatches[m] = append(swatches[m], lipgloss.NewStyle().Foreground(colors[i]))
		}
	}
	return styles{
		theme:    t,
		swatches: swatches,
		panel:    t.Box(style.Idle),
		title:    t.ToneText(style.Primary).Bold(true),
		heading:  t.ToneText(style.Secondary).Bold(true).MarginTop(1),
		item:     t.Text().Padding(0, 1),
		picked:   t.Tone(style.Primary, style.Solid, style.Selected).Padding(0, 1),
		hovered:  style.Onto(t.Text(), t.Row(style.Hover)).Padding(0, 1),
		label:    t.Muted(),
		muted:    t.Muted().Italic(true),
		status:   t.Muted(),
		ghost:    t.Palette().Background.LineStrong.Color,
		ramp:     heat(t, 64),
	}
}
