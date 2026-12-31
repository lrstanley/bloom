// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the keys a [Model] handles. A collection binds only the keys it
// can use: those for a tree only in a tree, and those for selecting only in
// the selection mode they are for.
type KeyMap struct {
	Up, Down, PageUp, PageDown, Home, End key.Binding
	// Left and Right move the cursor to the item before or after, in a
	// [Model.Grid].
	Left, Right key.Binding
	// Expand expands the branch under the cursor, or moves into it if it's
	// already expanded. Collapse collapses the branch, or moves to the
	// parent.
	Expand, Collapse key.Binding
	// Activate activates the item under the cursor.
	Activate key.Binding
	// Toggle selects the item under the cursor. In a multiple selection, it
	// marks the item, or takes its mark off.
	Toggle key.Binding
	// In a multiple selection, ExtendUp, ExtendDown, ExtendHome and
	// ExtendEnd move the cursor and mark every item from where marking
	// started. ExtendLeft and ExtendRight do too, in a [Model.Grid].
	ExtendUp, ExtendDown, ExtendHome, ExtendEnd key.Binding
	ExtendLeft, ExtendRight                     key.Binding
	// SelectAll marks every item shown, and ClearSelection clears the
	// selection.
	SelectAll, ClearSelection key.Binding
	// These keys move the item under the cursor, if items can be moved (see
	// [Model.Movable]). MoveUp and MoveDown move it past the sibling before
	// or after it. In a tree, Outdent moves it out of its parent, to just
	// after the parent. Indent moves it into the branch before it, as the
	// last child.
	MoveUp, MoveDown, Outdent, Indent key.Binding
}

// DefaultKeyMap returns the default keys:
//
//   - up and down, k and j, and ctrl+p and ctrl+n move the cursor, as do
//     page up, page down, home and end
//   - right and left, and l and h, expand and collapse in a tree, and move the
//     cursor in a grid
//   - enter activates, and space selects
//   - shift with a move marks a range, ctrl+a marks all, and esc clears the
//     selection
//   - alt with an arrow moves an item, if items can be moved
//
// Short help lists up and down first, as one hint, "↑↓ move" (see
// [key.Binding.Group] and [key.Binding.Order]). The paging keys, the keys
// that move items, and those of a multiple selection other than space show
// only in full help (see [key.Binding.Secondary]).
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:             key.New("collection.up", "up", "up", "k", "ctrl+p").WithHelp("↑/k").WithGroup("move").WithOrder(-1),
		Down:           key.New("collection.down", "down", "down", "j", "ctrl+n").WithHelp("↓/j").WithGroup("move").WithOrder(-1),
		PageUp:         key.New("collection.page-up", "page up", "pgup").WithSecondary(),
		PageDown:       key.New("collection.page-down", "page down", "pgdown").WithSecondary(),
		Home:           key.New("collection.home", "first", "home").WithSecondary(),
		End:            key.New("collection.end", "last", "end").WithSecondary(),
		Left:           key.New("collection.left", "left", "left", "h").WithHelp("←/h").WithGroup("move").WithOrder(-1),
		Right:          key.New("collection.right", "right", "right", "l").WithHelp("→/l").WithGroup("move").WithOrder(-1),
		Expand:         key.New("collection.expand", "expand", "right", "l").WithHelp("→/l"),
		Collapse:       key.New("collection.collapse", "collapse", "left", "h").WithHelp("←/h"),
		Activate:       key.New("collection.activate", "open", "enter"),
		Toggle:         key.New("collection.toggle", "select", "space"),
		ExtendUp:       key.New("collection.extend-up", "select up", "shift+up").WithSecondary(),
		ExtendDown:     key.New("collection.extend-down", "select down", "shift+down").WithSecondary(),
		ExtendHome:     key.New("collection.extend-home", "select to first", "shift+home").WithSecondary(),
		ExtendEnd:      key.New("collection.extend-end", "select to last", "shift+end").WithSecondary(),
		ExtendLeft:     key.New("collection.extend-left", "select left", "shift+left").WithSecondary(),
		ExtendRight:    key.New("collection.extend-right", "select right", "shift+right").WithSecondary(),
		SelectAll:      key.New("collection.select-all", "select all", "ctrl+a").WithSecondary(),
		ClearSelection: key.New("collection.clear-selection", "select none", "esc").WithSecondary(),
		MoveUp:         key.New("collection.move-up", "move up", "alt+up").WithSecondary(),
		MoveDown:       key.New("collection.move-down", "move down", "alt+down").WithSecondary(),
		Outdent:        key.New("collection.outdent", "move out", "alt+left").WithSecondary(),
		Indent:         key.New("collection.indent", "move in", "alt+right").WithSecondary(),
	}
}

// Typing returns km for use while something above the rows, for example a
// filter, takes the text that's typed. It keeps only the keys that don't
// type text and that move the cursor or mark a range by a row or a page. The
// arrows still move the cursor, but letters, space, home, end, enter and esc
// go to what takes the text.
func (km KeyMap) Typing() KeyMap {
	for _, b := range []*key.Binding{&km.Up, &km.Down, &km.PageUp, &km.PageDown, &km.ExtendUp, &km.ExtendDown} {
		*b = untyped(*b)
	}
	for _, b := range []*key.Binding{
		&km.Home, &km.End, &km.Left, &km.Right, &km.Expand, &km.Collapse, &km.Activate, &km.Toggle,
		&km.ExtendHome, &km.ExtendEnd, &km.ExtendLeft, &km.ExtendRight, &km.SelectAll, &km.ClearSelection,
		&km.MoveUp, &km.MoveDown, &km.Outdent, &km.Indent,
	} {
		*b = b.WithDisabled(true)
	}
	return km
}

