// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/typeahead"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the keys of a menu. All but Open work only while it's open.
type KeyMap struct {
	// Open opens the menu of a [Model.Area], and closes it again. The menu of
	// a [Model.Attach] is opened by what it's attached to instead.
	Open key.Binding
	// Up and Down move the highlight, and go around at the ends. PageUp and
	// PageDown move it by as many items as show, and Home and End to the
	// first and last item.
	Up, Down, PageUp, PageDown, Home, End key.Binding
	// Pick picks the highlighted item, or opens its submenu.
	Pick key.Binding
	// Submenu opens the submenu of the highlighted item, and Back closes the
	// submenu the highlight is in.
	Submenu, Back key.Binding
	// Close closes the submenu the highlight is in, or else the menu.
	Close key.Binding
}

// DefaultKeyMap returns the default keys. None of the keys that work in the
// open menu types text, because typing finds an item by its label. The space
// bar picks, except while letters are being typed, when it adds to them.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Open:     key.New("menu.open", "menu", "menu", "shift+f10").WithHelp("shift+f10"),
		Up:       key.New("menu.up", "up", "up", "ctrl+p").WithHelp("↑").WithGroup("move").WithOrder(-1),
		Down:     key.New("menu.down", "down", "down", "ctrl+n").WithHelp("↓").WithGroup("move").WithOrder(-1),
		PageUp:   key.New("menu.page-up", "page up", "pgup").WithSecondary(),
		PageDown: key.New("menu.page-down", "page down", "pgdown").WithSecondary(),
		Home:     key.New("menu.home", "first", "home").WithSecondary(),
		End:      key.New("menu.end", "last", "end").WithSecondary(),
		Pick:     key.New("menu.pick", "pick", "enter", "space"),
		Submenu:  key.New("menu.submenu", "open submenu", "right").WithHelp("→").WithSecondary(),
		Back:     key.New("menu.back", "back", "left").WithHelp("←").WithSecondary(),
		Close:    key.New("menu.close", "close", "esc"),
	}
}

// Registered so that a [key.Map] knows the menu's IDs.
var _ = key.Register(DefaultKeyMap())

// handlers returns the open menu's key handlers. The menu takes keys before
// anything else on screen, wherever the focus is. It takes every key that
// types text, even one that finds nothing, so that a mistyped letter doesn't
// run a shortcut of the program's under the menu.
func (m *Model) handlers() []key.Handler {
	km := m.km()
	// Without a highlight, a key that moves it only shows it.
	move := func(by func(l *level) tea.Cmd) func() tea.Cmd {
		return func() tea.Cmd {
			l := m.settle()
			if m.lit == 0 {
				m.lit = 1
				return nil
			}
			return by(l)
		}
	}
	return []key.Handler{
		key.Captures(key.CaptureAll),
		key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			if k.Text != " " || m.typed.Typed(m.now()) == "" {
				return nil, false
			}
			return m.find(" "), true
		}),
		key.Do(km.Down, move(func(l *level) tea.Cmd { return l.rows.Step(1) })),
		key.Do(km.Up, func() tea.Cmd {
			l := m.settle()
			if m.lit == 0 {
				m.lit = 1
				return l.rows.End()
			}
			return l.rows.Step(-1)
		}),
		key.Do(km.PageDown, move(func(l *level) tea.Cmd { return l.rows.Step(m.page(l)) })),
		key.Do(km.PageUp, move(func(l *level) tea.Cmd { return l.rows.Step(-m.page(l)) })),
		key.Do(km.Home, move(func(l *level) tea.Cmd { return l.rows.Home() })),
		key.Do(km.End, func() tea.Cmd {
			l := m.settle()
			m.lit = len(m.levels)
			return l.rows.End()
		}),
		key.Do(km.Pick, func() tea.Cmd {
			if m.lit == 0 {
				return nil
			}
			i := m.active()
			return m.pick(i, m.levels[i].cursor(), true)
		}),
		key.Do(km.Submenu, func() tea.Cmd {
			i := m.active()
			l, j := m.levels[i], -1
			if m.lit > 0 {
				j = l.cursor()
			}
			if m.bar != nil && (j < 0 || !l.items[j].opens()) {
				return m.bar.beside(1)
			}
			if j >= 0 {
				m.openSub(i, j, true)
			}
			return nil
		}),
		key.Do(km.Back, func() tea.Cmd {
			if !m.back() && m.bar != nil {
				return m.bar.beside(-1)
			}
			return nil
		}),
		// The float closes itself, so that its message says it was by a key. It
		// has the Close binding too, from km, which help lists.
		key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			if km.Close.Matches(k) && m.back() {
				return nil, true
			}
			return m.float.HandleKey(k, m.screen())
		}),
		key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			switch {
			case !key.IsText(k):
				return m.shortcut(k)
			case m.letters:
				return m.letter(k.Text), true
			}
			return m.find(k.Text), true
		}),
	}
}

// page returns how many rows of l a page key moves.
func (m *Model) page(l *level) int {
	l.rows.Scrolled(m.screen()) // has it read how many rows show
	return l.rows.Page()
}

// back closes the submenu the highlight is in. It reports false if the
// highlight isn't in a submenu.
func (m *Model) back() bool {
	i := m.active()
	m.cancel()
	m.keep(max(i, 1))
	return i > 0
}

// find adds s to the letters typed so far, and moves the highlight to the
// next item whose label starts with them.
func (m *Model) find(s string) tea.Cmd {
	i := m.active()
	l := m.levels[i]
	m.leave()
	prefix, next := m.typed.Type(m.now(), s)
	from := max(l.cursor(), 0)
	if next && m.lit > 0 {
		from++
	}
	j := typeahead.Find(len(l.items), from, prefix, func(j int) (string, bool) {
		return l.items[j].Label, l.items[j].usable()
	})
	if j >= 0 {
		m.keep(i + 1)
		m.light(i, j)
	}
	// Draw again once the letters no longer count, to stop showing them.
	return m.after(typeahead.Timeout+redrawSlack, redraw.Msg{})
}

// letter picks the item whose mnemonic is s, in the menu that the highlight is
// in. If the item can't be picked, it's highlighted, so that its reason is
// seen.
func (m *Model) letter(s string) tea.Cmd {
	i := m.active()
	j := markFor(m.levels[i].marks, s)
	if j < 0 {
		return nil
	}
	m.cancel()
	m.keep(i + 1)
	m.light(i, j)
	return m.pick(i, j, true)
}

// shortcut picks the item in an open level whose shortcut k presses. If the
// item can't be picked, it's highlighted, so that its reason is seen.
func (m *Model) shortcut(k tea.KeyPressMsg) (tea.Cmd, bool) {
	for i, l := range slices.Backward(m.levels) {
		for j := range l.items {
			if it := &l.items[j]; !it.inert && it.Binding.Matches(k) {
				m.keep(i + 1)
				m.light(i, j)
				return m.pick(i, j, true), true
			}
		}
	}
	return nil, false
}

// HandleKey gives k to the open menu, and reports whether the menu used it.
// f is the frame on screen. It's for a program that routes keys itself. With
// [bloom.Root.Update], the Root gives the menu its keys. While the menu is
// closed, HandleKey uses no keys.
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.IsOpen() {
		return nil, false
	}
	if f != nil {
		m.frame = func() *bloom.Frame { return f }
	}
	return key.Run(k, m.handlers()...)
}
