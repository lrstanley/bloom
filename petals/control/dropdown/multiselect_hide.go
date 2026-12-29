// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"slices"

	"bloomfx.dev/petals/collection"

	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// HidePicked sets whether an option leaves the menu once it's picked, and returns
// to its place there when it's taken away. The menu then has no check boxes: it
// holds what can still be picked, and the field what is.
//
// As the field is the only place to see what's picked, it doesn't fold any of it
// away. It shows every pick as a tag, whatever the [MultiSelect.Display], on as
// many lines as they need, and it grows with them. Left and right select a tag for
// the keys to take away. It's best for a few picks out of many options. Where the
// user is likely to pick most of them, check boxes keep the field small.
func (m *MultiSelect[T]) HidePicked(on bool) *MultiSelect[T] {
	m.hide, m.sel = on, -1
	if on {
		m.rows.Selection(collection.SelectNone)
	} else {
		m.rows.Selection(collection.SelectMultiple)
	}
	m.fill()
	m.rows.SetSource(&m.src)
	m.setPicks(slices.Clone(m.picks))
	return m
}

// listed reports whether the field shows what's picked as text.
func (m *MultiSelect[T]) listed() bool { return m.display == List && !m.hide }

// pick picks option o for the user, out of a menu that it then leaves.
func (m *MultiSelect[T]) pick(o int) tea.Cmd {
	m.sel = -1
	cmd := m.take(append(slices.Clone(m.picks), o))
	if m.search.Value() != "" && m.rows.Len() == 0 {
		// That was the last match, so go back to all of the options, at the one
		// that came after it.
		m.reset()
		m.rows.End()
		for i := o + 1; i < len(m.opts); i++ {
			if m.place[i] == 0 {
				m.rows.SetCursor(m.src.keys[i])
				break
			}
		}
	}
	return cmd
}

// selected reports whether option o has the tag that the keys act on.
func (m *MultiSelect[T]) selected(o int) bool {
	return m.sel == o && (m.Focused() || m.menu.IsOpen())
}

// beside returns the option whose tag is next to the selected one, toward by. It
// passes over those that can't be taken away. Past the last tag, it returns -1,
// for none. It reports false if there's no tag to select.
func (m *MultiSelect[T]) beside(by int) (int, bool) {
	at := len(m.picks)
	if m.sel >= 0 {
		at = m.place[m.sel] - 1
	} else if by > 0 {
		return -1, false
	}
	for i := at + by; i >= 0 && i < len(m.picks); i += by {
		if m.removable(m.picks[i]) {
			return m.picks[i], true
		}
	}
	if by > 0 {
		return -1, true
	}
	return m.sel, m.sel >= 0
}

// untyped reports whether the keys that edit text are free to act on the tags,
// because there's no text in the search that they could edit.
func (m *MultiSelect[T]) untyped() bool { return !m.menu.IsOpen() || m.search.Value() == "" }

// tagHandlers returns the handlers of the keys that act on the tags in the field.
// They come before those that open the menu and pick.
func (m *MultiSelect[T]) tagHandlers(km *MultiSelectKeyMap) []key.Handler {
	step := func(b key.Binding, by int) key.Handler {
		return key.Do(b, func() tea.Cmd { m.sel, _ = m.beside(by); return nil }).When(func() bool {
			_, ok := m.beside(by)
			return ok && m.untyped()
		})
	}
	some := func() bool { return m.sel >= 0 }
	take := func() tea.Cmd { return m.remove(m.sel) }
	return []key.Handler{
		step(km.Left, -1),
		step(km.Right, 1),
		key.Do(km.Remove, take).When(some),
		key.Do(km.Toggle.WithHidden(), take).When(some),
		key.Do(km.Close.WithHidden(), func() tea.Cmd { m.sel = -1; return nil }).When(some),
		// Any other key is for the menu.
		key.Func(func(tea.KeyPressMsg) (tea.Cmd, bool) { m.sel = -1; return nil, false }),
	}
}
