// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// BenchmarkType types a letter in the middle of texts of increasing length, and draws
// each. They should cost the same.
func BenchmarkType(b *testing.B) {
	for _, n := range []int{100, 10_000, 200_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			e := New(strings.Repeat(src, n/10)).Go(bloom.Pos{Line: n / 2})
			ui := bloom.New()
			ui.Update(tea.WindowSizeMsg{Width: 100, Height: 50})
			ui.View(e)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				k := tea.KeyPressMsg{Code: 'x', Text: "x"}
				if i%2 == 1 {
					k = tea.KeyPressMsg{Code: tea.KeyBackspace}
				}
				ui.Update(k)
				_ = ui.View(e).Content
			}
		})
	}
}
