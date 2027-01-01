// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/finder"
	"github.com/charmbracelet/x/ansi"
)

func files() []finder.Item {
	return []finder.Item{
		{Text: "README.md", Detail: "2.1 kB"},
		{Text: "layer/stack.go", Detail: "8.8 kB"},
		{Text: "layer/stack_test.go", Detail: "12 kB"},
		{Text: "layout.go", Detail: "31 kB"},
		{Text: "internal/layers/restack.go", Detail: "640 B"},
	}
}

func Example() {
	m := finder.New(files()...).Boxed(true).Title("Find file")
	m.SetQuery("lyrst")
	fmt.Println(trim(bloom.New().Render(50, 7, m)))
	// Output:
	// ╭─ Find file ────────────────────────────────────╮
	// │❯ lyrst                                  ×  3/5 │
	// │▎ layer/stack.go                        8.8 kB  │
	// │  layer/stack_test.go                    12 kB  │
	// │  internal/layers/restack.go             640 B  │
	// │                                                │
	// ╰────────────────────────────────────────────────╯
}

// Under the shell's prompt, a finder is only as tall as its results.
func ExampleModel_Inline() {
	m := finder.New(files()...).Inline(4)
	m.SetQuery("stack")
	fmt.Println(trim(bloom.New().Render(50, 0, m)))
	// Output:
	// ❯ stack                                    ×  3/5
	// ▎ layer/stack.go                          8.8 kB
	//   layer/stack_test.go                      12 kB
	//   internal/layers/restack.go               640 B
}

func ExampleModel_Reverse() {
	m := finder.New(files()...).Reverse(true)
	m.SetQuery("lay")
	fmt.Println(trim(bloom.New().Render(50, 7, m)))
	// Output:
	//   internal/layers/restack.go               640 B
	//   layer/stack_test.go                      12 kB
	//   layer/stack.go                          8.8 kB
	// ▎ layout.go                                31 kB
	// ❯ lay                                      ×  4/5
}

// The newest command that matches comes first, however well others match.
func ExampleModel_KeepOrder() {
	m := finder.New(
		finder.Item{Text: "git log --graph", Detail: "2m"},
		finder.Item{Text: "go test ./...", Detail: "5m"},
		finder.Item{Text: "git push", Detail: "1h"},
	).KeepOrder(true).Placeholder("Search the history")
	m.SetQuery("g t")
	fmt.Println(trim(bloom.New().Render(50, 4, m)))
	// Output:
	// ❯ g t                                      ×  3/3
	// ▎ git log --graph                             2m
	//   go test ./...                               5m
	//   git push                                    1h
}

func ExampleModel_Content() {
	m := finder.New(files()...)
	m.Render(func(r collection.Row) bloom.Child {
		icon := "·"
		if strings.HasSuffix(r.Key, ".md") {
			icon = "¶"
		}
		return bloom.Row(bloom.Fixed(2, bloom.Text(icon).Style(r.Ink.Muted)), bloom.Fill(m.Content(r)))
	})
	fmt.Println(trim(bloom.New().Render(50, 6, m)))
	// Output:
	// ❯ Search                                        5
	// ▎ ¶ README.md                             2.1 kB
	//   · layer/stack.go                        8.8 kB
	//   · layer/stack_test.go                    12 kB
	//   · layout.go                              31 kB
	//   · internal/layers/restack.go             640 B
}

// The items show as they come. A program returns the command from its Init or Update, and
// stops the load when the finder closes early.
func ExampleModel_Load() {
	fsys := os.DirFS(".")
	m := finder.New()
	_ = m.Load(func(ctx context.Context, send func(...finder.Item)) error {
		return fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				send(finder.Item{Text: path})
			}
			return ctx.Err()
		})
	})
	m.Stop()
	fmt.Println(m.Loading())
	// Output: false
}

// trim returns s without styles and without the spaces at the ends of its lines.
func trim(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}
