// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package board is a kanban board: cards in columns, such as the tasks of a team, that
// the user moves from one column to the next as work goes on.
//
//	tasks := board.New(
//		board.Column{Key: "todo", Title: "Backlog"},
//		board.Column{Key: "doing", Title: "In progress", Limit: 3},
//		board.Column{Key: "done", Title: "Done"},
//	).SetItems(
//		board.Item{Key: "T-1", Column: "todo", Title: "Rate limit the API", Assignee: "Mia Kern"},
//		board.Item{Key: "T-2", Column: "doing", Title: "Fix the login", Labels: []board.Label{{"bug", style.Danger}}},
//	).OnDrop(func(msg board.DropMsg) tea.Cmd {
//		return m.store(msg.Key, msg.Column, msg.Before)
//	}).FocusFrom(&m.focus)
//
// Each column has a header with its title and how many cards it has. They look like this,
// with the cursor on the first card, and the last column collapsed:
//
//	 Backlog · 2        ▾   In progress · 4/3 ▲ ▾   ▸ 2
//	┏━━━━━━━━━━━━━━━━━━━━┓ ╭────────────────────╮   D
//	┃ Rate limit the API ┃ │ Fix the login      │   O
//	┃ ◆ api         (MK) ┃ │ ◆ bug         (JP) │   N
//	┗━━━━━━━━━━━━━━━━━━━━┛ ╰────────────────────╯   E
//
// # Items
//
// An [Item] says which [Column] it's in, by the column's key. The cards of a column are in
// the order of the items. A card shows its title, labels in their tones, and the initials
// of who works on it. An item can be disabled, which shows the reason in place of its
// labels. It can't be moved or activated then.
//
// A title that doesn't fit is cut with "…", or wrapped to as many lines as
// [Model.TitleLines] allows. Labels that don't fit are counted, as in "+2". If the Root's
// tooltips are on, the whole title, all labels and the assignee's name show as tooltips.
//
// # Moving cards
//
// The user drags a card with the mouse, or moves the one under the cursor with shift and an
// arrow. While it's dragged, the other cards make room where it would drop, and the board
// scrolls at its edges. Off the board it goes back to where it was, as it does with esc.
//
// The board moves the card itself, and then says so with [Model.OnDrop] or a [DropMsg],
// which has where the card came from, where it is now, and which card it's before. If the
// move can't be stored, give the board the old items with [Model.SetItems]. [Model.Items]
// returns the items as the user arranged them. With [Model.Movable] off, cards stay where
// they are.
//
// # Limits
//
// [Column.Limit] is how many cards should be in a column at most. The header shows it after
// the count, as in "2/3", and warns with ▲ in the danger tone once there are more. It
// doesn't keep cards from being moved there. A program that wants that can put the card back
// in OnDrop.
//
// # Collapsed columns
//
// A click on a column's header, or c, collapses it to a narrow spine, with the count and
// the title down it. It can still have cards moved to it, which go to its end. Enter or a
// click expands it again. See [Model.SetCollapsed].
//
// Columns share the width there is, as [Model.ColumnWidth] allows. If they don't all fit,
// those around the cursor show, and arrows at the sides lead to the others.
//
// # Lanes
//
// [Model.SetLanes] divides the board into lanes, also called swimlanes, that go across all
// columns. An [Item] says which one it's in. The heading of a lane stays in sight while its
// cards scroll, and a click on it, or f, folds the lane. See [Model.SetFolded].
//
// Without lanes, each column scrolls on its own. With them, the board scrolls as one.
//
// Only the cards in sight are laid out. A board with a million cards draws as fast as one
// with ten.
//
// # Cards of your own
//
// [Model.Render] lets the program draw what's in each card. It's given a [Card], which has
// the item and the styles for its text. [Model.Content] returns the default content, to
// place inside the program's.
//
// # Keys
//
// The board's bindings are in [DefaultKeyMap], with these IDs:
//
//	board.up          ↑ k          move the cursor up
//	board.down        ↓ j          move it down
//	board.left        ← h          move it to the column at the left
//	board.right       → l          move it to the column at the right
//	board.page-up     pgup         move it up by as many cards as are in sight
//	board.page-down   pgdown       move it down by as many
//	board.home        home         move it to the first card of the column
//	board.end         end          move it to the last card of the column
//	board.activate    enter        open the card, the collapsed column or the folded lane
//	board.move-left   shift+← H    move the card to the column at the left
//	board.move-right  shift+→ L    move it to the column at the right
//	board.move-up     shift+↑ K    move it up, and on into the lane above
//	board.move-down   shift+↓ J    move it down, and on into the lane below
//	board.collapse    c            collapse or expand the column
//	board.fold        f            fold or unfold the lane, on a board with lanes
//
// During a drag, esc puts the card back where it was (see [bloom.DragKeyMap]).
//
// The bindings are on the board's node, and [bloom.Root.Update] routes keys to them while
// the board has focus. Give it the model's focus with [Model.FocusFrom]. A program that
// routes keys itself gives them to [Model.HandleKey]. [Model.Keys] adds the program's own
// bindings, such as one that adds a card to the column under the cursor (see
// [Model.Cursor]).
//
// # Mouse
//
// A click on a card moves the cursor to it and activates it. With
// [Model.ActivateOnDoubleClick], activating takes a double click. The right button also
// moves the cursor, and leaves the click to what's around the board, such as a menu. The
// wheel scrolls what's under the pointer, and leaves the cursor where it is.
//
// # Styles
//
// [Model.Look] sets how the cards look: [Outlined], [Filled], or [Compact], which has one
// line for each card. For anything else, give a [Styles] to [Model.Styles], or build one in
// [Model.StylesFunc]. [StylesFor] returns the styles for a look over a [style.Scope], as a
// starting point.
//
// A card that a key moves slides into its new place, from the side that it came from. It
// doesn't if the theme's motion is off or reduced.
//
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package board
