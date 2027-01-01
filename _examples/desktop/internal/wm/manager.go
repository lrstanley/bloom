// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package wm is the desktop's window manager, in which every window is a
// layer of the desktop's overlay. The manager keeps the windows in stacking
// order, and a rectangle for each. It gives a window's rectangle to its layer
// with Place. Where a window was dropped is therefore only state, and the
// layers are built again from it for each frame. The window on top has the
// focus.
//
// Windows can be:
//
//   - dragged by their title bars, and stay where they are dropped
//   - resized from their bottom right corners
//   - brought to the front with a click
//   - minimized to the taskbar
//   - maximized with a double click on the title
//   - snapped to half of the desktop by dragging them against its left or
//     right edge, or made to fill it by dragging them against the top
//   - closed
//
// Windows glide, with Animate, when they are maximized, snapped, or moved
// with the keyboard. A dragged window follows the pointer cell for cell, so
// Animate is left off during a drag. Once the window is dropped, the
// animation continues from where the window is. A window let go against an
// edge therefore glides into its half of the desktop.
//
// A right click on a title bar opens the window's menu, in menu.go, and so does
// one on its button on the taskbar. While a window is resized, its size shows
// on its bottom edge.
//
// The keys, in keys.go, work on the window in front. Tab brings the next
// window to the front, the arrows move the window, and shift with the arrows
// resizes it. f maximizes it, m minimizes it, w closes it, and shift+f10 opens
// its menu.
package wm

import (
	"image"
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/theme"
	"bloomfx.dev/bloom/anim"
	tea "charm.land/bubbletea/v2"
)

// reach is how many cells of a window stay on the desktop when it is dragged
// off a side, so that its title bar can be grabbed again.
const reach = 10

// Manager is the window manager. Make one with [New].
type Manager struct {
	st    theme.Styles
	keys  Keys
	frame func() *bloom.Frame // returns the frame on screen, which says where windows were drawn

	// Active, if set, reports whether the window manager's keys work. The
	// desktop uses it to turn them off while it shuts down.
	Active func() bool

	w, h    int       // the size of the desktop
	windows []*Window // bottom to top: the last one is in front, with the focus
	nextSeq int
	grab    *grab
	preview anim.Presence   // the outline of where a dragged window would snap
	target  image.Rectangle // where the preview is, kept while it fades out
}

// New returns a window manager with no windows. frame returns the frame on
// screen, for example [bloom.Root.Frame].
func New(frame func() *bloom.Frame) *Manager {
	return &Manager{
		keys:    DefaultKeys(),
		frame:   frame,
		preview: anim.NewPresence(anim.Duration(120 * time.Millisecond)),
	}
}

// SetStyles sets the styles the window manager is drawn with. The manager
// keeps its own copy, which a [theme.ChangeMsg] in Update replaces.
func (m *Manager) SetStyles(st theme.Styles) *Manager {
	m.st = st
	return m
}

// Resize sets the size of the desktop, in cells. Windows are kept within
// reach on it.
func (m *Manager) Resize(w, h int) { m.w, m.h = w, h }

// Update advances the windows' animations, takes the styles of a new theme,
// and removes each closed window once it has faded out. It also gives every
// message to the windows' contents, so that they take the new theme too.
func (m *Manager) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(theme.ChangeMsg); ok {
		m.st = *msg.Styles
	}
	anims := []anim.Animation{&m.preview}
	var cmds []tea.Cmd
	for _, w := range m.windows {
		anims = append(anims, &w.pres)
		if cmd := w.Content.Update(msg, m.frame()); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	cmd := tea.Batch(append(cmds, anim.Update(msg, anims...))...)
	m.windows = slices.DeleteFunc(m.windows, func(w *Window) bool {
		gone := w.shut && !w.pres.Visible()
		if gone {
			w.release()
		}
		return gone
	})
	return cmd
}

// Release tells the contents of all windows that they're gone, for when the
// desktop ends.
func (m *Manager) Release() {
	for _, w := range m.windows {
		w.release()
	}
}

// Windows returns the windows, bottom to top.
func (m *Manager) Windows() []*Window { return m.windows }

// desk returns the area of the desktop, which is the screen above the
// taskbar.
func (m *Manager) desk() image.Rectangle { return image.Rect(0, 0, m.w, m.h) }

// Top returns the window in front, which has the focus, or nil when every
// window is minimized or closing.
func (m *Manager) Top() *Window {
	for _, w := range slices.Backward(m.windows) {
		if w.pres.Shown() {
			return w
		}
	}
	return nil
}

