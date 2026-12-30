// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"charm.land/lipgloss/v2"
	tint "github.com/lrstanley/bubbletint/v2"
)

// styles holds the example's colors and styles. newStyles makes them all from
// one bloom/style theme, so none of them is a package global.
//
// The model keeps the styles, and gives a copy to each component it keeps. A
// component that is built again for each frame takes a pointer to its
// builder's styles, which avoids copying them every frame.
//
// The styles of the screen, the panes, and what is raised above them set a
// background, and so do those of highlighted rows, badges and swatches. The
// styles of plain text don't. Text is drawn over the background of whatever
// it is on.
type styles struct {
	tint      *tint.Tint   // the tint the theme is made from, whose name is shown
	theme     *style.Theme // the theme every style is made from
	base      lipgloss.Style
	screen    lipgloss.Style
	text      lipgloss.Style
	muted     lipgloss.Style
	logo      lipgloss.Style
	raised    lipgloss.Style
	pane      lipgloss.Style
	lifted    lipgloss.Style
	title     lipgloss.Style
	grabbed   lipgloss.Style
	item      lipgloss.Style
	hovered   lipgloss.Style
	selected  lipgloss.Style
	selHover  lipgloss.Style // the selected row, under the pointer
	highlight lipgloss.Style
	current   lipgloss.Style // the current tint's name, on its selected row
	toast     lipgloss.Style
	tour      lipgloss.Style
	status    [3]lipgloss.Style // indexed by a service's status
	shadow    color.Color
	bars      chart.Ramp          // the activity bars' gradient
	swatches  [2][]lipgloss.Style // the theme's tones, solid, then soft
	dots      [][]lipgloss.Style  // a few tones of each tint, indexed like tints
}

// dotTones holds the tones of the dots beside each tint's name.
var dotTones = []style.Tone{style.Danger, style.Warning, style.Success, style.Info, style.Secondary}

// newStyles makes the example's styles from theme t, which was made from tint
// tn. Every style asks the theme for a role, and never for a color, so the
// example reads well on any theme, dark or light. Effects and the bars'
// gradient need plain colors, which come from the theme's palette.
//
// all holds the themes of every tint. The dots beside a tint's name are drawn
// with that tint's theme.
func newStyles(tn *tint.Tint, t *style.Theme, all []*style.Theme) styles {
	raised := t.On(style.Raised) // for drawing on the toast and the tour's note
	// Text on the selected row takes its styles from the row's own scope, so
	// that it is readable there.
	onRow := t.On(style.SelectedRow)
	pal := t.Palette()

	pane := t.Box(style.Idle).Padding(0, 1)
	item := lipgloss.NewStyle().Padding(0, 1)

	tones := style.Tones()
	var swatches [2][]lipgloss.Style
	for _, tone := range tones {
		swatches[0] = append(swatches[0], t.Tone(tone, style.Solid, style.Idle))
		swatches[1] = append(swatches[1], t.Tone(tone, style.Soft, style.Idle))
	}
	dots := make([][]lipgloss.Style, len(all))
	for i, th := range all {
		for _, tone := range dotTones {
			dots[i] = append(dots[i], th.ToneText(tone))
		}
	}
	return styles{
		tint:      tn,
		theme:     t,
		base:      t.Fill(),
		screen:    t.Fill().Padding(0, 1),
		text:      t.Text(),
		muted:     t.Muted(),
		logo:      t.ToneText(style.Primary).Bold(true),
		raised:    raised.Fill(),
		pane:      pane,
		lifted:    t.Box(style.Focus).Padding(0, 1),
		title:     t.ToneText(style.Primary).Bold(true).Padding(0, 1),
		grabbed:   t.Tone(style.Primary, style.Solid, style.Idle).Padding(0, 1),
		item:      item,
		hovered:   t.Row(style.Hover).Padding(0, 1),
		selected:  t.Row(style.Selected|style.Focus).Padding(0, 1),
		selHover:  t.Row(style.Selected|style.Focus|style.Hover).Padding(0, 1),
		highlight: t.ToneText(style.Primary).Bold(true),
		current:   onRow.ToneText(style.Primary).Bold(true),
		toast:     raised.Frame(style.Primary, style.Idle).Padding(0, 2),
		tour:      raised.Frame(style.Info, style.Idle).Padding(0, 2),
		status:    [3]lipgloss.Style{t.ToneText(style.Success), t.ToneText(style.Warning), t.ToneText(style.Danger)},
		// The shadow under a dragged pane is the color of an inset, which is
		// a step darker than the background.
		shadow:   pal.Inset.Fill.Color,
		bars:     chart.NewRamp(pal.Background.Info.Text.Color, pal.Background.Secondary.Text.Color, pal.Background.Danger.Text.Color),
		swatches: swatches,
		dots:     dots,
	}
}
