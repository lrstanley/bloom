// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package toolbar joins buttons into a group or a toolbar, which is one stop
// for tab. The arrows move between its items.
//
// A [Model] draws a row of items: actions, items that stay pressed, items
// that open a menu, and split buttons. The items that don't fit in its width
// are in a menu at its end.
//
//	tools := toolbar.New(
//		toolbar.Item{ID: "bold", Icon: "B", Label: "Bold", Kind: menu.Check, Binding: keys.Bold},
//		toolbar.Item{ID: "italic", Icon: "I", Label: "Italic", Kind: menu.Check, Binding: keys.Italic},
//		toolbar.Separator(),
//		toolbar.Item{ID: "link", Icon: "⌘", Label: "Insert link", Run: m.link},
//	).Look(toolbar.Icons).FocusFrom(&m.focus)
//
// # Looks
//
// [Model.Look] sets how the items are drawn and joined, and [Model.Tone] the
// tone of those that are on:
//
//   - [Outline] is one box around the items, with a line between them. It's
//     three rows tall.
//   - [Solid] is one fill, a row tall.
//   - [Icons] shows the items' icons, and their labels in tooltips.
//
// For example, with a separator before the last item:
//
//	outline                              solid                      icons
//	╭─────┬──────┬───────╮ ╭──────╮       Day │ Week │ Month   Copy   B  I  U  │  ⌘
//	│ Day │ Week │ Month │ │ Copy │
//	╰─────┴──────┴───────╯ ╰──────╯
//
// For any other look, give [Model.Styles] or [Model.StylesFunc] a [Styles],
// starting from [StylesFor] a look. The styles of the items are those of a
// [bloomfx.dev/petals/control.Button].
//
// # Items that stay pressed
//
// [Item.Kind] makes an item a toggle. A [menu.Check] item is on or off by
// itself. Of several [menu.Radio] items next to each other, one is on, so
// they make a segmented control. [Item.On] is its state, which [Model.On]
// reads and [Model.SetOn] changes:
//
//	span := toolbar.New(
//		toolbar.Item{ID: "day", Label: "Day", Kind: menu.Radio},
//		toolbar.Item{ID: "week", Label: "Week", Kind: menu.Radio, On: true},
//		toolbar.Item{ID: "month", Label: "Month", Kind: menu.Radio},
//	)
//
// To pick a value in a form, use a [bloomfx.dev/petals/control.Choice], whose
// options have values.
//
// # Menus and split buttons
//
// An item with an [Item.Menu] opens it when it's pressed, and has a ▾ after
// its label. With [Item.Split], the item is a split button. It presses as
// usual, and a ▾ beside it opens the menu of alternatives:
//
//	toolbar.Item{ID: "merge", Label: "Merge", Split: true, Menu: []menu.Item{
//		{ID: "squash", Label: "Squash and merge"},
//		{ID: "rebase", Label: "Rebase and merge"},
//	}}
//
//	╭───────┬───╮
//	│ Merge │ ▾ │
//	╰───────┴───╯
//	        ╭───────────────────╮
//	        │▎ Squash and merge │
//	        │  Rebase and merge │
//	        ╰───────────────────╯
//
// To make the alternative picked the main action, change the item with
// [Model.Edit]. The menus are [bloomfx.dev/petals/nav/menu] menus, so they
// can have submenus, shortcuts and checks. [Model.Menu] gives access to how
// they look.
//
// # Items that don't fit
//
// If the toolbar is wider than the room it has, items from the end move into
// a menu that a » opens. They look and work there as they do in the toolbar:
// they show their keys, checks and status, and an item with a menu has it as
// a submenu. As the room grows, the items return.
//
//	B  I  U  │  »
//	            ╭──────────────────╮
//	            │▎ ● ◧ Align left  │
//	            │  ○ ◫ Center      │
//	            ╰──────────────────╯
//
// # Pressing an item
//
// When an item is pressed, the toolbar runs its [Item.Run]. Without one, it
// runs [Model.OnPress], or sends a [PressMsg] if that isn't set either. An
// item picked from an [Item.Menu] runs its own [menu.Item.Run], or the
// toolbar sends a [menu.PickMsg] with the toolbar's ID.
//
// An item's [Item.Binding] presses it from anywhere, also while it's in the »
// menu. The key shows in the item's tooltip.
//
// [Item.Status] marks an item that can't be pressed now, the way
// [bloomfx.dev/petals/feedback] marks actions everywhere. The focus still
// reaches the item, and its tooltip says why.
//
// Tooltips need [bloom.WithTooltips]. They show while the pointer rests on an
// item, or at once for the item that the keyboard moves to.
//
// # Routing
//
// Give the toolbar the model's focus with [Model.FocusFrom], so that tab and
// a click can focus it. [bloom.Root.Update] then gives it its keys. Pass the
// toolbar every message, with the frame on screen, after the Root has handled
// the message. The menus need it:
//
//	cmd, _ := m.tools.Update(msg, m.ui.Frame())
//
// A program that routes keys itself, without the Root, passes them to
// [Model.HandleKey].
//
// # Keys
//
// The toolbar's bindings are in [DefaultKeyMap], with these IDs. They work
// while it has the focus:
//
//	toolbar.left   left, h       previous item
//	toolbar.right  right, l      next item
//	toolbar.first  home          first item
//	toolbar.last   end           last item
//	toolbar.press  enter, space  press the item
//	toolbar.menu   down          open the item's menu
//
// At the first and last item, an arrow is left to the nodes around the
// toolbar. An open menu has the keys of [menu.DefaultKeyMap].
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [bloom.WithTooltips]: https://pkg.go.dev/bloomfx.dev/bloom#WithTooltips
package toolbar
