// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"cmp"
	"image"
	"math"
	"slices"

	"bloomfx.dev/bloom/style"
)

// grid is what the places of a scene are. Tiles are laid out in places, which are
// cells, or half of one. With lines, they're the room between the lines, and the places
// on a side are one fewer than the cells.
type grid struct {
	w, h   int
	aspect float64     // how much taller than wide a place is
	least  image.Point // the least a tile takes on each side
	area   float64     // the least it takes in all

	lines  bool // the tiles share lines
	halves bool // a place is half a cell, the upper or the lower
	block  image.Point
}

// gridFor returns the grid of w×h cells in look.
func gridFor(look Look, w, h int, gap image.Point) grid {
	g := grid{w: w, h: h, aspect: 2, least: image.Pt(2, 1), area: 4, block: image.Pt(2, 1)}
	switch look {
	case Lines:
		g.w, g.h, g.lines = w-1, h-1, true
		g.least, g.area, g.block = image.Pt(3, 2), 10, image.Pt(4, 2)
	case Boxes:
		g.least, g.area = image.Pt(4, 2).Add(gap), 14+float64(gap.X*2+gap.Y*4)
	case Cushion:
		g.h, g.aspect, g.halves = 2*h, 1, true
		g.least, g.area, g.block = image.Pt(2, 2), 6, image.Pt(2, 2)
	case Compact:
		g.h, g.aspect, g.halves = 2*h, 1, true
		g.least, g.area, g.block = image.Pt(1, 1), 2, image.Pt(1, 1)
	case Filled, Soft, shaded:
	}
	return g
}

// cells returns the cells of r, which is in places. With lines, that's with the lines
// around it.
func (g *grid) cells(r image.Rectangle) image.Rectangle {
	switch {
	case g.lines:
		r.Max = r.Max.Add(image.Pt(1, 1))
	case g.halves:
		r.Min.Y, r.Max.Y = (r.Min.Y+1)/2, r.Max.Y/2
	}
	return r
}

// at returns the place at a cell.
func (g *grid) at(x, y int) image.Point {
	if g.halves {
		y *= 2
	}
	return image.Pt(min(max(x, 0), g.w-1), min(max(y, 0), g.h-1))
}

// tile is a tile of a scene. The first is the item zoomed into, and each comes after the
// one it's in.
type tile struct {
	of     *Item // nil if it stands for the rest
	key    string
	id     string // the keys of the items it's in, and its own
	parent int    // or -1
	top    int    // the tile right below the first that it's in, or itself
	depth  int
	order  int // which of its siblings it is, in the order of the items
	color  int // the color of a tile right in the first, or the shade of another
	rest   int // how many items it stands for

	value, ratio, share float64
	tone                style.Tone // of the item, or of one it's in

	r      image.Rectangle   // around all of it, in places
	pieces []image.Rectangle // what it's made of if it isn't a rectangle, or nil
	head   bool              // its first row has its name
	branch bool              // it has tiles in it
	pick   bool              // the cursor can be on it
}

// scene is what's drawn: the tiles for a place in the tree, at a size. The tiles don't
// change once it's built.
type scene struct {
	grid

	view  []string // the item zoomed into
	skips []int    // see [Model]
	tiles []tile
	own   []int32 // the tile of each place, or -1
	left  int     // how many items there are, without those that skips leaves out

	// These are filled in when they're first drawn.
	light  []float32 // see [frame.shine]
	texts  []text    // what's on the tiles
	custom []custom  // the same, from [Model.Label]
}

// setup is what a scene depends on.
type setup struct {
	rev        int
	cols, rows int
	look       Look
	tiling     Tiling
	levels     int
	gap        image.Point
	head       bool
	colors     int // how many there are for the tiles right in the item zoomed into
}

// memory is what the next scene keeps of a scene, by the IDs of its tiles: how the room
// in them was split, and their colors (see [builder.color]).
type memory struct {
	plans  map[string]plan
	colors map[string]int
}

// builder builds a scene.
type builder struct {
	*scene
	setup

	sums  []sum
	was   memory // from the last scene
	next  memory // for the next one
	curve []image.Point
	bands int // the levels of an icicle
}

