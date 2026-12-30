// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"getsteep.dev/steep/snapshot"
)

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, size := range [][2]int{{72, 20}, {30, 8}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					p := newPage(tm, size[0], size[1], disk())
					p.m.Look(look)
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestStateSnapshots(t *testing.T) {
	t.Parallel()
	tests := map[string]func(p *page){
		"blurred":    func(p *page) { p.m.Blur() },
		"sliced":     func(p *page) { p.m.Tiling(Sliced) },
		"strips":     func(p *page) { p.m.Tiling(Strips) },
		"icicle":     func(p *page) { p.m.Tiling(Icicle).Look(Filled).Levels(3) },
		"jigsaw":     func(p *page) { p.m.Tiling(Jigsaw) },
		"one level":  func(p *page) { p.m.Levels(1) },
		"three":      func(p *page) { p.m.Levels(3) },
		"gauge":      func(p *page) { p.m.SetRoot(many(12, 2)).Gauge(true).Look(Filled) },
		"by ratio":   func(p *page) { p.m.SetRoot(many(12, 2)).Color(ByRatio).Look(Filled).Ramp(profit) },
		"by value":   func(p *page) { p.m.Color(ByValue).Look(Soft) },
		"gap":        func(p *page) { p.m.Look(Boxes).Gap(1, 0) },
		"zoomed":     func(p *page) { p.m.Zoom("src/") },
		"many":       func(p *page) { p.m.SetRoot(many(500, 6)) },
		"rest":       func(p *page) { p.m.SetRoot(many(500, 6)); p.m.rest = true; p.draw(); p.key("enter") },
		"one row":    func(p *page) { p.h = 1; p.m.Look(Compact).Levels(1) },
		"no room":    func(p *page) { p.w, p.h = 14, 2 },
		"empty":      func(p *page) { p.m.SetRoot(Item{Text: "x"}) },
		"tooltip":    func(p *page) { p.w = 40; p.m.SetCursor("src/", "store.go") },
		"zooming in": func(p *page) { p.draw(); p.m.Zoom("src/"); p.at = p.at.Add(p.m.styles.Get().Zoom.Duration / 5) },
	}
	for name, set := range tests {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 60, 14, disk())
				set(p)
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}

func profit(sc style.Scope) chart.Ramp { return chart.Diverging(sc, style.Danger, style.Success) }
