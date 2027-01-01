// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
)

// many returns n items, spread over the columns and the lanes.
func many(n int) []Item {
	cols, rows := columns(), lanes()
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{
			Key: strconv.Itoa(i), Title: "task " + strconv.Itoa(i), Column: cols[i%len(cols)].Key,
			Lane: rows[i/len(cols)%len(rows)].Key, Labels: []Label{{"api", style.Info}}, Assignee: "Mia Kern",
		}
	}
	return out
}

// BenchmarkLayout draws boards with more and more cards. Each should cost the same,
// because only the cards in sight are laid out.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{40, 10_000, 1_000_000} {
		its := many(n)
		for name, m := range map[string]*Model{
			"columns": New(columns()...).SetItems(its...),
			"lanes":   New(columns()...).SetLanes(lanes()...).SetItems(its...),
		} {
			m.down(n / 16)
			b.Run(name+"/"+strconv.Itoa(n), func(b *testing.B) {
				r := bloom.New()
				b.ReportAllocs()
				for b.Loop() {
					r.Render(120, 40, m)
				}
			})
		}
	}
}

func BenchmarkCarry(b *testing.B) {
	m := New(columns()...).SetItems(many(10_000)...)
	r := bloom.New()
	r.Render(120, 40, m)
	b.ReportAllocs()
	by := 1
	for b.Loop() {
		m.carryBeside(by)
		by = -by
	}
}
