// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/markdown"
	"github.com/charmbracelet/x/ansi"
)

// show prints c without its colors.
func show(w, h int, c bloom.Child) {
	for line := range strings.SplitSeq(ansi.Strip(bloom.Render(w, h, c)), "\n") {
		fmt.Println("|" + strings.TrimRight(line, " ")) //nolint:forbidigo // It's the example's output.
	}
}

const readme = `# Orchard

Deploys *services* from one file.

## Install

- Get the [package](https://example.com)
- Run it

## Use

> Start small.
`

func Example() {
	show(36, 0, markdown.New(readme).HideScrollbar(true))
	// Output:
	// |Orchard
	// |━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
	// |
	// |Deploys services from one file.
	// |
	// |## Install
	// |
	// |• Get the package
	// |• Run it
	// |
	// |## Use
	// |
	// |▎ Start small.
}

// The contents are a widget of their own, which can go anywhere. Here they're right of the
// text, in a box of the program's.
func ExampleView_Contents() {
	doc := markdown.New(readme)
	contents := doc.Contents().Title("On this page").Levels(2, 6).Boxed(true)
	doc.GoTo("use")

	show(60, 7, bloom.Row(
		bloom.Fill(doc),
		bloom.Fixed(20, contents),
	).Gap(1))
	// Output:
	// |                                        ╭─ On this page ───╮
	// |• Get the package                       │  Install         │
	// |• Run it                                │▎ Use             │
	// |                                      ┃ │                  │
	// |## Use                                ┃ │                  │
	// |                                      ┃ │                  │
	// |▎ Start small.                        ┃ ╰──────────────────╯
}

// A program can also draw the contents itself.
func ExampleView_Section() {
	doc := markdown.New(readme)
	doc.GoTo("install")

	at, _ := doc.Section()
	for _, h := range doc.Headings() {
		mark := " "
		if h.ID == at.ID {
			mark = ">"
		}
		fmt.Println(mark, strings.Repeat("  ", h.Level-1)+h.Text)
	}
	// Output:
	//   Orchard
	// >   Install
	//     Use
}

// The section that's being read and those around it, as breadcrumbs.
func ExampleView_Path() {
	doc := markdown.New("# Manual\n\n## Install\n\n### From source\n\n## Use\n\n### Deploy")
	for _, id := range []string{"from-source", "deploy"} {
		doc.GoTo(id)
		var names []string
		for _, h := range doc.Path() {
			names = append(names, h.Text)
		}
		fmt.Println(strings.Join(names, " › "))
	}
	// Output:
	// Manual › Install › From source
	// Manual › Use › Deploy
}

// The name of the section that's being read, on the border.
func ExampleView_TitleFunc() {
	doc := markdown.New(readme).Boxed(true)
	doc.TitleFunc(func() string {
		at, _ := doc.Section()
		return at.Text
	})

	show(36, 5, doc)
	doc.ScrollToEnd()
	show(36, 5, doc)
	// Output:
	// |╭─ Orchard ─────────────────── 0% ─╮
	// |│ Orchard                          ┃
	// |│ ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━ │
	// |│                                  │
	// |╰──────────────────────────────────╯
	// |╭─ Use ───────────────────── 100% ─╮
	// |│ ## Use                           │
	// |│                                  │
	// |│ ▎ Start small.                   ┃
	// |╰──────────────────────────────────╯
}

func ExampleView_Render() {
	doc := markdown.New("The load:\n\n```bars\n3 5 2\n```").HideScrollbar(true).
		Render(func(b markdown.Block) bloom.Child {
			if b.Lang != "bars" {
				return nil // the view draws it
			}
			var rows []bloom.Child
			for n := range strings.FieldsSeq(b.Text) {
				rows = append(rows, bloom.Text(strings.Repeat("█", int(n[0]-'0'))))
			}
			return bloom.Column(rows...)
		})
	show(20, 0, doc)
	// Output:
	// |The load:
	// |
	// |███
	// |█████
	// |██
}
