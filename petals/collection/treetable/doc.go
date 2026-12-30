// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package treetable is a table whose first column is a tree, for example the
// files on a disk with their sizes, or issues with their sub-issues. A row
// with others inside it is a branch, which expands to show them.
//
// It is a [table.Model] with [table.Model.Children] set, and columns that add
// up a tree:
//
//   - [Sum] shows a number for each row, with everything inside the row added
//     to it.
//   - [Share] shows how much of its parent each row takes up, as a bar.
//
// Everything else a table does works here too: a cell cursor, editing,
// details, menus, marking rows, and pinning, resizing and leaving out columns.
//
//	size := func(f *File) int64 { return f.Size } // 0 for a directory
//	files := treetable.New(func(f *File) []*File { return f.Files },
//		table.NewColumn("NAME", func(f *File) string { return f.Name }).Sortable().Pin(),
//		treetable.Sum("SIZE", size, bytes),
//		treetable.Share("SHARE", size, nil),
//		table.NewColumn("OWNER", func(f *File) string { return f.Owner }).Collapse(1),
//	).Key(func(f *File) string { return f.Path }).SetRows(root.Files).
//		SortBy(1, true).FocusFrom(&m.focus)
//
// # Rows
//
// [table.Model.SetRows] sets the rows at the top level, and the function given
// to [New] returns the rows inside each. Branches start collapsed.
// [table.Model.SetExpanded], [table.Model.Reveal] and [table.Model.FoldAll]
// expand them from the program, and [table.Model.OnExpand] runs when the user
// does.
//
// Sorting orders the rows inside each branch, so a row never leaves its
// parent. A filter keeps the ancestors of the rows it matches. With
// [table.Model.Sticky], the branches that the top row is in stay above it.
//
// # Keys
//
// The bindings are the table's (see [table.DefaultKeyMap]). These act on the
// tree:
//
//	collection.activate  enter     expand or collapse the branch under the cursor
//	table.left           left, h   collapse the branch, then go to the row's parent
//	table.right          right, l  expand the branch, then go to its first row
//	table.fold           z         collapse the branch, or the one the row is in
//	table.fold-all       Z         collapse every branch, or expand them all
//
// If the columns don't fit, left and right scroll them before they leave the
// row. A click on a branch's arrow expands and collapses it. So does a click on
// its row, unless clicks mark rows or move a cell cursor.
//
// # Styles
//
// The tree is drawn with arrows and an indent. [table.Model.Guides] adds lines
// that show which parent each row hangs from. For plain columns in place of
// the bars, give the [Share] column a nil [table.Column.Render], or leave it
// out.
package treetable
