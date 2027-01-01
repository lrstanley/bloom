// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"strconv"
	"testing"
)

func BenchmarkDraw(b *testing.B) {
	for _, n := range []int{10, 100_000} {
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

// BenchmarkDrawGroup draws a group whose tasks are all in one row, far higher than the screen.
func BenchmarkDrawGroup(b *testing.B) {
	tasks := many(30_000)
	for i := range tasks {
		tasks[i].Group = "all"
	}
	p := dark(160, 50, tasks...)
	p.m.Look(Compact)
	p.draw()
	b.ReportAllocs()
	for b.Loop() {
		p.ui.View(p.m)
	}
}

// BenchmarkNudge moves a task with the keys.
func BenchmarkNudge(b *testing.B) {
	p := dark(160, 50, many(100_000)...)
	p.m.Movable(true)
	p.draw()
	b.ReportAllocs()
	for b.Loop() {
		p.m.nudge(1, 1)
		p.m.nudge(-1, -1)
	}
}

func BenchmarkSetTasks(b *testing.B) {
	for _, n := range []int{10, 100_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			tasks := many(n)
			m := New(tasks...)
			b.ReportAllocs()
			for b.Loop() {
				m.SetTasks(tasks...)
			}
		})
	}
}
