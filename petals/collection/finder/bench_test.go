// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// BenchmarkLayout draws finders of more and more items. Each should cost the same, because
// only the rows in sight are laid out.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{100, 10_000, 1_000_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := New(many(n)...).Multiple(true)
			run(m, m.SetQuery("stack"))
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(80, 40, m)
			}
		})
	}
}

// BenchmarkQuery types a query over more and more items, and waits for its results.
func BenchmarkQuery(b *testing.B) {
	for _, n := range []int{1000, 10_000, 100_000, 1_000_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := New(many(n)...)
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				run(m, m.SetQuery("handler"[:1+i%7]))
				i++
			}
		})
	}
}

// BenchmarkArrive adds items to those that the query has matched already, which is few of
// them, most, or without a query, all.
func BenchmarkArrive(b *testing.B) {
	for _, query := range []string{"stack", "e", ""} {
		b.Run("query="+query, func(b *testing.B) {
			m := New(many(1_000_000)...)
			run(m, m.SetQuery(query))
			items, shown, more := m.items, m.shown, many(5000)
			b.ReportAllocs()
			for b.Loop() {
				m.items, m.shown = items, shown
				m.fed(fedMsg{items: more})
			}
		})
	}
}

// BenchmarkArriveMoved adds a few items at a time, with the cursor on one that the user
// moved it to.
func BenchmarkArriveMoved(b *testing.B) {
	for _, reverse := range []bool{false, true} {
		b.Run("reverse="+strconv.FormatBool(reverse), func(b *testing.B) {
			m := New(many(1_000_000)...).Reverse(reverse)
			run(m, m.SetQuery("e"))
			m.rows.Step(3)
			if reverse {
				m.rows.Step(-6)
			}
			m.moved = true
			more := many(20)
			for b.Loop() {
				m.fed(fedMsg{items: more})
			}
		})
	}
}

// BenchmarkShow shows the results of a query once they're matched.
func BenchmarkShow(b *testing.B) {
	m := New(many(1_000_000)...)
	run(m, m.SetQuery("stack"))
	few := m.shown
	run(m, m.SetQuery("e"))
	most := m.shown
	for b.Loop() {
		m.show(few)
		m.show(most)
	}
}

// run gives m what cmd sends, if it matches in the background.
func run(m *Model, cmd tea.Cmd) {
	each(cmd, func(msg tea.Msg) { m.Update(msg, nil) })
}
