// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"fmt"
	"image"
	"math"
	"slices"
	"testing"
)

// TestCover checks that at any size, the tiles cover the room exactly, each inside the
// one that it's in, in every tiling and look.
func TestCover(t *testing.T) {
	t.Parallel()
	roots := map[string]Item{
		"disk": disk(), "one": branch("x", leaf("a", 1)), "many": many(400, 1), "deep": deepTree(9, 4, 2),
		"uneven": branch("x", leaf("a", 1e12), leaf("b", 1), leaf("c", 1), branch("d", leaf("e", 1e11), leaf("f", 3))),
		"same":   branch("x", leaf("a", 1), leaf("b", 1), leaf("c", 1), leaf("d", 1), leaf("e", 1), leaf("f", 1), leaf("g", 1)),
	}
	for name, root := range roots {
		sums := addUp(nil, &root)
		for _, look := range append(Looks(), shaded) {
			for _, tiling := range Tilings() {
				if look == Boxes && tiling == Jigsaw {
					continue // it's drawn with lines
				}
				t.Run(fmt.Sprintf("%s/%d/%s", name, look, tiling), func(t *testing.T) {
					t.Parallel()
					for w := 1; w < 90; w += 1 + w/6 {
						for h := 1; h < 40; h += 1 + h/6 {
							s := setup{cols: w, rows: h, look: look, tiling: tiling, levels: 3, head: h >= 4, colors: 4}
							if look == Boxes {
								s.gap = image.Pt(w%3, h%2)
							}
							sc, _ := build(s, sums, ref{it: &root}, nil, nil, 0, memory{})
							checkScene(t, sc, &s, sums[0].value)
						}
					}
				})
			}
		}
	}
}

func checkScene(t *testing.T, sc *scene, s *setup, total float64) {
	t.Helper()
	if sc.w <= 0 || sc.h <= 0 {
		return
	}
	at := fmt.Sprintf("%dx%d", s.cols, s.rows)
	seen := make([]int, sc.w*sc.h)
	top := 0.0
	for i := range sc.tiles {
		tl := &sc.tiles[i]
		if i == 0 {
			continue
		}
		if tl.parent == 0 {
			top += tl.value
		}
		up := sc.tiles[tl.parent].r
		if s.tiling == Icicle {
			up.Max.Y = sc.h // it's below it
		}
		if !tl.r.In(up) || tl.r.Empty() {
			t.Fatalf("%s: tile %d %v isn't in %v", at, i, tl.r, up)
		}
		if tl.branch && s.tiling != Icicle {
			continue
		}
		pieces := tl.pieces
		if pieces == nil {
			pieces = []image.Rectangle{tl.r}
		}
		for _, r := range pieces {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					seen[y*sc.w+x]++
				}
			}
		}
	}
	if len(sc.tiles) > 1 && math.Abs(top-total) > total*1e-9 {
		t.Fatalf("%s: the tiles add up to %v, not %v", at, top, total)
	}
	for n, c := range seen {
		o := int(sc.own[n])
		switch {
		case o < 0:
			t.Fatalf("%s: nothing is at %d,%d", at, n%sc.w, n/sc.w)
		case s.tiling == Icicle:
			if c != 1 && o > 0 && s.gap == (image.Point{}) {
				t.Fatalf("%s: %d tiles are at %d,%d", at, c, n%sc.w, n/sc.w)
			}
		case c > 1:
			t.Fatalf("%s: %d tiles are at %d,%d", at, c, n%sc.w, n/sc.w)
		case c == 0 && !sc.tiles[o].branch && len(sc.tiles) > 1 && s.gap == (image.Point{}):
			t.Fatalf("%s: no tile is at %d,%d", at, n%sc.w, n/sc.w)
		}
		if up := sc.tiles[o]; c == 0 && up.branch && s.gap == (image.Point{}) && s.look != Boxes && s.tiling != Icicle {
			// It's the row with its name.
			first := up.r.Min.Y
			if y := n / sc.w; !up.head || y > first+1 || y > first && !sc.halves {
				t.Fatalf("%s: %d,%d of %q is empty", at, n%sc.w, y, up.key)
			}
		}
	}
}

// TestAreas checks that a tile is about as large as its value.
func TestAreas(t *testing.T) {
	t.Parallel()
	root := many(60, 5)
	sums := addUp(nil, &root)
	for _, tiling := range Tilings() {
		sc, _ := build(setup{cols: 160, rows: 50, look: Filled, tiling: tiling, levels: 1}, sums, ref{it: &root}, nil, nil, 0, memory{})
		area := make([]float64, len(sc.tiles))
		for _, o := range sc.own {
			area[o]++
		}
		for i, tl := range sc.tiles {
			if want := tl.share * 160 * 50; i > 0 && want > 300 && math.Abs(area[i]-want) > want*0.12 {
				t.Errorf("%s: %q takes %v places, want about %.0f", tiling, tl.key, area[i], want)
			}
		}
	}
}

