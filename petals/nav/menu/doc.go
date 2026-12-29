// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package menu is a menu of actions: the context menu of an area, the dropdown
// menu of a button, and those of a menu bar. It floats over the screen, and its
// submenus open to its side.
//
//	m.menu = menu.New(
//		menu.Item{Label: "Open", Binding: m.keys.Open, Run: m.open},
//		menu.Item{Label: "Sort by", Items: []menu.Item{
//			{Label: "Name", Kind: menu.Radio, On: true},
//			{Label: "Modified", Kind: menu.Radio},
//		}},
//		menu.Separator(),
//		menu.Item{Label: "Rename", Status: feedback.ReadOnly, Why: "read-only"},
//		menu.Item{Label: "Delete…", Binding: m.keys.Delete, Danger: true, Run: m.remove},
//	)
//
//	    Open               enter
//	    Open in new tab   ctrl+t
//	    Copy path              y
//	▎   Sort by                ▸ ▏  ● Name
//	─────────────────────────────▏▎ ○ Modified
//	    ◇ Rename  read-only   f2 ▏  ○ Size
//	  ✓ Show hidden              ▏───────────────
//	─────────────────────────────▏    Descending
//	    Delete…           delete
//
// # Opening it
//
// As a context menu, the menu opens on a right click in its [Model.Area], or
// with the menu key:
//
//	m.menu.KeyRect(m.files.Collection().CursorRect)
//	...
//	return m.menu.Area(m.files)
//
// It opens at the pointer, or to the left of it or above it near an edge of
// the screen. The menu key opens it below what [Model.KeyRect] returns, here
// the row under the list's cursor. [Model.ItemsFunc] makes the items as it
// opens. A right click on a row of a list, tree or table moves the cursor there
// first, so the items can always be those for the row under the cursor.
//
// As the menu of a button, it goes below what it's attached to, and the
// button toggles it:
//
//	m.more = control.NewButton("More ▾").OnPress(m.menu.Toggle)
//	...
//	return m.menu.Attach(m.more)
//
// The first item is highlighted then. To start on another, such as the choice
// in effect, call [Model.Highlight] after [Model.Open].
//
// To open it anywhere else, attach it to what it opens over, and call
// [Model.OpenAt]. One menu can then serve several places, each with items of
// its own. For example, a table says where its menu goes:
//
//	m.table.OnContext(func(msg table.ContextMsg[file]) tea.Cmd {
//		return m.menu.SetItems(m.actions(msg.Row)...).OpenAt(image.Pt(msg.X, msg.Y))
//	})
//	...
//	return m.menu.Attach(m.table)
//
// Pass the menu every message, with the frame on screen. Without that, the
// pointer opens a submenu only by clicking its item:
//
//	cmd, _ := m.menu.Update(msg, m.ui.Frame())
//
// # Items
//
// An [Item] runs its Run function when it's picked.
// Without one, the menu runs [Model.OnPick] or sends a [PickMsg]. Items can
// have an icon, a shortcut, a submenu, and the danger tone.
//
// Picking a [Check] item switches it, and picking a [Radio] item switches it
// on and those next to it off. The menu keeps the new states, unless
// ItemsFunc gives them. With [Model.StayOpen], it also stays open for the
// next.
//
// An item whose [feedback.Status] keeps it from running is dimmed, with the
// reason beside it. The highlight can rest on it, but it can't be picked.
//
// When the menu closes, it sends an [overlay.ClosedMsg] with its ID. Only
// [Model.SetItems] without items closes it silently.
//
// # Looks
//
// [Model.Look] marks the highlighted item with a [Bar], a solid fill
// ([Inverted]) or an [Arrow]. A menu is [Borderless], set apart by its shade,
// unless [Model.Frame] makes it [Bordered] or the terminal can't show the
// shade. A submenu touches the menu it opened from, with a thin line between
// them. SubGap in the [Styles] moves them apart. [Model.Density] sets the space
// around the items: [Normal], [Compact], or [Spacious] with room inside the
// edges too. A [Heading] before the other items is the title of the menu, such
// as the name of the file it's for. The columns for marks and icons are there
// only if an item needs them. For anything else, change the Styles.
//
// # Mouse
//
// The highlight follows the pointer. A submenu opens once the pointer rests
// on its item, and stays open while the pointer crosses other items on its
// way there. A click picks an item. The wheel and the scrollbar scroll a menu
// too tall for the screen. A click outside the menu closes it, and still
// reaches what it was on.
//
// # Keys
//
// The menu's bindings, in [DefaultKeyMap], by ID:
//
//	menu.open       menu, shift+f10  open the menu of an area, or close it
//	menu.down       down, ctrl+n     next item
//	menu.up         up, ctrl+p       item before
//	menu.page-down  pgdown           a page of items on
//	menu.page-up    pgup             a page of items back
//	menu.home       home             first item
//	menu.end        end              last item
//	menu.pick       enter, space     pick the item, or open its submenu
//	menu.submenu    right            open the item's submenu
//	menu.back       left             close the submenu
//	menu.close      esc              close the submenu, or the menu
//
// Typing finds an item by its first letters. "mo" goes to Modified, and one
// letter typed again goes to the next item that starts with it. The open menu
// takes keys first, wherever the focus is. An item's shortcut picks it too,
// unless that key types text.
//
// With [Model.Mnemonics], one letter of each label is underlined, and typing it
// picks the item. Typing then doesn't find items.
//
// The menu doesn't take the focus. With [Model.FocusFrom], it closes when the
// focus moves, and the menu key works only for the area that has the focus.
//
// # The menu bar
//
// A [MenuBar] is a row of titles across the top of a program, each with a menu.
// The titles are items, and their Items are the menus:
//
//	m.bar = menu.NewMenuBar(
//		menu.Item{Label: "File", Items: []menu.Item{
//			{Label: "New", Binding: m.keys.New, Run: m.create},
//			{Label: "Quit", Binding: m.keys.Quit, Run: m.quit},
//		}},
//		menu.Item{Label: "View", Items: []menu.Item{
//			{Label: "Sidebar", Kind: menu.Check, On: true},
//			{Label: "Layout", Items: []menu.Item{{Label: "Split right"}, {Label: "Split down"}}},
//		}},
//	)
//
//	 File  Edit [View] Help                             notes.md
//	            ▎ ✓ Sidebar    ctrl+b
//	              ✓ Status bar
//	                Layout          ▸
//	            ─────────────────────
//	              ○ Compact
//	              ● Comfortable
//
// Lay it out as a row of a column, and pass it every message, with the frame on
// screen:
//
//	return bloom.Column(bloom.Auto(m.bar), bloom.Fill(body))
//	...
//	cmd, _ := m.bar.Update(msg, m.ui.Frame())
//
// The bar keeps which items are on. If the program changes that too, or items
// depend on its state, make them with [MenuBar.ItemsFunc]. With
// [MenuBar.Shortcuts], the bar binds the shortcuts of its items, so that the
// program doesn't have to.
//
// Each title and item has an underlined letter, by default the first of its
// label that no other has. [Item.Mnemonic] sets it. Alt with the letter of a
// title opens its menu from anywhere but a modal dialog, and in a menu the
// letter alone picks an item. That comes before the keys of a text input, where
// alt+f otherwise moves by a word. The Binding of a title replaces its key.
//
// A click on a title opens its menu, and while one is open, moving onto another
// title switches to it. Titles that don't fit are in the menu of a "»".
//
// [MenuBar.Look] draws the bar flat or in reverse video ([MenuBarInverted]).
// [MenuBar.Menu] returns the menu that the titles open, to set its look too.
//
// These are the bindings of [DefaultMenuBarKeyMap], by ID:
//
//	menubar.activate    f10                 go to the bar, or leave it
//	menubar.tap         alt, by itself      the same
//	menubar.left        left                title before
//	menubar.right       right               next title
//	menubar.open        down, enter, space  open the menu
//	menubar.leave       esc                 leave the bar
//
// In an open menu, menu.submenu and menu.back also go to the menu of the title
// beside. Esc closes the menu, and goes back to the bar if that's where it was
// opened from.
//
// A terminal reports alt by itself only if it has the Kitty keyboard protocol,
// and the program asks for that in its View. F10 works everywhere:
//
//	v.KeyboardEnhancements.ReportEventTypes = true
//	v.KeyboardEnhancements.ReportAllKeysAsEscapeCodes = true
//	v.KeyboardEnhancements.ReportAssociatedText = true
package menu
