// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"fmt"
	"math"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"getsteep.dev/steep/snapshot"
)

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, tilted := range []bool{false, true} {
				for _, size := range [][2]int{{100, 24}, {40, 12}} {
					view := "flat"
					if tilted {
						view = "perspective"
					}
					t.Run(fmt.Sprintf("%s/%s/%s/%dx%d", name, look, view, size[0], size[1]), func(t *testing.T) {
						t.Parallel()
						p := live(tm, size[0], size[1], 12)
						p.m.Look(look).Perspective(tilted)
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
		"pointed":  func(p *page) { p.draw(); p.key("up", "up", "up") },
		"hovered":  func(p *page) { p.draw(); p.mouse(24, 9, moveTo) },
		"solid":    func(p *page) { p.m.Look(Solid); p.draw(); p.key("up", "up", "up") },
		"height":   func(p *page) { p.m.Look(Filled).Color(ByHeight) },
		"value":    func(p *page) { p.m.Look(Filled).Color(ByValue) },
		"ridge":    func(p *page) { p.m.Color(ByRidge) },
		"heat":     func(p *page) { p.m.Color(ByValue).Ramp(chart.Heat).NoHighlight() },
		"octant":   func(p *page) { p.m.Marker(chart.Octant) },
		"block":    func(p *page) { p.m.Marker(chart.Block) },
		"neutral":  func(p *page) { p.m.Tone(style.Neutral).Perspective(true).NoHighlight() },
		"normal":   func(p *page) { p.m.Normalize(true).ShowLabels(false).ShowAxis(false) },
		"between":  func(p *page) { p.m.Highlight(5, 20, style.Success) },
		"still":    func(p *page) { p.m.Keep(0) },
		"arriving": func(p *page) { p.m.Push(bump("new", 0.5, 60)); p.now = p.now.Add(60e6) },
		"rising":   func(p *page) { p.m.Rise(); p.now = p.now.Add(600e6) },
		"tip": func(p *page) {
			p.m.Tip(func(pt Point) bloom.Child { return bloom.Text("about " + pt.Label) })
			p.draw()
			p.key("up")
		},
		"few":       func(p *page) { p.m.Keep(0).SetRidges(bump("one", 0.3, 4), bump("two", 0.6, 3)) },
		"with tone": func(p *page) { r := bump("bad", 0.4, 50); r.Tone = style.Danger; p.m.Push(r); p.settle() },
		"empty":     func(p *page) { p.m.SetRidges() },
		"narrow":    func(p *page) { p.w = 12 },
		"short":     func(p *page) { p.h = 4 },
	}
	for name, set := range tests {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := live(terminals()[term], 64, 14, 8)
				set(p)
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}

// Everything works for a chart of nothing much.
func TestOddRidges(t *testing.T) {
	t.Parallel()
	for name, r := range map[string]Ridge{
		"no values": {Label: "a"},
		"one":       {Label: "a", Values: []float64{3}},
		"zeros":     {Label: "a", Values: []float64{0, 0, 0}},
		"odd":       {Label: "a", Values: []float64{math.NaN(), -4, math.Inf(1), 2, math.Inf(-1)}},
	} {
		for _, look := range Looks() {
			for _, size := range [][2]int{{30, 8}, {1, 1}, {3, 2}, {200, 1}} {
				p := dark(size[0], size[1], r, r, r)
				p.m.Look(look).Normalize(look == Filled).Perspective(look == Solid)
				p.draw()
				p.key("up", "left", "right", ".", "enter")
				p.mouse(size[0]/2, size[1]/2, moveTo, down, up)
				p.m.Push(r)
				p.m.To(r, r)
				if got := p.settle(); got == "" {
					t.Errorf("%s: nothing is drawn", name)
				}
			}
		}
	}
}
