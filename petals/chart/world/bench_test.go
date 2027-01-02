// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"testing"
	"time"
)

func BenchmarkDraw(b *testing.B) {
	for _, look := range Looks() {
		for name, change := range map[string]func(p *page){
			"still":  func(*page) {},
			"turned": func(p *page) { p.m.view.Lon = wrap(p.m.view.Lon + 1) },
		} {
			b.Run(look.String()+"/"+name, func(b *testing.B) {
				p := service(terminals()["truecolor"], 160, 50)
				p.m.Look(look).Night(p.now)
				p.draw()
				b.ReportAllocs()
				for b.Loop() {
					change(p)
					p.ui.View(p.m)
				}
			})
		}
	}
}

// BenchmarkSend is for a map with a lot going on.
func BenchmarkSend(b *testing.B) {
	p := service(terminals()["truecolor"], 160, 50)
	p.draw()
	b.ReportAllocs()
	for b.Loop() {
		p.m.Send(Arc{From: sydney, To: frankfurt})
		p.now = p.now.Add(50 * time.Millisecond)
		p.ui.View(p.m)
	}
}