// TestSquarified checks that tiles are about square on screen, where a cell is twice as
// tall as it's wide.
func TestSquarified(t *testing.T) {
	t.Parallel()
	root := many(40, 3)
	sums := addUp(nil, &root)
	sc, _ := build(setup{cols: 120, rows: 40, look: Filled, levels: 1}, sums, ref{it: &root}, nil, nil, 0, memory{})
	for _, tl := range sc.tiles[1:] {
		w, h := float64(tl.r.Dx()), 2*float64(tl.r.Dy())
		if long := max(w/h, h/w); long > 3 && w*h > 60 {
			t.Errorf("%q is %vx%v", tl.key, w, h)
		}
	}
}

// TestSteady checks that tiles stay in their places while their values change a little.
func TestSteady(t *testing.T) {
	t.Parallel()
	root := many(50, 9)
	s := setup{cols: 100, rows: 30, look: Filled, levels: 1, colors: 4}
	sums := addUp(nil, &root)
	was, kept := build(s, sums, ref{it: &root}, nil, nil, 0, memory{})
	anew := 0
	for step := range 20 {
		for i := range root.Children {
			root.Children[i].Value *= 1 + 0.04*math.Sin(float64(step*7+i*3))
		}
		var now *scene
		now, kept = build(s, addUp(sums[:0], &root), ref{it: &root}, nil, nil, 0, kept)
		moved := 0
		for i := range now.tiles {
			at := slices.IndexFunc(was.tiles, func(o tile) bool { return o.key == now.tiles[i].key && o.rest == now.tiles[i].rest })
			if at < 0 {
				continue
			}
			a, b := was.tiles[at].r, now.tiles[i].r
			if d := a.Min.Sub(b.Min); max(d.X, -d.X) > 6 || max(d.Y, -d.Y) > 3 {
				moved++
			}
			if i > 0 && now.tiles[i].rest == 0 && was.tiles[at].color != now.tiles[i].color {
				t.Errorf("step %d: %q changed its color", step, now.tiles[i].key)
			}
		}
		if moved > 2 {
			anew++
		}
		was = now
	}
	if anew > 3 {
		t.Errorf("the tiles went elsewhere %d times", anew)
	}
}

func TestColors(t *testing.T) {
	t.Parallel()
	root := deepTree(12, 2, 4)
	sc, _ := build(setup{cols: 120, rows: 40, look: Compact, levels: 2, colors: 5}, addUp(nil, &root), ref{it: &root}, nil, nil, 0, memory{})
	same, all := 0, 0
	for y := range sc.h {
		for x := range sc.w - 1 {
			a, b := &sc.tiles[sc.own[y*sc.w+x]], &sc.tiles[sc.own[y*sc.w+x+1]]
			if a == b || a.rest > 0 || b.rest > 0 {
				continue
			}
			all++
			if ta, tb := &sc.tiles[a.top], &sc.tiles[b.top]; ta.color == tb.color && (ta != tb || a.color == b.color) {
				same++
			}
		}
	}
	if same*20 > all {
		t.Errorf("%d of %d places beside each other have the same color", same, all)
	}
}

func TestCurve(t *testing.T) {
	t.Parallel()
	for w := 1; w < 40; w++ {
		for h := 1; h < 40; h++ {
			got := curve(w, h)
			seen := map[image.Point]bool{}
			for i, p := range got {
				if seen[p] || !p.In(image.Rect(0, 0, w, h)) {
					t.Fatalf("%dx%d: %v is there twice, or outside", w, h, p)
				}
				seen[p] = true
				if i > 0 {
					if d := p.Sub(got[i-1]); max(d.X, -d.X) > 1 || max(d.Y, -d.Y) > 1 {
						t.Fatalf("%dx%d: it jumps from %v to %v", w, h, got[i-1], p)
					}
				}
			}
			if len(got) != w*h {
				t.Fatalf("%dx%d: %d places", w, h, len(got))
			}
		}
	}
}

func TestAddUp(t *testing.T) {
	t.Parallel()
	root := branch("x",
		Item{Text: "a", Value: 3, Ratio: 1},
		Item{Text: "b", Value: 99, Children: []Item{{Text: "c", Value: 1, Ratio: 0.2}, {Text: "d", Value: -5}, {Text: "e", Value: math.NaN()}}},
		leaf("inf", math.Inf(1)),
	)
	got := addUp(nil, &root)
	want := []sum{{4, 0.8, 7}, {3, 1, 1}, {1, 0.2, 4}, {1, 0.2, 1}, {0, 0, 1}, {0, 0, 1}, {0, 0, 1}}
	for i := range want {
		if math.Abs(got[i].value-want[i].value) > 1e-9 || math.Abs(got[i].ratio-want[i].ratio) > 1e-9 || got[i].size != want[i].size {
			t.Errorf("item %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestNames(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ got, want string }{
		{Lines.String(), "lines"},
		{Compact.String(), "compact"},
		{Look(99).String(), "look(99)"},
		{Squarified.String(), "squarified"},
		{Jigsaw.String(), "jigsaw"},
		{Tiling(99).String(), "tiling(99)"},
		{ByBranch.String(), "branch"},
		{ByRatio.String(), "ratio"},
		{Coloring(99).String(), "coloring(99)"},
		{fmt.Sprint(len(Looks()), len(Tilings()), len(Colorings())), "6 5 3"},
		{percent(0.0002), "<0.1%"},
		{percent(0.0234), "2.3%"},
		{percent(0.05), "5%"},
		{percent(0.426), "43%"},
		{percent(0), "0%"},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
