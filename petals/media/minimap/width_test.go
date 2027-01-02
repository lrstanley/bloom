// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
)

func TestWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{30, 10, 6} {
		widthtest.Check(t, w, 1, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			m := New(&bloom.Buffer{}, "text", &bloom.ViewportPos{}).SetMarks(
				Marks{Name: "errors", Tone: style.Danger, Glyph: heart, Lines: []int{1, 2}},
				Marks{Name: "warnings", Tone: style.Warning, Glyph: heart, Lines: []int{3}},
			)
			return func() bloom.Child {
				return bloom.Row(bloom.Auto(m.Legend()), bloom.Fill(bloom.Text("the rest")))
			}, nil
		})
	}
}
