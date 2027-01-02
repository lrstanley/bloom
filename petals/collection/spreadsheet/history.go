// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"maps"

	tea "charm.land/bubbletea/v2"
)

// maxUndo is how many changes can be undone.
const maxUndo = 200

// change is a text that a cell gets, and the one it had.
type change struct {
	at       Ref
	from, to string
}

// step is something that the user did, which is undone at once: changes of cells, or rows or columns
// that were inserted or deleted. Then the changes are of what that lost.
type step struct {
	cells  []change
	shift  shift
	widths map[int]int // those of columns that were deleted
}

// history is what the user did, and what was undone of it.
type history struct{ done, undone []step }

// add adds what was just done.
func (h *history) add(s step) {
	h.undone = nil
	if h.done = append(h.done, s); len(h.done) > maxUndo {
		h.done = append(h.done[:0], h.done[1:]...)
	}
}

// apply changes cells as the user asked. All of it is undone at once.
func (v *View) apply(cs []change) tea.Cmd {
	kept := cs[:0]
	for _, c := range cs {
		if c.from = v.sheet.Text(c.at); c.from != c.to && c.at.valid() {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	v.sheet.replace(kept, func(c change) string { return c.to })
	v.past.add(step{cells: kept})
	return v.changed(bounds(kept))
}

// changed tells the program what changed.
func (v *View) changed(r Range) tea.Cmd {
	msg := ChangeMsg{ID: v.id, Range: r}
	if v.onChange != nil {
		return v.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// bounds returns the range that all changes are in.
func bounds(cs []change) Range {
	r := Range{cs[0].at, cs[0].at}
	for _, c := range cs[1:] {
		r.From = Ref{min(r.From.Col, c.at.Col), min(r.From.Row, c.at.Row)}
		r.To = Ref{max(r.To.Col, c.at.Col), max(r.To.Row, c.at.Row)}
	}
	return r
}

// CanUndo reports whether there's something to undo.
func (v *View) CanUndo() bool { return len(v.past.done) > 0 }

// CanRedo reports whether there's something that was undone.
func (v *View) CanRedo() bool { return len(v.past.undone) > 0 }

// Undo undoes the last thing that the user did to the cells, and selects those. It does nothing during an
// edit.
func (v *View) Undo() tea.Cmd {
	s, ok := v.take(&v.past.done, &v.past.undone)
	if !ok {
		return nil
	}
	if s.shift.n == 0 {
		return v.replaced(s.cells, func(c change) string { return c.from })
	}
	all := v.extent()
	v.shift(s.shift.back())
	v.sheet.replace(s.cells, func(c change) string { return c.from })
	maps.Copy(v.widths, s.widths)
	return v.shifted(s.shift, all)
}

// Redo does again what was last undone.
func (v *View) Redo() tea.Cmd {
	s, ok := v.take(&v.past.undone, &v.past.done)
	if !ok {
		return nil
	}
	if s.shift.n == 0 {
		return v.replaced(s.cells, func(c change) string { return c.to })
	}
	all := v.extent()
	v.shift(s.shift)
	return v.shifted(s.shift, all)
}

// take moves the last step from one list to another, and returns it.
func (v *View) take(from, to *[]step) (s step, ok bool) {
	n := len(*from)
	if n == 0 || v.edit != nil {
		return s, false
	}
	s = (*from)[n-1]
	*from, *to = (*from)[:n-1], append(*to, s)
	return s, true
}

// replaced writes one of the texts of each change, and selects the cells.
func (v *View) replaced(cs []change, text func(change) string) tea.Cmd {
	v.sheet.replace(cs, text)
	r := bounds(cs)
	cmd := v.changed(r)
	return tea.Batch(cmd, v.moving(func() { v.Select(Range{r.To, r.From}) }))
}
