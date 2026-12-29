// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
)

// BenchmarkMultiSelect measures drawing the field and its open menu, picking an
// option, and a typed key, with more and more options of which half are picked. hide
// is a pick and its removal with HidePicked, and many draws half of the options as
// tags. type-first types with nothing picked.
func BenchmarkMultiSelect(b *testing.B) {
	for _, n := range []int{100, 10_000} {
		var values []string
		opts := lots(n)
		for i := 0; i < n; i += 2 {
			values = append(values, opts[i].Value)
		}
		m := NewMultiSelect(opts...).Look(Boxed).SetValue(values)
		m.Open()
		r := bloom.New()
		b.Run("draw/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Render(60, 14, m)
			}
		})
		b.Run("pick/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				m.rows.Toggle()
				r.Render(60, 14, m)
			}
		})
		b.Run("hide/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			few := NewMultiSelect(opts...).Look(Boxed).HidePicked(true).SetValue(values[:8])
			few.Open()
			for b.Loop() {
				few.rows.Activate()
				r.Render(60, 14, few)
				few.remove(few.last())
				r.Render(60, 14, few)
			}
		})
		b.Run("many/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			many := NewMultiSelect(opts...).Look(Boxed).HidePicked(true).SetValue(values)
			for b.Loop() {
				r.Render(60, 14, many)
			}
		})
		b.Run("type-first/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			none := NewMultiSelect(opts...).Look(Boxed)
			none.Open()
			for i := 0; b.Loop(); i++ {
				q := []string{"s", "sv"}[i%2]
				none.search.SetValue(q)
				none.filter(q)
				r.Render(60, 14, none)
			}
		})
		b.Run("type/"+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			queries := []string{"s", "sv", "svc1", "svc1w", "idx"}
			i := 0
			for b.Loop() {
				q := queries[i%len(queries)]
				m.search.SetValue(q)
				m.filter(q)
				r.Render(60, 14, m)
				i++
			}
		})
	}
}
