// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// BenchmarkView draws a graph with 300 nodes, of which some are in sight.
func BenchmarkView(b *testing.B) {
	for _, flow := range Flows() {
		b.Run(flow.String(), func(b *testing.B) {
			p := dark(160, 50, nil, nil)
			nodes, edges := random(1, 300)
			p.m.SetNodes(nodes...).SetEdges(edges...).Flow(flow).SetCursor("n40")
			p.draw()
			b.ReportAllocs()
			for b.Loop() {
				p.draw()
			}
		})
	}
}

// BenchmarkPan draws the frames of a drag over a large graph.
func BenchmarkPan(b *testing.B) {
	p := dark(160, 50, nil, nil)
	nodes, edges := random(1, 300)
	p.m.SetNodes(nodes...).SetEdges(edges...)
	p.draw()
	b.ReportAllocs()
	x := 0
	p.ui.View(p.m).OnMouse(tea.MouseClickMsg{X: 80, Y: 20, Button: tea.MouseLeft})
	for b.Loop() {
		x++
		p.ui.View(p.m).OnMouse(tea.MouseMotionMsg{X: 80 - x%60, Y: 20, Button: tea.MouseLeft})
		p.draw()
	}
}

// BenchmarkArrange works out where everything is.
func BenchmarkArrange(b *testing.B) {
	for _, flow := range []Flow{Right, Free} {
		for _, n := range []int{30, 300} {
			b.Run(fmt.Sprintf("%s/%d", flow, n), func(b *testing.B) {
				nodes, edges := random(1, n)
				m := New(nodes, edges).Flow(flow)
				for b.Loop() {
					m.scene, m.stale = nil, true
					m.arranged()
				}
			})
		}
	}
}

// BenchmarkSettle draws the frames of nodes that find their places.
func BenchmarkSettle(b *testing.B) {
	p := dark(160, 50, nil, nil)
	nodes, edges := random(1, 60)
	p.m.SetNodes(nodes...).SetEdges(edges...).Flow(Free)
	p.draw()
	b.ReportAllocs()
	for b.Loop() {
		p.m.sim.warm(1, p.now)
		p.after(16 * time.Millisecond)
	}
}
