// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart_test

import (
	"fmt"
	"math"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/chart"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without its styles, and without the spaces at the ends of its
// lines.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// line draws a line through its values.
type line []float64

func (l line) Extent(x, y *chart.Extent) {
	x.Add(0, float64(len(l)-1))
	y.Add(l...)
}

func (l line) Draw(a *chart.Area) {
	for i, v := range l {
		if i > 0 {
			a.Canvas.Line(a.X(float64(i-1)), a.Y(l[i-1]), a.X(float64(i)), a.Y(v), a.Pen)
		}
		a.Hit(i, float64(i), v)
	}
}

// Two lines on the same axes, whose mark is the line type of this example.
func Example() {
	var in, out line
	for i := range 50 {
		in = append(in, 40+30*math.Sin(float64(i)/8))
		out = append(out, 20+10*math.Cos(float64(i)/5))
	}
	p := chart.NewPlot(chart.NewSeries("in", in), chart.NewSeries("out", out)).
		Titles("seconds", "MB/s").Axes(chart.AxisX | chart.AxisY)
	fmt.Println(show(p, 50, 12))
	// Output:
	// ━━ in  ━━ out
	// MB/s
	// 100 ┤
	//     │
	//     │    ⢀⣀⠤⠔⠒⠊⠉⠉⠉⠉⠒⠒⠤⢄⡀
	//  50 ┤ ⣀⠴⠊⠁             ⠈⠑⠢⢄⡀
	//     │⣉⣀⣀                   ⠈⠒⠤⣀⣀⣀⣀⣀⣀⣀          ⢀⡠⠔
	//     │   ⠉⠉⠑⠒⠢⠤⣀⣀       ⣀⣀⠤⠤⠒⠊⠉⠉⠉⠓⠤⢄⣀⡀⠉⠉⠒⠒⠤⣄⣀⡠⠤⠒⠁
	//   0 ┤           ⠉⠉⠉⠉⠉⠉⠉             ⠈⠉⠉⠉⠉⠉⠁ ⠈⠉⠉⠉⠉⠉
	//     └┬───┬────┬───┬────┬───┬────┬────┬───┬────┬───
	//      0   5    10  15   20  25   30   35  40   45
	//                         seconds
}

// Bars of two series for each day, side by side.
func ExampleBars() {
	p := chart.NewPlot(
		chart.NewSeries("requests", chart.NewBars(420, 610, 910, 560)),
		chart.NewSeries("errors", chart.NewBars(80, 160, 310, 120)),
	).X(chart.Categories("Mon", "Tue", "Wed", "Thu"))
	fmt.Println(show(p, 50, 12))
	// Output:
	// ■ requests  ■ errors
	// 1000 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈▂▂▂┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
	//      │                         ███
	//      │                         ███
	//      │              ▄▄▄        ███
	//  500 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈███┈┈┈┈┈┈┈┈███┈┈┈┈┈┈┈┈███┈┈┈┈┈
	//      │   ▆▆▆        ███        ███        ███
	//      │   ███        ███        ███▆▆▆     ███
	//      │   ███        ███▄▄▄     ██████     ███▁▁▁
	//    0 ┤   ███▆▆▆     ██████     ██████     ██████
	//      └─────┬──────────┬──────────┬──────────┬─────
	//           Mon        Tue        Wed        Thu
}

// With the categories on the y-axis, the bars go across.
func ExamplePlot_Stacked() {
	p := chart.NewPlot(
		chart.NewSeries("ok", chart.NewBars(420, 300, 520)),
		chart.NewSeries("failed", chart.NewBars(80, 160, 40)),
	).Y(chart.Categories("api", "billing", "search")).Stacked(true).Values(true)
	fmt.Println(show(p, 50, 9))
	// Output:
	// ■ ok  ■ failed
	//         │             ┊            ┊            ┊
	//     api ┤███████████████████████████▊█████ 500  ┊
	//         │             ┊            ┊            ┊
	// billing ┤███████████████████▉██████████▍ 460    ┊
	//         │             ┊            ┊            ┊
	//  search ┤██████████████████████████████████▍██ 560
	//         └┬────────────┬────────────┬────────────┬─
	//          0           200          400          600
}

// The dots of a canvas are smaller than a cell, for shapes of any kind.
func ExampleNewCanvas() {
	for _, m := range chart.Markers() {
		c := chart.NewCanvas(12, 3, m)
		w, h := c.Size()
		for x := range w {
			c.Dot(float64(x), float64(h-1)*(0.5-0.5*math.Sin(2*math.Pi*float64(x)/float64(w))), nil)
		}
		fmt.Printf("%s\n%s\n", m, show(bloom.View(c), 12, 3))
	}
	// Output:
	// braille
	//  ⡠⠊⠉⠢⡀
	// ⠌    ⠈⢂    ⢀
	//        ⠑⢄⣀⠔⠁
	// octant
	//  𜵑𜴁🮂𜴜▖
	// 𜴋    ▝𜵴    ▗
	//        𜴄𜶀▂𜴐▘
	// sextant
	//  🬖🬅🬂🬋🬏
	// 🬅    🬁🬢    🬞
	//        🬈🬢🬭🬋🬀
	// quadrant
	//  ▄▀▀▚▖
	// ▞    ▝▚    ▗
	//        ▀▄▄▞▘
	// half-block
	//  ▄▀▀▀▄
	// ▄     ▀
	//        ▀▄▄▄▀
	// block
	//   ███
	// ██   ███
	//         ████
}

// A scale picks round values for its ticks, up to as many as asked for.
func ExampleScale_Ticks() {
	start := time.Date(2026, time.March, 9, 21, 40, 0, 0, time.UTC)
	for _, s := range []chart.Scale{
		chart.Linear().Range(-3, 14),
		chart.Log().Range(1, 50_000),
		chart.Duration().Range(0, 200),
		chart.Time().In(time.UTC).Range(chart.Unix(start), chart.Unix(start.Add(4*time.Hour))),
	} {
		var labels []string
		for _, t := range s.Ticks(6) {
			labels = append(labels, t.Label)
		}
		fmt.Println(strings.Join(labels, " "))
	}
	// Output:
	// 0 5 10
	// 1 10 100 1k 10k
	// 0s 1m 2m 3m
	// 22:00 23:00 Mar 10 01:00
}
