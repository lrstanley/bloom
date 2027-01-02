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
// global. What the pixels show has colors of its own.
type styles struct {
	theme *style.Theme

	frame  lipgloss.Style // around the scene, which the backdrop shows through
	name   lipgloss.Style // the scene's name, on its frame, with a background to be read on
	panel  lipgloss.Style // around everything else
	title  lipgloss.Style // a panel's title
	text   lipgloss.Style // text in a panel
	note   lipgloss.Style // notes in a panel
	status lipgloss.Style // behind the status line

	sprite [8]color.Color          // the sprite's rows, from top to bottom
	events [failed + 1]color.NRGBA // the color of each kind of event
}

// newStyles makes the example's styles from theme t.
func newStyles(t *style.Theme) styles {
	on := t.On(style.Surface)
	bg := t.Palette().Background
	line := func(box lipgloss.Style) lipgloss.Style { // one that shows over what moves
		return box.Border(lipgloss.RoundedBorder()).BorderForeground(bg.Text.Color)
	}
	s := styles{
		theme:  t,
		frame:  line(lipgloss.NewStyle()),
		name:   on.Fill().Bold(true),
		panel:  line(on.Box(style.Idle)),
		title:  on.ToneText(style.Primary).Bold(true),
		text:   on.Text(),
		note:   on.Muted(),
		status: on.Fill(),
	}
	copy(s.sprite[:], lipgloss.Blend1D(len(s.sprite), bg.Success.Text.Color, bg.Info.Text.Color))
	s.events = [failed + 1]color.NRGBA{
		served: nrgba(bg.Success.Text.Color),
		cached: nrgba(bg.Info.Text.Color),
		slow:   nrgba(bg.Warning.Text.Color),
		failed: nrgba(bg.Danger.Text.Color),
	}
	return s
}

func nrgba(c color.Color) color.NRGBA {
	n, _ := color.NRGBAModel.Convert(c).(color.NRGBA)
	return n
}
