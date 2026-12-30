// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/collection/list"
)

func many(n int) list.Items {
	items := make(list.Items, n)
	for i := range items {
		items[i] = list.Item{Title: "item " + strconv.Itoa(i)}
	}
	return items
}

// BenchmarkLayout draws a transfer list. The number of items must not matter,
// because only the rows in sight are laid out.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{100, 100_000} {
		items := many(n)
		b.Run(strconv.Itoa(n), func(b *testing.B) { benchLayout(b, items) })
		for i := range items {
			items[i].Disabled = true
		}
		b.Run(strconv.Itoa(n)+"-disabled", func(b *testing.B) { benchLayout(b, items) })
	}
}

func benchLayout(b *testing.B, items list.Items) {
	b.Helper()
	ui := bloom.New()
	m := New(items)
	b.ReportAllocs()
	for b.Loop() {
		ui.Render(100, 30, m)
	}
}

// BenchmarkMove moves an item across and back.
func BenchmarkMove(b *testing.B) {
	for _, n := range []int{100, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := New(many(n))
			b.ReportAllocs()
			for b.Loop() {
				m.Add("item 50")
				m.Remove("item 50")
			}
		})
	}
}