// untyped returns b without the keys that type text, and without them in its
// help. For example, "↑/k" becomes "↑".
func untyped(b key.Binding) key.Binding {
	var gone []string
	keys := slices.DeleteFunc(slices.Clone(b.Keys), func(k string) bool {
		if key.TypesText(k) {
			gone = append(gone, k)
			return true
		}
		return false
	})
	if b.Help != "" && len(gone) > 0 {
		parts := slices.DeleteFunc(strings.Split(b.Help, "/"), func(p string) bool { return slices.Contains(gone, p) })
		b.Help = strings.Join(parts, "/")
	}
	return b.WithKeys(keys...)
}

// Register the keys, so that a [key.Map] knows the collection's IDs. A tree and
// a grid use the same keys for different things. No collection is both, so they
// are registered apart, for those keys not to be reported as conflicts.
var _, _ = key.Register(without("collection.left", "collection.right")),
	key.Register(without("collection.expand", "collection.collapse"))

// without returns the default bindings but for those with the given IDs.
func without(ids ...string) []key.Binding {
	return slices.DeleteFunc(key.All(DefaultKeyMap()), func(b key.Binding) bool { return slices.Contains(ids, b.ID) })
}

// handlers returns the collection's key bindings, for its node. Before a
// binding runs, it syncs with the frame on screen, which frame returns.
// frame may be nil.
func (m *Model) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.keys.Get()
	do := func(b key.Binding, fn func() tea.Cmd) key.Handler {
		return key.Do(b, func() tea.Cmd {
			if frame != nil {
				m.sync(frame())
			}
			return fn()
		})
	}
	some := func() bool { return m.count() > 0 }
	hs := []key.Handler{
		do(km.Up, func() tea.Cmd { return m.StepLines(-1) }).When(some),
		do(km.Down, func() tea.Cmd { return m.StepLines(1) }).When(some),
	}
	// Bind only the keys the collection can use, so that help lists no
	// others.
	if m.gridded() {
		hs = append(hs,
			do(km.Left, func() tea.Cmd { return m.Step(-1) }).When(some),
			do(km.Right, func() tea.Cmd { return m.Step(1) }).When(some),
		)
	}
	hs = append(hs,
		do(km.PageUp, func() tea.Cmd { return m.StepLines(-m.Page()) }).When(some),
		do(km.PageDown, func() tea.Cmd { return m.StepLines(m.Page()) }).When(some),
		do(km.Home, m.Home).When(some),
		do(km.End, m.End).When(some),
		do(km.Activate, m.Activate).When(func() bool {
			return m.cur >= 0 && m.cur < m.count() && m.selectable(m.cur)
		}),
	)
	if !m.flat {
		hs = append(hs, do(km.Expand, m.Expand).When(some), do(km.Collapse, m.Collapse).When(some))
	}
	if m.mode != SelectNone {
		hs = append(hs, do(km.Toggle, m.Toggle).When(func() bool {
			return m.cur >= 0 && m.cur < m.count() && m.selectable(m.cur)
		}))
	}
	if m.mode == SelectMultiple {
		hs = append(hs,
			do(km.ExtendUp, func() tea.Cmd { return m.extend(func() tea.Cmd { return m.StepLines(-1) }) }).When(some),
			do(km.ExtendDown, func() tea.Cmd { return m.extend(func() tea.Cmd { return m.StepLines(1) }) }).When(some),
			do(km.ExtendHome, func() tea.Cmd { return m.extend(m.Home) }).When(some),
			do(km.ExtendEnd, func() tea.Cmd { return m.extend(m.End) }).When(some),
			do(km.SelectAll, m.SelectAll).When(some),
			do(km.ClearSelection, m.ClearSelection).When(func() bool { return len(m.selected) > 0 }),
		)
		if m.gridded() {
			hs = append(hs,
				do(km.ExtendLeft, func() tea.Cmd { return m.extend(func() tea.Cmd { return m.Step(-1) }) }).When(some),
				do(km.ExtendRight, func() tea.Cmd { return m.extend(func() tea.Cmd { return m.Step(1) }) }).When(some),
			)
		}
	}
	if m.movable && !m.gridded() {
		can := func() bool { _, ok := m.movableRow(); return ok }
		hs = append(hs,
			do(km.MoveUp, func() tea.Cmd { return m.shift(-1) }).When(can),
			do(km.MoveDown, func() tea.Cmd { return m.shift(1) }).When(can),
		)
		if !m.flat {
			hs = append(hs, do(km.Outdent, m.outdent).When(can), do(km.Indent, m.indent).When(can))
		}
	}
	// The program's own bindings go before typing ahead, which takes every
	// letter that's left.
	hs = append(hs, m.extra...)
	if m.typeahead {
		hs = append(hs, key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) {
			if !key.IsText(msg) || msg.Text == " " {
				return nil, false
			}
			return m.typeAhead(msg.Text)
		}))
	}
	return hs
}

// HandleKey handles key press k with the collection's keys, and reports
// whether it used it. f is the frame on screen, which tells how many rows
// are in sight.
//
// It's for a program that routes keys itself. With [bloom.Root.Update], keys
// already reach the collection's node. HandleKey does what [key.Run] does,
// so a binding rebound to a sequence of keys works only through the Root.
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	m.sync(f)
	return key.Run(k, m.handlers(nil)...)
}
