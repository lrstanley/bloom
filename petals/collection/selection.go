// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"
)

// Selected returns the keys of the selected items, in the order of the
// source. It includes items that a filter or a collapsed branch hides.
func (m *Model) Selected() []string {
	if len(m.selected) == 0 || m.src == nil {
		return nil
	}
	out := make([]string, 0, len(m.selected))
	walkKeys(m.src, func(k string) bool {
		if _, ok := m.selected[k]; ok {
			out = append(out, k)
		}
		return len(out) < len(m.selected)
	})
	return out
}

// SelectedLen returns how many items are selected. Unlike [Model.Selected],
// it doesn't walk the source.
func (m *Model) SelectedLen() int { return len(m.selected) }

// IsSelected reports whether the item with key k is selected.
func (m *Model) IsSelected(k string) bool {
	_, ok := m.selected[k]
	return ok
}

// SetSelected selects the items with keys ks, and no others. A single
// selection takes only the first key. Keys that aren't in the source are
// ignored. It doesn't run OnSelect.
//
// The next range that the user marks starts at the cursor. If OnSelect calls
// SetSelected, for example to take away some of what was just marked, the range
// being marked goes on instead.
func (m *Model) SetSelected(ks ...string) *Model {
	clear(m.selected)
	if !m.telling {
		m.anchor, m.base = "", nil
	}
	if m.mode == SelectNone {
		return m
	}
	for _, k := range ks {
		m.selected[k] = struct{}{}
		if m.mode == SelectSingle {
			break
		}
	}
	m.prune() // drop keys that aren't in the source
	m.settle()
	return m
}

func (m *Model) selectionChanged() tea.Cmd {
	// Every selected key is in the source, so a single key needs no walk to
	// put it in order.
	var keys []string
	if len(m.selected) > 1 {
		keys = m.Selected()
	} else {
		keys = slices.Collect(maps.Keys(m.selected))
	}
	msg := SelectMsg{ID: m.id, Keys: keys}
	if m.onSelect != nil {
		m.telling = true
		defer func() { m.telling = false }()
		return m.onSelect(msg)
	}
	return send(msg)
}

// selectable reports whether row j can be selected.
func (m *Model) selectable(j int) bool {
	r := m.rowAt(j)
	return !r.has(rowDisabled) && !r.has(rowInert)
}

// markable reports whether marking a range, or marking all, marks row j. The
// row must be selectable. If marking a branch marks everything inside it, a
// branch that a filter shows only for the matches under it is left out.
func (m *Model) markable(j int) bool {
	return m.selectable(j) && (!m.cascading() || !m.rowAt(j).has(rowAncestor))
}

// Toggle selects the item under the cursor. In a multiple selection, it
// marks the item or takes its mark off, and a range of marks then starts
// from it.
func (m *Model) Toggle() tea.Cmd {
	if m.cur < 0 || !m.selectable(m.cur) {
		return nil
	}
	switch m.mode {
	case SelectSingle:
		return m.choose(m.cur)
	case SelectMultiple:
		k := m.keyAt(m.cur)
		_, on := m.selected[k]
		m.mark(m.cur, !on)
		m.anchor, m.anchorAt, m.base = k, m.cur, nil
		return m.selectionChanged()
	case SelectNone:
	}
	return nil
}

// extend moves the cursor by calling move. In a multiple selection, it also
// marks every row from where the range started to the cursor, on top of the
// marks there were when it started.
func (m *Model) extend(move func() tea.Cmd) tea.Cmd {
	if m.mode != SelectMultiple {
		return move()
	}
	if m.anchorRow() < 0 {
		if m.cur >= 0 {
			m.anchor, m.anchorAt = m.keyAt(m.cur), m.cur
		}
		m.base = nil
	}
	if m.base == nil {
		m.base = maps.Clone(m.selected)
	}
	cmd := move()
	return tea.Batch(cmd, m.markRange())
}

// markRange marks the rows from the anchor to the cursor, on top of base.
func (m *Model) markRange() tea.Cmd {
	from := m.anchorRow()
	if from < 0 || m.cur < 0 {
		return nil
	}
	lo, hi := min(from, m.cur), max(from, m.cur)
	next := make(map[string]struct{}, len(m.base)+hi-lo+1)
	maps.Copy(next, m.base)
	for j := lo; j <= hi; j++ {
		if m.markable(j) {
			next[m.keyAt(j)] = struct{}{}
		}
	}
	was := m.selected
	m.selected = next
	m.settle()
	if maps.Equal(was, m.selected) {
		return nil
	}
	return m.selectionChanged()
}

