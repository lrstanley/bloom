// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"strconv"
	"testing"
)

func BenchmarkMap(b *testing.B) {
	for _, n := range []int{1000, 1_000_000} {
		in := 1000
		root := many(n/in, 1)
		for i := range root.Children {
			root.Children[i].Children = many(in, uint64(i)).Children //nolint:gosec // it's a small number
		}
		for _, look := range []Look{Lines, Filled, Cushion} {
			name := look.String() + "/" + strconv.Itoa(n)
			b.Run("still/"+name, func(b *testing.B) {
				p := dark(160, 50, root)
				p.m.Look(look)
				p.draw()
				b.ReportAllocs()
				for b.Loop() {
					p.ui.View(p.m)
				}
			})
			b.Run("moving/"+name, func(b *testing.B) {
				p := dark(160, 50, root)
				p.m.Look(look)
				p.draw()
				p.m.Zoom(root.Children[0].Text)
				p.at = p.at.Add(p.m.styles.Get().Zoom.Duration / 4)
				p.draw()
				b.ReportAllocs()
				for b.Loop() {
					p.ui.View(p.m)
				}
			})
		}
		b.Run("layout/"+strconv.Itoa(n), func(b *testing.B) {
			p := dark(160, 50, root)
			p.draw()
			st := p.m.styles.Get()
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				p.m.sync(&st, 160+i%2, 50)
			}
		})
		b.Run("reload/"+strconv.Itoa(n), func(b *testing.B) {
			p := dark(160, 50, root)
			p.draw()
			b.ReportAllocs()
			st := p.m.styles.Get()
			for b.Loop() {
				p.m.SetRoot(root)
				p.m.sync(&st, 160, 50)
			}
		})
	}

	// A folder with many files of about the same size, and what's in its rest.
	flat := Item{Text: "flat"}
	for i := range 100_000 {
		flat.Children = append(flat.Children, Item{Text: strconv.Itoa(i), Value: 1000 + float64(i*7919%1000)})
	}
	for _, skips := range [][]int{nil, {500}} {
		b.Run("flat/"+strconv.Itoa(len(skips)), func(b *testing.B) {
			p := dark(160, 50, flat)
			p.m.goTo(nil, skips)
			p.draw()
			st := p.m.styles.Get()
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				p.m.sync(&st, 160+i%2, 50)
			}
		})
	}

	// As many colors as there are tiles, in the look that mixes them the most.
	b.Run("colors", func(b *testing.B) {
		p := dark(160, 50, deepTree(200, 2, 1))
		p.m.Look(Cushion).Color(ByRatio)
		p.draw()
		b.ReportAllocs()
		for b.Loop() {
			p.ui.View(p.m)
		}
	})
	b.Run("label", func(b *testing.B) {
		p := dark(160, 50, many(1000, 1))
		p.m.Look(Filled).Label(func(t Tile, _, _ int) string { return t.Item.Text })
		p.draw()
		b.ReportAllocs()
		for b.Loop() {
			p.ui.View(p.m)
		}
	})
}
