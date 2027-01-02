// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"getsteep.dev/steep/snapshot"
)

func TestSnapshots(t *testing.T) {
	t.Parallel()
	data := map[string]func() Data{
		"days":   func() Data { return year() },
		"matrix": func() Data { return traffic() },
	}
	for name, tm := range terminals() {
		for kind, of := range data {
			for _, look := range Looks() {
				for _, size := range [][2]int{{116, 10}, {40, 10}} {
					t.Run(fmt.Sprintf("%s/%s/%s/%dx%d", name, kind, look, size[0], size[1]), func(t *testing.T) {
						t.Parallel()
						p := newPage(tm, size[0], size[1], of())
						p.m.Look(look)
						snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
					})
				}
			}
		}
	}
}

func TestStateSnapshots(t *testing.T) {
	t.Parallel()
	tests := map[string]func(p *page){
		"blurred":    func(p *page) { p.m.Blur(); p.m.Caption("by hour") },
		"hovered":    func(p *page) { p.draw(); p.mouse(20, 2, moveTo) },
		"filled":     func(p *page) { p.m.Look(Filled); p.draw(); p.mouse(20, 2, moveTo) },
		"half":       func(p *page) { p.m.Look(Half); p.draw(); p.mouse(20, 2, moveTo) },
		"no legend":  func(p *page) { p.m.Legend(false) },
		"no readout": func(p *page) { p.m.Readout(false) },
		"diverging":  func(p *page) { p.m.Look(Filled).Ramp(profit).Scale(Continuous().Range(0, 1000)) },
		"around":     func(p *page) { p.m.Look(Filled).Ramp(profit).Scale(Continuous().Around(200)) },
		"heat":       func(p *page) { p.m.Look(Filled).Ramp(chart.Heat).Scale(Even(6)) },
		"filling":    func(p *page) { p.m.Look(Filled).CellSize(0, 0).SetData(large(6, 3)) },
		"large":      func(p *page) { p.m.SetData(large(200, 90)).SetCursor(40, 100) },
		"tip":        func(p *page) { p.m.Tip(func(c Cell) bloom.Child { return bloom.Text("about " + c.Label) }) },
		"empty":      func(p *page) { p.m.SetData(NewMatrix()) },
		"narrow":     func(p *page) { p.w = 14 },
		"short":      func(p *page) { p.h = 4 },
	}
	for name, set := range tests {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 64, 9, traffic())
				set(p)
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}

func profit(sc style.Scope) chart.Ramp { return chart.Diverging(sc, style.Danger, style.Success) }
