// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge_test

import (
	"fmt"
	"math"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/chart/ridge"
	"github.com/charmbracelet/x/ansi"
)

// The examples have no colors, so that the shapes show in what they print.
var noColor = bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthNone)))

func show(w, h int, c bloom.Child) string {
	lines := strings.Split(ansi.Strip(bloom.New(noColor).Render(w, h, c)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// bell returns n values around at, on a bell curve.
func bell(at, width float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		// Evenly spaced parts of the curve, by their place on a scale from -1 to 1.
		u := (float64(i)+0.5)/float64(n)*2 - 1
		out[i] = at + width*math.Atanh(u)
	}
	return out
}

func Example() {
	axis := chart.Linear().Range(0, 100)
	var ridges []ridge.Ridge
	for _, team := range []struct {
		name  string
		score float64
	}{{"red", 30}, {"green", 45}, {"blue", 65}} {
		h := chart.NewHistogram(axis, 40, bell(team.score, 8, 500)...)
		ridges = append(ridges, ridge.Ridge{Label: team.name, Values: h.Smooth(1)})
	}
	fmt.Println(show(50, 12, ridge.New(ridges...).Axis(axis)))
	// Output:
	//                  ⢠⠊⠉⢢
	//                 ⢀⠇  ⠈⢆
	//                 ⡎    ⠘⡄ ⡔⠉⠑⡄
	//                ⡜      ⠸⡰⠁  ⠸⡀
	//               ⡜       ⢠⠃    ⢱    ⡠⠒⢢
	//             ⣀⠎       ⢀⠇      ⢣  ⡰⠁  ⢣
	//   red ⠤⠤⠤⠔⠒⠊        ⢀⠎        ⢣⢤⠃   ⠈⢦⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤
	//                    ⡠⠃         ⢀⠇     ⠘⡄
	// green ⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠒⠒⠉          ⢀⠎       ⠘⡤⠤⠤⠤⠤⠤⠤⠤⠤⠤⠤
	//                             ⡠⠊         ⠘⢄
	//  blue ⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⠤⠔⠊             ⠑⠢⠤⢄⣀⣀⣀⣀⣀
	//       0                     50                 100
}

// A new ridge comes in at the front, and the oldest one leaves.
func ExampleModel_Push() {
	m := ridge.New().Axis(chart.Linear().Range(0, 100)).Keep(3).Perspective(true)
	for i := range 5 {
		h := chart.NewHistogram(chart.Linear().Range(0, 100), 40, bell(float64(25+12*i), 5, 500)...)
		// A program runs the command that Push returns, which moves the others back.
		m.Push(ridge.Ridge{Label: fmt.Sprintf("%d:00", i+1), Values: h.Counts()})
	}
	for _, r := range m.Ridges() {
		fmt.Println(r.Label)
	}
	// Output:
	// 3:00
	// 4:00
	// 5:00
}

// What's over a limit stands out.
func ExampleModel_Highlight() {
	h := chart.NewHistogram(chart.Linear().Range(0, 400), 40, bell(200, 45, 800)...)
	m := ridge.New(ridge.Ridge{Values: h.Smooth(1)}).Axis(h.Scale()).Highlight(250, math.Inf(1), style.Warning)
	fmt.Println(show(40, 9, m))
	// Output:
	//                   ⡰⠉⠉⢆
	//                  ⡰⠁  ⠈⢆
	//                 ⢠⠃    ⠘⡄
	//                ⢠⠃      ⠘⡄
	//               ⢀⠎        ⠱⡀
	//              ⢀⠎          ⠱⡀
	//            ⢀⡠⠃           ░⠘⢄⡀
	// ⣀⣀⣀⣀⣀⣀⣀⡠⠤⠤⠒⠁             ░░░⠈⠒⠤⠤⢄⣀⣀⣀⣀⣀⣀⣀
	// 0                      250           400
}