// build returns a scene of the item at, which is at view.
func build(s setup, sums []sum, at ref, view []string, skips []int, tone style.Tone, was memory) (built *scene, next memory) {
	b := &builder{
		scene: &scene{grid: gridFor(s.look, s.cols, s.rows, s.gap), view: view, skips: skips},
		setup: s, sums: sums, was: was, next: memory{plans: map[string]plan{}, colors: map[string]int{}},
	}
	if b.w <= 0 || b.h <= 0 {
		return b.scene, b.next
	}
	total := sums[at.at]
	all := image.Rect(0, 0, b.w, b.h)
	id := ""
	for _, k := range view {
		id = inID(id, k)
	}
	b.tiles = append(b.tiles, tile{
		of: at.it, key: at.it.key(), id: id, parent: -1, value: total.value, ratio: total.ratio, share: 1,
		tone: cmp.Or(at.it.Tone, tone), r: all, pick: true,
	})
	if total.value > 0 {
		b.root(at, all)
	}
	b.raster()
	b.color()
	return b.scene, b.next
}

// inID returns the ID of the tile with key k in the one with ID id.
func inID(id, k string) string { return id + "\x00" + k }

// root draws what's in at, the item zoomed into, in all of the room.
func (b *builder) root(at ref, all image.Rectangle) {
	skip := 0
	if n := len(b.skips); n > 0 {
		skip = b.skips[n-1]
	}
	if b.setup.head {
		b.tiles[0].head = true
		all.Min.Y++
		if b.halves {
			all.Min.Y++ // both halves of the first row
		}
	}
	switch b.tiling {
	case Icicle:
		b.bands = deepest(at.it, b.levels)
		fallthrough
	case Squarified, Sliced, Strips:
		all.Max = all.Max.Add(b.gap)
		b.fill(0, at, all, skip)
	case Jigsaw:
		b.wind(at, all, skip)
	}
	if skip == 0 {
		return
	}
	b.tiles[0].value = 0
	for i := range b.tiles[1:] {
		if t := &b.tiles[i+1]; t.parent == 0 {
			b.tiles[0].value += t.value
			b.left += max(t.rest, 1)
		}
	}
}

// deepest returns how many levels there are in it, up to most.
func deepest(it *Item, most int) int {
	if most == 0 || len(it.Children) == 0 {
		return 0
	}
	deep := 0
	for i := range it.Children {
		if deep = max(deep, deepest(&it.Children[i], most-1)); deep == most-1 {
			break
		}
	}
	return deep + 1
}

// kid is an item to draw. For the rest, it has no item.
type kid struct {
	ref

	order int
	value float64
	room  float64 // how much of the room it takes, which is its value unless it's small
	ratio float64
	rest  int
	last  ref // the last item that was added to the rest, and its place
	at    int
}

func (k *kid) key() string {
	if k.it == nil {
		return ""
	}
	return k.it.key()
}

// crowd is how much of the room the rest takes at most. If it's worth more, such as in
// a folder with thousands of files of one size, more of the items are drawn, as small as
// they can be. So there's always something to see, and opening the rest gets further.
const crowd = 1.0 / 3

// kids returns the items in at that are at least share of it, the largest first. What's
// left goes in rest. The largest skip items are left out of both. The items of p were
// drawn last, and can be a little smaller.
func (b *builder) kids(at ref, skip int, share float64, p *plan) (kids []kid, rest kid) {
	// At most this many can be drawn, also with the few more that p allows below. Most of
	// those of a large folder can't be, so they aren't sorted.
	most := skip + int(1.25/(share*stay)) + 3
	kids, rest = b.largest(at, most)
	total := b.sums[at.at].value
	if skip > 0 {
		kids = kids[min(skip, len(kids)):]
		total = rest.value
		for i := range kids {
			total += kids[i].value
		}
	}
	least := total * share
	limit := least
	if p != nil {
		// What's drawn is always the largest items, so that the rest can be opened by
		// how many those are.
		for i := range kids {
			if v := kids[i].value; v < limit && v >= limit*stay && slices.Contains(p.keys, kids[i].key()) {
				least = v
			}
		}
	}
	n, left := 0, total
	for n < len(kids) && kids[n].value >= least {
		left -= kids[n].value
		n++
	}
	if more := int((left - total*crowd) / limit); more > 0 {
		if p != nil {
			// A few more or fewer aren't worth moving all of them for.
			if had := p.items() - n; had > more*3/4 && had < more*5/4+2 {
				more = had
			}
		}
		for range min(more, len(kids)-n) {
			kids[n].room = max(kids[n].value, limit)
			left -= kids[n].room
			n++
		}
	}
	for i := n; i < len(kids); i++ {
		rest.fold(&kids[i])
	}
	if rest.rest > 0 {
		rest.room = max(left, limit)
	}
	return kids[:n], rest
}

