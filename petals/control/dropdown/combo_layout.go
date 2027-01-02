// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"strconv"

	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/internal/menubox"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Layout implements [bloom.Child]. It draws the field, which is a text
// input, with the menu floating from it while it's open. Pressing the mouse
// button on the field opens the menu.
//
// Layout doesn't change the combo's value. The handlers it makes do, when
// they run.
func (m *Combo[T]) Layout(ctx bloom.Context) bloom.Child {
	// The menu and the input draw with the styles of this layout, so that
	// they are built only once.
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	m.in.Intercept(m.handlers()...)
	// The menu may have closed since the ghost text was set, for example on
	// a click outside it.
	m.ghost()
	// This runs before the Root moves the focus to the field. The menu gives
	// the focus back to what had it when the menu opened, so the field takes
	// the focus first.
	field := bloom.Box(lipgloss.NewStyle(), m.in).On(on.Down(func() tea.Cmd {
		if m.in.IsDisabled() {
			return nil
		}
		return tea.Batch(m.Focus(), m.Open())
	}))
	return m.menu.Attach(field, comboBody[T]{m})
}

// comboBody is the content of the open menu: the options that match what's
// typed, their scrollbar, and the hint of the option under the cursor. If
// there are no rows, it says that no option matches.
//
// comboBody measures to the rows it shows, so the menu is no bigger than
// they need, and its float is no bigger than the room it has.
type comboBody[T comparable] struct{ m *Combo[T] }

// Measure implements [bloom.Measurer]. The width fits the widest row, the
// list's marks, and a scrollbar beside them. The height fits the rows, up to
// the MenuRows of the styles, and the lines of the hint.
func (b comboBody[T]) Measure(avail bloom.Size) bloom.Size {
	m := b.m
	st := &m.drawn
	check := markWidth(m.method, st.List.Rows.Chosen)
	w, h := m.wide.rowWidth(&st.List, check, m.method), 1
	// marks is the width of what a row has besides its text: its lead,
	// padding and check.
	marks := (&widths{}).rowWidth(&st.List, check, m.method)
	if n := m.list.Len(); n > 0 {
		rows := n
		if st.MenuRows > 0 {
			rows = min(rows, st.MenuRows)
		}
		h = menubox.RowsTall(rows, st.List.Rows.Gap) + m.wide.hintLines(&st.MenuStyles)
		if m.loading {
			w = max(w, marks+m.method.StringWidth(m.spinner.Text())+2)
		}
		if t := m.createText(); t != "" {
			w = max(w, marks+m.method.StringWidth(t))
		}
		if m.loadErr != nil {
			w = max(w, marks+m.method.StringWidth(m.loadErr.Error()))
		}
	} else {
		w = max(w, m.method.StringWidth(m.empty)+2)
	}
	w += st.Menu.GetHorizontalFrameSize()
	h = min(h+st.Menu.GetVerticalFrameSize(), avail.H)
	if m.barBeside(st, h) {
		w++
	}
	return bloom.Size{W: min(w, avail.W), H: h}
}

// Layout implements [bloom.Child].
func (b comboBody[T]) Layout(ctx bloom.Context) bloom.Child {
	m := b.m
	st := &m.drawn
	if m.list.Len() == 0 {
		return bloom.Box(st.Menu, bloom.Text(" "+m.empty).Style(st.Empty).Truncate())
	}
	var options bloom.Child = m.list
	if m.barBeside(st, ctx.Height()) {
		options = bloom.Row(bloom.Fill(m.list), bloom.Fixed(1, m.list.Scrollbar(ctx)))
	}
	parts := []bloom.Child{bloom.Fill(options)}
	if n := m.wide.hintLines(&st.MenuStyles); n > 0 {
		var hint bloom.Child
		if o := m.option(m.cursor()); o != nil {
			hint = hintLine(o.Hint, &st.List, st.Hint, n, m.method)
		}
		parts = append(parts, bloom.Fixed(n, hint))
	}
	node := bloom.Box(st.Menu, bloom.Column(parts...))
	if st.Menu.GetBorderRightSize() > 0 {
		node = menubox.BarOnBorder(node, &st.Menu, m.list.Scrollbar(ctx), st.List.Rows.Scrollbar)
	}
	return node
}

// barBeside reports whether the scrollbar goes in a column beside the
// options, in a menu of st that is h rows tall.
func (m *Combo[T]) barBeside(st *ComboStyles, h int) bool {
	return menubox.BarBeside(&st.Menu, menubox.RowsTall(m.list.Len(), st.List.Rows.Gap), h, m.wide.hintLines(&st.MenuStyles))
}

// createText returns the text of the row that creates what's typed, or empty
// if there is no such row.
func (m *Combo[T]) createText() string {
	if m.creates == "" {
		return ""
	}
	return m.drawn.CreateMark + " Create " + strconv.Quote(m.creates)
}

// row returns a row of the menu. It can be an option, with its label
// highlighted where it matched what's typed, or the row that creates an
// option for what's typed. It can also be the row that says options are
// loading, or why they didn't load.
func (m *Combo[T]) row(r list.Row) bloom.Child {
	st := &m.drawn
	switch r.Item.Key {
	case keyLoading:
		return m.spinner
	case keyFailed:
		return bloom.Text(r.Item.Title).Style(style.Onto(st.Failed, r.TextStyle())).Truncate()
	case keyCreate:
		base := r.TextStyle()
		s := style.Onto(st.Create, base).Render(st.CreateMark+" Create ") +
			style.Onto(st.CreateText, base).Render(strconv.Quote(r.Item.Title))
		return bloom.Text(s).Style(base).Truncate()
	}
	o := m.option(r.Item.Key)
	if o == nil {
		return nil
	}
	return optionRow(o, r.Row, m.lit(o.Label), &m.wide, st.List.Rows.Locked)
}
