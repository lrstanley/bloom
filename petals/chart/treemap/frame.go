// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"image"
	"math"
	"slices"
	"time"

	"bloomfx.dev/petals/internal/redraw"
)

// frame is the tiles as they're drawn at a moment: those of a scene, or of two while one
// turns into the other.
type frame struct {
	grid

	shown []shown
	own   []int32
	light []float32

	still bool    // it's all of one scene
	most  float64 // the largest value of a tile, for [ByValue]

	mixed   []int32 // the storage of own while it moves
	heights []float64
}

// shown is a tile where it's drawn.
type shown struct {
	*tile

	of    *scene
	index int             // in its scene
	r     image.Rectangle // as [tile.r]
	first int             // where the tiles of its scene start in the frame
}

// sync builds the scene for a map of w×h cells, if it isn't the one it has.
func (m *Model) sync(st *Styles, w, h int) {
	s := setup{
		rev: m.rev, cols: w, rows: h, look: st.look(), tiling: m.tiling, levels: m.levels, colors: len(st.Branches),
	}
	if s.tiling == Jigsaw && s.look == Boxes {
		s.look = Lines
	}
	if s.look == Boxes {
		s.gap = m.gap
	}
	s.head = !m.untitled && st.Look != Compact && h >= 4
	d := &m.drawn
	if d.scene != nil && d.setup == s {
		return
	}
	m.rebuild(s)
}

// rebuild builds the scene for s.
func (m *Model) rebuild(s setup) {
	d := &m.drawn
	same := d.setup
	if same.rev = s.rev; same != s {
		// Tiles stay in their places when values change, but not in another shape.
		d.from = nil
		d.kept.plans = nil
	}
	d.setup = s
	d.scene, d.kept = build(s, m.sums, m.at, m.view, m.skips, m.tone, d.kept)
	d.frame.heights = nil
}

// compose lays the tiles out for now.
func (m *Model) compose(st *Styles, now time.Time) *frame {
	d := &m.drawn
	f, s := &d.frame, d.scene
	f.grid, f.shown, f.still = s.grid, f.shown[:0], true
	if d.from != nil {
		window, in, zooms := way(d.from, s)
		tr := st.Glide
		if zooms {
			tr = st.Zoom
		}
		if t := redraw.Progress(tr, d.since, now); t < 1 && len(s.tiles) > 0 && (zooms || slices.Equal(d.from.view, s.view)) {
			f.still = false
			f.mixed = slices.Grow(f.mixed[:0], len(s.own))[:len(s.own)]
			all := image.Rect(0, 0, s.w, s.h)
			switch {
			case !zooms:
				f.put(d.from, nil, true)
				f.put(s, m.glide(d.from, s, t), false)
			case in:
				f.put(d.from, nil, true)
				f.put(s, into(all, between(window, all, t)), true)
			default:
				f.put(s, nil, true)
				f.put(d.from, into(all, between(all, window, t)), true)
			}
			f.own = f.mixed
		} else if t >= 1 {
			d.from = nil
		}
	}
	if f.still {
		for i := range s.tiles {
			f.shown = append(f.shown, shown{tile: &s.tiles[i], of: s, index: i, r: s.tiles[i].r})
		}
		f.own = s.own
	}
	f.most = 0
	for i := range f.shown {
		if t := f.shown[i].tile; !t.branch && t.rest == 0 && i > 0 {
			f.most = max(f.most, t.value)
		}
	}
	return f
}

// put adds the tiles of s to a frame, moved by to. With over, they replace what's
// already there, also where s has nothing.
func (f *frame) put(s *scene, to func(i int, r image.Rectangle) image.Rectangle, over bool) {
	first := len(f.shown)
	for i := range s.tiles {
		t := &s.tiles[i]
		sh := shown{tile: t, of: s, index: i, r: t.r, first: first}
		if to != nil {
			sh.r = to(i, t.r)
		}
		f.shown = append(f.shown, sh)
		if i == 0 && over {
			paint(f.mixed, f.w, f.h, sh.r, -1)
		}
		v := int32(first + i) //nolint:gosec // there are fewer than places
		if t.pieces == nil {
			paint(f.mixed, f.w, f.h, sh.r, v)
		}
		for _, r := range t.pieces {
			if to != nil {
				r = to(i, r)
			}
			paint(f.mixed, f.w, f.h, r, v)
		}
	}
}

