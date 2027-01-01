// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"fmt"
	"testing"
	"testing/synctest"

	"bloomfx.dev/petals/collection"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To rewrite them, run the
// tests with UPDATE_SNAPSHOTS=true.

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, size := range [][2]int{{96, 16}, {56, 12}, {28, 6}} {
			t.Run(fmt.Sprintf("%s/%dx%d", name, size[0], size[1]), func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					m := New(paths()...).Multiple(true).Boxed(true).Title("Find file").Scores(true).Preview(source)
					p := newPage(tm, size[0], size[1], m)
					p.typing("lyrst")
					p.press("tab")
					snapshot.AssertEqual(t, p.draw())
				})
			})
		}
	}
}

func TestVariantSnapshots(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(p *page){
		"reverse":  func(p *page) { p.m.Reverse(true).Multiple(true); p.typing("go"); p.press("tab", "up") },
		"inline":   func(p *page) { p.m.Inline(4); p.typing("sty") },
		"empty":    func(p *page) { p.m.SetItems() },
		"no match": func(p *page) { p.typing("zzz") },
		"blurred":  func(p *page) { p.m.Boxed(true); p.focus.Clear() },
		"inverted": func(p *page) { p.m.Look(collection.Inverted); p.typing("lyr") },
		"arrow":    func(p *page) { p.m.Look(collection.Arrow); p.typing("lyr") },
		"loading": func(p *page) {
			p.m.Load(nil)
			p.m.Update(fedMsg{id: p.m.id, seq: p.m.loadSeq, items: paths()}, nil)
		},
		"failed": func(p *page) {
			p.m.Load(nil)
			p.m.Update(fedMsg{id: p.m.id, seq: p.m.loadSeq, items: paths(), done: true, err: errTest}, nil)
		},
		"not previewed": func(p *page) { p.m.Preview(source); p.take(nil); p.press("up") },
		"hidden":        func(p *page) { p.m.Preview(source).ShowPreview(false) },
	} {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					p := newPage(terminals()[term], 72, 12, New(paths()...))
					set(p)
					p.m.spinner.Delay(0)
					snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
				})
			})
		}
	}
}
