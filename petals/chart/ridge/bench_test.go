// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ridge

import (
	"testing"
	"time"
)

func BenchmarkDraw(b *testing.B) {
	for _, look := range Looks() {
		b.Run(look.String(), func(b *testing.B) {
			p := live(terminals()["truecolor"], 160, 50, 30)
			p.m.Look(look).Perspective(true)
			p.draw()
			b.ReportAllocs()
			for b.Loop() {
				p.ui.View(p.m)
			}
		})
	}
}

// BenchmarkPush is for ridges that come in, with a frame of them on their way.
func BenchmarkPush(b *testing.B) {
	p := live(terminals()["truecolor"], 160, 50, 30)
	p.draw()
	r := p.m.Ridges()[0]
	b.ReportAllocs()
	for b.Loop() {
		p.m.Push(r)
		p.now = p.now.Add(100 * time.Millisecond)
		p.ui.View(p.m)
	}
}
