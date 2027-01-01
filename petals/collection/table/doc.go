// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package table is a data grid that shows rows of the program's own values
// in columns. Each [Column] says how to read, draw and compare its value,
// and the header stays in sight as the rows scroll.
//
// A table can:
//
//   - sort and filter its rows
//   - select one row or many
//   - put its cursor on a row or on a cell
//   - fit its columns to the width, or scroll them sideways
//   - show a footer of counts and totals
//   - edit cells in place
//   - fold groups of rows
//   - nest rows inside other rows, as a tree
//   - open a row to show its details
//   - stay at the newest row as rows are added, as a log does
//   - report a right click, so the program can open a menu
//
// The table is built on [bloomfx.dev/petals/collection], which moves the
// cursor, selects, filters, and lays out only the rows in sight. Drawing a
// table of a million rows therefore costs about as much as drawing one of
// ten.
//
//	services := table.New(
//		table.NewColumn("NAME", func(s *Service) string { return s.Name }).Sortable().Pin(),
//		table.NewColumn("STATUS", func(s *Service) string { return s.Status }).Tone(statusTone),
//		table.NewColumn("REGION", func(s *Service) string { return s.Region }).Collapse(1),
//		table.NewColumn("CPU", cpu).Align(lipgloss.Right).Sort(byCPU).Footer(totalCPU),
//	).Key(func(s *Service) string { return s.ID }).SetRows(rows).
//		Title("Services").Footer(true).FocusFrom(&m.focus)
//
// # Columns
//
// A [Column] has a title, and a function that reads a row's value as text.
// The table draws that text and filters by it. [Column.Sortable] lets the
// table sort by it too, or [Column.Sort] by another comparison.
// [Column.Tone] colors a cell by its row, and [Column.Render] draws the cell
// the program's way from a [Cell]. [Column.Footer] puts a total, or another
// summary of the rows shown, under the column.
//
// A column is as wide as its title or its widest value, whichever is wider.
// Only the first 2000 rows are measured, unless [Model.Measure] sets another
// number. [Column.Width] fixes the width instead. [Column.Max] caps it,
// [Column.Min] lets it shrink as the table narrows, and [Column.Grow] shares
// out any room left over.
//
// Where the columns don't fit, those with a [Column.Collapse] priority are
// left out before any other column is cut, the lowest priority first. If the
// rest still don't fit, they scroll sideways, and marks show which side has
// more. Columns set with [Column.Pin] stay at the left edge.
//
// Dragging the right edge of a title resizes its column. A double click on
// the edge returns the column to the width of its values.
//
// [Model.Footer] shows a line under the rows with the number of rows and
// each column's footer. Unless it's called, the line shows only when a
// column has a footer.
//
// Text that doesn't fit is cut with "…". Its tooltip shows the whole text,
// if the Root has tooltips on.
//
// # Rows
//
// [Model.SetRows] sets the rows, which can be of any type. [Model.Key] gives
// each row a key, and the cursor and the selection follow the keys as the
// rows change. While [Model.Loading] is on and there are no rows yet, the
// table draws a skeleton in their place, and the footer says it's loading.
// With [Model.Shimmer], a shine sweeps across the skeleton, as long as the
// program passes the table its messages.
//
// # Groups
//
// [Model.GroupBy] puts rows in groups under headings, in the order the
// groups first appear. Each heading has the number of rows in its group, and
// an arrow left of the columns, so that its name lines up with the rows.
//
// The cursor stops on headings. There, enter, z, or a click folds the group
// to hide its rows, or shows them again. Left folds the group and right
// shows its rows. Z folds every group, or shows them all. [Model.Fold] and
// [Model.FoldAll] do the same from the program.
//
// With [Model.Sticky], the heading of the group at the top stays under the
// column titles while the group's rows scroll.
//
// A filter shows the rows it matches even in a folded group, and the footer
// counts folded rows too. With [SelectMultiple], space on a heading marks
// all its rows. A heading with only some of its rows marked has a mark of
// its own.
//
// # Rows inside rows
//
// [Model.Children] says which rows are inside each row, and makes the table a
// tree. The first column draws the indent, and an arrow for each row that has
// children. [Model.Guides] adds lines that show which parent a row hangs from.
//
// Rows with children start collapsed. Enter or a click on the arrow expands and
// collapses them, and [Model.OnExpand] runs. So does a click elsewhere on the
// row, unless it marks the row or moves a cell cursor. Right expands a row and then steps into it,
// and left collapses it and then goes out to its parent. Z collapses every row,
// or expands them all. [Model.SetExpanded], [Model.Reveal] and [Model.FoldAll]
// do the same from the program.
//
// Sorting orders rows among their siblings. A filter keeps the ancestors of
// what it matches, drawn muted. With [SelectMultiple], marking a row marks
// everything inside it. The footer counts every row, expanded or not.
//
// Package [bloomfx.dev/petals/collection/treetable] adds columns that total
// what's inside each row, and show each row's share of its parent.
//
// # Details
//
// [Model.Detail] lets a row open, to show under it more than its columns
// have room for. The program draws those details. A click on the arrow
// before the row, or o, opens and closes it, and [Model.Open] does so from
// the program. [Model.Openable] says which rows can open, when some have
// nothing more to show.
//
// A program that reads the details only once they're asked for does so in
// [Model.OnOpen], and draws a loading message until they arrive. To open a
// row when it's activated as well:
//
//	services.OnActivate(func(e table.Event[*Service]) tea.Cmd { return services.ToggleOpen(e.Key) })
//
// # Scrolling
//
// The scrollbar is beside the rows: on the right border of a table with a
// box (see [Model.Boxed]), or otherwise in a column of its own.
// [Model.HideScrollbar] leaves it out. The program can then place
// [Model.Scrollbar] where it likes, or draw its own scrollbar, reading the
// position from [Model.Scrolled] and setting it with [Model.ScrollTo].
//
// # Following new rows
//
// [Model.Follow] keeps the newest row in sight as rows are added, which makes the
// table a live log with columns. It stops when the user scrolls away, and the rows
// being read stay in place, also when old ones are dropped. It starts again once
// they come back to the newest. [Model.Added] says how many rows are new since, and
// [Model.Newest] goes to them:
//
//	requests := table.New(columns...).Key(func(r *Request) string { return r.ID }).
//		Follow(table.FollowEnd)
//
// A filter shows the new rows that match. While the table is sorted, there is no
// newest row to stay at, so following waits until the order is back.
//
// # Sorting
//
// A click on the title of a sortable column sorts the rows by it. A second
// click reverses the order, and a third restores the order the rows were
// given in. From the keyboard, s sorts and S reverses the order.
// [Model.SortBy] sorts from the program, and [Model.OnSort] runs when the
// user sorts.
//
// # Cursor
//
// With [CursorRow], the default, the cursor moves through rows, and left and
// right scroll the columns. With [CursorCell], it moves through cells, and
// left and right move it along the row. A click moves it to a cell. A double
// click edits the cell if it can be edited, and otherwise activates the row.
// [Model.CursorColumn] returns the column the cursor is on, and [Event]
// carries it.
//
// # Editing
//
// [Column.Editable] lets a column's cells be edited, with an optional check
// of what's typed. With a cell cursor, e edits the cell in place. Enter
// commits the new value, and esc restores the old one. A click elsewhere
// commits the value if it's valid, and otherwise restores the old one.
//
// The table doesn't change the row itself. It hands the value to
// [Model.OnEdit], or sends an [EditMsg], and the program stores the value
// and calls [Model.Refresh].
//
// # Filtering
//
// The / key opens the filter, a line above the header. The filter shows only
// the rows with a value containing what's typed, and highlights the letters
// that matched. The line also says how many rows match, out of how many
// there are. Enter applies the filter and esc clears it. [Model.Matcher]
// changes how values are matched.
//
// # Selection
//
// [SelectNone], the default, only activates rows. [SelectSingle] selects the
// row activated. [SelectMultiple] marks any number of rows, with a check
// before each. Space marks one row, shift with a move or a click marks a
// range, and a drag marks every row it crosses.
//
// # Menus
//
// [Model.OnContext] runs on a right click on a row, a cell, a column's
// title, a group's heading, the footer, or the empty room under the rows. It
// also runs for shift+f10 or the menu key, for the row or cell under the
// cursor. It gets a [ContextMsg], which says what was clicked and where on
// screen to open a menu, for example an [overlay.Float]. A right click on a
// row moves the cursor to it first. If OnContext isn't set, a right
// click does only that, and passes to whatever contains the table.
//
// # Keys
//
// The table's own bindings, in [DefaultKeyMap], by ID:
//
//	table.left          left, h          move a cell left, scroll the columns, or fold a group or row
//	table.right         right, l         move a cell right, scroll the columns, or show a group or row
//	table.sort          s                sort by the column, reverse it, or put back the order
//	table.reverse       S                reverse the order sorted in
//	table.narrow        -                make the cursor's column narrower
//	table.widen         +                make the cursor's column wider
//	table.fit           =                fit the cursor's column to its values
//	table.fold          z                fold the group or row under the cursor, or show its rows
//	table.fold-all      Z                fold every group or row, or show them all
//	table.open          o                show the details of the row under the cursor, or hide them
//	table.menu          shift+f10, menu  open the menu of what's under the cursor
//	table.edit          e, f2            edit the cell under the cursor
//	table.commit        enter            commit the cell's new value (while editing)
//	table.cancel        esc              put the cell back (while editing)
//	table.filter        /                open the filter
//	table.apply-filter  enter            apply the filter, back to the rows (while typing)
//	table.clear-filter  esc              clear the filter
//
// The rows take the collection's keys, by the collection's IDs (see
// [collection.DefaultKeyMap] and [Model.RowKeyMap]):
//
//   - the arrows, j and k, ctrl+n and ctrl+p, and the paging keys move
//   - enter activates
//   - space selects
//   - shift with a move marks a range
//   - ctrl+a marks all, and esc clears the marks
//
// The bindings are on the table's node, so [bloom.Root.Update] routes keys
// to the table while it has focus. Give it the model's focus with
// [Model.FocusFrom]. [Model.Update] takes text pasted into a cell or the
// filter. A program that routes keys itself passes them to
// [Model.HandleKey], which handles them the way [key.Run] does. [Model.Keys]
// adds the program's own bindings.
//
// # Styles
//
// By default the table has a rule under its header and no lines between its
// columns. These options change how it looks:
//
//   - [Model.Look] sets how the row under the cursor is marked.
//   - [Model.Density] sets how far apart the rows are.
//   - [Model.Zebra] shades every other row, on terminals that can show
//     shades.
//   - [Model.Ruled] draws lines between the columns.
//   - [Model.Borderless] removes every line.
//   - [Model.Boxed] puts the table in a box, with its title and the number
//     of rows selected on the top border.
//   - [Model.Joined] joins the lines inside the box to its border.
//   - [Model.Guides] draws lines between rows and the rows inside them.
//
// For anything else, pass a [Styles] to [Model.Styles], or a function that
// returns one to [Model.StylesFunc]. [StylesFor] builds a Styles from a
// look, a density and a [style.Scope].
//
// # Your own look
//
// A program can also draw the table entirely its own way and keep the
// table's behavior. [Model.Parts] gives the program's own layout what
// [Model.Layout] draws from:
//
//   - the columns that fit, each a [Header] with its position and how it's
//     sorted
//   - the rows in sight, each a [Row] with its state and a [Cell] for any
//     column
//   - the handlers that sort, resize, select and edit, to put on what's
//     drawn
//
// [Parts.Line] puts something in each column's place, for a grid. A row
// doesn't have to be one line. It can be a card of several lines, with
// Stacked set in [Sizes], or a line with its [Row.Detail] under it.
//
//	func (v view) Layout(ctx bloom.Context) bloom.Child {
//		p := v.table.Parts(ctx, table.Sizes{Gutter: 2, Gap: 1, Sort: 2})
//		titles := p.Line(nil, nil, func(h table.Header[*Service]) bloom.Child {
//			return bloom.Text(h.Title).On(h.Handlers()...)
//		})
//		return p.Box(v.frame, bloom.Column(bloom.Fixed(1, titles), bloom.Fill(p.Rows(v.card))))
//	}
//
// The program draws whatever it likes around the parts from the table's
// state, for example [Model.Matched], [Model.SelectedLen], [Model.IsLoading]
// and [Model.Scrolled]. It also draws what shows when there are no rows.
// Everything else, including the keys, hooks and messages, works as it does
// with the table's own look.
//
// [key.Run]: https://pkg.go.dev/bloomfx.dev/bloom/key#Run
// [overlay.Float]: https://pkg.go.dev/bloomfx.dev/petals/overlay#Float
// [style.Scope]: https://pkg.go.dev/bloomfx.dev/bloom/style#Scope
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package table
