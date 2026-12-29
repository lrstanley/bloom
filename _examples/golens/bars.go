// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/nav"
	tea "charm.land/bubbletea/v2"
)

// newCrumbs returns the path of a top bar. A click on a function in it goes back
// to that function, and its menu lists the others called from the same place.
func (m *model) newCrumbs() *nav.Breadcrumbs[*fn] {
	return nav.NewBreadcrumbs[*fn]().OnGo(func(msg nav.CrumbMsg[*fn]) tea.Cmd {
		path := append(slices.Clone(m.path[:msg.Index]), slices.Index(m.level(msg.Index), msg.Value))
		if m.code.Visible() {
			return m.walk(path, bloom.Left)
		}
		return m.selectPath(path)
	})
}

// topbar shows the path to the selected function, in crumbs, and the project's
// module.
func (m *model) topbar(crumbs *nav.Breadcrumbs[*fn]) bloom.Child {
	path := make([]nav.Crumb[*fn], len(m.path))
	for k := range path {
		path[k] = crumb(m.nodeAt(k))
		if len(m.level(k)) > 1 {
			path[k].Siblings = func() []nav.Crumb[*fn] {
				var out []nav.Crumb[*fn]
				for _, f := range m.level(k) {
					out = append(out, crumb(f))
				}
				return out
			}
		}
	}
	return bloom.Row(
		bloom.Fill(crumbs.SetCrumbs(path...)),
		bloom.Text(m.st.muted.Render(m.prog.module)+"  "+m.st.accent.Render("Go Lens")+" "),
	)
}

func crumb(f *fn) nav.Crumb[*fn] { return nav.Crumb[*fn]{Value: f, Label: f.name} }

// barStyles returns the footers' styles, which separate hints with faint
// dots.
func (m *model) barStyles(sc style.Scope) help.BarStyles {
	st := help.DefaultBarStyles(sc)
	st.Bar, st.Sep = st.Bar.PaddingLeft(1), "  ·  "
	return st
}

// annotate adjusts the quit hint in the footers. While the code view shows,
// it makes the hint secondary, which leaves it out of the footer. While
// search shows, it shows only ctrl+c, because q types into the query.
func (m *model) annotate(h *help.Hint) {
	if h.ID != m.keys.app.Quit.ID {
		return
	}
	h.Secondary = m.code.Visible()
	if m.search.Visible() {
		h.Help = "ctrl+c"
	}
}