// anchorRow returns the row the anchor is on, or -1. It searches for the
// anchor only when it's no longer where it was last found.
func (m *Model) anchorRow() int {
	if m.anchor == "" {
		return -1
	}
	if j := m.anchorAt; j >= 0 && j < m.count() && m.keyAt(j) == m.anchor {
		return j
	}
	m.anchorAt = m.find(m.anchor)
	return m.anchorAt
}

// SelectAll marks every item shown that can be marked. It does nothing
// outside a multiple selection.
func (m *Model) SelectAll() tea.Cmd {
	if m.mode != SelectMultiple {
		return nil
	}
	was := len(m.selected)
	for j := range m.count() {
		if m.markable(j) {
			m.selected[m.keyAt(j)] = struct{}{}
		}
	}
	m.settle()
	m.anchor, m.base = "", nil
	if len(m.selected) == was {
		return nil
	}
	return m.selectionChanged()
}

// ClearSelection clears the selection.
func (m *Model) ClearSelection() tea.Cmd {
	m.anchor, m.base = "", nil
	if len(m.selected) == 0 {
		return nil
	}
	clear(m.selected)
	clear(m.marksIn)
	return m.selectionChanged()
}

// Cascade sets whether marking a branch of a tree marks everything inside
// it, in a multiple selection. It's on by default. When it's off, each item
// is marked on its own.
//
// When it's on, taking a branch's mark off also takes the marks off
// everything inside it, and off the branches it's in. A branch is marked
// while everything inside it that can be marked is, and shows [Styles]
// Partial while only some of it is. If a branch is marked before its
// children are known, they are marked once they are known.
//
// Marking a range, or marking all, leaves out branches that a filter shows
// only for the matches under them.
func (m *Model) Cascade(cascade bool) *Model {
	m.cascade = cascade
	m.settle()
	return m
}

// cascading reports whether marking a branch now marks what's inside it.
func (m *Model) cascading() bool { return m.cascade && m.mode == SelectMultiple && !m.flat }

// mark marks row j, or takes its mark off. With cascade, taking a mark off
// also takes it off everything inside the row, and off the branches the row
// is in.
func (m *Model) mark(j int, on bool) {
	k := m.keyAt(j)
	if on {
		m.selected[k] = struct{}{}
	} else {
		delete(m.selected, k)
	}
	if m.cascading() && !on {
		r := m.rowAt(j)
		if kids := r.src.Item(r.i).Children; kids != nil {
			walkKeys(kids, func(k string) bool {
				delete(m.selected, k)
				return true
			})
		}
		for p := r.parent; p >= 0; p = m.rowAt(p).parent {
			delete(m.selected, m.keyAt(p))
		}
	}
	m.settle() // with cascade, marks what's inside it, and maybe its branches
}

// settle completes the marks of a multiple selection in a tree. With
// cascade, it marks everything inside a marked branch, and marks a branch
// once everything inside it is marked. It also counts how many items are
// marked inside each branch.
func (m *Model) settle() {
	clear(m.marksIn)
	if m.mode != SelectMultiple || len(m.selected) == 0 || m.src == nil || m.flat {
		return
	}
	m.settleIn(m.src, false)
}

// settleIn settles the items of src. under is set if they are inside a
// marked branch. all reports whether every item that can be marked is, with
// at least one that can be. n is how many are marked, counting the items
// inside them.
func (m *Model) settleIn(src Source, under bool) (all bool, n int) {
	cascade := m.cascading()
	all, some := true, false
	for i := range src.Len() {
		it := src.Item(i)
		if it.Inert {
			continue
		}
		k := it.key()
		_, on := m.selected[k]
		if !it.Disabled {
			some = true
			if under && cascade && !on {
				m.selected[k], on = struct{}{}, true
			}
		}
		if kids := it.Children; kids != nil && kids.Len() > 0 {
			full, in := m.settleIn(kids, on || (under && it.Disabled))
			if full && cascade && !on && !it.Disabled {
				m.selected[k], on = struct{}{}, true
			}
			if in > 0 {
				m.marksIn[k] = in
			}
			n += in
		}
		switch {
		case on:
			n++
		case !it.Disabled:
			all = false
		}
	}
	return all && some, n
}

// topSelected returns the same keys as [Model.Selected], without the items
// inside a selected branch, because they move with the branch.
func (m *Model) topSelected() []string {
	if len(m.selected) == 0 || m.src == nil {
		return nil
	}
	var out []string
	var visit func(src Source)
	visit = func(src Source) {
		for i := range src.Len() {
			it := src.Item(i)
			k := it.key()
			if _, ok := m.selected[k]; ok {
				out = append(out, k)
				continue
			}
			if it.Children != nil {
				visit(it.Children)
			}
		}
	}
	visit(m.src)
	return out
}
