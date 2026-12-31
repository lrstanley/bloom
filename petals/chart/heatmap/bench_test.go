// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"math"
	"testing"
	"time"

	"bloomfx.dev/petals/control/datetime"
)

func BenchmarkDraw(b *testing.B) {
	for name, data := range map[string]Data{"year": year(), "large": large(1000, 1000)} {
		for _, look := range Looks() {
			b.Run(name+"/"+look.String(), func(b *testing.B) {
				p := dark(160, 50, data)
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

// BenchmarkSetData is for data that come in while they're on screen.
func BenchmarkSetData(b *testing.B) {
	for name, data := range map[string]Data{
		"year": year(), "large": large(1000, 1000),
		"century": NewDays(datetime.Range{From: datetime.NewDate(1926, time.January, 1), To: datetime.NewDate(2026, time.January, 1)},
			func(d datetime.Date) float64 { return math.Mod(float64(d.Day*d.Year), 17) }),
	} {
		b.Run(name, func(b *testing.B) {
			m := New(data)
			b.ReportAllocs()
			for b.Loop() {
				m.SetData(data)
			}
		})
	}
}
