// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package tree is a tree of items to move through, open and pick from. Its
// branches expand and collapse, and the children of a branch can stay unread
// until it's expanded. Lines show how each row hangs from its parent. A
// filter is typed into a line above the rows, and keeps the ancestors of
// what it matches. Items can be selected at any depth, and dragged to
// another place.
//
// It is built on [bloomfx.dev/petals/collection], which moves the cursor,
// selects, filters, and lays out only the rows in sight. A tree of a hundred
// thousand rows therefore costs what one of a hundred does.
//
//	files := tree.New(tree.Items{
//		{Key: "app", Text: "app/", Children: tree.Items{
//			{Key: "app/main.go", Text: "main.go", Hint: "2.1K"},
//			{Key: "app/store", Text: "store/", Lazy: true},
//		}},
//		{Key: "go.mod", Text: "go.mod"},
//	}).Title("Files").Selection(tree.SelectMultiple).FocusFrom(&m.focus).
//		OnLoad(readDir)
//
// # Items
//
// A [Source] says how many items there are and returns each of them. Items
// are read only when they're needed. [Items], [Strings] and [Of] make a
// source from what the program has.
//
// An [Item] has a key, and text, which is what a filter matches. It can have
// an icon in a tone before the text, a detail after it, and a hint at the
// right edge, for example a size. Its Children make it a branch. It can be
// disabled, which shows the reason in place of its detail, or dangerous,
// which tints it.
//
// Keys must be unique in the whole tree, and are stable. When
// [Model.SetSource] replaces the items, for example after a directory is
// read again, the cursor, the selection and the expanded branches stay with
// their keys. [Model.Reveal] opens the ancestors of an item and moves the
// cursor to it.
//
// With [Model.Sticky], the branches that the top row is in stay above it while
// what's inside them scrolls.
//
// [Model.Follow] keeps the newest item in sight as items are added at the end, or
// at the start, until the user scrolls away from it. [Model.Added] says how many
// are new since, and [Model.Newest] goes to them.
//
// # Children read later
//
// The children of a branch with [Item] Lazy set aren't known until the
// branch is expanded. Expanding it runs [Model.OnLoad], or sends a
// [LoadMsg], for the program to read them. Until the program gives them with
// [Model.SetSource], a spinner replaces the branch's arrow, and its row says
// they're loading. Pass every message to [Model.Update], which takes the
// spinner's frames.
//
// [Model.Loaded] tells the tree that the children were read, or why they
// couldn't be. After a failure, the branch collapses, a mark replaces its
// arrow, and its row says why. Pressing r, expanding the branch, or clicking
// the mark tries again.
//
// # Filtering
//
// The / key opens the filter, a line above the rows. It shows the items
// whose text fuzzily matches what's typed, with the matched letters
// highlighted, and says how many match. Their ancestors show too, expanded.
// A branch that matches and was already expanded shows all its children.
// Enter applies the filter. Esc clears it, and the branches go back to how
// they were expanded.
//
// While the filter is open, it takes the keys that type, and the rows take
// only the arrows and the paging keys. [Model.Filterable] turns filtering
// off, and [Model.Filter] filters from the program.
//
// # Selection
//
// [SelectNone] only activates leaves. [SelectSingle] selects the leaf
// activated, or with space, any item. [SelectMultiple] marks any number of
// items, at any depth: space marks one, shift with a move or a click marks a
// range, and a drag marks every row dragged over.
//
// Marking a branch marks everything inside it, even children that haven't
// been read yet. Taking its mark off takes theirs off. A branch is marked
// while everything inside it is, and shows a partial mark while only some of
// it is. [Model.Cascade] turns that off, so that each item is marked on its
// own.
//
// The number marked shows beside the title. A collapsed branch with marked
// items inside says how many.
//
// # Moving items
//
// [Model.Movable] lets items be dragged to another place, or moved with alt
// and an arrow. Each move sends a [DropMsg] that says where the items go.
// The program moves them in its source, and gives it back.
//
// Items dropped on a branch's arrow, or anywhere right of it, go into the
// branch, before its other children. With [IndentOnly], which has no arrows,
// that is anywhere right of the indent. Dropped elsewhere on a row,
// or on a disabled branch, they go before that row's item. Dropped below the
// last row, they go to the end of the top level.
//
// During the drag, a line shows where the items would go. Dragging a marked
// item moves every marked item, and a marked branch moves with what's inside
// it.
//
// # Rows of your own
//
// [Model.Render] lets the program draw each row's content, as many lines
// tall as it likes. It is given a [Row], which has the item, whether it's a
// branch, expanded, loading or failed, how many items are marked inside it,
// where the filter matched its text, and the styles of the row's text. The
// tree still draws the cursor's lead, the indent and guides, the arrow, the
// selection's check and the row's fill. [Model.Content] returns the tree's
// own content, to place inside the program's.
//
// # Mouse
//
// The keys, a click, the wheel, a drag across the rows, and the scrollbar
// all move the same cursor. A click on a branch's arrow expands or collapses
// it. So does a click elsewhere on its row, and a click on a leaf activates
// it, which selects it in a single selection. In a multiple selection, a
// click on a row marks the item instead, and a double click activates it.
//
// # Keys
//
// The tree's own bindings are in [DefaultKeyMap], with these IDs:
//
//	tree.filter        /      open the filter
//	tree.apply-filter  enter  apply the filter, back to the rows (while typing)
//	tree.clear-filter  esc    clear the filter
//	tree.retry         r      read a branch's children again, after they failed
//
// The rows take the collection's keys, with the collection's IDs (see
// [collection.DefaultKeyMap] and [Model.RowKeyMap]):
//
//   - the arrows, j and k, and ctrl+n and ctrl+p move the cursor, as do the
//     paging keys
//   - right and l expand a branch, or step into one that's expanded
//   - left and h collapse a branch, or go from a child to its parent
//   - enter activates, and space selects
//   - shift with a move marks a range, and ctrl+a marks all
//   - esc clears the marks, and once there are none, the filter
//   - alt with an arrow moves the item under the cursor, with
//     [Model.Movable]
//
// The bindings are on the tree's node, and [bloom.Root.Update] routes keys
// to them while the tree has focus. Give it the model's focus with
// [Model.FocusFrom]. [Model.Update] takes the spinner's frames and text
// pasted into the open filter. A program that routes keys itself gives them
// to [Model.HandleKey], which handles them as [key.Run] does. [Model.Keys]
// adds the program's own bindings.
//
// # Styles
//
// [Model.Guides] sets what the indent shows: [Square] or [Rounded] lines,
// [ArrowsOnly], or [IndentOnly]. [Model.Look] sets how the row under the
// cursor is marked: with a soft [Bar], [Inverted], or with an [Arrow].
// [Model.Density] sets how far apart rows are, [Compact] or [Comfortable].
// [Model.Boxed] puts the tree in a box, with its title and count on the top
// border and its scrollbar on the right one.
//
// For anything else, give a [Styles] to [Model.Styles], or build one in
// [Model.StylesFunc]. [StylesFor] returns the styles for all of those over a
// [style.Scope], as a starting point.
//
// [key.Run]: https://pkg.go.dev/bloomfx.dev/bloom/key#Run
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package tree
