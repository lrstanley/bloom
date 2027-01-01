// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
)

// big returns n services, with a new region every 100.
func big(n int) []*svc {
	out := make([]*svc, n)
	for i := range out {
		out[i] = &svc{
			Name: "service-" + strconv.Itoa(i), Status: "running", Owner: "owner" + strconv.Itoa(i%7),
			Region: "region-" + strconv.Itoa(i/100), CPU: i % 100,
		}
	}
	return out
}

func benchTable(n int) *Model[*svc] {
	return New(columns()...).Key(func(s *svc) string { return s.Name }).SetRows(big(n)).Footer(true)
}

// BenchmarkLayout draws tables of increasing size. The cost should stay
// about the same, because only the rows in sight are laid out.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{10, 10_000, 1_000_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := benchTable(n)
			m.Collection().Step(n / 2)
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(100, 40, m)
			}
		})
	}
}

// BenchmarkSetRows sorts and groups the rows again, as setting them does.
func BenchmarkSetRows(b *testing.B) {
	rows := big(100_000)
	m := benchTable(0).SortBy(4, true).GroupBy(func(s *svc) string { return s.Region })
	b.ReportAllocs()
	for b.Loop() {
		m.SetRows(rows)
	}
}

// nestedBig returns a table of n services, with up to ten inside each.
func nestedBig(n int) *Model[*svc] {
	rows := big(n)
	at := make(map[*svc]int, n)
	for i, s := range rows {
		at[s] = i
	}
	return New(columns()...).Key(func(s *svc) string { return s.Name }).Footer(true).
		Children(func(s *svc) []*svc {
			lo := at[s]*10 + 10
			return rows[min(lo, n):min(lo+10, n)]
		}).SetRows(rows[:min(10, n)])
}

// BenchmarkNested draws tables of increasing size whose rows are all inside
// each other. Like BenchmarkLayout, the cost should stay about the same.
func BenchmarkNested(b *testing.B) {
	for _, n := range []int{100, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := nestedBig(n).FoldAll(false)
			m.Collection().Step(n / 2)
			r := bloom.New()
			b.ReportAllocs()
			for b.Loop() {
				r.Render(100, 40, m)
			}
		})
	}
}

// BenchmarkNestedRefresh reads and sorts nested rows again.
func BenchmarkNestedRefresh(b *testing.B) {
	m := nestedBig(100_000).SortBy(4, true).FoldAll(false)
	b.ReportAllocs()
	for b.Loop() {
		m.Refresh()
	}
}

func BenchmarkFilter(b *testing.B) {
	m := benchTable(100_000)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		// Lengthen the query by a letter each time, as if typed, then start again.
		m.Filter("service-9"[:1+i%9])
		i++
	}
}

// BenchmarkFollow adds a row to the end, drops the oldest, and draws the table.
func BenchmarkFollow(b *testing.B) {
	for _, n := range []int{1_000, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			rows := big(n + 100_000)
			m := New(columns()...).Key(func(s *svc) string { return s.Name }).Follow(FollowEnd).SetRows(rows[:n])
			r := bloom.New()
			r.Render(100, 40, m)
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				i = (i + 1) % 100_000
				m.SetRows(rows[i : i+n])
				r.Render(100, 40, m)
			}
		})
	}
}
