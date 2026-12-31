// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vim

import (
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

// BenchmarkBlock moves the end of a visual block over texts of increasing length, and
// draws each. They should cost the same.
func BenchmarkBlock(b *testing.B) {
	for _, n := range []int{100, 10_000, 200_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			e := editor.New(strings.Repeat("some text\n", n)).Keys(New())
			ui := bloom.New()
			ui.Update(tea.WindowSizeMsg{Width: 100, Height: 50})
			ui.View(e)
			ui.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
			ui.Update(tea.KeyPressMsg{Code: 'G', Text: "G"})
			ui.View(e)
			if e.View().Finding() || e.Caret().Line < n-1 {
				b.Fatal("the block isn't over all of the text")
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r := 'k'
				if i%2 == 1 {
					r = 'j'
				}
				ui.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
				_ = ui.View(e).Content
			}
		})
	}
}
