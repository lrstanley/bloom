// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/chart"
)

// load is the requests per second of the last minutes, oldest first.
var load = []float64{12, 18, 25, 22, 30, 41, 38, 52, 47, 60, 58, 71, 66, 80, 74, 69, 85, 92, 88, 95}

// loadChart returns a bar chart of load. It has room for a bar in every other
// column, so it shows as many of the latest values as that allows.
func (st *styles) loadChart() bloom.Child {
	peak := slices.Max(load)
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		vals := load[max(len(load)-(ctx.Width()+1)/2, 0):]
		bars := chart.NewBars(vals...).Color(func(_ int, v float64) color.Color { return st.heat(v / peak) })
		return chart.NewPlot(chart.NewSeries("", bars)).Axes(chart.NoAxes).Reach(chart.ReachNone).BarSize(1, 0)
	})
}
