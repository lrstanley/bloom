// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
)

// metrics shows the cards along the top, each with a live sparkline.
type metrics struct {
	st    *styles
	frame int
}

// Layout lays the cards out in a row.
func (m metrics) Layout(bloom.Context) bloom.Child {
	names := []string{"requests/s", "p99 latency", "errors", "saturation"}
	cards := make([]bloom.Child, len(names))
	for i, name := range names {
		cards[i] = bloom.Fill(bloom.Box(m.st.panel, bloom.Column(
			bloom.Text(name).Style(m.st.label),
			chart.NewSparkline(traffic(m.frame, i, 40)...).Y(chart.Linear().Range(0, 4)).Tone(style.Success),
		)))
	}
	return bloom.Row(cards...).Gap(1)
}

// traffic returns n values of a made-up series, from 0 to 4, as it is at the given frame.
func traffic(frame, series, n int) []float64 {
	values := make([]float64, n)
	for i := range values {
		slow := math.Sin(float64(frame+i)/(4+float64(series)) + float64(series))
		fast := math.Sin(float64(frame+i*3) / 7)
		values[i] = slow + fast + 2
	}
	return values
}
