// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package list

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for name, setup := range map[string]func(m *Model){
		"bar":      func(*Model) {},
		"inverted": func(m *Model) { m.Look(Inverted).Boxed(true).Selection(SelectMultiple).SetSelected("a") },
		"arrow":    func(m *Model) { m.Look(Arrow).Density(Comfortable).DetailLines(2) },
		"filtered": func(m *Model) { m.Filter("o") },
	} {
		for _, w := range []int{60, 30, 16} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					m := New(Items{
						Heading(heart + " group"),
						{Key: "a", Title: heart + " one " + heart, Detail: heart + " detail o", Badge: heart + " new", Hint: heart + " 2h"},
						{Key: "b", Title: heart + " off", Disabled: true, Reason: heart + " locked"},
						{Key: "c", Title: heart + " two", Detail: "some words " + heart + " that wrap to the next line " + heart},
					}).Title(heart + " title").Info(heart + " info")
					setup(m)
					m.StylesFunc(func(sc style.Scope) Styles {
						s := StylesFor(sc, m.look, m.density)
						if s.Rows.Lead != "" {
							s.Rows.Lead, s.Rows.LeadTail = heart, heart
						}
						s.Rows.Check, s.Rows.Uncheck, s.Rows.Locked = heart, heart, heart+" "
						return s
					})
					return func() bloom.Child { return m }, nil
				})
			})
		}
	}
}
