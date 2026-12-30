// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/feedback/gauge"
	"github.com/charmbracelet/x/ansi"
)

// trim removes the styles from s, and the spaces at the end of each line.
func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// How full three things are. The labels and the values line up.
func ExampleMeters() {
	m := gauge.NewMeters(
		gauge.Meter{Label: "disk", Value: 0.72},
		gauge.Meter{Label: "mem", Value: 0.41},
		gauge.Meter{Label: "swap", Value: 0.93},
	).Thresholds(0.7, 0.9)

	fmt.Println(trim(bloom.Render(30, 3, m)))
	// Output:
	// disk ██████████████▍░░░░░  72%
	// mem  ████████▏░░░░░░░░░░░  41%
	// swap ██████████████████▌░  93%
}

// Meters that stand side by side, such as for the cores of a CPU.
func ExampleMeters_Vertical() {
	m := gauge.NewMeters(
		gauge.Meter{Label: "c0", Value: 0.36},
		gauge.Meter{Label: "c1", Value: 0.64},
		gauge.Meter{Label: "c2", Value: 0.82},
		gauge.Meter{Label: "c3", Value: 1},
	).Vertical(true).Values(false)

	fmt.Println(trim(bloom.Render(20, 5, m)))
	// Output:
	// ░░ ░░ ▂▂ ██
	// ░░ ▄▄ ██ ██
	// ▃▃ ██ ██ ██
	// ██ ██ ██ ██
	// c0 c1 c2 c3
}

// Values in a unit, out of what a full meter has.
func ExampleAmountOf() {
	m := gauge.NewMeters(
		gauge.Meter{Label: "/", Value: 212e9, Max: 500e9},
		gauge.Meter{Label: "/home", Value: 1.4e12, Max: 2e12},
	).Bar(feedback.LineBar).Format(gauge.AmountOf(feedback.Bytes))

	fmt.Println(trim(bloom.Render(40, 2, m)))
	// Output:
	// /     ━━━━━━━━──────────── 212 GB/500 GB
	// /home ━━━━━━━━━━━━━━──────   1.4 TB/2 TB
}

// What the memory of a machine is used for.
func ExampleSplit() {
	s := gauge.NewSplit(
		gauge.Part{Label: "used", Value: 9.4e9},
		gauge.Part{Label: "cached", Value: 4.1e9},
	).Total(20e9).Rest("free").Format(gauge.Amount(feedback.Bytes))

	fmt.Println(trim(bloom.Render(48, 2, s)))
	// Output:
	// ██████████████████████▌█████████▍░░░░░░░░░░░░░░░
	// █ used 9.4 GB  █ cached 4.1 GB  ░ free 6.5 GB
}

// A dial with the value in it.
func ExampleArc() {
	a := gauge.NewArc("cpu").Width(16).Set(0.72)

	fmt.Println(trim(bloom.Render(20, 6, a)))
	// Output:
	//    ⣠⣴⣶⣿⣿⣿⣿⣶⣦⣄
	//  ⣠⣾⣿⠟⠉⠁  ⠈⠉⠻⣿⣷⣄
	// ⢰⣿⡟⠁        ⠈⢻⣿⡆
	// ⣿⣿⠁   72%    ⠈⣿⣿
	//       cpu
}
