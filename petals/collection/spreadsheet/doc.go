// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package spreadsheet is a grid of cells with formulas, for small calculations without leaving the
// terminal. A [Sheet] holds the cells and works them out. A [View] shows one, and lets the user
// change it.
//
//	╭─ budget ─────────────────────────────────────────╮
//	│ D4    fx =SUM(D2:D3)                             ┃
//	│     │    A     │    B     │    C     │    D      │
//	│─────┼──────────┼──────────┼──────────┼───────────│
//	│   1 │ Item     │     Each │    Count │     Cost  │
//	│   2 │ Lamp     │     24.5 │        2 │       49  │
//	│   3 │ Chair    │      120 │        4 │      480  │
//	│   4 │ Total    │          │          │      529  │
//	╰──────────────────────────────────────────────────╯
//
//	sheet := spreadsheet.NewSheet(
//		[]string{"Item", "Each", "Count", "Cost"},
//		[]string{"Lamp", "24.5", "2", "=B2*C2"},
//	)
//	m.view = spreadsheet.New(sheet).
//		Title("budget").Boxed(true).Freeze(1, 1).
//		Format(spreadsheet.Decimals(-1, ",")).
//		FocusFrom(&m.focus)
//
// Give [View.Update] every message, for what's pasted.
//
// For rows of a program's own values, with sorting and filters, see
// [bloomfx.dev/petals/collection/table].
//
// # Sheet
//
// [Sheet.Set] writes a text into a cell, as if it were typed there, and [Sheet.Text] returns it.
// [Sheet.Value] returns what it comes to. [NewSheet] takes rows of texts, such as those of a CSV
// file, and [Sheet.Rows] returns them. A program can use a sheet without a view.
//
// # Formulas
//
// A text that starts with = is a formula. It has numbers, texts in double quotes, TRUE and FALSE,
// and the names of cells, such as B2, whatever their case. These are the operators, the first bind
// the closest:
//
//   - a % after a value, for hundredths
//   - a - before a value
//   - ^
//   - * and /
//   - + and -
//   - &, which joins texts
//   - =, <>, <, <=, > and >=
//
// A range, such as B2:D5, can only be an argument of a function. These are the functions:
//
//	SUM  AVG  AVERAGE  COUNT  MIN  MAX  MEDIAN    of numbers and ranges
//	ABS(n)  INT(n)  SQRT(n)  MOD(n, by)           of a number
//	ROUND(n, digits)                              to a whole number without digits
//	IF(test, then, else)  AND  OR  NOT            of TRUE and FALSE
//	SPARK                                         a small chart of numbers, ▂▄█
//
// [Sheet.Func] adds others. Cells of a range that don't hold a number are left out of a sum. An
// empty cell is 0 on its own.
//
// A formula that can't be worked out has an error as its value, such as #DIV/0!, and so has each
// that refers to it. While the cursor is on one, the status says what's wrong. Formulas that refer
// to each other in a circle are #CYCLE!.
//
// Only formulas whose values are asked for are worked out, and only if something changed.
//
// # Editing
//
// Typing replaces what's in the cell with the cursor, and enter edits it. Enter, tab, and those
// with shift save it, and go to the next cell in their direction. Esc leaves the cell as it was.
// The formula bar shows what a formula comes to so far, and the cells that it refers to have the
// color of their names.
//
// Where a formula can have a cell, as after an operator, the arrows and the mouse pick it in the
// grid. With shift or by dragging, they pick a range. Left and right only do so if the edit started
// by typing, and otherwise move the caret.
//
// Since letters are typed, the keys below that are letters only work with [View.ReadOnly], or with
// [View.TypeToEdit] off. The program's own keys need to be others as well, such as ctrl+q to quit.
//
// Rows and columns can be inserted and deleted where the selection is. Formulas then refer to where
// their cells went, a range gets larger or smaller, and what refers to a deleted cell is #REF!.
// [Sheet.InsertRows] and the like do so for a program.
//
// The program gets a [ChangeMsg] when the user changed something, which [View.Undo] takes back.
//
// # Selection
//
// Holding shift selects a range, and so does dragging. A press on the letter of a column or the
// number of a row selects all of it. The status has the sum and the average of what's selected, and
// [View.Stats] returns them. The program gets a [MoveMsg] when the cursor moves or the selection
// changes.
//
// Copying writes the values to the clipboard with tabs between them, as other spreadsheets do, and
// pasting reads that. What was copied in the view itself is pasted as formulas, which then refer to
// the cells next to their new place. A $ keeps a part of a name as it is, as in $B$2.
//
// # Layout
//
// A column is as wide as what's in its first 1000 rows, between 8 and 24 cells. [View.Width] sets
// another width, and so does dragging the edge of its letter. A double click there undoes that. A
// number that doesn't fit is shown as "…", so that it's never taken for a shorter one. The pointer
// shows all of what's cut.
//
// [View.Freeze] keeps the first columns and rows in sight. Only cells in sight are drawn, so a
// large sheet costs no more than a small one.
//
// There are three looks: [Ruled], with lines between the columns, [Zebra], which shades every other
// row, and [Borderless].
//
// # Keys
//
// The bindings are in [DefaultKeyMap], with these IDs:
//
//	spreadsheet.left           left, h                    go to the cell before
//	spreadsheet.right          right, l                   go to the next cell
//	spreadsheet.up             up, k                      go up a cell
//	spreadsheet.down           down, j                    go down a cell
//	spreadsheet.jump-left      ctrl+left, b               go to where the cells in use end, or start again
//	spreadsheet.jump-right     ctrl+right, w              the same to the right
//	spreadsheet.jump-up        ctrl+up, {                 the same going up
//	spreadsheet.jump-down      ctrl+down, }               the same going down
//	spreadsheet.row-start      home, 0                    go to the first column
//	spreadsheet.row-end        end, $                     go to the last column in use
//	spreadsheet.page-up        pgup, ctrl+b               go up a page
//	spreadsheet.page-down      pgdown, ctrl+f             go down a page
//	spreadsheet.top            ctrl+home, g               go to the first cell
//	spreadsheet.bottom         ctrl+end, G                go to the last cell in use
//	spreadsheet.select-left    shift+left, H              select, going left
//	spreadsheet.select-right   shift+right, L             select, going right
//	spreadsheet.select-up      shift+up, K                select, going up
//	spreadsheet.select-down    shift+down, J              select, going down
//	spreadsheet.select         f8, v                      select with all of these, or stop that
//	spreadsheet.select-column  ctrl+space, C              select whole columns
//	spreadsheet.select-row     alt+r, shift+space, V      select whole rows
//	spreadsheet.select-all     ctrl+a                     select all cells in use
//	spreadsheet.edit           enter, f2, e, i            edit the cell
//	spreadsheet.clear          delete, backspace, x       empty what's selected
//	spreadsheet.fill-down      ctrl+d                     copy the first row of the selection down
//	spreadsheet.fill-right     ctrl+r                     copy its first column to the right
//	spreadsheet.insert-rows    alt+i, O                   insert as many rows as are selected, above them
//	spreadsheet.insert-columns alt+shift+i                insert columns before those selected
//	spreadsheet.delete-rows    alt+d, D                   delete the rows that the selection is in
//	spreadsheet.delete-columns alt+shift+d                delete its columns
//	spreadsheet.copy           ctrl+c, alt+c,             copy what's selected; ctrl+c only does so
//	                           ctrl+insert, y             if that's more than one cell
//	spreadsheet.cut            ctrl+x, d                  copy it, and empty it
//	spreadsheet.paste          ctrl+v, shift+insert, p    paste from the first cell on
//	spreadsheet.undo           ctrl+z, u                  undo the last change
//	spreadsheet.redo           ctrl+y, ctrl+shift+z, U    do it again
//	spreadsheet.narrow         alt+left, -                make the column narrower
//	spreadsheet.widen          alt+right, +               make the column wider
//	spreadsheet.fit            alt+0, =                   make it as wide as what's in it
//	spreadsheet.deselect       esc                        end the selection
//
// These are for an edit:
//
//	spreadsheet.commit         enter                      save, and go down
//	spreadsheet.commit-up      shift+enter                save, and go up
//	spreadsheet.commit-right   tab                        save, and go right
//	spreadsheet.commit-left    shift+tab                  save, and go left
//	spreadsheet.cancel         esc                        leave the cell as it was
package spreadsheet
