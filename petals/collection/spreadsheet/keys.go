// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"slices"

	"bloomfx.dev/bloom/key"
)

// KeyMap holds the keys that a [View] handles while it has focus.
type KeyMap struct {
	// Left, Right, Up and Down move the cursor by a cell. JumpLeft, JumpRight, JumpUp and JumpDown go to
	// where the cells that hold something end, or start again.
	Left, Right, Up, Down                 key.Binding
	JumpLeft, JumpRight, JumpUp, JumpDown key.Binding
	// RowStart goes to the first column, and RowEnd to the last that's used. Top and Bottom go to the
	// first cell of the sheet and to the last.
	RowStart, RowEnd, PageUp, PageDown, Top, Bottom key.Binding
	// SelectLeft, SelectRight, SelectUp and SelectDown move the cursor too, and select the cells on
	// the way. Select has all keys do so, until it's pressed again.
	SelectLeft, SelectRight, SelectUp, SelectDown, Select key.Binding
	// SelectColumn and SelectRow select all of the columns or rows that the selection is in, and
	// SelectAll everything that's used.
	SelectColumn, SelectRow, SelectAll key.Binding
	// Edit edits the cell with the cursor. Commit takes what was typed and goes down a cell, CommitUp goes up,
	// and CommitRight and CommitLeft to the side. Cancel leaves the cell as it was.
	Edit, Commit, CommitUp, CommitRight, CommitLeft, Cancel key.Binding
	// Clear empties what's selected. FillDown copies the first row of the selection to the others, and
	// FillRight the first column. With a single row or column, they copy the one before it.
	Clear, FillDown, FillRight key.Binding
	// InsertRows inserts as many rows as are selected above them, and InsertColumns columns before them.
	// DeleteRows and DeleteColumns delete those that the selection is in.
	InsertRows, InsertColumns, DeleteRows, DeleteColumns key.Binding
	// Copy copies what's selected. Its ctrl+c only works if that's more than one cell, so that it can quit
	// the program otherwise. Cut empties the cells too.
	Copy, Cut, Paste key.Binding
	Undo, Redo       key.Binding
	// Narrow and Widen change the width of the cursor's column, and Fit makes it as wide as what's in it.
	Narrow, Widen, Fit key.Binding
	// Deselect ends the selection.
	Deselect key.Binding
}

// DefaultKeyMap returns the default keys. Those that type text only work if that doesn't start an
// edit (see [View.TypeToEdit]).
func DefaultKeyMap() KeyMap {
	more := func(id, label, group string, keys ...string) key.Binding {
		return key.New("spreadsheet."+id, label, keys...).WithGroup(group).WithSecondary()
	}
	return KeyMap{
		Left:  key.New("spreadsheet.left", "left", "left", "h").WithHelp("←").WithGroup("move"),
		Right: key.New("spreadsheet.right", "right", "right", "l").WithHelp("→").WithGroup("move"),
		Up:    key.New("spreadsheet.up", "up", "up", "k").WithHelp("↑").WithGroup("move"),
		Down:  key.New("spreadsheet.down", "down", "down", "j").WithHelp("↓").WithGroup("move"),

		JumpLeft:  more("jump-left", "jump left", "jump", "ctrl+left", "b"),
		JumpRight: more("jump-right", "jump right", "jump", "ctrl+right", "w"),
		JumpUp:    more("jump-up", "jump up", "jump", "ctrl+up", "{"),
		JumpDown:  more("jump-down", "jump down", "jump", "ctrl+down", "}"),
		RowStart:  more("row-start", "first column", "jump", "home", "0"),
		RowEnd:    more("row-end", "last column", "jump", "end", "$"),
		PageUp:    more("page-up", "page up", "page", "pgup", "ctrl+b"),
		PageDown:  more("page-down", "page down", "page", "pgdown", "ctrl+f"),
		Top:       more("top", "first cell", "jump", "ctrl+home", "g"),
		Bottom:    more("bottom", "last cell", "jump", "ctrl+end", "G"),

		SelectLeft:   more("select-left", "select left", "select", "shift+left", "H"),
		SelectRight:  more("select-right", "select right", "select", "shift+right", "L"),
		SelectUp:     more("select-up", "select up", "select", "shift+up", "K"),
		SelectDown:   more("select-down", "select down", "select", "shift+down", "J"),
		Select:       more("select", "select", "select", "f8", "v"),
		SelectColumn: more("select-column", "select columns", "select", "ctrl+space", "C"),
		SelectRow:    more("select-row", "select rows", "select", "alt+r", "shift+space", "V"),
		SelectAll:    more("select-all", "select all", "select", "ctrl+a"),

		Edit:        key.New("spreadsheet.edit", "edit", "enter", "f2", "e", "i"),
		Commit:      key.New("spreadsheet.commit", "save", "enter"),
		CommitUp:    more("commit-up", "save, go up", "save", "shift+enter"),
		CommitRight: more("commit-right", "save, go right", "save", "tab"),
		CommitLeft:  more("commit-left", "save, go left", "save", "shift+tab"),
		Cancel:      key.New("spreadsheet.cancel", "cancel", "esc"),

		Clear:     key.New("spreadsheet.clear", "clear", "delete", "backspace", "x"),
		FillDown:  more("fill-down", "fill down", "fill", "ctrl+d"),
		FillRight: more("fill-right", "fill right", "fill", "ctrl+r"),

		InsertRows:    more("insert-rows", "insert rows", "insert", "alt+i", "O"),
		InsertColumns: more("insert-columns", "insert columns", "insert", "alt+shift+i"),
		DeleteRows:    more("delete-rows", "delete rows", "remove", "alt+d", "D"),
		DeleteColumns: more("delete-columns", "delete columns", "remove", "alt+shift+d"),

		Copy:  key.New("spreadsheet.copy", "copy", "ctrl+c", "alt+c", "ctrl+insert", "y").WithGroup("clipboard"),
		Cut:   more("cut", "cut", "clipboard", "ctrl+x", "d"),
		Paste: key.New("spreadsheet.paste", "paste", "ctrl+v", "shift+insert", "p").WithGroup("clipboard"),
		Undo:  key.New("spreadsheet.undo", "undo", "ctrl+z", "u").WithGroup("undo"),
		Redo:  more("redo", "redo", "undo", "ctrl+y", "ctrl+shift+z", "U"),

		Narrow:   more("narrow", "narrower", "width", "alt+left", "-"),
		Widen:    more("widen", "wider", "width", "alt+right", "+"),
		Fit:      more("fit", "fit column", "width", "alt+0", "="),
		Deselect: more("deselect", "end selection", "select", "esc"),
	}
}

// Registered so that a [key.Map] knows the view's IDs.
var _ = key.Register(DefaultKeyMap())

// typing reports whether a letter starts an edit.
func (v *View) typing() bool { return !v.readOnly && !v.noTypeToEdit }

// km returns the keys in effect. Where letters are typed, no others have them.
func (v *View) km() *KeyMap {
	if v.keys.Sync() {
		v.typed = nil
	}
	if !v.typing() {
		return v.keys.Get()
	}
	if v.typed == nil {
		km := *v.keys.Get()
		key.Each(&km, func(b *key.Binding) { *b = without(*b, key.TypesText) })
		v.typed = &km
	}
	return v.typed
}

// without returns b without some of its keys.
func without(b key.Binding, drop func(k string) bool) key.Binding {
	return b.WithKeys(slices.DeleteFunc(slices.Clone(b.Keys), drop)...)
}
