// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"math"

	"bloomfx.dev/bloom/style"
)

// Item is an item of a treemap. With Children, it's a branch, whose value is the
// sum of what's inside it.
type Item struct {
	// Key identifies the item among its siblings, so that the cursor and the zoom
	// stay with it when the items are replaced. If it's empty, Text is the key.
	Key string
	// Text names the item, in plain text without styles.
	Text string
	// Value is how large the item is. That of a branch is ignored. An item whose
	// value isn't above zero isn't drawn.
	Value float64
	// Ratio is a second number, from 0 to 1, such as how full a disk is or how much of
	// a file is tested. It shows only with [ByRatio] or [Model.Gauge]. That of
	// a branch is the average of what's inside it, by value.
	Ratio float64
	// Tone colors the item, and what's inside it, in place of the color it would
	// have, for example by its status or the type of a file. With [style.Neutral],
	// the zero value, it isn't set.
	Tone style.Tone
	// Children are the items inside this one.
	Children []Item
}

// key returns the item's key, which is its Text if Key is empty.
func (it *Item) key() string {
	if it.Key != "" {
		return it.Key
	}
	return it.Text
}

// Tile is an item as it's drawn, or several that are too small to be.
type Tile struct {
	// Path has the keys of the item and those it's in, from one of the root's
	// children on. For Rest, it's the path of the item that they are in.
	Path []string
	// Item is the item. For Rest, it's the zero Item.
	Item Item
	// Value and Ratio are those of the item, or of everything in it. Share is how much
	// it is of what it's directly in, from 0 to 1.
	Value, Ratio, Share float64
	// Rest is how many items the tile stands for if they're too small to be drawn, and
	// otherwise 0.
	Rest int
}

// sum is what an item adds up to.
type sum struct {
	value, ratio float64
	size         int // how many items it is, with itself
}

// addUp appends the sums of it and everything in it to sums, depth first. An item's
// first child therefore comes right after it, and each child after everything in the
// one before.
func addUp(sums []sum, it *Item) []sum {
	at := len(sums)
	sums = append(sums, sum{})
	s := sum{size: 1}
	if len(it.Children) == 0 {
		if it.Value > 0 && !math.IsInf(it.Value, 0) {
			s.value = it.Value
		}
		if it.Ratio > 0 { // which leaves out NaN
			s.ratio = min(it.Ratio, 1)
		}
	}
	for i := range it.Children {
		child := len(sums)
		sums = addUp(sums, &it.Children[i])
		c := &sums[child]
		s.value += c.value
		s.ratio += c.ratio * c.value
		s.size += c.size
	}
	if len(it.Children) > 0 && s.value > 0 {
		s.ratio /= s.value
	}
	sums[at] = s
	return sums
}

// ref is an item in the tree, and where its sum is.
type ref struct {
	it *Item
	at int
}

// larger returns how many children of r go before one worth v, whose sum is at i, when
// they're ordered as in [bySize].
func (r ref) larger(sums []sum, v float64, i int) int {
	n, at := 0, r.at+1
	for range r.it.Children {
		if s := sums[at].value; s > v || s == v && at < i {
			n++
		}
		at += sums[at].size
	}
	return n
}

// child returns the child of r with key k.
func (r ref) child(sums []sum, k string) (ref, bool) {
	at := r.at + 1
	for i := range r.it.Children {
		c := &r.it.Children[i]
		if c.key() == k {
			return ref{c, at}, true
		}
		at += sums[at].size
	}
	return ref{}, false
}
