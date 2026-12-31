// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap_test

import (
	"fmt"
	"math"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/heatmap"
	"bloomfx.dev/petals/control/datetime"
	"github.com/charmbracelet/x/ansi"
)

// The examples have no colors, so that the values show in what they print.
var noColor = bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthNone)))

func Example() {
	commits := map[datetime.Date]float64{}
	for day := range 80 {
		commits[datetime.NewDate(2026, time.August, day)] = float64(day * day % 11)
	}
	days := heatmap.NewDays(datetime.Range{
		From: datetime.NewDate(2026, time.August, 1), To: datetime.NewDate(2026, time.October, 14),
	}, func(d datetime.Date) float64 { return commits[d] })

	m := heatmap.New(days).Caption("last 75 days")
	fmt.Println(trim(bloom.New(noColor).Render(60, 9, m)))
	// Output:
	//     Aug       Sep     Oct
	// Mon   █ ░ ░ ▒ ▒ ░ ░ █ ▓ · ▓
	//       ▓ · ▓ █ ░ ░ ▒ ▒ ░ ░ █
	// Wed   ░ ░ █ ▓ · ▓ █ ░ ░ ▒ ▒
	//       ░ ▒ ▒ ░ ░ █ ▓ · ▓ █
	// Fri   ▓ █ ░ ░ ▒ ▒ ░ ░ █ ▓
	//     ░ █ ▓ · ▓ █ ░ ░ ▒ ▒ ░
	//     ▒ ▒ ░ ░ █ ▓ · ▓ █ ░ ░
	//     Less · ░ ▒ ▓ █ More   last 75 days
}

func ExampleNewMatrix() {
	m := heatmap.New(heatmap.NewMatrix(
		heatmap.Row{Label: "api", Values: []float64{120, 340, 610, 840, 700, 420}},
		heatmap.Row{Label: "auth", Values: []float64{80, 90, math.NaN(), 260, 310, 150}},
		heatmap.Row{Label: "search", Values: []float64{0, 40, 380, 520, 480, 90}},
	).Columns("00", "04", "08", "12", "16", "20")).
		Look(heatmap.Filled).CellSize(4, 1).
		Format(func(v float64) string { return fmt.Sprintf("%.0f/s", v) })
	fmt.Println(trim(bloom.New(noColor).Render(60, 5, m)))
	// Output:
	//        00  04  08  12  16  20
	// api    ░░░░▒▒▒▒▓▓▓▓████▓▓▓▓▒▒▒▒
	// auth   ········    ░░░░░░░░░░░░
	// search ········▒▒▒▒▒▒▒▒▒▒▒▒····
	//        0/s ··░░▒▒▓▓██ 840/s
}

func ExampleBreaks() {
	m := heatmap.New(heatmap.NewMatrix(heatmap.Row{Values: []float64{0, 1, 4, 5, 9, 10, 200}})).
		Scale(heatmap.Breaks(1, 5, 10)).Readout(false)
	fmt.Println(trim(bloom.New(noColor).Render(40, 2, m)))
	// Output:
	//  · ░ ░ ▓ ▓ █ █
	//  Less · ░ ▓ █ More
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
