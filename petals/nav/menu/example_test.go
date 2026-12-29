// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu_test

import (
	"fmt"
	"image"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// root returns a Root whose theme has motion off, so that a menu is fully
// open in its first frame. No program runs here to draw the frames of a fade.
func root() *bloom.Root {
	return bloom.New(bloom.WithTheme(style.New(style.Derive(style.Colors{}, style.Depth16), style.WithMotion(anim.Off))))
}

// show returns s without its styles, and without the spaces at the ends of
// its lines.
func show(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// The context menu of a page, opened as a right click at the third cell of
// the first line does.
func Example() {
	m := menu.New(
		menu.Item{Label: "Open", Binding: key.New("file.open", "open", "enter")},
		menu.Item{Label: "Show hidden", Kind: menu.Check, On: true},
		menu.Item{Label: "Rename", Status: feedback.ReadOnly, Why: "read-only"},
		menu.Separator(),
		menu.Item{Label: "Delete…", Binding: key.New("file.delete", "delete", "delete"), Danger: true},
	)
	ui := root()
	page := m.Area(bloom.Text("notes.md"))
	ui.Render(40, 8, page)

	m.OpenAt(image.Pt(2, 1))
	fmt.Println(show(ui.Render(40, 8, page)))
	// Output:
	// notes.md
	//   ╭────────────────────────╮
	//   │    Open          enter │
	//   │  ✓ Show hidden         │
	//   │    ◇ Rename  read-only │
	//   │────────────────────────│
	//   │    Delete…      delete │
	//   ╰────────────────────────╯
}

// The menu of a button. Typing "mo" finds Modified in the submenu.
func ExampleModel_Attach() {
	m := menu.New(
		menu.Item{Label: "Refresh"},
		menu.Item{Label: "Sort by", Items: []menu.Item{
			{Label: "Name", Kind: menu.Radio, On: true},
			{Label: "Modified", Kind: menu.Radio},
		}},
	).OnPick(func(msg menu.PickMsg) tea.Cmd {
		fmt.Println("picked", msg.Item.Label)
		return nil
	})
	view := control.NewButton("View").OnPress(m.Toggle)

	ui := root()
	page := bloom.Column(bloom.Auto(bloom.Row(bloom.Auto(m.Attach(view)))), bloom.Fill(nil))
	ui.Render(40, 7, page)
	view.Press()
	for _, k := range []tea.KeyPressMsg{
		{Code: 's', Text: "s"},
		{Code: tea.KeyRight},
		{Code: 'm', Text: "m"},
		{Code: 'o', Text: "o"},
	} {
		ui.Render(40, 7, page)
		ui.Key(k)
	}
	fmt.Println(show(ui.Render(40, 7, page)))
	ui.Key(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Output:
	//  View
	// ╭──────────────╮
	// │  Refresh     │╭─ mo ────────╮
	// │▎ Sort by   ▸ ││  ● Name     │
	// ╰──────────────╯│▎ ○ Modified │
	//                 ╰─────────────╯
	// picked Modified
}

// A menu bar, whose View menu is opened with alt+v. Its letter then picks
// Sidebar.
func ExampleMenuBar() {
	bar := menu.NewMenuBar(
		menu.Item{Label: "File", Items: []menu.Item{
			{Label: "New", Binding: key.New("file.new", "new", "ctrl+n")},
			{Label: "Quit"},
		}},
		menu.Item{Label: "View", Items: []menu.Item{
			{Label: "Sidebar", Kind: menu.Check, On: true, Binding: key.New("view.sidebar", "sidebar", "ctrl+b")},
			{Label: "Status bar", Kind: menu.Check},
		}},
	).End("notes.md")
	bar.Menu().OnPick(func(msg menu.PickMsg) tea.Cmd {
		fmt.Println(msg.Item.Label, msg.Item.On)
		return nil
	})

	ui := root()
	page := bloom.Column(bloom.Auto(bar), bloom.Fill(nil))
	ui.Render(40, 6, page)
	ui.Key(tea.KeyPressMsg{Code: 'v', Mod: tea.ModAlt})
	fmt.Println(show(ui.Render(40, 6, page)))
	ui.Key(tea.KeyPressMsg{Code: 's', Text: "s"})
	// Output:
	// File  View                    notes.md
	//       ╭─────────────────────╮
	//       │▎ ✓ Sidebar   ctrl+b │
	//       │    Status bar       │
	//       ╰─────────────────────╯
	// Sidebar false
}
