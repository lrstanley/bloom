// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/datetime"
	"getsteep.dev/steep/snapshot"
)

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, size := range [][2]int{{108, 20}, {44, 12}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					p := newPage(tm, size[0], size[1], grouped()...)
					p.m.Look(look).Title("Platform v2")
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
	hover := func(p *page, task string, at int) {
		p.draw()
		i := p.m.index[task]
		x, _ := p.m.paint.bar(&p.m.tasks[i])
		p.mouse(p.left()+x+at, p.top()+p.m.tasks[i].line, moveTo)
	}
	tests := map[string]func(p *page){
		"blurred":    func(p *page) { p.m.Blur() },
		"hovered":    func(p *page) { hover(p, "billing", 6) },
		"end":        func(p *page) { hover(p, "billing", 20) },
		"box end":    func(p *page) { p.m.Look(Outlined); hover(p, "auth", 20) },
		"picked":     func(p *page) { p.m.SetTasks(grouped()...).Look(Compact); p.draw(); p.key("right") },
		"day":        func(p *page) { p.m.SetScale(Day) },
		"month":      func(p *page) { p.m.SetScale(Month) },
		"late":       func(p *page) { p.m.SetTasks(late()...) },
		"slipped":    func(p *page) { p.m.SetTasks(slipped()...) },
		"slip box":   func(p *page) { p.m.SetTasks(slipped()...).Look(Outlined); p.h = 26 },
		"slip row":   func(p *page) { p.m.SetTasks(slipped()...).Look(Compact) },
		"no readout": func(p *page) { p.m.Readout(false) },
		"toned":      func(p *page) { p.m.Tone(style.Secondary) },
		"empty":      func(p *page) { p.m.SetTasks().EmptyText("Nothing planned") },
		"short":      func(p *page) { p.h = 5 },
		"tiny":       func(p *page) { p.w, p.h = 12, 6 },
	}
	for name, set := range tests {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 90, 14, roadmap()...)
				set(p)
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}

// slipped returns tasks that aren't when they were first planned.
func slipped() []Task {
	plan := func(from, to datetime.Date) datetime.Range { return datetime.Range{From: from, To: to} }
	return []Task{
		{Text: "Later", Start: day(3, 12), End: day(3, 24), Progress: 0.4, Baseline: plan(day(3, 5), day(3, 17))},
		{Text: "Longer", Group: "a", Start: day(3, 10), End: day(4, 4), Progress: 0.3, Baseline: plan(day(3, 10), day(3, 22))},
		{Text: "Shorter", Group: "a", Start: day(4, 8), End: day(4, 12), Baseline: plan(day(4, 8), day(4, 20))},
		{Text: "Earlier", Group: "a", Start: day(4, 14), End: day(4, 20), Baseline: plan(day(4, 24), day(4, 30))},
		{Text: "On time", Group: "a", Start: day(4, 22), End: day(4, 28), Baseline: plan(day(4, 22), day(4, 28))},
		{Text: "Launch", Group: "b", Start: day(4, 20), Milestone: true, Baseline: plan(day(4, 13), day(4, 13))},
		{Text: "Not planned", Group: "b", Baseline: plan(day(4, 13), day(4, 13))},
	}
}

// late returns tasks that start before what they wait for has ended.
func late() []Task {
	a := Task{Key: "a", Text: "Design", Start: day(3, 10), End: day(3, 24)}
	return []Task{
		{Key: "before", Text: "Done before", Start: day(3, 4), End: day(3, 12), After: []string{"a"}},
		a,
		{Key: "during", Text: "Overlaps", Start: day(3, 20), End: day(4, 4), After: []string{"a"}},
		{Key: "next", Text: "Right after", Start: day(3, 25), End: day(4, 1), After: []string{"a"}},
		{Key: "later", Text: "With a gap", Start: day(3, 30), End: day(4, 9), After: []string{"a"}},
		{Key: "m", Text: "On the last day", Start: day(3, 24), Milestone: true, After: []string{"a"}},
		{Key: "no", Text: "Not planned", After: []string{"a"}},
	}
}
