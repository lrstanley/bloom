// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"strconv"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
)

func BenchmarkMap(b *testing.B) {
	for _, n := range []int{1000, 100_000, 1_000_000} {
		lines := code(n)
		page := func() *page {
			p := newPage(terminals()["truecolor"], 120, 40, lines...)
			p.m.SetMarks(Marks{Tone: style.Danger, Lines: every(n, 50)})
			p.draw()
			return p
		}
		b.Run("still/"+strconv.Itoa(n), func(b *testing.B) {
			p := page()
			b.ReportAllocs()
			for b.Loop() {
				p.ui.View(p.layout())
			}
		})
		b.Run("without/"+strconv.Itoa(n), func(b *testing.B) { // the same page without a map
			p := page()
			b.ReportAllocs()
			for b.Loop() {
				p.ui.View(bloom.Row(bloom.Fill(bloom.Viewport(p.buf).ID(text).At(p.pos)), bloom.Fixed(12, nil)))
			}
		})
		b.Run("scroll/"+strconv.Itoa(n), func(b *testing.B) {
			p := page()
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				p.pos.Line = i % n
				p.ui.View(p.layout())
			}
		})
		b.Run("wrapped/"+strconv.Itoa(n), func(b *testing.B) {
			p := page()
			p.wrap, p.w = true, 60
			p.draw()
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				p.pos.Line = i % n
				p.ui.View(p.layout())
			}
		})
		b.Run("append/"+strconv.Itoa(n), func(b *testing.B) {
			p := page()
			b.ReportAllocs()
			for b.Loop() {
				p.buf.Append("\tone more line")
				p.ui.View(p.layout())
			}
		})
	}
}
