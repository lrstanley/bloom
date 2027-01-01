// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"strconv"
	"testing"
)

func BenchmarkDraw(b *testing.B) {
	for _, n := range []int{10, 1000, 100_000} {
		for _, look := range Looks() {
			b.Run(strconv.Itoa(n)+"/"+look.String(), func(b *testing.B) {
				p := dark(160, 50, many(n)...)
				p.m.Look(look)
				p.draw()
				b.ReportAllocs()
				for b.Loop() {
					p.ui.View(p.m)
				}
			})
		}
	}
}

// BenchmarkZoom draws each frame closer, or further away.
func BenchmarkZoom(b *testing.B) {
	p := dark(160, 50, many(100_000)...)
	p.draw()
	whole := p.m.cam.Whole()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		v := whole
		v.Size /= float64(1 + i%200)
		v.Lo = whole.Size / 3
		p.m.cam.Set(v)
		p.ui.View(p.m)
	}
}

// BenchmarkDrawBusy has a lane with all of the spans in one row, and the cursor on one of them.
func BenchmarkDrawBusy(b *testing.B) {
	p := dark(160, 50, repeated(100_000)...)
	p.key("down")
	b.ReportAllocs()
	for b.Loop() {
		p.ui.View(p.m)
	}
}

func BenchmarkSetSpans(b *testing.B) {
	for _, n := range []int{10, 100_000} {
		for _, look := range Looks() {
			b.Run(strconv.Itoa(n)+"/"+look.String(), func(b *testing.B) {
				spans := many(n)
				m := New(spans...).Look(look)
				b.ReportAllocs()
				for b.Loop() {
					m.SetSpans(spans...)
				}
			})
		}
	}
}
