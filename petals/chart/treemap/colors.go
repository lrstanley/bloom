// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import "math"

// borders is which tiles touch, and for how long, by their places in the scene. Of two
// tiles that are in different ones, it's those that count: they have the color.
type borders struct {
	tiles []tile
	near  [][]int
	touch map[[2]int]int
}

// cross notes that a line through the scene goes from tile i to tile j.
func (b *borders) cross(i, j int) {
	t := b.tiles
	for t[i].depth > t[j].depth {
		i = t[i].parent
	}
	for t[j].depth > t[i].depth {
		j = t[j].parent
	}
	for t[i].parent != t[j].parent {
		i, j = t[i].parent, t[j].parent
	}
	if i == j {
		return
	}
	if b.touch[[2]int{i, j}] == 0 {
		b.near[i], b.near[j] = append(b.near[i], j), append(b.near[j], i)
	}
	b.touch[[2]int{i, j}]++
	b.touch[[2]int{j, i}]++
}

// borders returns which tiles touch.
func (b *builder) borders() *borders {
	out := &borders{tiles: b.tiles, near: make([][]int, len(b.tiles)), touch: map[[2]int]int{}}
	names := b.look != Boxes && b.tiling != Icicle // of the branches, which aren't filled
	last := 0
	meet := func(x, y int) {
		i := int(b.own[y*b.w+x])
		if i <= 0 || b.tiles[i].branch && names {
			return
		}
		if last > 0 && last != i {
			out.cross(last, i)
		}
		last = i
	}
	for y := range b.h {
		last = 0
		for x := range b.w {
			meet(x, y)
		}
	}
	for x := range b.w {
		last = 0
		for y := range b.h {
			meet(x, y)
		}
	}
	return out
}

// color gives the tiles their colors, or if they're deeper, their shades. Two that touch
// have different ones, if there are enough. Otherwise they're in the order of the items.
// A tile keeps the one it had, whatever is around it now.
func (b *builder) color() {
	near := b.borders()
	done := make([]bool, len(b.tiles))
	colors := func(i int) int {
		if b.tiles[i].parent == 0 {
			return max(b.colors, 1)
		}
		return shades
	}
	// Those that had one go first, so that the others can differ from them.
	for i := 1; i < len(b.tiles); i++ {
		t := &b.tiles[i]
		if was, ok := b.was.colors[t.id]; ok && t.rest == 0 && was < colors(i) {
			t.color, done[i] = was, true
		}
	}
	for i := 1; i < len(b.tiles); i++ {
		t := &b.tiles[i]
		if t.rest > 0 {
			continue
		}
		if !done[i] {
			t.color, done[i] = near.pick(i, colors(i), done), true
		}
		b.next.colors[t.id] = t.color
	}
}

// pick returns which of n colors tile i gets: the one that it touches the least of among
// the tiles that are done.
func (b *borders) pick(i, n int, done []bool) int {
	best, least := 0, math.MaxInt
	for k := range n {
		c, shared := (b.tiles[i].order+k)%n, 0
		for _, o := range b.near[i] {
			if done[o] && b.tiles[o].color == c {
				shared += b.touch[[2]int{i, o}]
			}
		}
		if shared < least {
			best, least = c, shared
		}
	}
	return best
}
