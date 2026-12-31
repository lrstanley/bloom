// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/cards"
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

// A card has a title, a line about the item, and badges. The one under the
// cursor shows what can be done with it.
func Example() {
	services := cards.New(cards.Items{
		{Title: "api-gateway", Meta: "eu-west · 3 pods", Badges: []cards.Badge{{Text: "● running", Tone: style.Success}}},
		{Title: "auth", Meta: "eu-west · 2 pods", Badges: []cards.Badge{{Text: "▲ degraded", Tone: style.Warning}}},
		{Title: "api-mock", Disabled: true, Reason: "read-only"},
	}).Actions(cards.Action{
		Key: key.New("app.edit", "edit", "e"),
		Run: func(e cards.Event) tea.Cmd { fmt.Println("edit", e.Key); return nil },
	})
	services.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight}, nil)
	services.HandleKey(tea.KeyPressMsg{Code: 'e', Text: "e"}, nil)
	fmt.Println(show(services, 53, 12))
	// Output:
	// edit auth
	// ╭───────────────────────╮ ┏━━━━━━━━━━━━━━━━━━━━━━━━┓
	// │ api-gateway           │ ┃ auth                   ┃
	// │ eu-west · 3 pods      │ ┃ eu-west · 2 pods       ┃
	// │ ● running             │ ┃ ▲ degraded             ┃
	// │                       │ ┃ enter open  e edit     ┃
	// ╰───────────────────────╯ ┗━━━━━━━━━━━━━━━━━━━━━━━━┛
	// ╭───────────────────────╮
	// │ api-mock              │
	// │ ⊘ read-only           │
	// │                       │
	// ╰───────────────────────╯
}

// Cards can keep one width. The rest of the line is left free.
func ExampleModel_CardWidth() {
	m := cards.New(cards.Items{{Title: "one"}, {Title: "two"}, {Title: "three"}}).
		CardWidth(9, 9)
	fmt.Println(show(m, 34, 3))
	// Output:
	// ┏━━━━━━━┓ ╭───────╮ ╭───────╮
	// ┃ one   ┃ │ two   │ │ three │
	// ┗━━━━━━━┛ ╰───────╯ ╰───────╯
}

// Compact cards have only a title and badges, on one line.
func ExampleModel_Look() {
	type issue struct{ id, title string }
	issues := []issue{{"#12", "Fix the login"}, {"#15", "Faster search"}}
	m := cards.New(cards.Of(issues, func(i issue) cards.Item {
		return cards.Item{Key: i.id, Title: i.title, Meta: "not shown", Badges: []cards.Badge{{Text: i.id}}}
	})).Look(cards.Compact).CardWidth(0, 0)
	fmt.Println(show(m, 27, 6))
	// Output:
	// ┏━━━━━━━━━━━━━━━━━━━━━━━━┓
	// ┃ Fix the login      #12 ┃
	// ┗━━━━━━━━━━━━━━━━━━━━━━━━┛
	// ╭────────────────────────╮
	// │ Faster search      #15 │
	// ╰────────────────────────╯
}

// Render lets the program draw what's in each card. These have the default
// content inside them, over a bar.
func ExampleModel_Render() {
	disks := cards.New(cards.Items{{Title: "/", Meta: "ssd"}, {Title: "/home", Meta: "ssd"}}).CardWidth(16, 0)
	used := []int{4, 9}
	disks.Render(func(c cards.Card) bloom.Child {
		bar := strings.Repeat("━", used[c.Index])
		return bloom.Column(bloom.Auto(disks.Content(c)), bloom.Fixed(1, bloom.Text(bar).Style(c.Ink.Text)))
	})
	fmt.Println(show(disks, 35, 5))
	// Output:
	// ┏━━━━━━━━━━━━━━┓ ╭───────────────╮
	// ┃ /            ┃ │ /home         │
	// ┃ ssd          ┃ │ ssd           │
	// ┃ ━━━━         ┃ │ ━━━━━━━━━     │
	// ┗━━━━━━━━━━━━━━┛ ╰───────────────╯
}
