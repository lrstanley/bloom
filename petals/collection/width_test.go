// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()

	styles := func(heart string, density Density) func(style.Scope) Styles {
		return func(sc style.Scope) Styles {
			s := StylesFor(sc, Bar, density)
			s.Lead, s.LeadTail = heart, heart
			s.Check, s.Partial, s.Uncheck, s.Chosen = heart, heart, heart, heart
			s.Indent, s.Expanded, s.Collapsed, s.Locked = heart+" ", heart, heart, heart
			s.Guide = Guide{Pipe: heart + " ", Tee: heart + "─", Elbow: heart + "─", Leaf: heart}
			return s
		}
	}
	items := func(heart string) Items {
		return Items{
			{Text: heart + " heading", Inert: true},
			{Key: "a", Text: heart + " first " + heart, Children: Items{
				{Key: "b", Text: heart, Children: Items{{Key: "c", Text: heart + " deep"}}},
				{Key: "d", Text: heart + " off", Disabled: true, Reason: heart + " locked"},
			}},
			{Key: "e", Text: heart + " a much longer one " + heart},
		}
	}
	for name, setup := range map[string]func(m *Model, heart string){
		"plain":    func(*Model, string) {},
		"single":   func(m *Model, _ string) { m.Selection(SelectSingle); m.SetSelected("b") },
		"multiple": func(m *Model, _ string) { m.Selection(SelectMultiple); m.SetSelected("c") },
		"matches":  func(m *Model, _ string) { m.Filter("o") },
		"grid": func(m *Model, heart string) {
			m.SetSource(append(items(heart)[2:], items(heart)[0], Item{Key: "f", Text: heart + " f"}, Item{Key: "g", Text: "g " + heart}))
			m.Grid(Grid{MinWidth: 12})
		},
		"tall": func(m *Model, _ string) {
			m.Render(func(r Row) bloom.Child { return bloom.Text(r.Item.Text + "\nmore") })
		},
		"under": func(m *Model, _ string) {
			m.RenderUnder(func(r Row) bloom.Child { return bloom.Text(r.Item.Text + "\nmore") })
		},
	} {
		for _, density := range []Density{Compact, Comfortable} {
			for _, w := range []int{40, 16} {
				t.Run(name+"/"+density.String(), func(t *testing.T) {
					t.Parallel()
					widthtest.Check(t, w, 20, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						m := New(items(heart)).StylesFunc(styles(heart, density))
						m.SetExpandedKeys(true, "a", "b")
						setup(m, heart)
						return func() bloom.Child { return m }, nil
					})
				})
			}
		}
	}
	t.Run("empty", func(t *testing.T) {
		t.Parallel()
		widthtest.Check(t, 20, 3, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			m := New(nil).StylesFunc(styles(heart, Compact)).Empty(heart + " none")
			return func() bloom.Child { return m }, nil
		})
	})
}
