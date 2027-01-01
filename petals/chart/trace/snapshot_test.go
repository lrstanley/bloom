// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, size := range [][2]int{{110, 24}, {44, 12}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					spans := request()
					if look == Waterfall {
						spans = steps()
					}
					p := newPage(tm, size[0], size[1], spans...)
					p.m.Look(look)
					p.draw()
					p.key("down", "down")
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestStateSnapshots(t *testing.T) {
	t.Parallel()
	hover := func(p *page, x, y int) { p.draw(); p.mouse(x, y, moveTo); p.settle() }
	tests := map[string]func(p *page){
		"blurred":     func(p *page) { p.m.Blur() },
		"hovered":     func(p *page) { hover(p, 60, 4) },
		"hovered run": func(p *page) { hover(p, 40, 6) },
		"slowest":     func(p *page) { p.draw(); p.key("n") },
		"close":       func(p *page) { p.draw(); p.m.SetCursor("price40q"); p.key("enter", "s") },
		"closest":     func(p *page) { p.draw(); p.m.Show(400*ms, 400*ms+20_000) },
		"called":      func(p *page) { p.draw(); p.m.SetCursor("pay"); p.settle() },
		"folded":      func(p *page) { p.m.Fold("checkout", true).Fold("postgres", true) },
		"names":       func(p *page) { hover(p, 3, 4) },
		"toned":       func(p *page) { p.m.Tones(style.Secondary) },
		"only bars":   func(p *page) { p.m.Overview(false).Readout(false) },
		"flame":       func(p *page) { p.m.Look(Flame); p.draw(); p.key("n", "0") },
		"flame close": func(p *page) { p.m.Look(Flame); p.draw(); p.m.SetCursor("pay"); p.key("enter") },
		"shut steps": func(p *page) {
			p.m.SetSpans(steps()...).Look(Waterfall)
			p.draw()
			p.m.SetCursor("lint")
			p.key("space")
		},
		"empty": func(p *page) { p.m.SetSpans().EmptyText("Nothing ran") },
		"short": func(p *page) { p.h = 6 },
		"tiny":  func(p *page) { p.w, p.h = 14, 5 },
		"scrolled": func(p *page) {
			p.h = 9
			p.draw()
			p.mouse(3, 4, wheel(tea.MouseWheelDown, 0))
		},
	}
	for name, set := range tests {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 90, 18, request()...)
				set(p)
				snapshot.AssertEqual(t, p.settle(), snapshot.WithSpinners(true))
			})
		}
	}
}