// largest returns the largest n items in at, in order of size, and the others in rest.
func (b *builder) largest(at ref, n int) (kids []kid, rest kid) {
	kids = make([]kid, 0, min(len(at.it.Children), 2*n))
	trim := func() {
		slices.SortFunc(kids, bySize)
		for i := n; i < len(kids); i++ {
			rest.fold(&kids[i])
		}
		kids = kids[:min(n, len(kids))]
	}
	from := 0.0 // those that aren't larger than this aren't among them
	child := at.at + 1
	for i := range at.it.Children {
		s := &b.sums[child]
		k := kid{ref: ref{&at.it.Children[i], child}, order: i, value: s.value, room: s.value, ratio: s.ratio}
		child += s.size
		switch {
		case s.value <= 0:
		case s.value <= from:
			rest.fold(&k)
		default:
			if kids = append(kids, k); len(kids) == 2*n {
				trim()
				from = kids[n-1].value
			}
		}
	}
	trim()
	return kids, rest
}

// bySize orders the largest items first, and those of one size as they came.
func bySize(x, y kid) int { return cmp.Or(cmp.Compare(y.value, x.value), x.order-y.order) }

// arrange puts kids, which are ordered by size, in the order that they're drawn in, with
// rest at the end.
func (b *builder) arrange(kids []kid, rest kid) []kid {
	out := slices.Clone(kids)
	if rest.rest == 1 {
		// It's one tile either way, so it may as well have its name.
		out = append(out, kid{ref: rest.last, order: rest.at, value: rest.value, room: rest.room, ratio: rest.ratio})
	}
	if b.tiling != Squarified {
		slices.SortFunc(out, func(x, y kid) int { return x.order - y.order })
	}
	if rest.rest > 1 {
		out = append(out, rest)
	}
	return out
}

// stay is how small an item gets before it's no longer drawn, as a share of how large it
// has to be for that. It keeps items around that size from coming and going.
const stay = 0.7

// fold adds o to the rest.
func (k *kid) fold(o *kid) {
	k.ratio = (k.ratio*k.value + o.ratio*o.value) / (k.value + o.value)
	k.value += o.value
	k.room += o.room
	k.rest++
	k.last, k.at = o.ref, o.order
}

// fewer moves about an eighth of kids to rest, the smallest ones.
func fewer(kids []kid, rest *kid) []kid {
	for range (len(kids) + 7) / 8 {
		rest.fold(&kids[len(kids)-1])
		kids = kids[:len(kids)-1]
	}
	return kids
}

// fill draws what's in at, which is tile p, in area. It reports false if there isn't
// room for any of it.
func (b *builder) fill(p int, at ref, area image.Rectangle, skip int) bool {
	level := b.tiles[p].depth + 1
	t := tiler{tiling: b.tiling, aspect: b.aspect, least: b.least, depth: level - 1}
	if area.Dx() < t.least.X || area.Dy() < t.least.Y {
		return false
	}
	room := area
	if b.tiling == Icicle && b.bands > 1 {
		// Its levels are the same height, but for what they're off by.
		left := b.bands - level + 1
		if room.Max.Y = area.Min.Y + area.Dy()/max(left, 1); room.Dy() < t.least.Y {
			return false
		}
	}
	id := b.tiles[p].id
	old, has := b.was.plans[id]
	var was *plan
	if has {
		was = &old
	}
	share := b.area / float64(area.Dx()*area.Dy())
	switch {
	case b.tiling == Icicle || b.tiling == Sliced && t.depth%2 == 0:
		// The tiles are as tall as the room, so only the width counts.
		share = max(share, 0.75*float64(t.least.X)/float64(area.Dx()))
	case b.tiling == Sliced:
		share = max(share, 0.75*float64(t.least.Y)/float64(area.Dy()))
	}
	largest, rest := b.kids(at, skip, share, was)
	var kids []kid
	var rects []image.Rectangle
	for {
		if len(largest) == 0 && (p > 0 || rest.rest == 0) {
			return false
		}
		kids = b.arrange(largest, rest)
		pl, ok := plan{}, false
		if was != nil && b.tiling == Squarified {
			if as := old.sort(kids); as != nil {
				if rects, ok = t.again(&old, rooms(as), area); ok {
					kids, pl = as, old
				}
			}
		}
		if !ok {
			rects, pl, ok = t.lay(rooms(kids), room)
			pl.keys = make([]string, len(kids))
			for i := range kids {
				pl.keys[i] = kids[i].key()
			}
			pl.rest = rest.rest > 1
		}
		if ok {
			b.next.plans[id] = pl
			break
		}
		if len(largest) == 0 {
			return false
		}
		largest = fewer(largest, &rest)
	}

	first := len(b.tiles)
	total := b.sums[at.at].value
	for i := range kids {
		b.add(p, &kids[i], rects[i], total)
	}
	b.tiles[p].branch, b.tiles[p].pick = true, b.tiling == Icicle && p > 0
	for i := range kids {
		b.open(first+i, &kids[i], rects[i], area, room)
	}
	return true
}

