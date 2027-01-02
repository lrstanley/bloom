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
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	tea "charm.land/bubbletea/v2"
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

// Two lines on the same axes.
func Example() {
	var in, out []float64
	for i := range 50 {
		in = append(in, 40+30*math.Sin(float64(i)/8))
		out = append(out, 20+10*math.Cos(float64(i)/5))
	}
	p := chart.NewPlot(chart.NewSeries("in", chart.NewLine(in...)), chart.NewSeries("out", chart.NewLine(out...))).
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

// The load of a machine, with its last value and its peak in the corners.
func ExampleHistory() {
	cpu := chart.NewHistory().Labels(true).Ramp(chart.Heat)
	for i := range 60 {
		cpu.Push(float64(i), math.Round(45+30*math.Sin(float64(i)/6)+15*math.Sin(float64(i)/1.7)))
	}
	p := chart.NewPlot(chart.NewSeries("cpu", cpu)).Y(chart.Linear().Range(0, 100)).Axes(chart.NoAxes)
	fmt.Println(show(p, 50, 6))
	// Output:
	// peak 89   ⢀                          ⢀⣀         31
	//  ⢀⣤⣤⡀   ⣠⣾⣿⣿⣄                       ⣸⣿⣿⣿⣄
	// ⢠⣿⣿⣿⣿⣷⣶⣶⣿⣿⣿⣿⣿⣆                    ⢀⣼⣿⣿⣿⣿⣿⣧⣄⣤⣴⣾⣷⣦
	// ⣾⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣧⡀  ⣀⣤⡄       ⣤⣿⣿⣦⣤⣤⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣷⡀
	// ⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣧⡀   ⢠⣾⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿
	// ⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣤⣀⣰⣾⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿
}

// What a network receives goes up, and what it sends goes down.
func ExampleHistory_Down() {
	rx, tx := chart.NewHistory(), chart.NewHistory().Down(true)
	for i := range 60 {
		rx.Push(float64(i), 50+40*math.Sin(float64(i)/5))
		tx.Push(float64(i), 25+20*math.Sin(float64(i)/3))
	}
	p := chart.NewPlot(chart.NewSeries("rx", rx), chart.NewSeries("tx", tx)).
		Titles("", "MB/s").Axes(chart.AxisX | chart.AxisY)
	fmt.Println(show(p, 50, 12))
	// Output:
	// ▄▄ rx  ▀▀ tx
	// MB/s
	// 100 ┤   ⣀⣤⣤⣤⣤⣀                 ⢀⣠⣤⣤⣤⣤⡀
	//     │⢀⣴⣿⣿⣿⣿⣿⣿⣿⣷⣦⡀            ⣠⣶⣿⣿⣿⣿⣿⣿⣿⣷⣤
	//     │⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣷⣤       ⢀⣴⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣦⣄
	//     │⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣷⣦⣤⣤⣶⣾⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣶⣤⣤⣴⣶⣿
	//   0 ┤⣿⣿⣿⣿⣿⣿⣿⣿⠟⠋⠉⠙⠻⢿⣿⣿⣿⣿⣿⣿⣿⣿⠿⠛⠉⠉⠛⢿⣿⣿⣿⣿⣿⣿⣿⣿⠿⠛⠉⠙⠛⠿⣿⣿⣿
	//     │⠈⠛⠿⠿⠿⠟⠋       ⠉⠛⠿⠿⠿⠿⠋⠁      ⠈⠛⠿⠿⠿⠟⠛⠁      ⠈⠙⠻
	//     │
	// 100 ┤
	//     └┬──────┬───────┬──────┬───────┬──────┬───────
	//      0      10      20     30      40     50
}

// Values that come in one by one. Only the last 30 seconds are in sight.
func ExampleLine_Push() {
	load := chart.NewLine().Keep(1000)
	p := chart.NewPlot(chart.NewSeries("load", load)).
		X(chart.Time().In(time.UTC).Last(30)).Y(chart.Linear().Range(0, 100))
	at := time.Date(2026, time.March, 9, 13, 10, 0, 0, time.UTC)
	for i := range 90 {
		load.Push(chart.Unix(at.Add(time.Duration(i)*time.Second)), 50+40*math.Sin(float64(i)/6))
	}
	fmt.Println(show(p, 50, 9))
	// Output:
	// 100 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈⣀⣀⣀⣀⣀⣀⣀┈┈┈
	//     │                             ⢀⡠⠤⠒⠊⠉       ⠉⠑⠒
	//     │                          ⣀⠤⠊⠁
	//  50 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈⢀⡠⠔⠉┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
	//     │⠤⣀                 ⢀⡠⠔⠊
	//     │  ⠉⠒⠤⢄⣀⡀      ⣀⣀⠤⠔⠊⠁
	//   0 ┤       ⠈⠉⠉⠉⠉⠉⠉
	//     └─┬──────────────┬──────────────┬─────────────
	//    13:11:00       13:11:10       13:11:20
}

// Each value stays the same until the next one.
func ExampleLine_Step() {
	p := chart.NewPlot(chart.NewSeries("workers", chart.NewLine(2, 2, 5, 9, 4, 4, 3).Step(true)))
	fmt.Println(show(p, 50, 9))
	// Output:
	// 10 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈⣀⣀⣀⣀⣀⣀⣀⣀┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
	//    │                       ⡇      ⢸
	//    │                       ⡇      ⢸
	//  5 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈⡤⠤⠤⠤⠤⠤⠤⠤⠇┈┈┈┈┈┈⢸┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
	//    │               ⡇              ⠈⠉⠉⠉⠉⠉⠉⠉⠉⠉⠉⠉⠉⠉⠉⢹
	//    │⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠇
	//  0 ┤
	//    └┬──────┬───────┬───────┬──────┬───────┬──────┬
	//     0      1       2       3      4       5      6
}

// The duration of requests by their size, both on scales where every power of ten
// takes the same room.
func ExamplePoints() {
	sizes := []float64{120, 90_000, 2_500, 700, 14_000, 400_000, 1_100, 33_000}
	durations := []float64{0.002, 0.31, 0.02, 0.004, 0.09, 2.4, 0.3, 0.12}
	p := chart.NewPlot(chart.NewSeries("requests", chart.NewPoints(durations...).At(sizes...))).
		X(chart.Log()).Y(chart.Log()).Titles("bytes", "seconds").Reach(chart.ReachNear)
	fmt.Println(show(p, 50, 12))
	// Output:
	// seconds
	//      │
	//      │                                           ●
	//    1 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
	//      │            ●                 ●    ●
	//      │                         ●
	// 0.01 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈●┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
	//      │         ●
	//      │●
	//      └───────────┬───────────┬────────────┬───────
	//                  1k         10k          100k
	//                          bytes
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

// Two plots of the same time, which zoom and move together.
func ExamplePlot_ZoomWith() {
	cpu := chart.NewPlot(chart.NewSeries("cpu", chart.NewLine(20, 35, 90, 40))).Zoom(chart.ZoomAlong)
	mem := chart.NewPlot(chart.NewSeries("mem", chart.NewLine(51, 52, 60, 58))).Zoom(chart.ZoomAlong)
	cpu.OnZoom(func(_, _ float64) tea.Cmd { mem.ZoomWith(cpu); return nil })
	mem.OnZoom(func(_, _ float64) tea.Cmd { cpu.ZoomWith(mem); return nil })

	// It can start out together too.
	show(cpu.ZoomTo(1, 2), 40, 10)
	show(mem.ZoomWith(cpu), 40, 10)
	fmt.Println(mem.Zoomed())
	// Output: 1 2 true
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
	// box
	//   •••
	// ••   •••
	//         ••••
	// ascii
	//  //"\.
	// /    '\    .
	//        \\_/'
}

// Lines made of what borders are made of, or of what's on a keyboard.
func ExamplePlot_Marker() {
	var load []float64
	for i := range 40 {
		load = append(load, 50+40*math.Sin(float64(i)/6))
	}
	for _, m := range []chart.Marker{chart.Box, chart.ASCII} {
		p := chart.NewPlot(chart.NewSeries("", chart.NewLine(load...))).Marker(m).Axes(chart.AxisX | chart.AxisY)
		fmt.Println(show(p, 46, 9))
	}
	// Output:
	// 100 ┤
	//     │     ╭─────────╮
	//     │  ╭──╯         ╰──╮                     ╷
	//  50 ┤──╯               ╰───╮               ╭─╯
	//     │                      ╰─╮          ╭──╯
	//     │                        ╰──────────╯
	//   0 ┤
	//     └┬────┬────┬────┬─────┬────┬────┬────┬────
	//      0    5    10   15    20   25   30   35
	// 100 +       .____.
	//     |    //""    '\\_
	//     | ./"            "\_                     .
	//  50 +/'                '-\                 _/'
	//     |                     \-.           ./-
	//     |                       '--_     _-/"
	//   0 +                           """""
	//     ++----+----+----+-----+----+----+----+----
	//      0    5    10   15    20   25   30   35
}

// What's expected of a plot, and what happened in it.
func ExamplePlot_Notes() {
	var ms []float64
	for i := range 60 {
		ms = append(ms, 120+20*math.Sin(float64(i)/4)+140*math.Exp(-math.Pow(float64(i-36)/4, 2)))
	}
	p := chart.NewPlot(chart.NewSeries("p95", chart.NewLine(ms...))).Titles("", "ms").Axes(chart.AxisX|chart.AxisY).Notes(
		chart.RuleY(200).Label("SLO 200ms").Tone(style.Warning),
		chart.SpanX(30, 42).Label("outage").Tone(style.Danger),
		chart.RuleX(12).Label("v2.3"),
	)
	fmt.Println(show(p, 66, 12))
	// Output:
	// ms
	// 300 ┤            ╎ v2.3             ╎  outage   ╎
	//     │            ╎                  ╎   ⢀⠤⢤     ╎
	//     │            ╎                  ╎  ⢀⠎  ⢣    ╎
	//     │            ╎                  ╎ ⢀⠇    ⢇   ╎
	// 200 ┤╌╌╌╌╌╌╌╌╌╌╌╌╎╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌⡎╌╌╌╌╌⠘⡄╌╌╌╌╌╌╌╌╌╌SLO 200ms╌
	//     │            ╎                  ╎⡜       ⠱⡀ ╎
	//     │            ╎                ⢀⡠⠎         ⢣ ╎
	//     │⢀⡠⠴⠒⠊⠉⠉⠉⠉⠒⠲⠤⣀             ⣀⠤⠒⠉ ╎          ⠣⡀       ⢀⣀⠤⠔⠒⠉⠉⠉⠉⠓
	// 100 ┤⠁           ╎⠉⠑⠢⠤⢄⣀⣀⣀⣀⠤⠔⠚⠉     ╎           ⠑⠦⣄⣀⡠⠤⠖⠊⠉
	//     └┬────┬────┬────┬────┬────┬─────┬────┬────┬────┬────┬────┬────
	//      0    5    10   15   20   25    30   35   40   45   50   55
}

// What was sold, and how far that is from what was planned.
func ExampleBetween() {
	plan, sales := chart.NewLine(0, 10, 20, 30, 40, 50), chart.NewLine(0, 16, 30, 34, 32, 30)
	p := chart.NewPlot(
		chart.NewSeries("", chart.NewBetween(sales, plan).Tones(style.Success, style.Danger)),
		chart.NewSeries("plan", plan).Tone(style.Neutral),
		chart.NewSeries("sales", sales),
	).Marker(chart.Box)
	fmt.Println(show(p, 50, 11))
	// Output:
	// ── plan  ── sales
	//    │                                          ╭───
	// 40 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈╭─────╯░░░
	//    │                       ╭────────────╮░░░░░░░░░
	//    │               ╭───────╯─────╯      ╰─────────
	// 20 ┤┈┈┈┈┈┈┈┈┈┈┈╭───╯░╭─────╯┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
	//    │       ╭───╯─────╯
	//    │   ╭───╯──╯
	//  0 ┤───╯╯
	//    └┬────┬───┬────┬───┬────┬───┬───┬────┬────┬───┬
	//     0   0.5  1   1.5  2   2.5  3  3.5   4   4.5  5
}

// A price by day.
func ExampleCandles() {
	var days []chart.Candle
	price := 100.0
	for i := range 44 {
		open := price
		price += 7 * math.Sin(float64(i)*2.1) * math.Cos(float64(i)/6)
		days = append(days, chart.Candle{
			Open: open, Close: price, High: max(open, price) + 1 + float64(i%3), Low: min(open, price) - 1 - float64(i%4),
		})
	}
	p := chart.NewPlot(chart.NewSeries("ACME", chart.NewCandles(days...))).Axes(chart.AxisX | chart.AxisY)
	fmt.Println(show(p, 50, 12))
	// Output:
	// 110 ┤  ╷                                 ╷  ╷  ╷
	//     │ ││ ╷│        ╷  ╷  ╷   ╷        ╷ ││ ││ ││
	//     │ ┃┃ ╽╽ ││  │ ╷│╷│╽╽│╽╽ ││╷╷│ ╷╷ ││ ┃┃ ┃┃ ┃┃ ╽
	//     │ ┃┃ ┃┃ ┃┃╷│╽╽╽┃╿┃┃╿┃┃╿ ┃┃┃╽╽╽╽╽╷┃┃╷┃┃ ┃┃ ┃┃ ┃
	//     │╷┃┃╽┃┃╽┃╿╿╿╿╵┃┃│┃┃│┃┃╵ ┃┃╵┃┃│╵╿╿╿┃┃╿┃╽┃┃╽┃┃┃╿
	// 100 ┤╹╿││╵│││ ╵││ ╿╿╵┃┃ ┃┃  ┃┃ │││ ╵││╵││╿╿│╿╿╵╿╿│
	//     │  ╵│  ╵╵   ╵ ╵│ ╵│ │╵  ││  ╵    ╵   │  ││ ╵╵╵
	//     │                   │   ╵│           ╵   ╵
	//     │
	//  90 ┤
	//     └┬────┬────┬────┬────┬─────┬────┬────┬────┬───
	//      0    5    10   15   20    25   30   35   40
}

// How long most requests take, and how long the others do.
func ExampleBoxes() {
	p := chart.NewPlot(chart.NewSeries("", chart.NewBoxes(
		chart.Quartiles{Min: 12, Q1: 40, Median: 62, Q3: 95, Max: 210},
		chart.QuartilesOf(20, 31, 35, 44, 52, 61, 70, 140),
	))).Y(chart.Categories("orders", "search"))
	fmt.Println(show(p, 50, 6))
	// Output:
	//        │              ┊            ┊             ┊
	// orders ┤ ╶────██┃████────────────────╴           ┊
	//        │              ┊            ┊             ┊
	// search ┤  ╶──█┃██──────────╴       ┊             ┊
	//        └┬─────────────┬────────────┬─────────────┬
	//         0            100          200          300
}

// How sure a measurement is.
func ExampleRanges() {
	p := chart.NewPlot(
		chart.NewSeries("", chart.NewRanges(chart.Range{Low: 2, High: 6}, chart.Range{Low: 3, High: 9}, chart.Range{Low: 7, High: 8})),
		chart.NewSeries("", chart.NewPoints(4, 5, 7.5)),
	)
	fmt.Println(show(p, 30, 10))
	// Output:
	// 10 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈╷┈┈┈┈┈┈┈┈┈┈┈┈
	//    │             │           ╷
	//    │             │           ▲
	//    ││            │
	//  5 ┤▲┈┈┈┈┈┈┈┈┈┈┈┈▲┈┈┈┈┈┈┈┈┈┈┈┈
	//    ││            │
	//    │╵
	//  0 ┤
	//    └┬─────┬──────┬─────┬─────┬
	//     0    0.5     1    1.5    2
}

// Two plots of the same time with one crosshair.
func ExampleCrosshair() {
	var cross chart.Crosshair
	cpu := chart.NewPlot(chart.NewSeries("cpu", chart.NewLine(20, 60, 90, 40))).CrosshairFrom(&cross)
	memory := chart.NewPlot(chart.NewSeries("memory", chart.NewLine(3, 4, 7, 6))).CrosshairFrom(&cross)
	// The pointer or the keys move it in both. So can the program:
	cross.Set(2)
	bloom.Render(60, 20, bloom.Column(bloom.Fill(cpu), bloom.Fill(memory)))
	fmt.Println(cpu.Pointed()[0].Y, memory.Pointed()[0].Y)
	// Output: 90 7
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

// The load of a machine, with its last value. Give it a range to compare it with others.
func ExampleSparkline() {
	var load []float64
	for i := range 30 {
		load = append(load, math.Round(50+40*math.Sin(float64(i)/4)))
	}
	percent := func(v float64) string { return fmt.Sprintf("%.0f%%", v) }
	cpu := chart.NewSparkline(load...).Y(chart.Linear().Range(0, 100).Format(percent)).Labels(chart.SparkLast)
	fmt.Println(show(bloom.Row(bloom.Text("cpu"), cpu).Gap(1), 50, 1))
	// Output:
	// cpu ▅▅▆▆▇▇▇▇▇▇▆▆▅▄▄▃▂▂▂▂▂▂▃▃▄▄▅▆▆▇ 83%
}

// The looks, with the highest and the lowest value.
func ExampleSparkline_Look() {
	latency := []float64{0.042, 0.038, 0.051, 0.094, 0.071, 0.045, 0.029, 0.012, 0.018, 0.033, 0.047, 0.042}
	for _, look := range chart.SparklineLooks() {
		s := chart.NewSparkline(latency...).Look(look).Y(chart.Duration()).Width(12).
			Extremes(true).Labels(chart.SparkHigh | chart.SparkLow)
		fmt.Println(show(s, 50, 1))
	}
	// Output:
	// ▄▄▅█▆▄▃▂▂▃▅▄ ▲ 94ms ▼ 12ms
	// ⠤⠤⠒⠉⠒⠤⠤⣀⠤⠤⠢⠤ ▲ 94ms ▼ 12ms
	// ⣤⣤⣶⣿⣶⣤⣤⣀⣤⣤⣦⣤ ▲ 94ms ▼ 12ms
	// ▄▃▄█▆▄▂▁▂▃▄▄ ▲ 94ms ▼ 12ms
	// ▀▀▀▀▀▀▀▀▀▀▀▀ ▲ 94ms ▼ 12ms
}

// Live values come in at the right. There's room for eight from the start.
func ExampleSparkline_Push() {
	s := chart.NewSparkline().Keep(8)
	for i := range 12 {
		s.Push(float64(i % 5))
		if i%3 == 2 {
			fmt.Printf("|%s|\n", ansi.Strip(bloom.Render(8, 1, s)))
		}
	}
	// Output:
	// |     ▁▅█|
	// |  ▁▃▅▆█▁|
	// |▃▅▆█▁▃▅▆|
	// |█▁▃▅▆█▁▃|
}

// A sparkline in a sentence.
func ExampleSpark() {
	fmt.Println("Errors went " + chart.Spark(1, 2, 2, 4, 9, 7, 3, 0) + " in the last hour.")
	// Output:
	// Errors went ▂▃▃▄█▆▃▁ in the last hour.
}

// What a bill is made up of, with the total in the middle.
func ExampleNewPie() {
	p := chart.NewPie(
		chart.Slice{Label: "compute", Value: 6720},
		chart.Slice{Label: "storage", Value: 4320},
		chart.Slice{Label: "network", Value: 2880},
		chart.Slice{Label: "other", Value: 2080},
	).Format(func(v float64) string { return fmt.Sprintf("$%.0f", v) })
	fmt.Println(show(p, 52, 11))
	// Output:
	//        ⣀⣀⣤⣤⣤⣤⣀⣀
	//     ⣠⣴⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣦⣄
	//   ⢀⣾⣿⣿⣿⣿⠿⠟⠛⠛⠻⠿⣿⣿⣿⣿⣷⡀
	//  ⢠⣿⣿⣿⣿⠟⠁      ⠈⠻⣿⣿⣿⣿⡄    ● compute  $6720  42%
	//  ⣼⣿⣿⣿⠇  total   ⠸⣿⣿⣿⣧    ● storage  $4320  27%
	//  ⣿⣿⣿⣿   $16000   ⣿⣿⣿⣿    ● network  $2880  18%
	//  ⢻⣿⣿⣿⡆          ⢰⣿⣿⣿⡟    ● other    $2080  13%
	//  ⠘⣿⣿⣿⣿⣦⡀      ⢀⣴⣿⣿⣿⣿⠃
	//   ⠈⢿⣿⣿⣿⣿⣶⣦⣤⣤⣴⣶⣿⣿⣿⣿⡿⠁
	//     ⠙⠻⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⠟⠋
	//        ⠉⠉⠛⠛⠛⠛⠉⠉
}

// A strip has room in the header of a pane.
func ExamplePie_Look() {
	p := chart.NewPie(
		chart.Slice{Label: "passed", Value: 182, Tone: style.Success},
		chart.Slice{Label: "skipped", Value: 14, Tone: style.Warning},
		chart.Slice{Label: "failed", Value: 9, Tone: style.Danger},
	).Look(chart.Strip)
	fmt.Println(show(p, 60, 2))
	// Output:
	// █████████████████████████████████████████████████████▎███▍██
	// ■ passed 182 89%  ■ skipped 14 7%  ■ failed 9 4%
}

// Latency went up, which is bad, so the change is in the danger tone.
func ExampleNewStat() {
	s := chart.NewStat("Latency p95", 0.142).Format(chart.Duration().Text).
		Compare(0.120, "vs last week").Goal(chart.LessIsBetter).
		Trend(chart.NewSparkline(118, 121, 130, 128, 139, 144, 142).FromLowest(true)).Period("7d")
	fmt.Println(show(s, 32, 4))
	fmt.Println(show(s.Look(chart.StatInline), 60, 1))
	// Output:
	// ╭─ Latency p95 ────────────────╮
	// │ 142ms ▲ 18% vs last week     │
	// │ ▁▁▁▂▂▂▂▄▄▄▄▄▄▄▇▇▇████▇▇▇▇ 7d │
	// ╰──────────────────────────────╯
	// Latency p95 142ms ▲ 18% vs last week ▁▂▄▄▇█▇ 7d
}

// The value in large digits, and a change that isn't written as a percent.
func ExampleStat_Look() {
	s := chart.NewStat("Uptime", 99.98).Look(chart.StatLarge).
		Format(func(v float64) string { return fmt.Sprintf("%.2f%%", v) }).
		Compare(99.96, "vs last 30d").
		Change(func(by float64) string { return fmt.Sprintf("%.2f pts", by) }).
		Period("30 days")
	fmt.Println(show(s, 32, 7))
	// Output:
	// ╭─ Uptime ─────────── 30 days ─╮
	// │ ┌─┐ ┌─┐   ┌─┐ ┌─┐            │
	// │ └─┤ └─┤   └─┤ ├─┤            │
	// │ ╶─┘ ╶─┘ . ╶─┘ └─┘ %          │
	// │                              │
	// │ ▲ 0.02 pts vs last 30d       │
	// ╰──────────────────────────────╯
}

// The columns follow the width.
func ExampleNewStatGrid() {
	g := chart.NewStatGrid(
		chart.NewStat("Requests", 1.24e6).Compare(1.15e6, ""),
		chart.NewStat("Errors", 31).Compare(35, "").Goal(chart.LessIsBetter),
		chart.NewStat("Signups", 318).Compare(306, ""),
		chart.NewStat("Refunds", 4).Compare(4, ""),
	)
	fmt.Println(show(g, 76, 3))
	fmt.Println(show(g, 60, 6))
	// Output:
	// ╭─ Requests ──────╮╭─ Errors ────────╮╭─ Signups ───────╮╭─ Refunds ───────╮
	// │ 1.24M ▲ 7.8%    ││ 31 ▼ 11%        ││ 318 ▲ 3.9%      ││ 4 → 0%          │
	// ╰─────────────────╯╰─────────────────╯╰─────────────────╯╰─────────────────╯
	// ╭─ Requests ─────────────────╮╭─ Errors ───────────────────╮
	// │ 1.24M ▲ 7.8%               ││ 31 ▼ 11%                   │
	// ╰────────────────────────────╯╰────────────────────────────╯
	// ╭─ Signups ──────────────────╮╭─ Refunds ──────────────────╮
	// │ 318 ▲ 3.9%                 ││ 4 → 0%                     │
	// ╰────────────────────────────╯╰────────────────────────────╯
}

// How many of some values are in each range.
func ExampleNewHistogram() {
	ages := []float64{3, 12, 19, 22, 24, 25, 31, 33, 35, 36, 38, 41, 44, 47, 52, 58, 63, 71}
	h := chart.NewHistogram(chart.Linear().Range(0, 80), 4, ages...)
	fmt.Println(h.Labels(), h.Counts())
	fmt.Printf("half are under %.0f\n", h.Quantile(0.5))
	p := chart.NewPlot(chart.NewSeries("", chart.NewBars(h.Counts()...))).X(chart.Categories(h.Labels()...))
	fmt.Println(show(p, 40, 8))
	// Output:
	// [0–20 20–40 40–60 60–80] [3 8 5 2]
	// half are under 35
	// 10 ┤┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈┈
	//    │           ▆▆▆▆▆▆
	//    │           ██████
	//    │           ██████   ██████
	//    │  ▆▆▆▆▆▆   ██████   ██████   ▂▂▂▂▂▂
	//  0 ┤  ██████   ██████   ██████   ██████
	//    └────┬────────┬────────┬────────┬────
	//        0–20    20–40    40–60    60–80
}
