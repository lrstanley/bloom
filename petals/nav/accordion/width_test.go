// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, glyphs := range []bool{false, true} {
			for _, w := range []int{50, 24, 12} {
				widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					st := StylesFor(style.Default().Scope, look, style.Primary)
					if glyphs {
						st.Opened, st.Closed = heart, heart+heart
					}
					a := New(
						NewSection(heart+" one").SetID("one").Body(bloom.Text(heart+" in it")).Opened(true).Badge("new", style.Info),
						NewSection(heart+" the second "+heart).SetID("two").End(bloom.Text("end "+heart)),
						NewSection("the third").SetID("three").Badge(heart+" 3", style.Neutral),
					).SetID("sections").Styles(st)
					return func() bloom.Child { return a }, nil
				})
			}
		}
	}
}