// way returns where in the outer one of two scenes the inner one is, and whether it goes
// from the outer one to the inner. It reports false for zooms if neither is in the other.
func way(from, to *scene) (window image.Rectangle, in, zooms bool) {
	if from.grid != to.grid {
		return window, false, false
	}
	outer, inner := from, to
	switch {
	case under(to.view, from.view) && (len(to.view) > len(from.view) || len(to.skips) > len(from.skips)):
		in = true
	case under(from.view, to.view) && (len(from.view) > len(to.view) || len(from.skips) > len(to.skips)):
		outer, inner = to, from
	default:
		return window, false, false
	}
	i := outer.find(inner.view, len(inner.skips) > 0)
	if i <= 0 {
		return window, false, false
	}
	return outer.tiles[i].r, in, true
}

// between returns the rectangle that's t of the way from a to b.
func between(a, b image.Rectangle, t float64) image.Rectangle {
	at := func(a, b int) int { return int(math.Round(float64(a) + float64(b-a)*t)) }
	return image.Rect(at(a.Min.X, b.Min.X), at(a.Min.Y, b.Min.Y), at(a.Max.X, b.Max.X), at(a.Max.Y, b.Max.Y))
}

// into returns a function that moves what's in all to the same place in window. Tiles
// beside each other in all still are there.
func into(all, window image.Rectangle) func(int, image.Rectangle) image.Rectangle {
	x := func(v int) int { return window.Min.X + (v*window.Dx()+all.Dx()/2)/all.Dx() }
	y := func(v int) int { return window.Min.Y + (v*window.Dy()+all.Dy()/2)/all.Dy() }
	return func(_ int, r image.Rectangle) image.Rectangle {
		return image.Rect(x(r.Min.X), y(r.Min.Y), x(r.Max.X), y(r.Max.Y))
	}
}

// same reports whether every tile of s is where it is in o.
func (s *scene) same(o *scene) bool {
	return s.grid == o.grid && slices.Equal(s.own, o.own) && slices.EqualFunc(s.tiles, o.tiles, func(x, y tile) bool {
		return x.id == y.id && x.rest > 0 == (y.rest > 0)
	})
}

// glide returns a function that moves the tiles of to from where they are in from. The
// pieces of a jigsaw don't move, since they have no shape to keep.
func (m *Model) glide(from, to *scene, t float64) func(int, image.Rectangle) image.Rectangle {
	type name struct {
		id   string
		rest bool
	}
	old := make(map[name]image.Rectangle, len(from.tiles))
	for i := range from.tiles {
		o := &from.tiles[i]
		old[name{o.id, o.rest > 0}] = o.r
	}
	return func(i int, r image.Rectangle) image.Rectangle {
		now := &to.tiles[i]
		if i == 0 || now.pieces != nil {
			return r
		}
		if was, ok := old[name{now.id, now.rest > 0}]; ok {
			return between(was, r, t)
		}
		return r
	}
}

// has reports whether all of a cell is tile i's. With lines, those around it aren't.
func (f *frame) has(x, y, i int) bool {
	at := func(x, y int) bool { return x >= 0 && y >= 0 && x < f.w && y < f.h && int(f.own[y*f.w+x]) == i }
	switch {
	case f.lines:
		return at(x-1, y-1) && at(x, y-1) && at(x-1, y) && at(x, y)
	case f.halves:
		return at(x, 2*y) && at(x, 2*y+1)
	}
	return at(x, y)
}

// owner returns the tile at a place, or -1.
func (f *frame) owner(x, y int) int {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return -1
	}
	return int(f.own[y*f.w+x])
}

