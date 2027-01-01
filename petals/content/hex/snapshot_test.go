// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"fmt"
	"testing"

	"bloomfx.dev/bloom/style"
	"getsteep.dev/steep/snapshot"
)

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, size := range [][2]int{{120, 18}, {80, 18}, {40, 9}} {
			for _, look := range []Look{Plain, Colored} {
				t.Run(fmt.Sprintf("%s/%dx%d/%d", name, size[0], size[1], look), func(t *testing.T) {
					t.Parallel()
					p := newPage(tm, size[0], size[1], elf())
					p.v.Title("a.out").Look(look).Boxed(look == Plain).Ranges(parts()...).Inspect(true).Ruler(true).Go(18)
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			}
		}
	}
}

func TestVariantSnapshots(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(p *page){
		"grouped":   func(p *page) { p.v.Group(2) },
		"grouped 4": func(p *page) { p.v.Group(4) },
		"binary":    func(p *page) { p.v.Format(Binary).Ruler(true) },
		"no text":   func(p *page) { p.v.HideText(true).HideTitle(true).HideScrollbar(true) },
		"text pane": func(p *page) { p.v.SetPane(Text).Go(35) },
		"selected":  func(p *page) { p.v.Ranges(parts()...).Select(2, 21) },
		"tones": func(p *page) {
			var rs []Range
			for i, tone := range style.Tones() {
				rs = append(rs, Range{From: 16 * i, To: 16*i + 6, Tone: tone})
			}
			p.v.Ranges(rs...).Go(200)
		},
		"text found":  func(p *page) { p.v.OpenFind(); _ = p.v.Find(Query{Text: "hello"}) },
		"bytes found": func(p *page) { p.v.OpenFind(); _ = p.v.Find(Query{Text: "00 00", Bytes: true}) },
		"blurred":     func(p *page) { p.focus.Clear() },
		"based":       func(p *page) { p.v.Base(0x7ffe_0000_1000).Title("stack") },
		"empty":       func(p *page) { p.v.SetData(nil).Boxed(true) },
	} {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				p := newPage(terminals()[term], 80, 12, elf())
				set(p)
				snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
			})
		}
	}
}
