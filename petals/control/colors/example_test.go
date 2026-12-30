// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/control/colors"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show returns s without its styles, and without the spaces at the ends of its
// lines.
func show(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// A field with a color. Space or a click on the sample opens its picker.
func Example() {
	accent := colors.NewField(nil).Label("Accent").SetValue(colors.RGB{R: 0xff, G: 0x6f, B: 0x91})

	fmt.Println(show(bloom.Render(28, 1, accent)))
	c, ok := accent.Value()
	fmt.Println(c, ok)
	// Output:
	// Accent  #ff6f91         ███
	// #ff6f91 true
}

// Sliders, with how well the color can be read on a dark background, and what it
// becomes with fewer colors.
func ExamplePicker() {
	p := colors.NewPicker().Look(colors.Sliders).Parts(colors.Inputs, colors.Readable, colors.Depths).
		Against(colors.RGB{R: 0x1a, G: 0x1b, B: 0x26}).
		SetValue(colors.RGB{R: 0xff, G: 0x6f, B: 0x91})

	// Only the details here, because the strips are all color.
	for line := range strings.SplitSeq(show(bloom.Render(64, 7, p)), "\n") {
		fmt.Println(strings.TrimSpace(ansi.Cut(line, 34, 64)))
	}
	// Output:
	// hex   #ff6f91            ███
	// rgb   255 111 145
	// hsl   346 100% 72%
	//
	// text Aa 6.4:1 AA ✓
	// 256  ██ ansi 204 ΔE 3
	// 16   ██ bright red ΔE 15
}

// The colors picked last can be kept from one run of a program to the next.
func ExampleRecent() {
	recent := colors.NewRecent().Limit(2)
	p := colors.NewPicker().Recent(recent).FocusFrom(&bloom.Focus{})
	p.Focus()
	for _, hex := range []string{"#ff6f91", "#7aa2f7", "#9ece6a"} {
		c, _ := colors.Parse(hex)
		p.SetValue(c).HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	}
	fmt.Println(recent.Colors())
	// Output: [#9ece6a #7aa2f7]
}

func ExampleContrast() {
	page := colors.RGB{R: 0x1a, G: 0x1b, B: 0x26}
	for _, hex := range []string{"#ff6f91", "#9f2542"} {
		c, _ := colors.Parse(hex)
		fmt.Printf("%s %.1f:1\n", c, colors.Contrast(c, page))
	}
	// Output:
	// #ff6f91 6.5:1
	// #9f2542 2.3:1
}