// open draws what's in tile i, which takes r, if there's room.
func (b *builder) open(i int, k *kid, r, area, room image.Rectangle) {
	inside := k.it != nil && len(k.it.Children) > 0 && b.tiles[i].depth < b.levels
	defer func() {
		t := &b.tiles[i]
		if b.tiling == Icicle && !t.branch {
			t.r.Max.Y = area.Max.Y // there's nothing below it
		}
		t.r.Max = t.r.Max.Sub(b.gap)
	}()
	if !inside {
		return
	}
	in := r
	head := false
	switch {
	case b.tiling == Icicle:
		in = image.Rect(r.Min.X, room.Max.Y, r.Max.X, area.Max.Y)
	case b.look == Boxes:
		in = r.Inset(1)
		head = true
	case b.lines && r.Dy() >= 4:
		// Its name is in the line at its top, so what's inside starts below it.
		in.Min.Y++
		head = true
	case b.lines:
	case !b.halves && r.Dy() >= 3:
		in.Min.Y++
		head = true
	}
	if b.fill(i, k.ref, in, 0) {
		b.tiles[i].head = head
	}
}

// add adds the tile of k in tile p.
func (b *builder) add(p int, k *kid, r image.Rectangle, total float64) {
	t := tile{
		of: k.it, key: k.key(), id: inID(b.tiles[p].id, k.key()), parent: p, top: len(b.tiles), depth: b.tiles[p].depth + 1, order: k.order, rest: k.rest,
		value: k.value, ratio: k.ratio, share: k.value / total, tone: b.tiles[p].tone, r: r, pick: true,
	}
	if p > 0 {
		t.top = b.tiles[p].top
	}
	if k.it != nil && k.it.Tone != style.Neutral {
		t.tone = k.it.Tone
	}
	b.tiles = append(b.tiles, t)
}

// rooms returns how much of the room each of kids takes.
func rooms(kids []kid) []float64 {
	out := make([]float64, len(kids))
	for i := range kids {
		out[i] = kids[i].room
	}
	return out
}

// items returns how many items were drawn, without the rest.
func (p *plan) items() int {
	n := len(p.keys)
	if n > 0 && p.rest {
		n--
	}
	return n
}

// sort returns kids in the order of p, or nil if they aren't the same items.
func (p *plan) sort(kids []kid) []kid {
	if len(p.keys) != len(kids) {
		return nil
	}
	at := make(map[string]int, len(kids))
	for i := range kids {
		at[kids[i].key()] = i
	}
	out := make([]kid, len(kids))
	for i, k := range p.keys {
		j, ok := at[k]
		if !ok {
			return nil
		}
		out[i] = kids[j]
		delete(at, k) // a key that's there twice doesn't match
	}
	return out
}

// wind draws what's in at as a jigsaw in area.
func (b *builder) wind(at ref, area image.Rectangle, skip int) {
	w, h := max(area.Dx()/b.block.X, 1), max(area.Dy()/b.block.Y, 1)
	b.curve = curve(w, h)
	piece := func(p image.Point) image.Rectangle {
		// The blocks at the ends take what doesn't make up a block.
		r := image.Rectangle{Min: image.Pt(p.X*b.block.X, p.Y*b.block.Y)}
		r.Max = r.Min.Add(b.block)
		if p.X == w-1 {
			r.Max.X = area.Dx()
		}
		if p.Y == h-1 {
			r.Max.Y = area.Dy()
		}
		return r.Add(area.Min)
	}
	least := max(int(math.Ceil(b.grid.area/float64(b.block.X*b.block.Y)/2)), 1)
	b.piece(0, at, 0, len(b.curve), least, skip, piece)
}

