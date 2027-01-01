// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package wm

import (
	"image"

	"bloomfx.dev/bloom/_examples/desktop/internal/popup"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// Keys are the window manager's bindings, which act on the window in front.
type Keys struct {
	Cycle                        key.Binding
	Left, Right, Up, Down        key.Binding
	Narrow, Widen, Shorten, Grow key.Binding
	Maximize, Minimize, Close    key.Binding
	Menu                         key.Binding
}

// DefaultKeys returns the window manager's default bindings. Tab brings the
// next window to the front. The others act on the window in front: the arrows
// move it, shift with the arrows resizes it, f maximizes it, m minimizes it,
// w closes it, and shift+f10 or the menu key opens its menu.
func DefaultKeys() Keys {
	return Keys{
		Cycle:    key.New("wm.cycle", "next window", "tab"),
		Left:     key.New("wm.left", "move left", "left"),
		Right:    key.New("wm.right", "move right", "right"),
		Up:       key.New("wm.up", "move up", "up"),
		Down:     key.New("wm.down", "move down", "down"),
		Narrow:   key.New("wm.narrow", "narrow", "shift+left"),
		Widen:    key.New("wm.widen", "widen", "shift+right"),
		Shorten:  key.New("wm.shorten", "shorten", "shift+up"),
		Grow:     key.New("wm.grow", "lengthen", "shift+down"),
		Maximize: key.New("wm.maximize", "maximize", "f"),
		Minimize: key.New("wm.minimize", "minimize", "m"),
		Close:    key.New("wm.close", "close", "w"),
		Menu:     key.New("wm.menu", "menu", "shift+f10", "menu"),
	}
}

// The bindings are registered here, separately from the desktop's, because
// the window manager is a scope of its own.
var _ = key.Register(DefaultKeys())

// Keys returns the window manager's bindings, for help and hints.
func (m *Manager) Keys() Keys { return m.keys }

// active reports whether the window manager's keys work. They do unless
// [Manager.Active] says otherwise.
func (m *Manager) active() bool { return m.Active == nil || m.Active() }

// handlers returns the key handlers of window w, the one in front, for its
// layer. A layer can't take focus, so its handlers get keys wherever the
// focus is, before the desktop's own handlers do.
func (m *Manager) handlers(w *Window) []key.Handler {
	k := &m.keys
	on := func(b key.Binding, fn func(w *Window) tea.Cmd) key.Handler {
		return key.Do(b, func() tea.Cmd { return fn(w) }).When(m.active)
	}
	nudge := func(b key.Binding, d image.Point, resize bool) key.Handler {
		return on(b, func(w *Window) tea.Cmd { m.nudge(w, d, resize); return nil })
	}
	return []key.Handler{
		key.Do(k.Cycle, m.Cycle).When(m.active),
		nudge(k.Left, image.Pt(-2, 0), false),
		nudge(k.Right, image.Pt(2, 0), false),
		nudge(k.Up, image.Pt(0, -1), false),
		nudge(k.Down, image.Pt(0, 1), false),
		nudge(k.Narrow, image.Pt(-2, 0), true),
		nudge(k.Widen, image.Pt(2, 0), true),
		nudge(k.Shorten, image.Pt(0, -1), true),
		nudge(k.Grow, image.Pt(0, 1), true),
		on(k.Maximize, func(w *Window) tea.Cmd { m.ToggleMax(w); return nil }),
		on(k.Minimize, m.Minimize),
		on(k.Close, m.Close),
		on(k.Menu, func(w *Window) tea.Cmd {
			// Under the title, as if the title bar was clicked there.
			return popup.Open(m.place(w).Min.Add(image.Pt(1, 1)), m.Menu(w))
		}),
	}
}
