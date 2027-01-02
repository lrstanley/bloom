// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package picture

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{40, 12} {
		widthtest.Check(t, w, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			p := New(nil).Alt(heart + " a picture " + heart).Caption(heart + " a caption " + heart)
			return func() bloom.Child { return p }, nil
		})
	}
}
