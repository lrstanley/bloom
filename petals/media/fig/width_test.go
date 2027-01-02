// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package fig

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

// No font has the emoji, so it's the plain text that shows.
func TestWidth(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for _, w := range []int{40, 12} {
			widthtest.Check(t, w, 8, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				d := NewDisplay(heart + " text " + heart).Look(look)
				return func() bloom.Child {
					return bloom.Row(bloom.Auto(d), bloom.Fill(bloom.Text("the rest")))
				}, nil
			})
		}
	}
}
