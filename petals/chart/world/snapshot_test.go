// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"fmt"
	"testing"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"getsteep.dev/steep/snapshot"
)

// service is a map of users, with regions.
func service(tm terminal, w, h int) *page {
	p := newPage(tm, w, h, users()...)
	places, arcs := regions()
	p.m.SetPlaces(places...).SetArcs(arcs...).Caption("users")
	return p
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, size := range [][2]int{{100, 28}, {40, 12}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					p := service(tm, size[0], size[1])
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
		"pointed":      func(p *page) { p.draw(); p.key("home") },
		"at a place":   func(p *page) { p.m.aim = aim{by: aimKeys, stop: stop{-1, 0}} },
		"zoomed":       func(p *page) { p.m.ZoomTo(Point{48, 10}, 6) },
		"zoomed globe": func(p *page) { p.m.Look(Globe).ZoomTo(Point{48, 10}, 3) },
		"night":        func(p *page) { p.m.Night(p.now) },
		"globe night":  func(p *page) { p.m.Look(Globe).ZoomTo(Point{10, 40}, 1).Night(p.now) },
		"half-block":   func(p *page) { p.m.Marker(chart.HalfBlock) },
		"braille":      func(p *page) { p.m.Marker(chart.Braille) },
		"ascii":        func(p *page) { p.m.Marker(chart.ASCII) },
		"heat":         func(p *page) { p.m.Ramp(chart.Heat).Scale(chart.Log().Range(100, 5000)) },
		"change": func(p *page) {
			p.m.SetCountries(Country{Code: "US", Value: 12}, Country{Code: "BR", Value: -30}, Country{Code: "RU", Value: 2}, Country{Code: "CN", Value: 28}, Country{Code: "AU", Value: -8})
		},
		"tones": func(p *page) {
			p.m.SetArcs().SetPlaces().SetCountries(Country{Code: "US", Tone: style.Success}, Country{Code: "BR", Tone: style.Danger}, Country{Code: "IN", Tone: style.Warning})
		},
		"sending": func(p *page) {
			p.m.SetArcs()
			p.draw()
			p.m.Send(Arc{From: sydney, To: frankfurt, Tone: style.Info})
			p.m.Ping(saoPaulo, style.Danger)
			p.now = p.now.Add(500 * time.Millisecond)
		},
		"nothing": func(p *page) { p.m.SetCountries().SetPlaces().SetArcs() },
	}
	for name, set := range tests {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := service(terminals()[term], 80, 22)
				set(p)
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}
