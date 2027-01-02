// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, w := range []int{60, 30, 16} {
			widthtest.Check(t, w, 8, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				m := New(
					Item{Text: heart + " first " + heart, Value: 90},
					Item{Text: "the second", Value: 30},
				).Look(look)
				return func() bloom.Child { return m }, nil
			})
		}
	}
}
