// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package transfer provides a transfer list: two lists with buttons between
// them, for moving items from what's available to what's chosen.
//
// Make a [Model] from the source of a [bloomfx.dev/petals/collection/list],
// which has every item. [Model.Value] is the keys of the chosen ones, and
// [Model.SetValue] sets them:
//
//	m.formatters = transfer.New(list.Strings("gofumpt", "golines", "prettier", "ruff", "shfmt")).
//		Titles("Available", "Enabled").
//		SetValue([]string{"gofumpt"}).
//		FocusFrom(&m.focus)
//
//	╭─ Available ────── 2/4 ─╮      ╭─ Enabled ──────── 0/1 ─╮
//	│  [ ] golines           │  >   │▎ [ ] gofumpt           │
//	│  [x] prettier          │  >>  │                        │
//	│▎ [x] ruff              │      │                        │
//	│  [ ] shfmt             │  <   │                        │
//	│                        │  <<  │                        │
//	│                        │      │                        │
//	╰────────────────────────╯      ╰────────────────────────╯
//
// The count beside each title is how many items are marked, of how many there
// are.
//
// For a few options in a small space, use a
// [bloomfx.dev/petals/control/dropdown.MultiSelect] instead.
//
// # Moving items
//
// Space or a click marks an item. The > and < buttons, or right and left, move
// the marked items to the other side. With nothing marked, the keys move the
// item under the cursor. Enter or a double click moves one item, whatever is
// marked.
//
// The >> and << buttons move every item that their side shows. Each side has a
// filter of its own, so typing a filter first moves only what it matches.
//
// A disabled item stays on its side. One that is chosen from the start, by
// SetValue, is therefore always chosen.
//
// Each time the user changes what's chosen, the transfer list runs
// [Model.OnChange], or sends a [ChangeMsg] if that isn't set.
//
// # Order
//
// Items are chosen in order, each after the last. The user moves them up and
// down with alt and the arrows, or by dragging them, and Value has that order.
// An item that goes back takes its place in the source again.
//
// If the order means nothing, [Model.SourceOrder] keeps the chosen items in the
// order of the source, under its headings. The available ones always are. A
// heading shows only while there are items under it.
//
// # Looks
//
// With less width than [Model.StackBelow], one list goes above the other, with
// the buttons in a row between them. The lists fill the height they're given,
// so in a page that scrolls, give the transfer list a fixed height.
//
// [Model.Look], [Model.Density] and [Model.Boxed] set how the lists look. For any other look, give [Model.Styles] or [Model.StylesFunc] a [Styles], starting
// from [StylesFor]. [Model.Available] and [Model.Chosen] return the lists, for
// their other options.
//
// # Routing
//
// Give the transfer list the model's focus with [Model.FocusFrom], so that tab
// and a click can focus it. [bloom.Root.Update] then gives it its keys. Pass it
// every message, with the frame on screen, for text pasted into a filter:
//
//	cmd, _ := m.formatters.Update(msg, m.ui.Frame())
//
// A program that routes keys itself, without the Root, passes them to
// [Model.HandleKey].
//
// It can be the control of a field in a [bloomfx.dev/petals/form], bound to
// a []string.
//
// # Keys
//
// The bindings of a transfer list are in [DefaultKeyMap], with these IDs:
//
//	transfer.add         right, l     choose the marked items
//	transfer.add-all     shift+right  choose every item shown
//	transfer.remove      left, h      take the marked items back
//	transfer.remove-all  shift+left   take every item shown back
//	transfer.next        tab          go to the chosen side
//	transfer.prev        shift+tab    go to the available side
//
// While a filter is open for typing, the keys that move items edit its text. On
// the chosen side, tab is left to the program, and shift+tab on the available
// one.
//
// The lists have the keys of [bloomfx.dev/petals/collection.DefaultKeyMap],
// which mark items, move the cursor and reorder, and those of
// [bloomfx.dev/petals/collection/list.DefaultKeyMap], which filter.
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package transfer
