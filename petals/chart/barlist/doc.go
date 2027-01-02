// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package barlist ranks items by a value, with a bar for each, such as the busiest routes of
// a server or the largest tables of a database.
//
//	m.routes = barlist.New(
//		barlist.Item{Text: "/api/v2/orders", Value: 18420},
//		barlist.Item{Text: "/api/v2/search", Value: 12904},
//		barlist.Item{Text: "/healthz", Value: 6240},
//	).Top(10).FocusFrom(&m.focus)
//
// The [Model] sorts the items, and fills the width it has. If it's too low for all of them,
// it scrolls. Only the rows in sight are drawn, so there can be many.
//
// # Looks
//
// [Model.Look] sets how the rows are laid out. Columns is the default, with the label, the
// bar and the value beside each other:
//
//	1  /api/v2/orders  ████████████████████  18,420
//	2  /api/v2/search  ██████████████        12,904
//	3  /healthz        ██████▊                6,240
//	Show all 14 ▾
//
// Inside has the label on top of the bar, which leaves more room for both. Thin has a thin
// bar under them, and takes two lines for each item:
//
//	1  /api/v2/orders                        18,420
//	   ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
//	2  /api/v2/search                        12,904
//	   ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔
//
// [Model.Tone] sets the color of the bars, and [Item] Tone that of one, such as for a route
// that fails a lot. Without colors, a mark before its value says so. [Model.Ranks] leaves
// out the numbers.
//
// In little room, the ranks go first, and then the bars. A label that's cut is in a tooltip.
//
// # Values
//
// The largest value has the longest bar. [Model.Max] sets what that stands for instead, such
// as 100 for percentages, and [Model.Format] writes the values. A bar ends at an eighth of a
// cell, and one that isn't zero always shows.
//
// If there are values below zero, such as losses, their bars go the other way from the ones
// above it, on the same scale. [Model.Below] gives them a tone of their own:
//
//	Acme       ███████▌  +7,500
//	Globex     ██▎       +2,250
//	Initech  ██          −1,980
//
// [Model.Order] sorts the smallest value first, or keeps the order the items are given in.
//
// # Live data
//
// [Model.Set] replaces the items, and [Model.To] has the bars glide to their new lengths:
//
//	case countsMsg: // in Update
//		return m, m.routes.To(msg.items...)
//
// An item is the same one as before if its Key is, or without one, its Text. The cursor
// stays with it.
//
// While the pointer is over the list, the ranks stay as they are, so that a click opens the
// item that was aimed at. The values still change. Once the pointer leaves, the items are
// sorted again. Terminals don't say that it left the window, so set [tea.View.ReportFocus]:
// it then also counts as gone when the window loses the focus.
//
// # Opening items
//
// A click on a row or enter opens it. The list sends an [ActivateMsg], or runs
// [Model.OnActivate], for example to show the requests of that route:
//
//	m.routes.OnActivate(func(e barlist.ActivateMsg) tea.Cmd { return m.load(e.Key) })
//
// It sends a [MoveMsg], or runs [Model.OnMove], as the cursor moves. [Model.SetCursor] moves
// it from code, and sends nothing. The cursor doesn't show until the list has focus or an
// item was opened.
//
// With [Model.Top], only the first few items show, and a row under them shows all. That
// sends an [ExpandMsg], or runs [Model.OnExpand].
//
// # Keys
//
// While it has focus, the list handles a key of its own (see [KeyMap]):
//
//	barlist.all  a  show all of the items, or only the top ones
//
// These are those of the [bloomfx.dev/petals/collection] that holds the rows (see
// [Model.RowKeyMap]):
//
//	collection.up         up      move the cursor up (also k and ctrl+p)
//	collection.down       down    (also j and ctrl+n)
//	collection.page-up    pgup    move it by the rows in sight
//	collection.page-down  pgdown
//	collection.home       home    move it to the first row
//	collection.end        end     move it to the last row
//	collection.activate   enter   open the item, or show all
//
// The wheel scrolls the rows and leaves the cursor where it is.
package barlist
