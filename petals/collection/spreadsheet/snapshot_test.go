// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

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
		for _, size := range [][2]int{{100, 16}, {60, 14}, {30, 9}} {
			for look := Ruled; look <= Borderless; look++ {
				t.Run(fmt.Sprintf("%s/%dx%d/%d", name, size[0], size[1], look), func(t *testing.T) {
					t.Parallel()
					p := newPage(tm, size[0], size[1], sales())
					p.v.Title("sales-2026").Info("Sheet1").Look(look).Boxed(look != Zebra).Freeze(1, 1).
						Format(Decimals(-1, ",")).Select(Range{At("B3"), At("D5")})
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestVariantSnapshots(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(p *page){
		"plain":   func(*page) {},
		"blurred": func(p *page) { p.v.Select(Range{At("B3"), At("C4")}); p.focus.Clear() },
		"failed":  func(p *page) { p.v.Go(At("C8")) },
		"editing": func(p *page) {
			p.v.Go(At("F2"))
			p.draw()
			p.press("enter")
		},
		"pointing": func(p *page) {
			p.v.Go(At("C7"))
			p.draw()
			p.write("=SUM(")
			p.press("up", "up", "shift+up", "shift+left")
			p.write(")+D2+E3*D2")
		},
		"scrolled": func(p *page) { p.v.Freeze(1, 2).Go(At("M40")) },
		"bare":     func(p *page) { p.v.HideBar(true).HideStatus(true).HideTitle(true).HideScrollbar(true) },
		"tones": func(p *page) {
			p.v.Go(At("H9")).Tone(func(at Ref, _ Value) style.Tone { return style.Tones()[at.Col%len(style.Tones())] })
		},
		"edge": func(p *page) {
			p.draw()
			p.mouse(tea.MouseMotionMsg{X: p.v.drawn.across[1].x + p.v.drawn.across[1].w, Y: 2})
		},
		"empty": func(p *page) { p.v.SetSheet(NewSheet()).Size(3, 4).Boxed(true) },
	} {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 80, 14, sales())
				p.v.Title("sales")
				set(p)
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}
