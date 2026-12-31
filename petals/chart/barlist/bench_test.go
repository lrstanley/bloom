// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

func BenchmarkDraw(b *testing.B) {
	for name, n := range map[string]int{"10": 10, "100000": 100_000} {
		for _, look := range Looks() {
			b.Run(name+"/"+look.String(), func(b *testing.B) {
				p := dark(160, 50, numbered(n)...)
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

// BenchmarkSet is for values that come in while they're on screen.
func BenchmarkSet(b *testing.B) {
	for name, n := range map[string]int{"10": 10, "100000": 100_000} {
		for _, over := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/hovered=%v", name, over), func(b *testing.B) {
				r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // it's to be the same each time
				var sets [2][]Item
				for i := range sets {
					sets[i] = numbered(n)
					for j := range sets[i] {
						sets[i][j].Value = r.Float64() * 1e6
					}
				}
				m := New(sets[0]...).Top(10)
				m.over = over
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					m.Set(sets[i%2]...)
				}
			})
		}
	}
}
