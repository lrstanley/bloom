// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
)

// long returns a sheet with n rows of numbers, and a formula in each.
func long(n int) *Sheet {
	s := NewSheet()
	for row := range n {
		at := strconv.Itoa(row + 1)
		for col := range 8 {
			s.Set(Ref{col, row}, strconv.Itoa(row*col))
		}
		s.Set(Ref{8, row}, "=SUM(A"+at+":H"+at+")")
	}
	return s
}

// BenchmarkLayout draws sheets of increasing size, scrolled to the middle. Each should cost the same,
// because only the cells in sight are read.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{100, 10_000, 200_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			v := New(long(n)).Freeze(1, 1).Go(Ref{2, n / 2})
			r := bloom.New()
			r.Render(140, 50, v)
			b.ReportAllocs()
			for b.Loop() {
				r.Render(140, 50, v)
			}
		})
	}
}

// BenchmarkScroll scrolls through the rows, one for each frame.
func BenchmarkScroll(b *testing.B) {
	v := New(long(10_000))
	r := bloom.New()
	r.Render(140, 50, v)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if !v.scroll(0, 1) {
			v.scroll(0, -10_000)
		}
		r.Render(140, 50, v)
	}
}

// BenchmarkType types into a large sheet, which shows what a formula comes to with each letter.
func BenchmarkType(b *testing.B) {
	v := New(long(100_000).Set(Ref{9, 0}, "=SUM(I1:I100000)")).Go(Ref{9, 1})
	r := bloom.New()
	r.Render(140, 50, v)
	v.editWith("=SUM(I1:I100000)", true)
	b.ReportAllocs()
	for b.Loop() {
		v.typedIn()
		r.Render(140, 50, v)
	}
}

// BenchmarkClear empties a column, and undoes that.
func BenchmarkClear(b *testing.B) {
	v := New(long(100_000)).Select(Range{At("B1"), At("B100000")})
	for b.Loop() {
		v.Clear()
		v.Undo()
	}
}

// BenchmarkRecalculate changes a cell that all others depend on.
func BenchmarkRecalculate(b *testing.B) {
	const n = 10_000
	s := NewSheet([]string{"1"})
	for row := 1; row < n; row++ {
		s.Set(Ref{0, row}, "=A"+strconv.Itoa(row)+"+1")
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		s.Set(Ref{}, strconv.Itoa(i+2))
		_ = s.Value(Ref{0, n - 1})
	}
}
