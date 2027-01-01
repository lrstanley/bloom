// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/board"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without styles, and trims the spaces at the end of each line.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

var (
	api = board.Label{Text: "api", Tone: style.Info}
	bug = board.Label{Text: "bug", Tone: style.Danger}
)

// Shift and an arrow move the card under the cursor. The program is told where it went.
func Example() {
	tasks := board.New(
		board.Column{Key: "todo", Title: "Backlog"},
		board.Column{Key: "doing", Title: "In progress", Limit: 1},
	).SetItems(
		board.Item{Key: "T-1", Column: "todo", Title: "Rate limit the API", Labels: []board.Label{api}, Assignee: "Mia Kern"},
		board.Item{Key: "T-2", Column: "todo", Title: "Write a guide"},
		board.Item{Key: "T-3", Column: "doing", Title: "Fix the login", Labels: []board.Label{bug, api}, Assignee: "Jo Park"},
	).OnDrop(func(msg board.DropMsg) tea.Cmd {
		fmt.Printf("%s: %s -> %s, before %s\n", msg.Key, msg.FromColumn, msg.Column, msg.Before)
		return nil
	})
	tasks.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}, nil)
	fmt.Println(show(tasks, 54, 10))
	// Output:
	// T-1: todo -> doing, before T-3
	//  Backlog · 1            ▾   In progress · 2/1 ▲    ▾
	// ╭────────────────────────╮ ┏━━━━━━━━━━━━━━━━━━━━━━━━┓
	// │ Write a guide          │ ┃ Rate limit the API     ┃
	// │                        │ ┃ ◆ api             (MK) ┃
	// ╰────────────────────────╯ ┗━━━━━━━━━━━━━━━━━━━━━━━━┛
	//                            ╭────────────────────────╮
	//                            │ Fix the login          │
	//                            │ ◆ bug ◆ api       (JP) │
	//                            ╰────────────────────────╯
}

// A lane goes across all columns. A folded one shows only its heading, and a collapsed
// column is a narrow spine.
func ExampleModel_SetLanes() {
	tasks := board.New(board.Column{Title: "To do"}, board.Column{Title: "Doing"}, board.Column{Title: "Done"}).
		SetLanes(board.Lane{Title: "Platform"}, board.Lane{Title: "Docs"}).
		SetItems(
			board.Item{Title: "Rate limit the API", Column: "To do", Lane: "Platform", Labels: []board.Label{api}},
			board.Item{Title: "Fix the login", Column: "Doing", Lane: "Platform", Assignee: "Jo Park"},
			board.Item{Title: "Write a guide", Column: "Doing", Lane: "Docs"},
			board.Item{Title: "Renew certificates", Column: "Done", Lane: "Platform"},
		).
		SetCollapsed("Done", true).
		SetFolded("Docs", true)
	fmt.Println(show(tasks, 60, 10))
	// Output:
	// To do · 1              ▾   Doing · 2              ▾   ▸ 1
	// ▾ Platform  3
	// ┏━━━━━━━━━━━━━━━━━━━━━━━━┓ ╭────────────────────────╮   D
	// ┃ Rate limit the API     ┃ │ Fix the login          │   O
	// ┃ ◆ api                  ┃ │                   (JP) │   N
	// ┗━━━━━━━━━━━━━━━━━━━━━━━━┛ ╰────────────────────────╯   E
	// ▸ Docs  1
}

// Compact cards have one line each.
func ExampleModel_Look() {
	tasks := board.New(board.Column{Title: "To do"}, board.Column{Title: "Done"}).SetItems(
		board.Item{Title: "Fix the login", Column: "To do", Labels: []board.Label{bug}, Assignee: "Jo Park"},
		board.Item{Title: "Faster search", Column: "To do"},
	).Look(board.Compact)
	fmt.Println(show(tasks, 64, 4))
	// Output:
	// To do · 2                   ▾   Done · 0                    ▾
	// ▎Fix the login      ◆ bug (JP)   no cards
	//  Faster search
}

// Render lets the program draw what's in each card. These have the default content inside
// them, over a bar.
func ExampleModel_Render() {
	progress := map[string]int{"Fix the login": 12, "Faster search": 5}
	tasks := board.New(board.Column{Title: "Doing"}).SetItems(
		board.Item{Title: "Fix the login", Column: "Doing"},
		board.Item{Title: "Faster search", Column: "Doing"},
	)
	tasks.Render(func(c board.Card) bloom.Child {
		bar := strings.Repeat("━", progress[c.Key])
		return bloom.Column(bloom.Auto(tasks.Content(c)), bloom.Fixed(1, bloom.Text(bar).Style(c.Ink.Text)))
	})
	fmt.Println(show(tasks, 28, 10))
	// Output:
	// Doing · 2               ▾
	// ┏━━━━━━━━━━━━━━━━━━━━━━━━━┓
	// ┃ Fix the login           ┃
	// ┃ ━━━━━━━━━━━━            ┃
	// ┗━━━━━━━━━━━━━━━━━━━━━━━━━┛
	// ╭─────────────────────────╮
	// │ Faster search           │
	// │ ━━━━━                   │
	// ╰─────────────────────────╯
}
