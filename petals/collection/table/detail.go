// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/collection"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Detail lets each row open to show details under it, for more of the row
// than its columns have room for. fn returns what to draw for a row, and
// it's drawn across the table. A click on the arrow before the row, or the
// [KeyMap] Open key, opens and closes the row. Any number of rows can be
// open. fn is called only for open rows in sight. With nil, the default, no
// rows open.
//
// The details are as tall as they ask to be. Something that fills the room
// it's given, for example another table, needs a fixed height: put it in a
// [bloom.Fixed] of a column. If the details are taller than the table, their
// end can't be reached: put long ones in a [bloom.Scroll] of a fixed height.
//
// A click on the details only moves the cursor to their row. Anything inside
// that handles clicks, for example a button, gets its own. The filter
// doesn't match text in the details.
func (m *Model[T]) Detail(fn func(row T) bloom.Child) *Model[T] { m.detail = fn; return m }

// Openable sets fn to report which rows have details to open. Rows without
// them have no arrow. Without Openable, every row can open.
func (m *Model[T]) Openable(fn func(row T) bool) *Model[T] { m.canOpen = fn; return m }

// Open opens the row with key k, or closes it if open is false. The row
// keeps that state while the filter or a folded group hides it, and when the
// rows are given again, until the row is gone. It doesn't run OnOpen.
func (m *Model[T]) Open(k string, open bool) *Model[T] {
	if open {
		m.open[k] = true
	} else {
		delete(m.open, k)
	}
	return m
}

// OpenAll opens every row, or closes them all if open is false. It doesn't
// run OnOpen.
func (m *Model[T]) OpenAll(open bool) *Model[T] {
	clear(m.open)
	if open {
		for i := range m.data {
			m.open[m.keyOf(i)] = true
		}
	}
	return m
}

// Opened reports whether the row with key k is set open, by [Model.Open], a
// key or a click on its arrow. A row that [Model.Openable] rules out can be
// set open, but shows no details.
func (m *Model[T]) Opened(k string) bool { return m.open[k] }

// ToggleOpen opens or closes the row with key k, if it can be opened, as a
// click on its arrow does. For example, call it from [Model.OnActivate] to
// open the row activated. Unlike [Model.Open], it runs OnOpen.
func (m *Model[T]) ToggleOpen(k string) tea.Cmd {
	if e, ok := m.entryAt(k); ok {
		return m.toggleOpen(k, e)
	}
	return nil
}

// OnOpen sets fn to run when a click, a key or [Model.ToggleOpen] opens or
// closes a row. Use it, for example, to read what the row's details show.
// Without it, the table sends an [OpenMsg].
func (m *Model[T]) OnOpen(fn func(msg OpenMsg[T]) tea.Cmd) *Model[T] { m.onOpen = fn; return m }

// OpenMsg reports that a row was opened or closed. It's sent when
// [Model.OnOpen] isn't set.
type OpenMsg[T any] struct {
	Event[T]

	// Open is whether the row is open now.
	Open bool
}

// openable reports whether the row of entry e has details to open.
func (m *Model[T]) openable(e entry) bool {
	return m.detail != nil && e.row >= 0 && (m.canOpen == nil || m.canOpen(m.data[e.row]))
}

// toggleOpen is [Model.ToggleOpen] for the row with key k and entry e.
func (m *Model[T]) toggleOpen(k string, e entry) tea.Cmd {
	if !m.openable(e) {
		return nil
	}
	m.Open(k, !m.open[k])
	msg := OpenMsg[T]{Event: m.event(e), Open: m.open[k]}
	if m.onOpen != nil {
		return m.onOpen(msg)
	}
	return func() tea.Msg { return msg }
}

// openKey opens or closes the row under the cursor, as the [KeyMap] Open key
// does.
func (m *Model[T]) openKey() tea.Cmd {
	e, k, _ := m.cursorEntry()
	return m.toggleOpen(k, e)
}

// canOpenKey reports whether the row under the cursor can be opened.
func (m *Model[T]) canOpenKey() bool {
	e, _, ok := m.cursorEntry()
	return ok && m.openable(e)
}

// closeGone removes rows that no longer exist from the set of open rows.
func (m *Model[T]) closeGone() {
	if len(m.open) == 0 {
		return
	}
	left, still := len(m.open), make(map[string]bool, len(m.open))
	for i := 0; i < len(m.data) && left > 0; i++ {
		if k := m.keyOf(i); m.open[k] && !still[k] {
			still[k] = true
			left--
		}
	}
	m.open = still
}

// openHandlers returns the handlers for the arrow of the row with key k. A
// click moves the cursor to the row, and opens or closes it.
func (m *Model[T]) openHandlers(k string) []on.Handler {
	return []on.Handler{
		on.Click(func() tea.Cmd {
			if m.edit != nil {
				return nil
			}
			moved, ok := m.moveOnto(k)
			if !ok {
				return nil
			}
			return tea.Batch(moved, m.ToggleOpen(k))
		}),
		// Each click opens or closes the row. Without this handler, the second of
		// two quick clicks would also count as a double click on the row.
		on.DoubleClick(func() tea.Cmd { return nil }),
	}
}

// moveOnto moves the cursor to the row with key k, for a click on something in
// that row. It runs OnMove if the cursor was on another row. It returns false
// if the row is gone since it was drawn.
func (m *Model[T]) moveOnto(k string) (tea.Cmd, bool) {
	if _, at, ok := m.cursorEntry(); ok && at == k {
		return nil, true
	}
	if !m.rows.SetCursor(k) {
		return nil, false
	}
	return m.moved(), true
}

// arrowWidth returns the width of the arrow that marks rows that can open.
func (s *Styles) arrowWidth(method ansi.Method) int {
	return max(method.StringWidth(s.Rows.Expanded), method.StringWidth(s.Rows.Collapsed))
}

// under returns what the collection draws under a row. In the table's own
// look, that's the details of an open row, from under its arrow to the
// table's right edge. A row kept at the top has none (see [Model.Sticky]). In
// a table with guides, the gap between rows goes under them. A program that
// uses [Model.Parts] draws the details itself, so under returns nil.
func (m *Model[T]) under(cr collection.Row) bloom.Child {
	if m.custom {
		return nil
	}
	var details bloom.Child
	if !cr.Stuck {
		details = m.details(cr)
	}
	gap := m.guideGap(&cr)
	switch {
	case gap == nil:
		return details
	case details == nil:
		return gap
	}
	return bloom.Column(bloom.Auto(details), bloom.Auto(gap))
}

// details returns the details of the row cr, or nil if it isn't open.
func (m *Model[T]) details(cr collection.Row) bloom.Child {
	e, ok := m.entryOf(cr.Source, cr.Index)
	if !ok || !m.open[cr.Key] || !m.openable(e) {
		return nil
	}
	c := m.detail(m.data[e.row])
	if c == nil {
		return nil
	}
	return bloom.Row(
		bloom.Fixed(max(m.laid.gutter-m.drawn.arrowWidth(m.method), 0), nil),
		bloom.Fill(bloom.Box(m.drawn.Detail, c)),
	).On(m.rightClick(TargetRow, cr.Key, e, -1))
}
