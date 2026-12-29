// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/collection/internal/shell"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the table's own keys, for its columns, its cells and its
// filter. The keys that move through the rows, select them and activate them
// belong to the collection (see [Model.RowKeyMap]).
type KeyMap struct {
	// Left and Right move a cell cursor to the column beside it. With a row
	// cursor, they scroll the columns sideways when the columns don't all fit.
	// On a group's heading, Left folds the group and Right shows its rows.
	//
	// With [Model.Children], Left collapses the row under the cursor and Right
	// expands it, before they do anything else. With a row cursor and no columns
	// to scroll to, Left then goes to the row's parent, and Right to the first
	// row inside it. With a cell cursor, they do so only in the first column.
	Left, Right key.Binding
	// Sort sorts the rows by a column. With a cell cursor, that's the cursor's
	// column: pressing Sort again reverses the order, and once more restores
	// the order the rows were given in. With a row cursor, each press moves on
	// to the next sortable column, and after the last, restores the given
	// order. Reverse reverses the current order.
	Sort, Reverse key.Binding
	// Narrow and Widen make the column under a cell cursor one cell narrower or
	// wider. Fit returns it to the width of its values.
	Narrow, Widen, Fit key.Binding
	// Edit edits the cell under a cell cursor, if its column can be edited.
	// Commit commits what's typed, and Cancel restores the old value.
	Edit, Commit, Cancel key.Binding
	// Fold folds the group the cursor is in, or shows its rows again. FoldAll
	// folds every group, or shows them all if every group is already folded.
	// With [Model.Children], they do the same with rows that have children.
	Fold, FoldAll key.Binding
	// Open shows the details of the row under the cursor, or hides them, in a
	// table whose rows can open (see [Model.Detail]).
	Open key.Binding
	// Menu asks for a menu for the row or cell under the cursor, as a right
	// click does (see [Model.OnContext]).
	Menu key.Binding
	// Filter opens the filter for typing. Apply closes it but keeps its query,
	// and Clear closes it and clears its query.
	Filter, Apply, Clear key.Binding
}

// DefaultKeyMap returns the table's default keys:
//
//   - left and right, or h and l, move along the cells or scroll the columns
//   - s sorts, and S reverses the order
//   - + and - resize a column, and = fits it to its values
//   - e or f2 edits a cell, enter commits, and esc cancels
//   - z folds a group or a row with children, and Z folds them all
//   - o opens a row's details
//   - shift+f10 or the menu key opens a menu
//   - / opens the filter, enter applies it, and esc clears it
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:    key.New("table.left", "left", "left", "h").WithHelp("←/h").WithGroup("column"),
		Right:   key.New("table.right", "right", "right", "l").WithHelp("→/l").WithGroup("column"),
		Sort:    key.New("table.sort", "sort", "s"),
		Reverse: key.New("table.reverse", "reverse", "S").WithSecondary(),
		Narrow:  key.New("table.narrow", "narrower", "-").WithSecondary(),
		Widen:   key.New("table.widen", "wider", "+").WithSecondary(),
		Fit:     key.New("table.fit", "fit column", "=").WithSecondary(),
		Edit:    key.New("table.edit", "edit", "e", "f2"),
		Commit:  key.New("table.commit", "save", "enter"),
		Cancel:  key.New("table.cancel", "cancel", "esc"),
		Fold:    key.New("table.fold", "fold", "z").WithGroup("groups"),
		FoldAll: key.New("table.fold-all", "fold all", "Z").WithSecondary().WithGroup("groups"),
		Open:    key.New("table.open", "details", "o"),
		Menu:    key.New("table.menu", "menu", "shift+f10", "menu").WithSecondary(),
		Filter:  key.New("table.filter", "filter", "/"),
		Apply:   key.New("table.apply-filter", "apply filter", "enter"),
		Clear:   key.New("table.clear-filter", "clear filter", "esc"),
	}
}

// Registering the keys lets a [key.Map] recognize the table's IDs.
var _ = key.Register(DefaultKeyMap())

// shell returns the keys of km that the filter uses.
func (km *KeyMap) shell() shell.Keys {
	return shell.Keys{Filter: km.Filter, Apply: km.Apply, Clear: km.Clear}
}

// handlers returns the bindings for the table's node: the filter's first,
// then the table's own, then the program's. frame returns the frame on
// screen. Each binding that depends on the columns places them for that
// frame before it runs.
func (m *Model[T]) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.keys.Get()
	k := km.shell()
	idle := func() bool { return m.edit == nil && m.rows.Len() > 0 }
	cells := func() bool { return idle() && m.cursor == CursorCell }
	do := func(b key.Binding, fn func() tea.Cmd) key.Handler {
		return key.Do(b, func() tea.Cmd {
			m.sync(frame())
			return fn()
		})
	}
	own := []key.Handler{
		do(km.Left, func() tea.Cmd { return m.side(-1) }).When(func() bool { return idle() && m.canSide(-1) }),
		do(km.Right, func() tea.Cmd { return m.side(1) }).When(func() bool { return idle() && m.canSide(1) }),
		do(km.Sort, m.sortKey).When(func() bool { return idle() && m.sortable() }),
		do(km.Reverse, m.reverse).When(func() bool { return idle() && m.sortCol >= 0 }),
		do(km.Narrow, func() tea.Cmd { m.nudge(-1); return nil }).When(cells),
		do(km.Widen, func() tea.Cmd { m.nudge(1); return nil }).When(cells),
		do(km.Fit, func() tea.Cmd { m.SetWidth(m.col, 0); return nil }).When(func() bool {
			return cells() && m.widths[m.col] > 0
		}),
		do(km.Edit, m.Edit).When(func() bool { return cells() && m.editable() }),
		key.Do(km.Cancel, func() tea.Cmd { m.CancelEdit(); return nil }).When(func() bool { return m.edit != nil }),
		do(km.Fold, m.foldKey).When(func() bool { return idle() && m.canFold() }),
		do(km.FoldAll, m.foldAllKey).When(func() bool { return idle() && (len(m.heads) > 0 || m.nested()) }),
		do(km.Open, m.openKey).When(func() bool { return idle() && m.canOpenKey() }),
		key.Do(km.Menu, func() tea.Cmd {
			f := frame()
			m.sync(f)
			return m.menu(f)
		}).When(func() bool { return idle() && m.onContext != nil }),
	}
	return m.sh.Handlers(&k, own...)
}