// piece draws what's in at, which is tile p, along the curve between two places.
func (b *builder) piece(p int, at ref, from, to, least, skip int, piece func(image.Point) image.Rectangle) {
	largest, rest := b.kids(at, skip, b.area/float64((to-from)*b.block.X*b.block.Y), nil)
	n := (to - from) / least
	for len(largest) > 0 && len(largest)+min(rest.rest, 1) > n {
		largest = fewer(largest, &rest)
	}
	if n == 0 || len(largest) == 0 && (p > 0 || rest.rest == 0) {
		return
	}
	kids := b.arrange(largest, rest)
	first := len(b.tiles)
	total := b.sums[at.at].value
	ends := cut(rooms(kids), to-from, least)
	start := from
	for i := range kids {
		end := from + ends[i]
		b.add(p, &kids[i], image.Rectangle{}, total)
		t := &b.tiles[len(b.tiles)-1]
		for _, c := range b.curve[start:end] {
			r := piece(c)
			t.pieces, t.r = append(t.pieces, r), t.r.Union(r)
		}
		start = end
	}
	b.tiles[p].branch, b.tiles[p].pick = true, false
	start = from
	for i := range kids {
		end := from + ends[i]
		if k := &kids[i]; k.it != nil && len(k.it.Children) > 0 && b.tiles[first+i].depth < b.levels {
			b.piece(first+i, k.ref, start, end, least, 0, piece)
		}
		start = end
	}
}

// raster notes which tile each place belongs to.
func (s *scene) raster() {
	s.own = make([]int32, s.w*s.h)
	for i := range s.own {
		s.own[i] = -1
	}
	for i := range s.tiles {
		t := &s.tiles[i]
		if t.pieces == nil {
			paint(s.own, s.w, s.h, t.r, int32(i)) //nolint:gosec // there are fewer than places
		}
		for _, r := range t.pieces {
			paint(s.own, s.w, s.h, r, int32(i)) //nolint:gosec // as above
		}
	}
}

// paint sets the places of r in own to v.
func paint(own []int32, w, h int, r image.Rectangle, v int32) {
	r = r.Intersect(image.Rect(0, 0, w, h))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := own[y*w+r.Min.X : y*w+r.Max.X]
		for x := range row {
			row[x] = v
		}
	}
}

// owner returns the tile at a place, or -1.
func (s *scene) owner(p image.Point) int {
	if p.X < 0 || p.Y < 0 || p.X >= s.w || p.Y >= s.h {
		return -1
	}
	return int(s.own[p.Y*s.w+p.X])
}

// first returns the first tile in tile i that the cursor can be on, or itself. It's the
// largest, unless the items are in an order of their own.
func (s *scene) first(i int) int {
	for j := i + 1; j < len(s.tiles); j++ {
		if s.tiles[j].parent == i {
			if s.tiles[j].pick {
				return j
			}
			i = j
		}
	}
	return -1
}

// path returns the path of tile i. That of the rest is the path of the item it's in.
func (s *scene) path(i int) []string {
	n := len(s.view) + s.tiles[i].depth
	if s.tiles[i].rest > 0 {
		n--
		i = s.tiles[i].parent
	}
	out := make([]string, n)
	copy(out, s.view)
	for ; s.tiles[i].parent >= 0; i = s.tiles[i].parent {
		n--
		out[n] = s.tiles[i].key
	}
	return out
}

// find returns the tile of the item at path, or the one that it's in. With rest, it's
// the one for the rest of that item. It returns -1 if there is none.
func (s *scene) find(path []string, rest bool) int {
	if len(s.tiles) == 0 || len(path) < len(s.view) || !slices.Equal(path[:len(s.view)], s.view) {
		return -1
	}
	at := 0
	for _, k := range path[len(s.view):] {
		next, other := -1, -1
		for i := at + 1; i < len(s.tiles); i++ {
			switch t := &s.tiles[i]; {
			case t.parent != at:
			case t.rest > 0:
				other = i
			case t.key == k:
				next = i
			}
		}
		if next < 0 {
			if other >= 0 {
				return other // it's one of those too small to be drawn
			}
			return at
		}
		at = next
	}
	if rest {
		for i := at + 1; i < len(s.tiles); i++ {
			if t := &s.tiles[i]; t.parent == at && t.rest > 0 {
				return i
			}
		}
	}
	return at
}

// tile returns tile i for the program.
func (s *scene) tile(i int) Tile {
	t := &s.tiles[i]
	out := Tile{Path: s.path(i), Value: t.value, Ratio: t.ratio, Share: t.share, Rest: t.rest}
	if t.of != nil {
		out.Item = *t.of
	}
	return out
}
