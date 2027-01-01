// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package wm

import (
	"image"
	"math"
	"slices"

	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// Menu returns the items of the menu of w, for its title bar and its button on
// the taskbar. Those that the window's content adds go in the middle.
func (m *Manager) Menu(w *Window) []menu.Item {
	k := &m.keys
	items := []menu.Item{menu.Heading(w.Status().Title)}
	if w != m.Top() {
		items = append(items, menu.Item{Label: "Show", Run: func() tea.Cmd { return m.Restore(w) }})
	}
	if w.Shown() {
		items = append(items, menu.Item{Label: "Minimize", Binding: k.Minimize, Run: func() tea.Cmd { return m.Minimize(w) }})
	}
	size := "Maximize"
	if w.snap != snapNone {
		size = "Restore size"
	}
	// These also bring the window to the front, so that it can be seen.
	hold := func(s snap) func() tea.Cmd {
		return func() tea.Cmd { w.snap = s; return m.Restore(w) }
	}
	items = append(items,
		menu.Item{Label: size, Binding: k.Maximize, Run: func() tea.Cmd { m.ToggleMax(w); return m.Restore(w) }},
		menu.Item{Label: "Snap to", Items: []menu.Item{
			{Label: "Left half", Run: hold(snapLeft)},
			{Label: "Right half", Run: hold(snapRight)},
		}},
		menu.Separator(),
	)
	if c, ok := w.Content.(Menuer); ok {
		if own := c.Menu(); len(own) > 0 {
			items = append(append(items, own...), menu.Separator())
		}
	}
	if len(m.open()) > 1 {
		items = append(items, menu.Item{Label: "Close others", Run: func() tea.Cmd { return m.closeOthers(w) }})
	}
	return append(items, menu.Item{Label: "Close", Binding: k.Close, Danger: true, Run: func() tea.Cmd { return m.Close(w) }})
}

// DeskMenu returns the items that are about all windows, for the menu of the
// desktop. There are none while no window is open.
func (m *Manager) DeskMenu() []menu.Item {
	open, shown := len(m.open()), len(m.shown())
	var items []menu.Item
	if shown > 1 {
		items = append(items, menu.Item{Label: "Tile windows", Run: m.tile})
	}
	if shown > 0 {
		items = append(items, menu.Item{Label: "Minimize all", Run: m.minimizeAll})
	}
	if open > shown {
		items = append(items, menu.Item{Label: "Show all", Run: m.showAll})
	}
	return items
}

// open returns the windows that aren't closing, bottom to top.
func (m *Manager) open() []*Window {
	return m.which(func(w *Window) bool { return !w.shut })
}

// shown returns the windows that are neither closing nor minimized.
func (m *Manager) shown() []*Window { return m.which((*Window).Shown) }

func (m *Manager) which(is func(w *Window) bool) []*Window {
	ws := make([]*Window, 0, len(m.windows))
	for _, w := range m.windows {
		if is(w) {
			ws = append(ws, w)
		}
	}
	return ws
}

func (m *Manager) closeOthers(keep *Window) tea.Cmd {
	return each(m.open(), func(w *Window) tea.Cmd {
		if w == keep {
			return nil
		}
		return m.Close(w)
	})
}

func (m *Manager) minimizeAll() tea.Cmd { return each(m.shown(), m.Minimize) }

// showAll brings the minimized windows back. They stay in their order.
func (m *Manager) showAll() tea.Cmd {
	return each(m.open(), func(w *Window) tea.Cmd { return w.pres.Show() })
}

func each(ws []*Window, fn func(w *Window) tea.Cmd) tea.Cmd {
	cmds := make([]tea.Cmd, len(ws))
	for i, w := range ws {
		cmds[i] = fn(w)
	}
	return tea.Batch(cmds...)
}

// tile lays the windows out side by side, in the order of the taskbar. There are
// about as many in a row as there are rows. The last row can have fewer, which
// are wider. They glide there, because their layers are animated.
func (m *Manager) tile() tea.Cmd {
	ws := m.shown()
	slices.SortFunc(ws, func(a, b *Window) int { return a.seq - b.seq })
	cols := int(math.Ceil(math.Sqrt(float64(len(ws)))))
	rows := (len(ws) + cols - 1) / cols
	for i, w := range ws {
		x, y := i%cols, i/cols
		n := min(cols, len(ws)-y*cols) // how many are in this row
		w.snap = snapNone
		w.Rect = image.Rect(m.w*x/n, m.h*y/rows, m.w*(x+1)/n, m.h*(y+1)/rows)
	}
	return nil
}
