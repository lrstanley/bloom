// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/petals/chart"
	tea "charm.land/bubbletea/v2"
)

// activity is a bar chart whose bars rise and fall in a loop, colored with a
// gradient through the theme's tones.
type activity struct {
	st   styles
	bars anim.Sequence // the loop that moves the bars
}

// Update advances the bars, and takes the new styles from a themeMsg.
func (a *activity) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(themeMsg); ok {
		a.st = *msg.st
	}
	return a.bars.Update(msg)
}

// Layout shows the chart under its caption.
func (a *activity) Layout(bloom.Context) bloom.Child {
	return bloom.Column(
		bloom.Text("requests per second").Style(a.st.muted).Truncate(),
		bloom.Fixed(1, nil),
		bloom.Fill(bloom.LayoutFunc(a.chart)),
	)
}

// chart returns the chart, with as many bars as fit. Each is two cells wide, with
// a cell between them.
func (a *activity) chart(ctx bloom.Context) bloom.Child {
	n, phase := max((ctx.Width()+1)/3, 1), a.bars.Float()
	levels := make([]float64, n)
	for i := range levels {
		x := float64(i) / float64(n)
		levels[i] = 0.55 + 0.3*math.Sin(2*math.Pi*(phase+x)) + 0.15*math.Sin(2*math.Pi*(2*phase-1.7*x))
	}
	bars := chart.NewBars(levels...).Color(func(i int, _ float64) color.Color {
		return a.st.bars(float64(i) / float64(max(n-1, 1)))
	})
	return chart.NewPlot(chart.NewSeries("", bars)).Y(chart.Linear().Range(0, 1)).
		Axes(chart.NoAxes).Reach(chart.ReachNone).BarSize(2, 0)
}
