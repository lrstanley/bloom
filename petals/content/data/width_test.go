// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	// marked puts a heart in the glyphs of the rows.
	marked := func(heart string) func(sc style.Scope) Styles {
		return func(sc style.Scope) Styles {
			st := DefaultStyles(sc)
			st.Rows.Lead, st.Rows.LeadTail = heart+" ", heart+" "
			st.Rows.Indent, st.Rows.Expanded, st.Rows.Collapsed = heart+" ", heart, heart
			return st
		}
	}
	doc := func(heart string) Node {
		return Node{Kind: Object, Children: []Node{
			{Key: heart + " name", Kind: String, Value: heart + " a text that is long enough to be cut or wrapped " + heart},
			{Key: "nested", Kind: Object, Children: []Node{
				{Key: heart, Kind: Object, Note: heart + " a note", Children: []Node{
					{Key: heart + " deep", Kind: Array, Children: []Node{{Kind: Number, Value: "1"}, {Kind: String, Value: heart}}},
				}},
			}},
			{Key: "closed", Kind: Array, Children: []Node{{Kind: String, Value: heart}}},
		}}
	}
	for name, with := range map[string]func(m *Model, heart string) *Model{
		"plain":    func(m *Model, _ string) *Model { return m },
		"yaml":     func(m *Model, _ string) *Model { return m.Syntax(YAML).Guides(true) },
		"inverted": func(m *Model, _ string) *Model { return m.Look(Inverted).Boxed(true) },
		"arrow":    func(m *Model, _ string) *Model { return m.Look(Arrow).Free(true) },
		"wrapped":  func(m *Model, _ string) *Model { return m.Wrap(true) },
		"marked":   func(m *Model, heart string) *Model { return m.StylesFunc(marked(heart)).Wrap(true) },
		"filter":   func(m *Model, heart string) *Model { return m.Filterable(true).Filter(heart) },
		"empty": func(m *Model, heart string) *Model {
			return m.Filterable(true).Filter("nothing").Empty(heart+" none", heart+" a hint")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{70, 34, 20, 12} {
				widthtest.Check(t, w, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					m := with(New(doc(heart)).SetID("data").Title(heart+" data").Info(heart+" info").ExpandTo(3), heart)
					m.Focus()
					m.Reveal(0, `.nested["`+heart+`"]["`+heart+` deep"][1]`)
					return func() bloom.Child { return m }, func(msg tea.Msg) tea.Cmd {
						cmd, _ := m.Update(msg, nil)
						return cmd
					}
				})
			}
		})
	}
}
