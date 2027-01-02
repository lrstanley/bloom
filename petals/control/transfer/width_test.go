// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{72, 10}, {36, 16}} {
		widthtest.Check(t, size[0], size[1], func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			m := New(list.Strings(heart+" golines", "ruff "+heart, "shfmt")).SetValue([]string{"ruff " + heart}).
				Titles(heart+" Available", "Enabled "+heart).
				StylesFunc(func(sc style.Scope) Styles {
					st := DefaultStyles(sc)
					st.Beside.Add, st.Stacked.Add = heart+">", heart
					return st
				})
			return func() bloom.Child { return m }, nil
		})
	}
}
