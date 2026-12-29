// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/help"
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

	header lipgloss.Style     // the title bar
	title  lipgloss.Style     // the text in the title bar
	live   feedback.DotStyles // the live indicator, in the title bar
	bar    lipgloss.Style     // the headline bar
	panel  lipgloss.Style     // the frame of the watchlist
	keys   help.BarStyles     // the line of keys at the bottom
	banner lipgloss.Style     // the frame of the banner, in the warning tone
	alert  lipgloss.Style     // the banner's text

	// item and selected are a row of the watchlist and the selected row.
	// itemRight and selectedRight are the same, aligned to the right for
	// numbers. up and down are a stock's change on a plain row, and upOn and
	// downOn on the selected row.
	item          lipgloss.Style
	selected      lipgloss.Style
	itemRight     lipgloss.Style
	selectedRight lipgloss.Style
	up, down      lipgloss.Style
	upOn, downOn  lipgloss.Style
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, never a color, so the example reads well on any theme,
// dark or light.
func newStyles(t *style.Theme) styles {
	panel := t.On(style.Surface)   // for drawing on the headline bar
	toast := t.On(style.Raised)    // for drawing on the banner
	row := t.On(style.SelectedRow) // for drawing on the selected row

	header := t.Tone(style.Primary, style.Solid, style.Idle).Padding(0, 1)
	onPanel := panel.Fill()
	item := t.Text().Padding(0, 1)
	// The watchlist is the only list, and its keys always reach it. Its
	// selected row is therefore drawn as in a list with focus.
	selRow := t.Row(style.Selected | style.Focus)
	selected := style.Onto(row.Text(), selRow).Padding(0, 1)
	right := func(s lipgloss.Style) lipgloss.Style { return s.Padding(0, 1).Align(lipgloss.Right) }
	onRow := func(s lipgloss.Style) lipgloss.Style { return right(style.Onto(s, selRow)) }

	keys := help.DefaultBarStyles(t.Scope)
	keys.Bar = keys.Bar.Padding(0, 1)

	// On the title bar's fill, the indicator is in the bar's text color, and
	// fades into the fill.
	title, live := header.Padding(0), feedback.DefaultDotStyles(t.Scope)
	live.Dot, live.Label = title, title
	live.Dim = title.Foreground(header.GetBackground())

	return styles{
		theme: t,

		header: header,
		title:  title,
		live:   live,
		bar:    onPanel.Padding(0, 1),
		panel:  t.Box(style.Idle),
		keys:   keys,
		banner: toast.Frame(style.Warning, style.Idle).Padding(0, 1),
		alert:  toast.ToneText(style.Warning),

		item:          item,
		selected:      selected,
		itemRight:     right(t.Text()),
		selectedRight: right(selected),
		up:            right(t.ToneText(style.Success)),
		down:          right(t.ToneText(style.Danger)),
		upOn:          onRow(row.ToneText(style.Success)),
		downOn:        onRow(row.ToneText(style.Danger)),
	}
}
