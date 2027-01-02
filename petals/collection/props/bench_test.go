// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
)

// many returns an inspector of n settings, in categories of 50.
func many(n int) *Model {
	var items []Item
	for i := 0; i < n; i += 50 {
		var rows []Item
		for j := i; j < min(i+50, n); j++ {
			key, label := fmt.Sprintf("section%d.setting-%d", i/50, j), fmt.Sprintf("Setting %d", j)
			if j%2 == 0 {
				rows = append(rows, Setting(key, label, control.NewSwitch("")).Help("What it does."))
			} else {
				rows = append(rows, Setting(key, label, input.NewNumber()).Help("What it does."))
			}
		}
		items = append(items, Category(fmt.Sprintf("Category %d", i/50), rows...))
	}
	return New(items...)
}

// BenchmarkLayout draws a screen in the middle of many settings.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{100, 2_000} {
		for _, look := range Looks() {
			b.Run(fmt.Sprintf("%s-%d", look, n), func(b *testing.B) {
				m := many(n).Look(look)
				r := bloom.New()
				r.Render(100, 40, m)
				m.SetCursor(fmt.Sprintf("section%d.setting-%d", n/100, n/2))
				b.ReportAllocs()
				for b.Loop() {
					r.Render(100, 40, m)
				}
			})
		}
	}
}

// BenchmarkUpdate handles a message that none of many settings has a use for.
func BenchmarkUpdate(b *testing.B) {
	m := many(2_000)
	r := bloom.New()
	r.Render(100, 40, m)
	b.ReportAllocs()
	for b.Loop() {
		m.Update(tea.MouseMotionMsg{X: 1, Y: 1}, r.Frame())
	}
}

// BenchmarkSearch searches many settings.
func BenchmarkSearch(b *testing.B) {
	m := many(2_000)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		m.Search([]string{"setting 19", "category"}[i%2])
	}
}
