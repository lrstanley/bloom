// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package alert

import (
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
		t.Run(look.String(), func(t *testing.T) {
			t.Parallel()
			// The banner's message fits beside its button in 47 cells.
			for _, w := range []int{70, 47, 46, 24} {
				for _, text := range []bool{true, false} {
					widthtest.Check(t, w, 10, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						a := New(heart+" expires "+heart).Dismissible(true).
							Action("Renew "+heart, key.Binding{}, nil).
							StylesFunc(func(sc style.Scope) Styles {
								st := StylesFor(sc, look, Comfortable, style.Warning)
								st.Glyph, st.Sep, st.CloseGlyph = heart, " "+heart+" ", heart
								return st
							})
						if text {
							a.Glyph(heart + heart).Text("Seven days are left " + heart)
						}
						return func() bloom.Child { return a }, nil
					})
				}
			}
		})
	}
}
