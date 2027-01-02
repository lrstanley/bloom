// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"fmt"
	"testing"
	"time"

	"getsteep.dev/steep/snapshot"
)

// jobs is the pipeline, with its tests folded or not.
func jobs(tm terminal, w, h int, folded bool) *page {
	n, e := pipeline()
	p := newPage(tm, w, h, n, e)
	p.m.SetGroups(Group{Key: "tests", Detail: "4 jobs · 41s"}).SetFolded("tests", folded).Legend(true)
	return p
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		for _, look := range Looks() {
			for _, size := range [][2]int{{128, 28}, {60, 16}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", name, look, size[0], size[1]), func(t *testing.T) {
					t.Parallel()
					p := jobs(tm, size[0], size[1], true)
					p.m.Look(look).SetCursor("package")
					snapshot.AssertEqual(t, p.draw())
				})
			}
		}
	}
}

func states() map[string]func(tm terminal) *page {
	return map[string]func(tm terminal) *page{
		"unfolded": func(tm terminal) *page { return jobs(tm, 128, 28, false) },
		"down":     func(tm terminal) *page { p := jobs(tm, 100, 36, true); p.m.Flow(Down); return p },
		"down compact": func(tm terminal) *page {
			p := jobs(tm, 80, 30, false)
			p.m.Flow(Down).Look(Compact).SetCursor("report")
			return p
		},
		"after": func(tm terminal) *page {
			p := jobs(tm, 128, 28, false)
			p.m.Reach(After).SetCursor("unit")
			return p
		},
		"before": func(tm terminal) *page {
			p := jobs(tm, 128, 28, false)
			p.m.Look(Compact).Reach(Before).SetCursor("package")
			return p
		},
		"blurred": func(tm terminal) *page {
			p := jobs(tm, 128, 20, true)
			p.m.SetCursor("tests")
			p.m.Blur()
			return p
		},
		"circle": func(tm terminal) *page {
			p := newPage(tm, 70, 12, []Node{{Text: "plan", Status: OK}, {Text: "apply", Detail: "attempt 3", Status: Running}, {Text: "verify"}},
				[]Edge{{"plan", "apply"}, {"apply", "verify"}, {"verify", "apply"}})
			p.m.SetCursor("verify")
			return p
		},
		"free": func(tm terminal) *page {
			p := mesh(tm, 100, 26)
			p.m.Legend(true).SetCursor("orders")
			return p
		},
		"free boxed": func(tm terminal) *page {
			p := mesh(tm, 100, 36)
			p.m.Look(Boxed).Reach(After).SetCursor("search")
			return p
		},
		"settling": func(tm terminal) *page {
			p := mesh(tm, 100, 26)
			p.draw()
			p.m.Settle()
			p.now = p.now.Add(150 * time.Millisecond)
			return p
		},
		"tip": func(tm terminal) *page {
			p := jobs(tm, 128, 20, true)
			p.m.Look(Compact)
			p.draw()
			p.key("home", "right")
			return p
		},
		"hovered": func(tm terminal) *page {
			p := jobs(tm, 128, 28, true)
			p.draw()
			r, _ := p.m.scene.find("lint")
			at := r.Sub(p.m.sight(p.now).Min).Min
			p.mouse(at.X+3, at.Y+1, moveTo)
			return p
		},
		"nothing": func(tm terminal) *page { return newPage(tm, 40, 6, nil, nil) },
	}
}

func TestStateSnapshots(t *testing.T) {
	t.Parallel()
	for name, set := range states() {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			t.Run(name+"/"+term, func(t *testing.T) {
				t.Parallel()
				snapshot.AssertEqual(t, set(terminals()[term]).draw())
			})
		}
	}
}
