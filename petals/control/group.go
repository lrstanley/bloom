// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// Group is a set of toggles under a select-all. The select-all is checked
// while every item is checked, unchecked while every item is unchecked,
// and [Mixed] otherwise. Flipping it checks every item that can be
// changed, or unchecks them if all of those are already checked. Make one
// with [NewGroup].
//
// Each toggle is its own stop for tab. It runs its own [Toggle.OnChange], or
// sends its own [ToggleMsg], whenever the user changes it, directly or
// through the select-all.
//
// A group is a [bloom.Child] that lays out the select-all above its items,
// which are indented to line up with its label. To lay them out another way,
// place the toggles yourself instead of the group.
type Group struct {
	all   *Toggle
	items []*Toggle
}

// NewGroup returns a group of items under all, the select-all. The
// select-all takes its value from the items, replacing any value it had.
func NewGroup(all *Toggle, items ...*Toggle) *Group {
	g := &Group{all: all, items: items}
	all.group = g
	for _, t := range items {
		t.group = g
	}
	all.state = g.value()
	return g
}

// All returns the select-all.
func (g *Group) All() *Toggle { return g.all }

// Items returns the toggles under the select-all.
func (g *Group) Items() []*Toggle { return g.items }

// value returns the value the items give the select-all: checked if every
// item is checked, unchecked if every item is unchecked, and mixed
// otherwise. One mixed item is enough to make it mixed.
func (g *Group) value() CheckState {
	var checked, unchecked int
	for _, t := range g.items {
		switch t.state {
		case Checked:
			checked++
		case Unchecked:
			unchecked++
		case Mixed:
		}
	}
	switch len(g.items) {
	case unchecked:
		return Unchecked
	case checked:
		return Checked
	}
	return Mixed
}

// set updates the group after the program sets toggle t. If t is the
// select-all and isn't mixed, every item takes its value. The select-all
// then takes its value from the items.
func (g *Group) set(t *Toggle) {
	if t == g.all && t.state != Mixed {
		for _, it := range g.items {
			it.state = t.state
			it.endSlide()
		}
	}
	g.all.state = g.value()
}

// follow updates the select-all after the user changes an item, and runs its
// OnChange if its value changed.
func (g *Group) follow() tea.Cmd { return g.all.change(g.value()) }

// flipAll flips the group when the user flips the select-all. It checks
// every item that can be changed, or unchecks them if all of those are
// already checked.
func (g *Group) flipAll() tea.Cmd {
	to := Unchecked
	for _, t := range g.items {
		if t.changeable() && t.state != Checked {
			to = Checked
			break
		}
	}
	cmds := make([]tea.Cmd, 0, len(g.items)+1)
	for _, t := range g.items {
		if t.changeable() {
			cmds = append(cmds, t.change(to))
		}
	}
	return tea.Batch(append(cmds, g.follow())...)
}

// HandleKey gives key press k to the select-all or the item that has focus,
// as [Toggle.HandleKey] does. It's for a program that routes keys itself.
func (g *Group) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	for _, t := range append([]*Toggle{g.all}, g.items...) {
		if cmd, used := t.HandleKey(k); used {
			return cmd, true
		}
	}
	return nil, false
}

// Update passes msg to the select-all and every item, and reports whether
// any of them used it. Pass it every message, for the frames of a switch's
// knob as it slides.
func (g *Group) Update(msg tea.Msg) (tea.Cmd, bool) {
	cmd, used := g.all.Update(msg)
	for _, t := range g.items {
		c, u := t.Update(msg)
		cmd, used = tea.Batch(cmd, c), used || u
	}
	return cmd, used
}

// Layout implements [bloom.Child]. It draws the select-all with its items
// under it, indented to line up with its label. If the select-all's mark is
// [Toggle.Trailing], they're indented by two cells.
func (g *Group) Layout(ctx bloom.Context) bloom.Child {
	st := g.all.styles.In(ctx)
	indent := st.markWidth(ctx.WidthMethod()) + st.Gap
	if g.all.trailing {
		indent = 2
	}
	rows := make([]bloom.Child, 0, len(g.items)+1)
	rows = append(rows, g.all)
	for _, t := range g.items {
		rows = append(rows, bloom.Row(bloom.Fixed(indent, bloom.Space()), bloom.Fill(t)))
	}
	return bloom.Column(rows...)
}
