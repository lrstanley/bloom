// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package palette

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, shape := range []Shape{Dialog, Sheet, Inline} {
		for _, w := range []int{70, 30} {
			for name, open := range map[string]func(m *Model){
				"first page": func(m *Model) { m.Open() },
				"a page":     func(m *Model) { m.OpenPage(m.cmds[0].Page()) },
				"a mode":     func(m *Model) { m.OpenMode("@", "") },
				"no match":   func(m *Model) { m.Open(); m.in.SetValue("zzz"); m.match("") },
			} {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						st := still(StylesFor(style.Default().Scope, shape))
						st.Title, st.TitleSep, st.Prompt, st.CrumbSep = heart+" title", heart, heart, heart
						st.PageMark, st.ModeSep, st.ModeAll, st.List.Rows.Lead = heart, heart, heart+" all", heart
						page := func() Page {
							return Page{Title: heart + " page", Empty: heart + " none", Commands: []Command{{Title: heart + " red"}}}
						}
						m := New(bloom.New()).SetID("palette").Styles(st).Mode("@", "find "+heart, page).Commands(
							Command{ID: "1", Title: heart + " themes", Group: heart + " looks", Page: page},
							Command{ID: "2", Title: heart + " save " + heart, Detail: heart + " to disk", Binding: key.New("", "", "ctrl+s")},
							Command{ID: "3", Title: "send", Status: feedback.ReadOnly, Why: heart + " why"},
						)
						open(m)
						back := bloom.Text("page")
						return func() bloom.Child { return m.Attach(back) }, nil
					})
				})
			}
		}
	}
}