// The ridges of the cushions: how high those of the first level are, and how much lower
// each level is than the one it's in. The light comes from the top left.
const (
	ridge   = 0.34
	flatter = 0.7
)

var sun = [3]float64{-0.30, -0.42, 0.856}

// shine works out how much light falls on each place, from 0 to 1. A flat one has about
// 0.86.
func (f *frame) shine() []float32 {
	if f.still && f.shown[0].of.light != nil {
		return f.shown[0].of.light
	}
	n := len(f.own)
	f.light = slices.Grow(f.light[:0], n)[:n]
	if f.jagged() {
		f.shineEdges()
	} else {
		f.shineCushions()
	}
	if f.still {
		f.shown[0].of.light = slices.Clone(f.light)
	}
	return f.light
}

func (f *frame) jagged() bool {
	return slices.ContainsFunc(f.shown, func(s shown) bool { return s.pieces != nil })
}

// shineCushions gives each tile the sum of the ridges that it and those it's in have
// across them, after van Wijk and van de Wetering's cushion treemaps.
func (f *frame) shineCushions() {
	type slope struct{ x1, x2, y1, y2 float64 }
	slopes := make([]slope, len(f.shown))
	high := func(depth int) float64 { return ridge * math.Pow(flatter, float64(depth-1)) }
	for i := range f.shown {
		s := &f.shown[i]
		if s.parent < 0 {
			continue
		}
		o := slopes[s.first+s.parent]
		if w, h := float64(s.r.Dx()), float64(s.r.Dy())*f.aspect; w > 0 && h > 0 {
			k := 4 * high(s.depth)
			x, y := float64(s.r.Min.X), float64(s.r.Min.Y)*f.aspect
			o.x1, o.x2 = o.x1+k*(2*x+w)/w, o.x2-k/w
			o.y1, o.y2 = o.y1+k*(2*y+h)/h, o.y2-k/h
		}
		slopes[i] = o
	}
	for y := range f.h {
		for x := range f.w {
			at := y*f.w + x
			if f.own[at] < 0 {
				continue
			}
			s := &slopes[f.own[at]]
			dx := s.x1 + 2*s.x2*(float64(x)+0.5)
			dy := s.y1 + 2*s.y2*(float64(y)+0.5)*f.aspect
			f.light[at] = lit(dx, dy)
		}
	}
}

// shineEdges is for tiles of any shape: they rise from their edges to their middles.
func (f *frame) shineEdges() {
	n := len(f.own)
	f.heights = slices.Grow(f.heights[:0], n)[:n]
	dist := f.heights
	near := func(at, x, y int, by float64) {
		if o := f.owner(x, y); o != int(f.own[at]) {
			dist[at] = min(dist[at], by/2)
		} else {
			dist[at] = min(dist[at], dist[y*f.w+x]+by)
		}
	}
	for at := range dist {
		dist[at] = math.Inf(1)
		x, y := at%f.w, at/f.w
		near(at, x-1, y, 1)
		near(at, x, y-1, f.aspect)
	}
	const soft = 4 // how far the edges reach
	for at := n - 1; at >= 0; at-- {
		x, y := at%f.w, at/f.w
		near(at, x+1, y, 1)
		near(at, x, y+1, f.aspect)
	}
	for at, d := range dist {
		k := 1 - min(d/soft, 1)
		dist[at] = (1 - k*k) * soft
	}
	high := func(at, x, y int) float64 {
		if f.owner(x, y) != int(f.own[at]) {
			return 0
		}
		return dist[y*f.w+x]
	}
	for at := range dist {
		x, y := at%f.w, at/f.w
		f.light[at] = lit((high(at, x+1, y)-high(at, x-1, y))/2, (high(at, x, y+1)-high(at, x, y-1))/2/f.aspect)
	}
}

// lit returns how much light falls on a place that rises by dx and dy.
func lit(dx, dy float64) float32 {
	cos := (-dx*sun[0] - dy*sun[1] + sun[2]) / math.Sqrt(dx*dx+dy*dy+1)
	return float32(min(max(cos, 0), 1))
}