// Find returns the open window whose Key is key, or nil if there is none.
func (m *Manager) Find(key any) *Window {
	for _, w := range m.windows {
		if w.Key == key && !w.shut {
			return w
		}
	}
	return nil
}

// Open opens window w in front of the others.
func (m *Manager) Open(w *Window) tea.Cmd {
	w.id, w.seq = bloom.NewID("window"), m.nextSeq
	w.pres = anim.NewPresence(anim.Duration(180 * time.Millisecond))
	m.nextSeq++
	if w.Cascade {
		// Offset the window down and to the right, by one step more than the
		// last window opened. The offset starts over after three steps.
		w.Rect = w.Rect.Add(image.Pt(3, 1).Mul(m.nextSeq % 4))
	}
	m.windows = append(m.windows, w)
	if c, ok := w.Content.(Initer); ok {
		return tea.Batch(w.pres.Show(), c.Init())
	}
	return w.pres.Show()
}

// Raise brings w to the front.
func (m *Manager) Raise(w *Window) {
	if i := slices.Index(m.windows, w); i >= 0 && i != len(m.windows)-1 {
		m.windows = append(slices.Delete(m.windows, i, i+1), w)
	}
}

// Cycle brings the window at the back to the front, so that calling it
// repeatedly goes through every window. It skips minimized windows.
func (m *Manager) Cycle() tea.Cmd {
	for _, w := range m.windows {
		if w.pres.Shown() && w != m.Top() {
			m.Raise(w)
			break
		}
	}
	return nil
}

// Restore brings w to the front, and back from the taskbar if it was
// minimized.
func (m *Manager) Restore(w *Window) tea.Cmd {
	m.Raise(w)
	if w.pres.Shown() {
		return nil
	}
	return w.pres.Show()
}

// Minimize hides w, and leaves its button on the taskbar.
func (m *Manager) Minimize(w *Window) tea.Cmd {
	w.slide = true
	return w.pres.Hide()
}

// Close fades w out. Update removes the window once it has faded.
func (m *Manager) Close(w *Window) tea.Cmd {
	w.shut, w.slide = true, false
	return w.pres.Hide()
}

// Maximize makes w fill the desktop.
func (m *Manager) Maximize(w *Window) { w.snap = snapMax }

// ToggleMax maximizes w, or puts it back where it was.
func (m *Manager) ToggleMax(w *Window) {
	if w.snap != snapNone {
		w.snap = snapNone
		return
	}
	w.snap = snapMax
}

// Task handles a click on the taskbar button of w. It minimizes the window in
// front, and brings any other to the front, restoring it if it was minimized.
func (m *Manager) Task(w *Window) tea.Cmd {
	if w == m.Top() {
		return m.Minimize(w)
	}
	return m.Restore(w)
}

// place returns where w goes on the desktop. That is where it is snapped, or
// else its own rectangle, kept within reach.
func (m *Manager) place(w *Window) image.Rectangle {
	d := m.desk()
	switch w.snap {
	case snapMax:
		return d
	case snapLeft:
		return image.Rect(0, 0, d.Dx()/2, d.Dy())
	case snapRight:
		return image.Rect(d.Dx()/2, 0, d.Dx(), d.Dy())
	case snapNone:
	}
	return m.clamp(w.Rect)
}

// clamp returns r, made no bigger than the desktop and moved so that the
// window can be dragged back. Its title bar stays on the desktop, and so do
// at least reach cells of its width.
//
// place doesn't store the result in the window's own rectangle. If the
// terminal shrinks and pushes a window in, the window goes back out when the
// terminal grows again.
func (m *Manager) clamp(r image.Rectangle) image.Rectangle {
	d := m.desk()
	size := image.Pt(min(r.Dx(), d.Dx()), min(r.Dy(), d.Dy()))
	at := image.Pt(
		min(max(r.Min.X, reach-size.X), d.Dx()-reach),
		min(max(r.Min.Y, 0), d.Dy()-1),
	)
	return image.Rectangle{Min: at, Max: at.Add(size)}
}

// nudge moves w by d, or resizes it by d if resize is true. The keyboard uses
// it.
func (m *Manager) nudge(w *Window, d image.Point, resize bool) {
	r := m.place(w)
	w.snap = snapNone
	if resize {
		r.Max = r.Max.Add(d)
		w.Rect = m.clamp(w.fit(r))
		return
	}
	w.Rect = m.clamp(r.Add(d))
}
