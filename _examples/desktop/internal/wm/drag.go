// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package wm

import (
	"fmt"
	"image"

	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// grab is the state of a window being dragged by its title bar, or resized by
// its corner.
type grab struct {
	win   *Window
	from  image.Rectangle // where the window was drawn when the button went down
	rect  image.Rectangle // the window's Rect and snap then, to put back if the drag is canceled
	snap  snap
	moved bool // whether the pointer has moved since then
	zone  snap // where the window snaps to if dropped now
}

// zoneAt returns where a window snaps to if it is dropped with the pointer at
// p. Against the top of the desktop, it fills the desktop. Against either
// side, it fills that half.
func (m *Manager) zoneAt(p image.Point) snap {
	d := m.desk()
	switch {
	case p.Y <= d.Min.Y:
		return snapMax
	case p.X <= d.Min.X:
		return snapLeft
	case p.X >= d.Max.X-1:
		return snapRight
	default:
		return snapNone
	}
}

// mover returns the drag handler of the title bar of w. It moves the window
// by as much as the pointer has moved since the button went down.
func (m *Manager) mover(w *Window) on.Handler {
	return on.Drag(func(e on.Event) tea.Cmd {
		if e.Canceled {
			return m.putBack(w)
		}
		g := m.grabbed(w, e)
		if g == nil {
			return nil
		}
		if w.snap != snapNone {
			// Dragging a maximized or snapped window tears it off, at its own
			// size. Place it so that the pointer stays the same fraction of
			// the way along the title bar.
			x := e.Screen.X - (e.Start.X-g.from.Min.X)*w.Rect.Dx()/max(g.from.Dx(), 1)
			at := image.Pt(x, g.from.Min.Y).Sub(e.Screen.Sub(e.Start))
			g.from, w.snap = image.Rectangle{Min: at, Max: at.Add(w.Rect.Size())}, snapNone
		}
		// Move the window on a release too. Motion is throttled, so the
		// release can be somewhere that no motion event reported.
		w.Rect = g.from.Add(e.Screen.Sub(e.Start))
		if e.Done {
			g.zone = m.zoneAt(e.Screen)
			return m.drop(false)
		}
		m.status(fmt.Sprintf("moving %s: %d,%d", w.Title, w.Rect.Min.X, w.Rect.Min.Y))
		return m.aim(m.zoneAt(e.Screen))
	})
}

// resizer returns the drag handler of the corner of w, which resizes the
// window.
func (m *Manager) resizer(w *Window) on.Handler {
	return on.Drag(func(e on.Event) tea.Cmd {
		if e.Canceled {
			return m.putBack(w)
		}
		g := m.grabbed(w, e)
		if g == nil {
			return nil
		}
		r := g.from
		r.Max = r.Max.Add(e.Screen.Sub(e.Start))
		w.Rect, w.snap = w.fit(r), snapNone
		if e.Done {
			return m.drop(true)
		}
		m.status(fmt.Sprintf("resizing %s: %d×%d", w.Title, w.Rect.Dx(), w.Rect.Dy()))
		return nil
	})
}

// grabbed returns the grab of w for drag event e. It starts the grab when the
// button goes down.
//
// It returns nil while the window should not follow the pointer, which is
// until the pointer has moved. A click or a double click on a title bar
// therefore leaves the window where it is.
func (m *Manager) grabbed(w *Window, e on.Event) *grab {
	g := m.grab
	if g == nil || g.win != w {
		if !e.Done {
			// Start from where the window was drawn in the frame that was
			// pressed on. A window that is still gliding hasn't reached its
			// final place. The window then moves by exactly as much as the
			// pointer does.
			from, _ := m.frame().Rect(w.id)
			m.grab = &grab{win: w, from: from, rect: w.Rect, snap: w.snap}
		}
		return nil
	}
	g.moved = g.moved || e.Screen != e.Start
	if !g.moved {
		if e.Done {
			m.grab = nil
		}
		return nil
	}
	return g
}

// putBack ends the grab of w when its drag is canceled. The window goes back to
// where it was, at the size it had.
func (m *Manager) putBack(w *Window) tea.Cmd {
	g := m.grab
	if g == nil || g.win != w {
		return nil
	}
	m.grab = nil
	if g.moved {
		w.Rect, w.snap = g.rect, g.snap
		m.status("put back " + w.Title)
	}
	return m.preview.Hide()
}

// aim shows a preview of where a dragged window would snap to if dropped in
// zone z. It hides the preview if the window wouldn't snap.
func (m *Manager) aim(z snap) tea.Cmd {
	if z == m.grab.zone {
		return nil
	}
	m.grab.zone = z
	if z == snapNone {
		return m.preview.Hide()
	}
	m.target = m.place(&Window{snap: z})
	return m.preview.Show()
}

// drop ends the grab of a window that was moved or resized. The window stays
// where it was let go. A window that was moved snaps instead if it was
// dropped against an edge.
func (m *Manager) drop(resize bool) tea.Cmd {
	g := m.grab
	m.grab = nil
	w := g.win
	w.Rect = m.clamp(w.Rect)
	switch {
	case resize:
		m.status(fmt.Sprintf("resized %s to %d×%d", w.Title, w.Rect.Dx(), w.Rect.Dy()))
	case g.zone != snapNone:
		w.snap = g.zone
		m.status(fmt.Sprintf("snapped %s to %s", w.Title, g.zone))
	default:
		m.status(fmt.Sprintf("dropped %s at %d,%d", w.Title, w.Rect.Min.X, w.Rect.Min.Y))
	}
	return m.preview.Hide()
}
