// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, frame := range []Frame{Divided, Boxed, Panel} {
			for _, width := range []int{34, 18} {
				for i := range 4 {
					rail, alone := i%2 == 1, i >= 2
					widthtest.Check(t, 90, 20, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						st := StylesFor(style.Default().Scope, look, frame, style.Primary)
						st.Opened, st.Closed, st.Guide, st.Dot, st.Break = heart, heart, heart, heart, heart
						st.More, st.Less, st.Rest, st.Fold = heart, heart, heart, style.Transition{}
						acts := []Action{{Icon: heart, Label: "add", Always: true}}
						s := New(
							Section[int]{Title: heart + " pages", Foldable: true, Actions: acts, Peek: 3, Items: []Item[int]{
								{Value: 1, Label: heart + " home " + heart, Icon: heart, Badge: heart + " 3", Key: key.New("", "", "ctrl+h")},
								{Value: 2, Label: "docs", Icon: heart + heart, Open: true, Items: []Item[int]{
									{Value: 3, Label: heart + " guide", Icon: heart},
									{Value: 4, Label: heart + " a long name of a page " + heart, Badge: heart, Actions: acts},
								}},
								{Value: 5, Label: heart + "without an icon"},
								{Value: 6, Label: "the rest"},
							}},
							Section[int]{Title: "bottom", Bottom: true, Items: []Item[int]{{Value: 7, Label: heart + " settings", Badge: "2"}}},
						).SetID("side").Styles(st).Title(heart, heart+" app").Start(width).SetRail(rail)
						s.Header(func(State) bloom.Child { return bloom.Text(strings.Repeat(heart+" top ", 5) + heart) })
						s.SetValue(1)
						page := bloom.Text("the page")
						return func() bloom.Child {
							if alone {
								return bloom.Row(bloom.Fixed(width, s), bloom.Fill(page))
							}
							return s.Beside(page)
						}, nil
					})
				}
			}
		}
	}
}
