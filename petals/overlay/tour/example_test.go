// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/overlay/tour"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// draw returns page with the tour over it, without styles. The light finds its
// target in the frame before, so it's drawn twice.
func draw(w, h int, t *tour.Tour, page bloom.Child) string {
	ui := bloom.New(bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthNone))))
	ui.Render(w, h, t.Attach(page))
	lines := strings.Split(ansi.Strip(ui.Render(w, h, t.Attach(page))), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

// A step points at a node by its ID. The ring takes the place of the border that
// the node has.
func Example() {
	t := tour.New(
		tour.Step{Target: "folders", Title: "Folders live here", Text: "Press g then a letter to jump."},
		tour.Step{Target: "search", Title: "Find anything"},
	).Width(38)
	t.Start()

	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder())
	page := bloom.Column(
		bloom.Fixed(3, bloom.Row(bloom.Fixed(12, bloom.Box(box, bloom.Text("Inbox")).ID("folders")))),
	)
	fmt.Println(draw(38, 10, t, page))
	// Output:
	// ┏━━━━━━━━━━┓
	// ┃Inbox     ┃
	// ┗━━━━━━━━━━┛
	//      ▲
	// ╭─ 1 / 2 ───────────────── Skip esc ─╮
	// │ Folders live here                  │
	// │ Press g then a letter to jump.     │
	// │                                    │
	// │               ● ○      Next enter  │
	// ╰────────────────────────────────────╯
}

// What a release brought, as bullets under a title. Without a target, the
// callout is in the middle of the screen.
func ExampleNewWhatsNew() {
	t := tour.NewWhatsNew("What's new in 0.9",
		tour.Step{Items: []string{"Folders open at once", "Search shows what it found so far"}},
	).Width(40)
	t.Start()

	fmt.Println(draw(40, 6, t, bloom.Text("")))
	// Output:
	// ╭─ ✦ What's new in 0.9 ────────────────╮
	// │ • Folders open at once               │
	// │ • Search shows what it found so far  │
	// │                                      │
	// │                          Done enter  │
	// ╰──────────────────────────────────────╯
}

// A dot after each target. A click on one opens its callout.
func ExampleNewBeacons() {
	t := tour.NewBeacons(
		tour.Step{Target: "rules", Title: "Rules have a tab"},
		tour.Step{Target: "search", Title: "Search is faster"},
	)
	t.SetSeen(1) // from the last time the program ran
	t.Start()

	page := bloom.Row(
		bloom.Text("Mail"), bloom.Text("Rules").ID("rules"), bloom.Text("Search").ID("search"),
	).Gap(3)
	fmt.Println(strings.NewReplacer("○", "●").Replace(draw(30, 1, t, page))) // it pulses
	// Output:
	// Mail   Rules ● Search
}
