// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// menuOf returns the part that opens the menu of the button at s, for a key
// that opens it from either part of a split button. It reports false if there
// is none.
func (m *Model) menuOf(s stop) (stop, bool) {
	switch {
	case s == none:
		return s, false
	case s == more:
		return s, m.shows(s)
	case m.tools[s.i].item.splits():
		return stop{i: s.i, menu: true}, true
	}
	return s, m.tools[s.i].item.opens() && m.tools[s.i].item.Status.Runs()
}

// openMenu opens the menu of the button at s, or closes it if it's open.
func (m *Model) openMenu(s stop) tea.Cmd {
	var closed tea.Cmd
	if m.menu.IsOpen() {
		closed = m.menu.Close()
		if m.menuAt == s {
			return closed
		}
	}
	m.menuAt = s
	m.menu.SetItems(m.menuItems(s)...)
	return tea.Batch(closed, m.menu.Open())
}

// refresh gives an open menu its items again, after the toolbar's changed.
func (m *Model) refresh() {
	if !m.menu.IsOpen() {
		return
	}
	if s := m.menuAt; s != more && (s.i >= len(m.tools) || len(m.tools[s.i].item.Menu) == 0) {
		m.menu.SetItems() // which closes it
		return
	}
	m.menu.SetItems(m.menuItems(m.menuAt)...)
}

// hidden returns how many items are folded into the ».
func (m *Model) hidden() int {
	n := 0
	for i, t := range m.tools {
		if !t.item.separator && !m.shows(stop{i: i}) {
			n++
		}
	}
	return n
}

// menuItems returns the menu of the button at s. For the », that is every item
// that isn't on screen.
func (m *Model) menuItems(s stop) []menu.Item {
	if s != more {
		return m.wrap(m.tools[s.i].item.Menu)
	}
	m.folds = m.hidden()
	var out []menu.Item
	split := false
	for i, t := range m.tools {
		switch {
		case t.item.separator:
			split = len(out) > 0
			continue
		case m.shows(stop{i: i}):
			continue
		case split:
			out, split = append(out, menu.Separator()), false
		}
		out = append(out, m.folded(i))
	}
	return out
}

// folded returns item i as an item of the » menu.
func (m *Model) folded(i int) menu.Item {
	it := &m.tools[i].item
	out := menu.Item{
		ID: it.ID, Label: it.name(), Icon: it.Icon,
		Binding: *m.tools[i].key.Get(), Status: it.Status, Why: it.Why, Danger: it.Danger,
	}
	if out.Icon == out.Label {
		out.Icon = ""
	}
	if it.opens() {
		out.Items = m.wrap(it.Menu)
		return out
	}
	run := out
	run.Kind, run.On = it.Kind, it.On
	run.Run = func() tea.Cmd { return m.run(i) }
	if !it.splits() {
		return run
	}
	// The alternatives can be picked even if the main action can't run.
	return menu.Item{
		Label: out.Label, Icon: out.Icon,
		Items: append([]menu.Item{run, menu.Separator()}, m.wrap(it.Menu)...),
	}
}

// wrap returns items for the menu, in which picking one switches it in items
// too, because the menu switches only its own copy.
func (m *Model) wrap(items []menu.Item) []menu.Item {
	out := make([]menu.Item, len(items))
	for j, it := range items {
		out[j] = it
		if len(it.Items) > 0 {
			out[j].Items = m.wrap(it.Items)
			continue
		}
		out[j].Run = func() tea.Cmd {
			menu.Switch(items, j)
			if it.Run != nil {
				return it.Run()
			}
			msg := menu.PickMsg{ID: m.id, Item: items[j]}
			return func() tea.Msg { return msg }
		}
	}
	return out
}
