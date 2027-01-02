// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, arrange := range []Arrangement{Sections, Flat, Split, Tabbed} {
		for _, look := range Looks() {
			for _, w := range []int{100, 60, 34} {
				t.Run(arrange.String()+"/"+look.String(), func(t *testing.T) {
					t.Parallel()
					widthtest.Check(t, w, 30, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						on, name := true, "x"
						m := New(
							Category(heart+" general",
								Setting("a", heart+" one "+heart, control.NewSwitch("")).Bind(&on).Default(false).Tag(heart+" new").Help(heart+" some help "+heart),
								Setting("b", heart+" two", input.NewText()).Bind(&name).Default(heart+" name").Help("more help "+heart),
								Setting("e", "button", control.NewButton(heart+" press "+heart)),
							).Icon(heart).Help(heart+" about"),
							Category(heart+" other",
								Setting("c", heart+" locked", control.NewSwitch("")).Locked(heart+" managed"),
								Setting("d", heart+" env", control.NewSwitch("")).Overridden(heart+" env"),
							),
						).SetID("props").Title(heart+" title").Arrange(arrange).Look(look).Align(lipgloss.Right, lipgloss.Left)
						m.StylesFunc(func(sc style.Scope) Styles {
							s := StylesFor(sc, look)
							s.Lead, s.Modified, s.Overridden, s.Invalid, s.Lock = heart, heart, heart, heart, heart
							s.Reset, s.Folded, s.Unfolded = heart, heart, heart
							s.Pages.Lead = heart
							s.Tabs.Glide = style.Transition{} // the indicator would still be on its way
							return s
						})
						m.SetCursor("b")
						return func() bloom.Child { return m }, nil
					})
				})
			}
		}
	}
}
