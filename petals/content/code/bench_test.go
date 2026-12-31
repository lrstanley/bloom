// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
)

// BenchmarkLayout draws texts of increasing length, scrolled to the middle. Each
// should cost the same, because only the lines in sight are read.
func BenchmarkLayout(b *testing.B) {
	for _, n := range []int{100, 10_000, 200_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			v := New(strings.Repeat(src, n/14)).Highlighter(&words{}).Guides(AllGuides)
			v.ScrollTo(bloom.ViewportPos{Line: n / 2})
			r := bloom.New()
			for range 5 {
				r.Render(100, 50, v)
			}
			b.ReportAllocs()
			for b.Loop() {
				r.Render(100, 50, v)
			}
		})
	}
}

// BenchmarkType types a letter in the middle of a text, and draws it.
func BenchmarkType(b *testing.B) {
	for _, n := range []int{100, 10_000, 200_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			v := New(strings.Repeat(src, n/14)).Highlighter(&words{}).Search(mustMatch("nil"))
			v.ScrollTo(bloom.ViewportPos{Line: n / 2})
			r := bloom.New()
			for range 5 {
				r.Render(100, 50, v)
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				v.Buffer().Insert(bloom.Pos{Line: n / 2, Col: i % 5}, "x")
				if i%50 == 49 {
					v.Buffer().Delete(bloom.Pos{Line: n / 2}, bloom.Pos{Line: n / 2, Col: 50})
				}
				r.Render(100, 50, v)
			}
		})
	}
}

// BenchmarkScopes moves the caret through a block of thousands of lines, with all that's
// drawn for the blocks around it.
func BenchmarkScopes(b *testing.B) {
	v := New("func a() {\n" + strings.Repeat("    b()\n", 20_000) + "}\n").Highlighter(&words{}).
		Guides(CaretGuide).Sticky(3).HighlightWord(true).Swatches(true)
	r := bloom.New()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		at := bloom.Pos{Line: 10_000 + i%5_000, Col: 5}
		v.Select(bloom.Range{Anchor: at, Head: at})
		v.ScrollTo(bloom.ViewportPos{Line: at.Line - 10})
		r.Render(100, 50, v)
	}
}
