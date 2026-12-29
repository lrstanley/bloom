// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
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

	card    lipgloss.Style // the frame of the panel
	title   lipgloss.Style // the panel's title
	text    lipgloss.Style // what a backdrop does, and blank lines
	dim     lipgloss.Style // notes
	label   lipgloss.Style // the name before a row of tabs
	item    lipgloss.Style // the name of a dialog backdrop
	picked  lipgloss.Style // the name of the dialog backdrop last opened
	pickHov lipgloss.Style // the same name, under the pointer
	hover   lipgloss.Style // any other name, under the pointer
	status  lipgloss.Style // the screen's backdrop and state, before the keys

	// fx holds the colors the effects draw in, from the palette's roles.
	// Effects take colors rather than styles.
	fx struct {
		text, primary, info, success, line, inset color.Color
	}
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, never a color, so the example reads well on any theme,
// dark or light.
func newStyles(t *style.Theme) styles {
	panel := t.On(style.Surface) // for drawing on the panel

	dim := panel.Muted()
	tab := func(tone style.Tone, v style.Variant, st style.State) lipgloss.Style {
		return panel.Tone(tone, v, st).Padding(0, 1)
	}
	s := styles{
		theme:   t,
		card:    panel.Box(style.Idle).Padding(1, 3),
		title:   panel.ToneText(style.Primary).Bold(true),
		text:    panel.Fill(),
		dim:     dim,
		label:   dim.Width(8),
		item:    tab(style.Neutral, style.Ghost, style.Idle),
		picked:  tab(style.Primary, style.Solid, style.Idle),
		pickHov: tab(style.Primary, style.Solid, style.Hover),
		hover:   tab(style.Neutral, style.Ghost, style.Hover),
		status:  t.Muted(),
	}
	g := t.Palette().Background
	s.fx.text, s.fx.primary, s.fx.info = g.Text.Color, g.Primary.Text.Color, g.Info.Text.Color
	s.fx.success, s.fx.line, s.fx.inset = g.Success.Text.Color, g.Line.Color, g.Inset.Color
	return s
}

// dialogs returns a row of clickable backdrop names from list, after the
// label name. Clicking one calls pick with its index, which opens the dialog
// with that backdrop. The backdrop at index current, which the dialog last
// opened with, is drawn as picked.
//
// There are too many names for one line of the panel. Whole names wrap onto
// another line, aligned under the first name.
func (st *styles) dialogs(name string, list []backdrop, current int, pick func(i int) tea.Cmd) bloom.Child {
	items := make([]bloom.Child, 0, len(list))
	for i, d := range list {
		s, h := st.item, st.hover
		if i == current {
			s, h = st.picked, st.pickHov
		}
		items = append(items, bloom.Text(d.name).Style(s).HoverStyle(h).NoWrap().On(on.Click(func() tea.Cmd { return pick(i) })))
	}
	return bloom.Row(bloom.Text(name).Style(st.label), bloom.Fill(bloom.Wrap(items...).Gap(1, 0))).Gap(1)
}
