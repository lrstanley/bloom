// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tree_test

import (
	"errors"
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/tree"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without styles, and trims the spaces at the end of each line.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// Items with children are branches. An item can have an icon in a tone, a
// detail after its text, and a hint at the right edge. Guides show which
// parent each row hangs from.
func Example() {
	files := tree.New(tree.Items{
		{Key: "app", Text: "app/", Children: tree.Items{
			{Key: "app/main.go", Text: "main.go", Hint: "2.1K"},
			{Key: "app/store", Text: "store/", Detail: "(1)", Children: tree.Items{
				{Key: "app/store/sqlite.go", Text: "sqlite.go", Hint: "8.4K"},
			}},
			{Key: "app/web", Text: "web/", Children: tree.Items{{Key: "app/web/index.html", Text: "index.html"}}},
		}},
		{Key: "go.mod", Text: "go.mod", Icon: "◆", Tone: style.Info},
	})
	files.SetExpanded("app", true).SetExpanded("app/store", true)
	fmt.Println(show(files, 36, 6))
	// Output:
	// ▎ ▾ app/
	//   ├── main.go                 2.1K
	//   ├─▾ store/  (1)
	//   │ └── sqlite.go             8.4K
	//   └─▸ web/
	//     ◆ go.mod
}

// The guides come in four styles. This draws lines with a rounded last
// corner, then arrows only, then the indent alone. The fourth, the default,
// is square lines.
func ExampleStylesFor() {
	items := tree.Items{
		{Key: "eu", Text: "eu-west", Children: tree.Items{{Key: "api-1", Text: "api-1"}, {Key: "api-2", Text: "api-2"}}},
		{Key: "us", Text: "us-east", Children: tree.Items{{Key: "api-3", Text: "api-3"}}},
	}
	sc := style.Default().Scope
	for _, g := range []tree.Guides{tree.Rounded, tree.ArrowsOnly, tree.IndentOnly} {
		t := tree.New(items).Styles(tree.StylesFor(sc, g, tree.Arrow, tree.Compact))
		t.SetExpanded("eu", true)
		fmt.Println(show(t, 20, 4))
	}
	// Output:
	// › ▾ eu-west
	//   ├── api-1
	//   ╰── api-2
	//   ▸ us-east
	// › ▾ eu-west
	//       api-1
	//       api-2
	//   ▸ us-east
	// › eu-west
	//     api-1
	//     api-2
	//   us-east
}

// The children of a Lazy branch are read once it's expanded. OnLoad asks for
// them, and the branch shows that they're loading until Loaded says they
// were read, or why they couldn't be. After a failure, r tries again.
func ExampleModel_OnLoad() {
	src := tree.Items{{Key: "vendor", Text: "vendor/", Lazy: true}, {Key: "go.mod", Text: "go.mod"}}
	var asked string
	files := tree.New(src).OnLoad(func(e tree.Event) tea.Cmd {
		asked = e.Key // a command would read the directory here
		return nil
	})
	files.Collection().Expand() // as right does
	fmt.Println("asked for", asked)
	fmt.Println(show(files, 30, 2))

	files.Loaded("vendor", errors.New("permission denied"))
	fmt.Println(show(files, 44, 2))

	src[0].Children = tree.Items{{Key: "vendor/x", Text: "x.go"}}
	files.SetSource(src).Loaded("vendor", nil).SetExpanded("vendor", true)
	fmt.Println(show(files, 30, 3))
	// Output:
	// asked for vendor
	// ▎ ⠴ vendor/  loading…
	//     go.mod
	// ▎ ✗ vendor/  permission denied  r retry
	//     go.mod
	// ▎ ▾ vendor/
	//   └── x.go
	//     go.mod
}

// A filter shows the items whose text matches, with their ancestors expanded
// to show them. Clearing it puts back what was expanded.
func ExampleModel_Filter() {
	files := tree.New(tree.Items{
		{Key: "api", Text: "api/", Children: tree.Items{
			{Key: "api/gen.go", Text: "gen.go"},
			{Key: "api/handlers", Text: "handlers/", Children: tree.Items{
				{Key: "api/handlers/generate.go", Text: "generate.go"},
				{Key: "api/handlers/user.go", Text: "user.go"},
			}},
		}},
		{Key: "docs", Text: "docs/", Children: tree.Items{{Key: "docs/gen-notes.md", Text: "gen-notes.md"}}},
	}).Filter("gen")
	fmt.Println(show(files, 32, 7))
	// Output:
	// / gen                  3 matches
	//   ▾ api/
	// ▎ ├── gen.go
	//   └─▾ handlers/
	//     └── generate.go
	//   ▾ docs/
	//   └── gen-notes.md
}
