// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package wm

import (
	"fmt"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/desktop/internal/popup"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/media/terminal"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// previewID is the ID of the outline that shows where a window would snap.
var previewID = bloom.NewID("snap-preview")

// Layers returns the windows as layers of the desktop's overlay. They are in
// stacking order, with the window in front last.
func (m *Manager) Layers() []bloom.LayerNode {
	layers := make([]bloom.LayerNode, 0, len(m.windows)+1)
	top := m.Top()
	for i, w := range m.windows {
		if i == len(m.windows)-1 {
			// The outline of where a window would snap goes just beneath the
			// window in front, because that is the one being dragged.
			layers = append(layers, bloom.Layer(bloom.Box(m.st.Outline, bloom.Space())).
				ID(previewID).Transparent().Place(m.target).
				Presence(m.preview, fx.Fade{}))
		}
		layers = append(layers, m.window(w, w == top))
	}
	return layers
}

// window returns the layer of window w, at the place the manager keeps for
// it.
func (m *Manager) window(w *Window, focused bool) bloom.LayerNode {
	r := m.place(w)
	st, ti, gr := m.st.Frame, m.st.Title, m.st.Grip
	if focused {
		st, ti, gr = m.st.FrameOn, m.st.TitleOn, m.st.GripOn
	}
	glyph := "□"
	if w.snap != snapNone {
		glyph = "❐"
	}
	status := w.Status()
	// The title bar is the title and the border beside it. Dragging it moves
	// the window, and a double click maximizes the window. It is a single
	// edge child because a cell between two edge children would belong to the
	// box, and wouldn't take the drag.
	bar := bloom.Row(
		bloom.Auto(bloom.Text(" "+w.Glyph+" "+status.Title+" ").Style(ti).Truncate()),
		bloom.Fill(m.rule(status.Progress, gr)),
	).On(
		m.mover(w),
		on.DoubleClick(func() tea.Cmd { m.ToggleMax(w); return nil }),
		popup.On(func() []menu.Item { return m.Menu(w) }),
	)

	box := bloom.Box(st, w.Content).
		Edge(bloom.Top, bloom.End, m.button("×", m.st.CtlShut, func() tea.Cmd { return m.Close(w) })).
		Edge(bloom.Top, bloom.End, m.button(glyph, m.st.CtlOver, func() tea.Cmd { m.ToggleMax(w); return nil })).
		Edge(bloom.Top, bloom.End, m.button("−", m.st.CtlOver, func() tea.Cmd { return m.Minimize(w) })).
		Edge(bloom.Top, bloom.Stretch, bar).
		EdgeAt(bloom.Bottom, -1, bloom.Text("◢").Style(gr).HoverStyle(m.st.Corner).On(m.resizer(w)))
	if g := m.grab; g != nil && g.win == w && g.sizes {
		size := fmt.Sprintf(" %d × %d ", r.Dx(), r.Dy())
		box = box.Edge(bloom.Bottom, bloom.Center, bloom.Text(size).Style(gr))
	}

	layer := bloom.Layer(box).ID(w.id).Place(r).
		Shadow(2, 1, fx.Dim{Amount: 0.6}).
		// A press anywhere on a window brings it to the front. That includes
		// a press on a button, and one on the title bar that starts a drag.
		On(on.Down(func() tea.Cmd { m.Raise(w); return nil }))
	// While dragged, a window follows the pointer cell for cell, so it isn't
	// animated. Otherwise it glides: to its new place when it is maximized,
	// snapped, or moved with the keyboard, and back into place when it is
	// dropped against an edge or off the screen.
	if g := m.grab; g == nil || g.win != w || !g.moved {
		layer = layer.Animate(anim.Spring(22, 1))
	}
	if focused {
		layer = layer.Keys(m.handlers(w)...)
	}
	if w.slide {
		return layer.Presence(w.pres, fx.Slide{From: bloom.Bottom}, fx.Fade{})
	}
	return layer.Presence(w.pres, fx.Fade{})
}

// rule returns the line beside a title, in style gr. While the program in the
// window works on something, as much of the line is heavy as is done.
func (m *Manager) rule(p terminal.Progress, gr lipgloss.Style) bloom.Child {
	line := bloom.Rule(lipgloss.NormalBorder()).Style(gr)
	st := m.st.Progress
	switch p.State {
	case terminal.ProgressNone:
		return line
	case terminal.ProgressError:
		st = m.st.ProgressBad
	case terminal.ProgressWarning:
		st = m.st.ProgressWait
	case terminal.ProgressBusy:
		p.Percent = 100
	case terminal.ProgressNormal:
	}
	return bloom.Row(
		bloom.Percent(p.Percent, bloom.Rule(lipgloss.ThickBorder()).Style(st)),
		bloom.Fill(line),
	)
}

// button returns a control for a title bar, which calls fn when clicked.
func (m *Manager) button(glyph string, hover lipgloss.Style, fn func() tea.Cmd) bloom.Child {
	return bloom.Text(" " + glyph + " ").Style(m.st.Control).HoverStyle(hover).On(on.Click(fn))
}
