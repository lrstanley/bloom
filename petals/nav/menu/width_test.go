// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"image"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

// hearts returns items with heart in every text, in a menu that has a title.
func hearts(heart string) []Item {
	return []Item{
		Heading(heart + " title"),
		{Label: heart + " open", Icon: heart, Binding: key.New("open", "open", "ctrl+o")},
		{Label: "wrap " + heart, Kind: Check, On: true},
		Heading(heart + " more"),
		{Label: heart, Kind: Radio, On: true},
		{Label: "other", Kind: Radio},
		Separator(),
		{Label: heart + " gone", Status: feedback.ReadOnly, Why: heart + " why"},
		{Label: "sub " + heart, Items: []Item{{Label: heart + " in it"}, {Label: "plain"}}},
	}
}

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, density := range []Density{Normal, Compact, Spacious} {
		for _, frame := range []Frame{Borderless, Bordered} {
			for _, size := range [][2]int{{70, 20}, {30, 20}, {30, 7}} {
				for _, glyphs := range []bool{false, true} {
					widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						st := StylesFor(style.Default().Scope, Bar, frame, density)
						if glyphs {
							st.CheckOn, st.CheckOff, st.RadioOn, st.RadioOff = heart, heart+heart, heart, heart
							st.Submenu, st.Rows.Lead = heart, heart
						}
						m := New(hearts(heart)...).SetID("menu").Styles(st)
						m.OpenAt(image.Pt(1, 1))
						m.Highlight(8)
						m.openSub(0, 7, true)
						page := bloom.Text("page")
						return func() bloom.Child { return m.Area(page) }, nil
					})
				}
			}
		}
	}
}

func TestMenuBarWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []MenuBarLook{MenuBarFlat, MenuBarInverted} {
		for _, w := range []int{60, 30, 10} {
			widthtest.Check(t, w, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				st := MenuBarStylesFor(style.Default().Scope, look)
				st.More = heart
				b := NewMenuBar(
					Item{Label: heart + " file", Items: hearts(heart)},
					Item{Label: "edit", Icon: heart, Items: hearts(heart)},
					Item{Label: "view " + heart},
				).SetID("bar").Styles(st).End(heart + " the end")
				b.open(0, true)
				return func() bloom.Child { return b }, nil
			})
		}
	}
}
