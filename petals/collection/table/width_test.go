// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

// heartRow is a row of the tables of TestWidth.
type heartRow struct {
	key, text, group string
	kids             []heartRow
}

func heartTable(heart string) *Model[heartRow] {
	return New(
		NewColumn(heart+" NAME "+heart, func(r heartRow) string { return r.text }).Sortable().Pin(),
		NewColumn(heart, func(r heartRow) string { return heart + r.key }).
			Footer(func([]heartRow) string { return heart + " total " + heart }),
		NewColumn(heart+" LONG", func(heartRow) string { return heart + " a longer text " + heart }).Min(8),
		NewColumn("LAST "+heart, func(heartRow) string { return heart }).Width(9).Collapse(1),
	).Key(func(r heartRow) string { return r.key }).SetRows([]heartRow{
		{key: "a", text: heart + " one " + heart, group: heart + " group", kids: []heartRow{
			{key: "b", text: heart + " two", kids: []heartRow{{key: "c", text: heart + " three"}}},
			{key: "d", text: heart + " four"},
		}},
		{key: "e", text: heart + " five", group: "other"},
	}).Title(heart + " title")
}

func heartStyles(m *Model[heartRow], heart string) {
	m.StylesFunc(func(sc style.Scope) Styles {
		s := StylesFor(sc, m.look.mark, m.look.density)
		s.Rows.Lead = heart
		s.Rows.Check, s.Rows.Uncheck, s.Rows.Partial, s.Rows.Chosen = heart, heart, heart, heart
		s.Rows.Expanded, s.Rows.Collapsed, s.Rows.Indent = heart, heart, heart+" "
		s.SortAsc, s.SortDesc, s.MoreLeft, s.MoreRight = heart, heart, heart, heart
		s.Separator = heart
		return s
	})
}

func TestWidth(t *testing.T) {
	t.Parallel()
	children := func(r heartRow) []heartRow { return r.kids }
	guide := func(heart string) collection.Guide {
		return collection.Guide{Pipe: heart + " ", Tee: heart + "─", Elbow: heart + "─", Leaf: heart}
	}
	for name, setup := range map[string]func(m *Model[heartRow], heart string){
		"plain":    func(m *Model[heartRow], _ string) { m.SortBy(0, false) },
		"multiple": func(m *Model[heartRow], _ string) { m.Selection(SelectMultiple).SetSelected("a") },
		"single":   func(m *Model[heartRow], _ string) { m.Selection(SelectSingle).SetSelected("a") },
		"groups":   func(m *Model[heartRow], _ string) { m.GroupBy(func(r heartRow) string { return r.group }) },
		"details": func(m *Model[heartRow], heart string) {
			m.Detail(func(heartRow) bloom.Child { return bloom.Text(heart + " detail") }).Open("a", true)
		},
		"children": func(m *Model[heartRow], heart string) {
			m.Children(children).Guides(guide(heart)).Density(Comfortable).Reveal("c")
		},
		"cells": func(m *Model[heartRow], _ string) { m.Cursor(CursorCell).SetCursorColumn(2) },
		"ruled": func(m *Model[heartRow], _ string) { m.Ruled(true).Joined(true).Boxed(true) },
		"parts": nil,
	} {
		for _, w := range []int{90, 40, 20} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					m := heartTable(heart)
					if setup == nil {
						m.Children(children).Reveal("c")
						return func() bloom.Child { return heartParts(m, guide(heart)) }, nil
					}
					setup(m, heart)
					heartStyles(m, heart)
					return func() bloom.Child { return m }, nil
				})
			})
		}
	}
}

// heartParts draws m from its parts.
func heartParts(m *Model[heartRow], g collection.Guide) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		p := m.Parts(ctx, Sizes{Gap: 1, Pad: 1, Indent: 2, Branch: 2})
		rows := p.Rows(func(r Row[heartRow]) bloom.Child {
			return p.Line(nil, nil, func(h Header[heartRow]) bloom.Child {
				text := r.Cell(h.Column).Value
				if h.Column == 0 {
					text = r.Guides(g) + text
				}
				return bloom.Text(text).Truncate()
			})
		})
		head := p.Line(nil, nil, func(h Header[heartRow]) bloom.Child { return bloom.Text(h.Title).Truncate() })
		return bloom.Column(bloom.Fixed(1, head), bloom.Fill(rows))
	})
}
