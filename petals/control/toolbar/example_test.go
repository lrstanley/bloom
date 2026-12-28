// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/control/toolbar"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show prints c as it's drawn in w cells, without its styles.
func show(w int, c bloom.Child) {
	for line := range strings.Lines(ansi.Strip(bloom.Render(w, 0, c))) {
		fmt.Println(strings.TrimRight(line, " \n")) //nolint:forbidigo // the output is what's tested
	}
}

// A group of segments, of which one is on.
func Example() {
	span := toolbar.New(
		toolbar.Item{ID: "day", Label: "Day", Kind: menu.Radio},
		toolbar.Item{ID: "week", Label: "Week", Kind: menu.Radio, On: true},
		toolbar.Item{ID: "month", Label: "Month", Kind: menu.Radio},
	).OnPress(func(msg toolbar.PressMsg) tea.Cmd {
		fmt.Println("showing a", msg.Item.ID)
		return nil
	})
	show(40, span)

	// The user presses enter on the first item.
	span.Focus()
	span.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, nil)
	fmt.Println("week is on:", span.On("week"))
	// Output:
	// ╭─────┬──────┬───────╮
	// │ Day │ Week │ Month │
	// ╰─────┴──────┴───────╯
	// showing a day
	// week is on: false
}

// A split button, whose main action becomes the alternative picked last.
func ExampleModel_Edit() {
	merge := toolbar.New(toolbar.Item{ID: "merge", Label: "Merge", Split: true, Menu: []menu.Item{
		{ID: "squash", Label: "Squash and merge"},
		{ID: "rebase", Label: "Rebase and merge"},
	}})
	show(40, merge)

	picked := menu.Item{ID: "squash", Label: "Squash and merge"} // from a menu.PickMsg
	merge.Edit("merge", func(it *toolbar.Item) { it.Label = picked.Label })
	show(40, merge)
	// Output:
	// ╭───────┬───╮
	// │ Merge │ ▾ │
	// ╰───────┴───╯
	// ╭──────────────────┬───╮
	// │ Squash and merge │ ▾ │
	// ╰──────────────────┴───╯
}

// The items that don't fit are in the menu that the » opens.
func ExampleModel_Look() {
	tools := toolbar.New(
		toolbar.Item{Icon: "B", Label: "Bold", Kind: menu.Check},
		toolbar.Item{Icon: "I", Label: "Italic", Kind: menu.Check},
		toolbar.Item{Icon: "U", Label: "Underline", Kind: menu.Check},
		toolbar.Separator(),
		toolbar.Item{Icon: "⌘", Label: "Insert link"},
	).Look(toolbar.Icons)
	show(20, tools)
	show(14, tools)
	// Output:
	//  B  I  U  │  ⌘
	//  B  I  │  »
}
