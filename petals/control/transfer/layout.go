// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. It lays out the two lists side by side with
// the buttons in a column between them, or if there is less room than
// [Model.StackBelow], one above the other with the buttons in a row. The lists
// share the room that is left.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	m.drawn = m.styles.Ref(ctx)
	m.sync()

	stacked := ctx.Width() > 0 && ctx.Width() < m.stackBelow
	m.label(stacked)
	left, right := bloom.Fill(m.list(available)), bloom.Fill(m.list(chosen))
	var body bloom.Child
	if stacked {
		body = bloom.Column(left, bloom.Fixed(1, bloom.Centered(m.row())), right)
	} else {
		buttons := m.column(ctx.Height())
		body = bloom.Row(left, bloom.Auto(bloom.Centered(buttons)), right).Gap(m.drawn.Gap)
		// The lists can be narrower than this, and a parent that then asks how
		// tall they are at that width would get the height of the stacked ones.
		body = bloom.MinSize(m.stackBelow, 0, body)
	}

	node := bloom.Box(lipgloss.NewStyle(), body).ID(m.id)
	switch {
	case m.focus != nil:
		// With the model's focus, the Root moves the focus to this node when
		// the mouse button goes down in it, and gives it keys while it has the
		// focus.
		node = node.Keys(m.handlers()...).Focusable()
	case m.focused:
		// Without it, the node would get keys wherever the focus is, so it has
		// them only while the transfer list is focused.
		node = node.Keys(m.handlers()...)
	}
	return node
}

// list returns the list of side s, with how many of its items are marked. The
// mouse button going down anywhere on it moves the focus there.
func (m *Model) list(s side) bloom.Child {
	l := m.lists[s]
	_, total := l.Matched()
	l.Info(strconv.Itoa(l.Collection().SelectedLen()) + "/" + strconv.Itoa(total))
	return bloom.Box(lipgloss.NewStyle(), l).
		On(on.Down(func() tea.Cmd { m.clicked(s); return on.Pass }))
}

// tips say what the buttons do.
var tips = [actions]string{"Add marked", "Add all", "Remove marked", "Remove all"}

// label labels the buttons with the arrows for the layout, and with tooltips
// that name their keys.
func (m *Model) label(stacked bool) {
	arrows := &m.drawn.Beside
	if stacked {
		arrows = &m.drawn.Stacked
	}
	km := m.keys.Get()
	for a, kb := range [actions]*key.Binding{&km.Add, &km.AddAll, &km.Remove, &km.RemoveAll} {
		tip := tips[a]
		if kb.Enabled() {
			tip += "  " + kb.HelpKey()
		}
		m.buttons[a].Label(arrows.of(action(a))).Tooltip(tip)
	}
}

// row returns the buttons side by side.
func (m *Model) row() bloom.Child {
	b := &m.buttons
	return bloom.Row(b[add], b[addAll], bloom.Fixed(1, nil), b[remove], b[removeAll]).Gap(1)
}

// column returns the buttons one under the other, as far as they fit in height
// lines. Without room for all of them, those that move every item are left out.
// If height is 0, all of them fit.
func (m *Model) column(height int) bloom.Child {
	b := &m.buttons
	switch n := int(actions); {
	case height > 0 && height < n:
		return bloom.Column(b[add], b[remove])
	case height == n:
		return bloom.Column(b[add], b[addAll], b[remove], b[removeAll])
	}
	return bloom.Column(b[add], b[addAll], bloom.Fixed(1, nil), b[remove], b[removeAll])
}
