// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// paneSizes says how wide each pane is. A pane has a fixed width, or grows by
// weight to share what is left, down to a minimum. Panes with a collapse
// priority collapse as the terminal narrows, lowest first.
var paneSizes = map[bloom.ID]struct {
	fixed    int
	grow     int
	min      int
	collapse int
}{
	paneTints:    {fixed: 30, collapse: 2},
	paneActivity: {grow: 4, min: 30},
	panePalette:  {grow: 3, min: 28, collapse: 1},
	paneServices: {grow: 3, min: 26},
}

// glide moves panes to their new places and sizes as they are zoomed. It also
// makes a dragged pane trail the pointer a little, and glide into its place
// when dropped.
var glide = anim.Spring(14, 0.85)

// flight moves the panes that make way for a dragged pane. Their cells take
// off from where they were and land where they go, over this duration.
var flight = []anim.Option{anim.Duration(800 * time.Millisecond), anim.Ease(anim.Linear)}

// dragLayer returns a layer that floats the dragged pane under the pointer,
// over a shadow. The pointer stays where it grabbed the pane. The layer has
// the pane's ID, so its animation continues from the pane's place in the row.
// When the pane is dropped, its animation continues from the layer in the
// same way.
func (m *model) dragLayer() bloom.LayerNode {
	at := m.at.Sub(m.grab)
	return bloom.Layer(m.pane(m.dragging)).
		Anchor(bloom.Start, bloom.Start).
		Offset(at.X, at.Y).
		Size(m.size.X, m.size.Y).
		Shadow(2, 1, fx.Recolor{Fg: m.st.shadow, Bg: m.st.shadow}).
		ID(m.dragging).
		Animate(glide)
}

// slot returns the place of pane id in the row. The pane shares the width, or
// takes all of it while zoomed, or none while another pane is zoomed. While
// the pane is dragged, its place is left empty, and the other panes fly into
// the space it leaves as it moves along the row.
func (m *model) slot(id bloom.ID) bloom.SlotNode {
	if id == m.dragging {
		size := paneSizes[id]
		return bloom.Grow(size.grow, nil).Min(size.min)
	}

	pane, size := m.pane(id), paneSizes[id]
	s := bloom.Fill(pane)
	switch {
	case m.zoomed.IsZero() && size.fixed > 0:
		s = bloom.Fixed(size.fixed, pane)
	case m.zoomed.IsZero():
		s = bloom.Grow(size.grow, pane).Min(size.min)
	case m.zoomed != id:
		s = bloom.Fixed(0, pane)
	}
	if m.zoomed.IsZero() && size.collapse > 0 {
		s = s.Collapsible(size.collapse)
	}
	if id == paneTints || m.zooming {
		return s.ID(id).Animate(glide)
	}
	return s.ID(id).Animate(flight...).MoveWith(fx.Fly{Seed: uint32(len(id))}) //nolint:gosec // IDs are short.
}

// pane returns pane id: its content in a box, under its title. The title can
// be dragged to move the pane, and double clicked to zoom it. The sidebar's
// title does neither.
func (m *model) pane(id bloom.ID) bloom.Child {
	var body bloom.Child
	switch id {
	case paneTints:
		body = tintList{st: &m.st, current: m.tint, pick: m.switchTint}
	case paneActivity:
		body = &m.activity
	case panePalette:
		body = palette{st: &m.st}
	case paneServices:
		body = &m.services
	}

	box, title := m.st.pane, m.st.title
	if id == m.dragging {
		// A lifted pane has its own background, to cover the panes beneath
		// it.
		box, title = m.st.lifted, m.st.grabbed
	}

	head := bloom.Text(string(id)).Style(title)
	if id != paneTints {
		// The title has its own ID. With it, bloom keeps following the drag
		// when the pane moves from the row to its own layer.
		head = bloom.Text("⠿ "+string(id)).Style(title).HoverStyle(m.st.grabbed).ID(id.Sub("title")).On(
			on.Drag(func(e on.Event) tea.Cmd { return m.drag(id, e) }),
			on.DoubleClick(func() tea.Cmd { return m.zoom(id) }),
		)
	}
	return bloom.Box(box, bloom.Column(head, bloom.Fixed(1, nil), bloom.Fill(body)))
}

// drag handles a drag of pane id's title. It lifts the pane out of the row,
// to float under the pointer, and moves the pane's slot in the row to where
// the pointer is. The other panes fly out of the way. When the pane is
// dropped, it glides into its slot. If the drag is canceled, that's the slot it
// came from.
func (m *model) drag(id bloom.ID, e on.Event) tea.Cmd {
	if e.Done {
		if e.Canceled && !m.dragging.IsZero() {
			m.order = m.before
		}
		m.dragging = ""
		return nil
	}
	if m.dragging.IsZero() {
		// A press is not a drag until the pointer moves.
		r, ok := m.ui.Frame().Rect(id)
		if !ok || !m.zoomed.IsZero() || e.Screen == e.Start {
			return nil
		}
		m.dragging, m.grab, m.size, m.zooming = id, e.Start.Sub(r.Min), r.Size(), false
		m.before = m.order
	}
	m.at = e.Screen

	// Find the pane's new place in the order. It goes after the last pane on
	// screen whose middle is left of the pointer. If there is none, it goes
	// before the first pane on screen. Panes that are collapsed out of sight
	// don't count, so they keep their places around it.
	others := slices.DeleteFunc(slices.Clone(m.order), func(p bloom.ID) bool { return p == id })
	i, placed := slices.Index(m.order, id), false
	for j, p := range others {
		r, ok := m.ui.Frame().Rect(p)
		switch {
		case !ok:
		case (r.Min.X+r.Max.X)/2 < e.Screen.X:
			i, placed = j+1, true
		case !placed:
			i, placed = j, true
		}
	}
	m.order = slices.Insert(others, i, id)
	return nil
}

// zoom gives pane id the full width. If it already has that, zoom gives the
// other panes their width back.
func (m *model) zoom(id bloom.ID) tea.Cmd {
	m.zooming = true
	if m.zoomed == id {
		m.zoomed = ""
		return nil
	}
	m.zoomed = id
	return m.toast.notify("⤢ " + string(id))
}
