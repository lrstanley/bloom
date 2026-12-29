// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/nav/accordion"
	"github.com/charmbracelet/x/ansi"
)

// ui is used by the examples. Its motion is off, so sections open and close at once.
var ui = bloom.New(bloom.WithTheme(
	style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(anim.Off)),
))

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func Example() {
	a := accordion.New(
		accordion.NewSection("Environment").
			Badge("2 vars", style.Info).
			Body(bloom.Text("PORT=8080\nLOG_LEVEL=info")).
			Opened(true),
		accordion.NewSection("Networking").Badge("healthy", style.Success),
	)

	fmt.Println(trim(ui.Render(40, 5, a)))
	// Output:
	//  ▾ Environment                 [2 vars]
	//    PORT=8080
	//    LOG_LEVEL=info
	// ────────────────────────────────────────
	//  ▸ Networking                 [healthy]
}

// The headers can be on the lines around the sections.
func ExampleAccordion_Look() {
	a := accordion.New(
		accordion.NewSection("Environment").Body(bloom.Text("PORT=8080")).Opened(true),
		accordion.NewSection("Networking").Badge("healthy", style.Success),
	).Look(accordion.Titled)

	fmt.Println(trim(ui.Render(40, 4, a)))
	// Output:
	// ╭─ ▾ Environment ──────────────────────╮
	// │ PORT=8080                            │
	// ├─ ▸ Networking ─────────── [healthy] ─┤
	// ╰──────────────────────────────────────╯
}

// The lines can go without the sides.
func ExampleAccordion_Look_divided() {
	a := accordion.New(
		accordion.NewSection("Environment").Body(bloom.Text("PORT=8080")).Opened(true),
		accordion.NewSection("Networking").Badge("healthy", style.Success),
	).Look(accordion.Divided)

	fmt.Println(trim(ui.Render(40, 3, a)))
	// Output:
	// ─ ▾ Environment ────────────────────────
	//   PORT=8080
	// ─ ▸ Networking ───────────── [healthy] ─
}

// Each section can have a box of its own, over the bottom of the one above.
func ExampleAccordion_Boxes() {
	a := accordion.New(
		accordion.NewSection("Environment").Body(bloom.Text("PORT=8080")).Opened(true),
		accordion.NewSection("Networking").Badge("healthy", style.Success),
	).Look(accordion.Titled).Boxes(accordion.Stacked)

	fmt.Println(trim(ui.Render(40, 4, a)))
	// Output:
	// ╭─ ▾ Environment ──────────────────────╮
	// │ PORT=8080                            │
	// ╭─ ▸ Networking ─────────── [healthy] ─╮
	// ╰──────────────────────────────────────╯
}

// Opening a section of a single accordion closes the others.
func ExampleAccordion_Single() {
	first := accordion.NewSection("First").Body(bloom.Text("one")).Opened(true)
	second := accordion.NewSection("Second").Body(bloom.Text("two"))
	a := accordion.New(first, second).Look(accordion.Flush).Single(true)

	second.Open()
	fmt.Println(trim(ui.Render(20, 3, a)))
	// Output:
	//  ▸ First
	//  ▾ Second
	//    two
}

// An accordion in a section of another one.
func ExampleSection_Body() {
	probes := accordion.New(
		accordion.NewSection("liveness"),
		accordion.NewSection("readiness").Body(bloom.Text("GET /healthz")).Opened(true),
	).Look(accordion.Nested)
	a := accordion.New(accordion.NewSection("Probes").Body(probes).Opened(true))

	fmt.Println(trim(ui.Render(24, 4, a)))
	// Output:
	//  ▾ Probes
	//    │ ▸ liveness
	//    │ ▾ readiness
	//    │   GET /healthz
}
