// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
)

func marked(m *Map, n int) *Map {
	return m.SetMarks(
		Marks{Name: "found", Tone: style.Primary, Lines: every(n, n/3)},
		Marks{Name: "warnings", Tone: style.Warning, Lines: []int{n / 5}},
		Marks{Name: "errors", Tone: style.Danger, Lines: []int{n / 2, n/2 + 1}},
	)
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, size := range [][3]int{{60, 12, 90}, {34, 6, 2000}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					p := newPage(tm, size[0], size[1], code(size[2])...)
					marked(p.m, size[2]).Look(look)
					p.pos.Line = size[2] / 3
					p.draw()
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestStateSnapshots(t *testing.T) {
	t.Parallel()
	border := lipgloss.NewStyle().Border(lipgloss.RoundedBorder())
	tests := map[string]func(p *page) bloom.Child{
		"focused": func(p *page) bloom.Child { p.m.Focus(); return p.layout() },
		"scrolls": func(p *page) bloom.Child { p.m.LinesPerDot(1); return p.layout() },
		"columns": func(p *page) bloom.Child { p.m.Columns(40); return p.layout() },
		"legend": func(p *page) bloom.Child {
			return bloom.Box(border, p.layout()).Edge(bloom.Bottom, bloom.End, p.m.Legend())
		},
		"on a border": func(p *page) bloom.Child {
			return bloom.Box(border, bloom.Viewport(p.buf).ID(text).At(p.pos)).
				Edge(bloom.Right, bloom.Stretch, p.m.Look(MarksOnly))
		},
	}
	for name, layout := range tests {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 50, 10, code(300)...)
				marked(p.m, 300)
				p.pos.Line = 200
				p.draw()
				p.ui.View(layout(p))
				snapshot.AssertEqual(t, p.ui.View(layout(p)).Content, snapshot.WithSpinners(true))
			})
		}
	}
}
