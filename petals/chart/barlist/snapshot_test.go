// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom/style"
	"getsteep.dev/steep/snapshot"
)

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, size := range [][2]int{{64, 12}, {30, 7}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					p := newPage(tm, size[0], size[1], routes()...)
					p.m.Look(look).Top(6)
					p.draw()
					p.key("down")
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestStateSnapshots(t *testing.T) {
	t.Parallel()
	tests := map[string]func(p *page){
		"blurred":  func(p *page) { p.m.Blur() },
		"opened":   func(p *page) { p.draw(); p.key("down", "enter"); p.m.Blur() },
		"hovered":  func(p *page) { p.draw(); p.mouse(20, 2, moveTo) },
		"more":     func(p *page) { p.m.Top(3); p.draw(); p.key("end") },
		"expanded": func(p *page) { p.m.Top(3).SetExpanded(true) },
		"percentages": func(p *page) {
			p.m.Set(shares()...).Max(100).Format(func(v float64) string { return fmt.Sprintf("%.0f%%", v) })
		},
		"toned":             func(p *page) { p.m.Tone(style.Success).Look(Inside) },
		"no ranks":          func(p *page) { p.m.Ranks(false) },
		"empty":             func(p *page) { p.m.Set().EmptyText("No requests") },
		"below zero":        func(p *page) { p.m.Set(accounts()...).Below(style.Danger) },
		"below zero inside": func(p *page) { p.m.Set(accounts()...).Below(style.Danger).Look(Inside) },
		"below zero thin":   func(p *page) { p.m.Set(accounts()[:4]...).Look(Thin) },
		"all below zero":    func(p *page) { p.m.Set(accounts()[4:]...).Order(Ascending) },
		"tiny":              func(p *page) { p.w = 12 },
	}
	for name, set := range tests {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 56, 9, routes()...)
				set(p)
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}

func shares() []Item {
	return []Item{{Text: "Chrome", Value: 62}, {Text: "Safari", Value: 21}, {Text: "Firefox", Value: 9}, {Text: "Other", Value: 8}}
}

// accounts are how much each of some customers pays more than last month, or less.
func accounts() []Item {
	return []Item{
		{Text: "Acme", Value: 7500},
		{Text: "Umbrella", Value: -3120},
		{Text: "Globex", Value: 2250},
		{Text: "Hooli"},
		{Text: "Initech", Value: -1980, Tone: style.Warning},
		{Text: "Stark", Value: -40},
	}
}
