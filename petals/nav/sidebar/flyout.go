// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"slices"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// flyout opens the menu of what row r of the rail hides, or closes it if it's open there.
func (s *Sidebar[T]) flyout(r *row[T]) tea.Cmd {
	var closed tea.Cmd
	if s.menu.IsOpen() {
		closed = s.menu.Close()
		if s.menuAt == r.at() {
			return closed
		}
	}
	s.menuAt = r.at()
	s.menu.SetItems(s.listed(s.menuAt)...)
	return tea.Batch(closed, s.menu.Open())
}

// listed returns the menu of the row at a of the rail: what's under a branch, or the rest of
// a section. It returns none if the row is gone.
func (s *Sidebar[T]) listed(a at[T]) []menu.Item {
	if a.sec == "" {
		if it := s.Item(a.value); it != nil && it.branch() {
			return s.under(it)
		}
		return nil
	}
	sh := s.settled(true)
	for _, r := range slices.Concat(s.rows(false, sh), s.rows(true, sh)) {
		if r.kind != moreRow || r.at() != a {
			continue
		}
		var items []menu.Item
		if r.sec.Title != "" {
			items = append(items, menu.Heading(r.sec.Title))
		}
		return append(items, s.entries(r.hidden)...)
	}
	return nil
}

// under returns the menu of branch it. A branch that's a page comes first in its own menu,
// and otherwise it's the title.
func (s *Sidebar[T]) under(it *Item[T]) []menu.Item {
	items := make([]menu.Item, 0, len(it.Items)+2)
	if it.Page {
		items = append(items, s.pick(it), menu.Separator())
	} else {
		items = append(items, menu.Heading(it.name()))
	}
	return append(items, s.entries(refs(it.Items))...)
}

// entries returns items as those of a menu.
func (s *Sidebar[T]) entries(items []*Item[T]) []menu.Item {
	var out []menu.Item
	for _, in := range items {
		switch {
		case in.block != nil:
			continue
		case in.still:
			out = append(out, menu.Heading(in.Label))
			continue
		case !in.branch():
			out = append(out, s.pick(in))
			continue
		}
		sub := menu.Item{Label: in.name(), Icon: in.Icon, Items: s.under(in)}
		if in.Disabled {
			sub.Status, sub.Why = feedback.Unavailable, in.Why
		}
		out = append(out, sub)
	}
	return out
}

// pick returns the item of the menu that goes to it, with a check if it's the current
// page.
func (s *Sidebar[T]) pick(it *Item[T]) menu.Item {
	v := it.Value
	m := menu.Item{
		Label: it.name(), Icon: it.Icon,
		Kind: menu.Check, On: s.chosen && v == s.value,
		Run: func() tea.Cmd { return s.Go(v) },
	}
	if it.runs() {
		m.Kind, m.On = menu.Action, false
	}
	if it.Disabled {
		m.Status, m.Why = feedback.Unavailable, it.Why
	}
	return m
}
