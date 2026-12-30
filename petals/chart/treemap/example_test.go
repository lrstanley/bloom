// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/chart/treemap"
	"github.com/charmbracelet/x/ansi"
)

var project = treemap.Item{Text: "app", Children: []treemap.Item{
	{Text: "assets", Children: []treemap.Item{
		{Text: "intro.mp4", Value: 48},
		{Text: "logo.png", Value: 12},
	}},
	{Text: "src", Children: []treemap.Item{
		{Text: "main.go", Value: 9},
		{Text: "view.go", Value: 16},
	}},
	{Text: "go.sum", Value: 10},
}}

func Example() {
	sizes := treemap.New(project).Format(func(v float64) string { return fmt.Sprintf("%.0f MB", v) })
	fmt.Println(trim(bloom.New().Render(56, 12, sizes)))
	// Output:
	// ╭─ app  95 MB ─────────────────────────────────────────╮
	// ┝ assets 60 MB ━━━━━━━━━━━━━━━━━━━━┳ src 25 MB ━━┳━━━━━┥
	// ┢━━━━━━━━━━━━━━━━━━━━━━━━━━━┱──────╂─────────────┨     │
	// ┃                           ┃      ┃             ┃     │
	// ┃                           ┃      ┃   view.go   ┃     │
	// ┃                           ┃      ┃    16 MB    ┃go.s…│
	// ┃         intro.mp4         ┃logo.…┃             ┃10 MB│
	// ┃           48 MB           ┃12 MB ┃             ┃     │
	// ┃                           ┃      ┠─────────────┨     │
	// ┃                           ┃      ┃   main.go   ┃     │
	// ┃                           ┃      ┃    9 MB     ┃     │
	// ┗━━━━━━━━━━━━━━━━━━━━━━━━━━━┹──────┸─────────────┸─────╯
}

func ExampleModel_Zoom() {
	sizes := treemap.New(project).Look(treemap.Boxes)
	sizes.Zoom("src")
	fmt.Println(sizes.Zoomed())
	fmt.Println(trim(bloom.New().Render(40, 7, sizes)))
	// Output:
	// [src]
	//  ‹ src  25
	// ╭ view.go ───────────────╮╭ main.go ───╮
	// │                        ││            │
	// │           16           ││     9      │
	// │                        ││            │
	// │                        ││            │
	// ╰────────────────────────╯╰────────────╯
}

func ExampleModel_Label() {
	files := treemap.New(project).Levels(1).Title(false).Label(func(t treemap.Tile, _, _ int) string {
		return fmt.Sprintf("%s\n%.0f%%", t.Item.Text, 100*t.Value/95)
	})
	fmt.Println(trim(bloom.New().Render(40, 8, files)))
	// Output:
	// ╭────────────────────────┬─────────┬───╮
	// │                        │         │   │
	// │                        │         │   │
	// │         assets         │   src   │go.│
	// │         63%            │   26%   │11%│
	// │                        │         │   │
	// │                        │         │   │
	// ╰────────────────────────┴─────────┴───╯
}

func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
