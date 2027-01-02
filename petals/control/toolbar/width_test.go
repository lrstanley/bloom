// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

func TestTextWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, w := range []int{70, 30, 14} {
			widthtest.Check(t, w, 3, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				m := New(
					Item{ID: "like", Icon: heart, Label: "Like " + heart},
					Item{ID: "bold", Label: "Bold " + heart, Kind: menu.Check, On: true},
					Separator(),
					Item{ID: "no", Icon: "N", Label: "No", Status: feedback.Denied},
					Item{ID: "merge", Label: "Merge", Split: true, Menu: []menu.Item{{ID: "squash", Label: "Squash"}}},
					Item{ID: "more", Icon: heart + "+", Label: "More", Menu: []menu.Item{{ID: "close", Label: "Close"}}},
				).StylesFunc(func(sc style.Scope) Styles {
					st := StylesFor(sc, look, style.Primary)
					st.Down, st.More = heart, heart+heart
					if look != Outline {
						st.Sep = heart
					}
					return st
				})
				return func() bloom.Child { return m }, nil
			})
		}
	}
}
