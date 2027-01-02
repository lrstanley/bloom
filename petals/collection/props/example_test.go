// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection/props"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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

type config struct {
	TabSize int
	Spaces  bool
	Shell   string
}

func settings(c *config) []props.Item {
	return []props.Item{
		props.Category("Editor",
			props.Setting("editor.tab-size", "Tab size", input.NewNumber().Min(1).Max(8)).
				Bind(&c.TabSize).Default(4).Help("How many columns a tab takes."),
			props.Setting("editor.spaces", "Insert spaces", control.NewSwitch("")).
				Bind(&c.Spaces).Default(true).Help("Insert spaces when tab is pressed."),
		),
		props.Category("Terminal",
			props.Setting("terminal.shell", "Shell", input.NewText()).
				Bind(&c.Shell).Default("/bin/sh").Help("The program that a new terminal runs."),
		),
	}
}

// A setting that isn't the default has a mark, and a button that resets it. What the one
// under the cursor is for shows at the bottom.
func Example() {
	c := config{TabSize: 2, Spaces: true, Shell: "/bin/sh"}
	fmt.Println(show(props.New(settings(&c)...), 64, 11))
	// Output:
	//  / search settings                                ● 1 modified
	//  ▾ Editor  1 modified
	// ▎● Tab size        −  2  +                           ↺ 4
	//    Insert spaces  ━━━●
	//
	//  ▾ Terminal
	//    Shell           /bin/sh
	//
	// ────────────────────────────────────────────────────────────────
	//  Tab size editor.tab-size                             default 4
	//  How many columns a tab takes.
}

// With Detailed, each setting has its description under it. Here the categories are in
// tabs.
func ExampleModel_Look() {
	c := config{TabSize: 2, Spaces: true, Shell: "/bin/sh"}
	m := props.New(settings(&c)...).Arrange(props.Tabbed).Look(props.Detailed).Searchable(false)
	fmt.Println(show(m, 52, 8))
	// Output:
	// ● 1 modified
	//  Editor 1  Terminal
	// ━━━━━━━━━━──────────────────────────────────────────
	// ▎● Tab size  ↺ 4                         −  2  +
	// ▎  How many columns a tab takes.
	//
	//    Insert spaces                             ━━━●
	//    Insert spaces when tab is pressed.
}

// With the labels at the right and the controls at the left, they meet in the middle.
func ExampleModel_Align() {
	c := config{TabSize: 4, Spaces: true, Shell: "/bin/sh"}
	m := props.New(settings(&c)...).Look(props.Grid).Align(lipgloss.Right, lipgloss.Left).Searchable(false).Footer(false)
	fmt.Println(show(m, 52, 6))
	// Output:
	// 3 settings
	//  ▾ Editor
	// ▎       Tab size │ − 4 +
	//    Insert spaces │ ━━━●
	//  ▾ Terminal
	//            Shell │ /bin/sh
}

// A reset gives a setting its default, and says to take its key out of the file. That isn't
// the same as changing it to the default.
func ExampleModel_Reset() {
	c := config{TabSize: 2, Spaces: true, Shell: "/bin/sh"}
	file := map[string]any{"editor.tab-size": 2, "terminal.shell": "/bin/sh"}
	m := props.New(settings(&c)...).
		IsSet(func(key string) bool { _, ok := file[key]; return ok }).
		OnChange(func(msg props.ChangeMsg) tea.Cmd {
			for _, c := range msg.Changes {
				if c.Unset {
					delete(file, c.Key)
				} else {
					file[c.Key] = c.Value
				}
			}
			return nil
		})
	fmt.Println(m.Modified())
	m.Reset("editor.tab-size")
	fmt.Println(c.TabSize, file)
	m.Undo()
	fmt.Println(c.TabSize, file)
	// Output:
	// [editor.tab-size terminal.shell]
	// 4 map[terminal.shell:/bin/sh]
	// 2 map[editor.tab-size:2 terminal.shell:/bin/sh]
}

// A pointer in a config struct is nil while the setting isn't set.
func ExampleRow_Bind() {
	var size *int
	m := props.New(props.Setting("font-size", "Font size", input.NewNumber()).Bind(&size).Default(12))
	fmt.Println(m.Value("font-size"), size == nil)
	m.Step(2)
	fmt.Println(m.Value("font-size"), *size)
	m.Reset("font-size")
	fmt.Println(m.Value("font-size"), size == nil)
	// Output:
	// 12 true
	// 14 14
	// 12 true
}
