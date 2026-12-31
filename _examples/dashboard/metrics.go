// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"fmt"
	"math"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
)

// metrics are the tiles along the top, each with a live number and how it went.
type metrics struct {
	*chart.StatGrid

	stats  []*chart.Stat
	trends []*chart.Sparkline
}

func newMetrics() metrics {
	var m metrics
	add := func(label, format string, scale float64) {
		trend := chart.NewSparkline().Y(chart.Linear().Range(0, 4)).Tone(style.Success)
		m.trends = append(m.trends, trend)
		m.stats = append(m.stats, chart.NewStat(label, 0).Trend(trend).
			Format(func(v float64) string { return fmt.Sprintf(format, v*scale) }))
	}
	add("requests", "%.0f/s", 310)
	add("p99", "%.0fms", 24)
	add("errors", "%.1f%%", 0.4)
	add("load", "%.0f%%", 25)
	m.StatGrid = chart.NewStatGrid(m.stats...).Gap(1, 0).MinWidth(14)
	m.tick(0)
	return m
}

// tick shows the numbers as they are at the given frame.
func (m *metrics) tick(frame int) {
	for i, s := range m.stats {
		values := traffic(frame, i, 40)
		m.trends[i].SetValues(values...)
		s.Set(values[len(values)-1])
	}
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
