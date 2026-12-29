// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// Fold folds group g, hiding its rows under its heading, or shows them again
// if folded is false. If the cursor is on one of the hidden rows, it moves
// to the heading. A filter still shows the rows it matches in a folded
// group, and the footer still counts them all.
//
// A group stays folded when the rows are given again. A group that doesn't
// exist yet can be folded too, and is then folded when it first shows.
func (m *Model[T]) Fold(g string, folded bool) *Model[T] {
	if folded {
		m.folded[g] = true
	} else {
		delete(m.folded, g)
	}
	if m.grouped() {
		m.rows.SetExpanded(groupKey(g), !folded)
	}
	return m
}

// Folded reports whether group g is folded.
func (m *Model[T]) Folded(g string) bool { return m.folded[g] }

// FoldAll folds every group, or shows all their rows if folded is false.
// When folding, a cursor on a row moves to the heading of the row's group.
//
// With [Model.Children], it collapses every row that has children, or expands
// them all. When collapsing, a cursor inside a row moves out to the top level.
func (m *Model[T]) FoldAll(folded bool) *Model[T] {
	if m.nest != nil {
		m.foldAllRows(folded)
		return m
	}
	in, inGroup := m.cursorGroup()
	ks := make([]string, 0, len(m.heads))
	for _, h := range m.heads {
		g := m.view[h].group
		ks = append(ks, groupKey(g))
		if folded {
			m.folded[g] = true
		}
	}
	if !folded {
		clear(m.folded)
	}
	m.rows.SetExpandedKeys(!folded, ks...)
	if folded && inGroup {
		m.rows.SetCursor(groupKey(in))
	}
	return m
}

// cursorGroup returns the group of the row or heading under the cursor, and
// whether there is one.
func (m *Model[T]) cursorGroup() (string, bool) {
	r, ok := m.rows.Cursor()
	if !ok || !m.grouped() {
		return "", false
	}
	e, ok := m.entryOf(r.Source, r.Index)
	return e.group, ok
}

// onHeading returns the group whose heading is under the cursor, and whether
// the cursor is on a heading.
func (m *Model[T]) onHeading() (string, bool) {
	r, ok := m.rows.Cursor()
	if !ok {
		return "", false
	}
	return groupOf(r.Key)
}

// foldKey folds the group that the cursor is in, or shows its rows again, as
// the [KeyMap] Fold key does. If rows nest, it folds the row under the cursor
// (see [Model.foldBranch]).
func (m *Model[T]) foldKey() tea.Cmd {
	if m.nest != nil {
		return m.foldBranch()
	}
	g, ok := m.cursorGroup()
	if !ok {
		return nil
	}
	m.Fold(g, !m.folded[g])
	return m.moved()
}

// foldAllKey folds every group if any group shows its rows, and otherwise
// shows them all, as the [KeyMap] FoldAll key does. If rows nest, it does the
// same with the rows that have children.
func (m *Model[T]) foldAllKey() tea.Cmd {
	if m.nest != nil {
		_, was, _ := m.cursorEntry()
		m.FoldAll(slices.ContainsFunc(m.branchKeys(), m.rows.Expanded))
		if _, k, _ := m.cursorEntry(); k == was {
			return nil
		}
		return m.moved()
	}
	m.FoldAll(slices.ContainsFunc(m.heads, func(h int) bool { return !m.folded[m.view[h].group] }))
	return m.moved()
}

// side runs the [KeyMap] Left key, for dir -1, or Right key, for dir 1. On a
// group's heading, left folds the group and right shows its rows. If rows
// nest, see [Model.branchSide]. Elsewhere, it moves a cell cursor or scrolls
// the columns.
func (m *Model[T]) side(dir int) tea.Cmd {
	if g, ok := m.onHeading(); ok {
		m.Fold(g, dir < 0)
		return nil
	}
	if m.nested() {
		if fn := m.branchSide(dir); fn != nil {
			return fn()
		}
		return nil
	}
	return m.step(dir)
}

// canSide reports whether the [KeyMap] Left key, for dir -1, or Right key,
// for dir 1, would do anything (see [Model.side]).
func (m *Model[T]) canSide(dir int) bool {
	if g, ok := m.onHeading(); ok {
		return m.folded[g] == (dir > 0)
	}
	if m.nested() {
		return m.branchSide(dir) != nil
	}
	return m.canStep(dir)
}
