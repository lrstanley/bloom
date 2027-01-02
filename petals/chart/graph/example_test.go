// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/graph"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// The examples have no colors.
var noColor = bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.DepthNone)))

func show(w, h int, c bloom.Child) string {
	lines := strings.Split(ansi.Strip(bloom.New(noColor).Render(w, h, c)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

var (
	jobs = []graph.Node{
		{Text: "checkout", Detail: "3s", Status: graph.OK},
		{Text: "lint", Detail: "12s", Status: graph.OK},
		{Text: "unit", Detail: "21s", Status: graph.OK, Group: "tests"},
		{Text: "race", Detail: "34s", Status: graph.Running, Group: "tests"},
		{Text: "deploy", Status: graph.Queued},
	}
	needs = []graph.Edge{
		{From: "checkout", To: "lint"},
		{From: "checkout", To: "unit"},
		{From: "checkout", To: "race"},
		{From: "lint", To: "deploy"},
		{From: "tests", To: "deploy"},
	}
)

func Example() {
	fmt.Println(show(76, 17, graph.New(jobs, needs)))
	// Output:
	//                               ╭────────╮
	//                            ╭─▸│ ✓ lint │──────────╮
	//                            │  │ 12s    │          │
	//                            │  ╰────────╯          │  ╭──────────╮
	//            ╭────────────╮  │                      ├─▸│ ○ deploy │
	//            │ ✓ checkout │──┤  ╭─ ▾ tests ──────╮  │  ╰──────────╯
	//            │ 3s         │  │  │    ╭────────╮  │  │
	//            ╰────────────╯  │  │ ╭─▸│ ✓ unit │  │──╯
	//                            │  │ │  │ 21s    │  │
	//                            ╰────┤  ╰────────╯  │
	//                               │ │              │
	//                               │ │  ╭────────╮  │
	//                               │ ╰─▸│ ● race │  │
	//                               │    │ 34s    │  │
	//                               │    ╰────────╯  │
	//                               ╰────────────────╯
}

// A folded group is a single node, and the selected one has its edges lit.
func ExampleModel_SetFolded() {
	m := graph.New(jobs, needs).SetGroups(graph.Group{Key: "tests", Detail: "2 jobs"}).SetFolded("tests", true)
	m.SetCursor("unit") // which is in the group
	fmt.Println(show(76, 9, m))
	// Output:
	//                               ╭───────────────╮
	//                            ╭─▸│ ✓ lint        │──╮
	//                            │  │ 12s           │  │  ╭──────────╮
	//            ╭────────────╮  │  ╰───────────────╯  ┏━▸│ ○ deploy │
	//            │ ✓ checkout │━━┓                     ┃  ╰──────────╯
	//            │ 3s         │  ┃  ┏┅┅┅┅┅┅┅┅┅┅┅┅┅┅┅┓  ┃
	//            ╰────────────╯  ┗━▸┇ ▸ ● tests  +2 ┇━━┛
	//                               ┇ 2 jobs        ┇
	//                               ┗┅┅┅┅┅┅┅┅┅┅┅┅┅┅┅┛
}

func ExampleModel_Look() {
	fmt.Println(show(76, 8, graph.New(jobs, needs).Look(graph.Compact)))
	// Output:
	//                             ╭─▸ ✓ lint ──────────╮
	//                             │                    │
	//                ✓ checkout ──┤  ╭─ ▾ tests ────╮  ├─▸ ○ deploy
	//                             │  │ ╭─▸ ✓ unit   │  │
	//                             ╰────┤            │──╯
	//                                │ ╰─▸ ● race   │
	//                                ╰──────────────╯
}

func ExampleModel_Flow() {
	fmt.Println(show(44, 13, graph.New(jobs, needs).Flow(graph.Down).Look(graph.Compact)))
	// Output:
	//              ✓ checkout
	//                   │
	//         ╭─────────┴────────╮
	//         ▾                  │
	//      ✓ lint    ╭─ ▾ tests ─│───────────╮
	//         │      │      ╭────┴─────╮     │
	//         │      │      ▾          ▾     │
	//         │      │   ✓ unit     ● race   │
	//         │      ╰───────────────────────╯
	//         │                  │
	//         ╰────────┬─────────╯
	//                  ▾
	//              ○ deploy
}

// Services that call each other have no direction.
func ExampleModel_Flow_free() {
	m := graph.New(
		[]graph.Node{{Text: "web"}, {Text: "api"}, {Text: "auth"}, {Text: "users"}, {Text: "redis"}},
		[]graph.Edge{
			{From: "web", To: "api"},
			{From: "api", To: "auth"},
			{From: "api", To: "users"},
			{From: "auth", To: "users"},
			{From: "auth", To: "redis"},
		},
	).Flow(graph.Free).Look(graph.Compact)
	fmt.Println(show(60, 14, m))
	// Output:
	//                                          redis
	//                                             ⠂
	//                                             ⢈
	//                                              ⠄
	//                                              ⠐
	//                                        ⡀⢀ ⡀ auth
	//            web ⠄⠠ ⠄⠠ ⠄⠠ api ⠐ ⠂⠐ ⠂⠈ ⠁⠈      ⠠
	//                            ⠁⠠              ⠂
	//                               ⠁⠠        ⢀ ⠁
	//                                  ⠁⠠    ⠄
	//                                    users
}

func ExampleModel_OnActivate() {
	m := graph.New(jobs, needs).OnActivate(func(e graph.ActivateMsg) tea.Cmd {
		fmt.Println("open", e.Text, e.Status)
		return nil
	})
	m.Focus()
	m.SetCursor("race")
	m.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Output:
	// open race running
}
