// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/media/fig"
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

	onBg  lipgloss.Style // the background, and nothing else
	panel lipgloss.Style // the frame of a card
	title lipgloss.Style // a card's title
	text  lipgloss.Style // the names of services and deploys
	dim   lipgloss.Style // notes, and the keys' descriptions

	// good, bad, and warn color what is up, down, and slow.
	good lipgloss.Style
	bad  lipgloss.Style
	warn lipgloss.Style

	// meter is the bar that shows a service's latency. It turns from the
	// success tone to the warning tone past 200ms of 300, where a service
	// counts as slow.
	meter feedback.ProgressStyles

	// heat colors the chart's bars by how high they are.
	heat chart.Ramp

	toastPaint fig.Paint
}

// newStyles makes the example's styles from theme t. Every style asks the
// theme for a role, never a color, so the example reads well on any theme,
// dark or light.
func newStyles(t *style.Theme) styles {
	// Everything is drawn on the background's fill, so that the toast's
	// backdrop has a color to dim.
	onBg := t.Fill()
	meter := feedback.DefaultProgressStyles(t.Scope)
	meter.Bar.Empty, meter.Track, meter.TrackFill = " ", onBg, false
	meter.Color = feedback.Thresholds(t.Scope, 2.0/3, math.Inf(1)) // a slow service is never colored as down
	return styles{
		theme: t,
		onBg:  onBg,
		panel: t.Box(style.Idle).Padding(0, 1),
		title: t.Filled(t.ToneText(style.Primary).Bold(true)),
		text:  onBg,
		dim:   t.Filled(t.Muted()),
		good:  t.Filled(t.ToneText(style.Success)),
		bad:   t.Filled(t.ToneText(style.Danger)),
		warn:  t.Filled(t.ToneText(style.Warning)),
		meter: meter,

		heat: chart.Heat(t.Scope),

		toastPaint: fig.Tones(t.Scope, style.Success, style.Warning),
	}
}

// card returns a panel with a title at the left of its top border and a note
// at the right.
func (st *styles) card(title, note string, child bloom.Child) bloom.BoxNode {
	return bloom.Box(st.panel, child).
		Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(st.title)).
		Edge(bloom.Top, bloom.End, bloom.Text(" "+note+" ").Style(st.dim))
}
