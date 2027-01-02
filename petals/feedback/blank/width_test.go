// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package blank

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
		for _, open := range []bool{false, true} {
			for i := range 64 {
				w, h := 14+i%16*3, [...]int{20, 9, 2, 1}[i/16]
				widthtest.Check(t, w, h, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					s := New(Failed, heart+" couldn't load "+heart+heart).
						Text(heart+" The server took more than ten seconds to answer "+heart+heart).
						Art("/"+heart+"\\\n\\_/").Glyph(heart).
						Details("GET /runs: "+heart+" deadline exceeded\n"+heart+" attempt 3 of 3").SetOpen(open).
						Action(heart+" Retry", key.Binding{}, nil).Action("Log "+heart, key.Binding{}, nil).
						StylesFunc(func(sc style.Scope) Styles {
							st := StylesFor(sc, Failed, look, style.Danger)
							st.Sep = " " + heart + " "
							return st
						})
					return func() bloom.Child { return s }, nil
				})
			}
		}
	}
}
