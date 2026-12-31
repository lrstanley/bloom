// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
)

// retab updates the tabs after the sets or the search changed. Sets without a match
// can't be gone to.
func (m *Model) retab() {
	tabs := make([]nav.Tab[int], len(m.sets))
	for i := range m.sets {
		s := &m.sets[i]
		tabs[i] = nav.Tab[int]{Value: i, Label: s.label(), Disabled: m.hits[i] == 0, Why: "no match"}
		if s.Label != "" && s.Label != s.Name {
			tabs[i].Tip = s.Name
		}
	}
	m.tabs.SetTabs(tabs...)
}

// set returns the set that the cursor is in.
func (m *Model) set() int {
	if it := m.at(); it != nil {
		return it.set
	}
	return 0
}

// stepSet goes to the next set with a match, or with -1, to the one before.
func (m *Model) stepSet(dir int) tea.Cmd {
	for i := m.set() + dir; i >= 0 && i < len(m.sets); i += dir {
		if m.hits[i] > 0 {
			return m.goTo(i)
		}
	}
	return nil
}

// goTo moves the cursor to the first match in set i, and scrolls the set's heading to
// the top.
func (m *Model) goTo(i int) tea.Cmd {
	for j, at := range m.src.shown {
		if it := &m.src.all[at]; it.glyph != nil && it.set == i && it.hit {
			cmd := m.rows.MoveTo(j, 1)
			m.rows.RevealFrom(m.heading())
			return cmd
		}
	}
	return nil
}

// reveal brings the cursor into sight, if it isn't, with the heading of its set at the
// top rather than with the cursor at the bottom, so that what follows is in sight too.
func (m *Model) reveal() {
	r, ok := m.rows.Cursor()
	f := m.onScreen()
	if !ok || f == nil {
		return
	}
	v, _ := m.rows.Scrolled(f)
	if line := m.rows.LineOf(r.At, f); line < v.First || line >= v.First+v.Visible {
		m.rows.RevealFrom(m.heading())
	}
}

// heading returns the row of the heading that the cursor is under, or the first row
// without one.
func (m *Model) heading() int {
	r, _ := m.rows.Cursor()
	j := r.At
	for j > 0 && m.src.all[m.src.shown[j]].glyph != nil {
		j--
	}
	return j
}

// onScreen returns the frame on screen, or nil before the first one.
func (m *Model) onScreen() *bloom.Frame {
	if m.frame == nil {
		return nil
	}
	return m.frame()
}

// grid returns the columns that the glyphs go in.
func (m *Model) grid() collection.Grid {
	if m.drawn.Names {
		return collection.Grid{MinWidth: m.nameWidth, Gap: 1}
	}
	w := m.cellWidth()
	return collection.Grid{MinWidth: w, MaxWidth: w}
}

// cellWidth returns the cells of a glyph in the grid. There's a space before each
// glyph, and one after those that are narrower than the widest.
func (m *Model) cellWidth() int { return 1 + max(m.widest, 2) }
