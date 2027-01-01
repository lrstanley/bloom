// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textsel

import (
	"image"
	"math"
)

// Item is an item of a list that contains an end of a selection. List
// identifies the list by its path inside the node being selected in, and
// Index is the item's index in the list.
type Item struct {
	List  uint64
	Index int
}

// MaxNest is how many nested lists an end of a selection records its items
// for. For an end in a list nested deeper than that, only the items of the
// outermost MaxNest lists are recorded.
const MaxNest = 4

// Place is what is needed to order an end of a selection, besides its leaf.
// It lets the end be ordered even while a list does not build the item the
// end is in.
//
//   - Edge is -1 for the start of all the text of the node being selected
//     in, 1 for its end, and 0 for an end anywhere else.
//   - Items are the items of the lists that the end is in, outermost first.
//     Only the first Nest are set.
type Place struct {
	Edge  int8
	Items [MaxNest]Item
	Nest  int
}

// Leaf is a leaf of text recorded in an [Outline].
//
//   - Rect is where the whole leaf is laid out. Clip is the part of it that
//     is visible, or empty when none is.
//   - Inner is set for cells drawn for a node that are not text of their
//     own.
//   - Open is set for a leaf that does not report how much of its text is
//     out of sight.
//   - List is the index in [Outline.Lists] of the innermost list that the
//     leaf is in, and Item is the item of it. Both are -1 outside a list.
type Leaf struct {
	Rect, Clip image.Rectangle
	Inner      bool
	Open       bool
	List, Item int
}

// List is a list among the leaves of an [Outline]. The items it did not
// build are not among the leaves. Their text is read at the list's marks.
//
//   - Path identifies the list inside the node being selected in.
//   - Box is the caller's index for the list's node.
//   - Rect is where the list is laid out.
//   - Count is how many items the list has.
//   - First and Last are the first and last item it built. Last is First-1
//     when it built none.
//   - Open and Close are the indexes of its marks in [Outline.Marks].
//   - Parent and Item are the list and the item that this list is in, or -1.
type List struct {
	Path        uint64
	Box         int
	Rect        image.Rectangle
	Count       int
	First, Last int
	Open, Close int
	Parent      int
	Item        int
	// Above and Below are set when the first and the last item built are partly
	// out of sight there. An item may have no leaf for what is out of sight.
	Above, Below bool
}

// Mark is where the items that a list did not build belong among the leaves.
// With Close unset, it stands for the items before the first one built. With
// Close set, it stands for the items after the last one built. The mark
// comes before leaf At, and after any earlier mark with the same At.
type Mark struct {
	List  int
	At    int
	Close bool
}

// StopKind is the kind of position that a [Stop] is at.
type StopKind uint8

const (
	StopNone  StopKind = iota // nowhere: the end's leaf is not in the frame
	StopLeaf                  // at a leaf
	StopMark                  // at a mark, for an item that the mark's list did not build
	StopBegin                 // before all the leaves
	StopEnd                   // after all the leaves
	StopLost                  // nowhere, permanently: the end's list is gone, or has no item at its index
)

// Stop is where an end of a selection is among the leaves of an [Outline]. I
// is the index of the leaf or mark it is at. For a mark, Level is the index
// in [Place.Items] of the end's item in the mark's list.
type Stop struct {
	Kind  StopKind
	I     int
	Level int
}

// Outline records the order in which the leaves of text of a node were
// drawn, and the lists among them. Marks show where the items that the lists
// did not build belong. Use it to find where the ends of a selection are,
// and to walk the text between them.
//
// The Outline does not hold the text. The caller keeps what each leaf holds,
// at the same index as the leaf.
type Outline struct {
	Leaves []Leaf
	Lists  []List
	Marks  []Mark
	// list and item are the list and the item of it that leaves are
	// currently being added to, or -1.
	list, item int
}

// Reset empties o, so that the leaves of a node can be recorded again.
func (o *Outline) Reset() {
	o.Leaves, o.Lists, o.Marks = o.Leaves[:0], o.Lists[:0], o.Marks[:0]
	o.list, o.item = -1, -1
}

// AddLeaf records l as the next leaf, in the current item.
func (o *Outline) AddLeaf(l Leaf) {
	l.List, l.Item = o.list, o.item
	o.Leaves = append(o.Leaves, l)
}

// OpenList records list l in the current item, along with the mark before
// the items it built. It returns the list's index. Call [Outline.InItem]
// before adding the leaves of each of its items, and [Outline.CloseList]
// after the last.
func (o *Outline) OpenList(l List) int {
	k := len(o.Lists)
	l.Open, l.Parent, l.Item = len(o.Marks), o.list, o.item
	o.Lists = append(o.Lists, l)
	o.Marks = append(o.Marks, Mark{List: k, At: len(o.Leaves)})
	return k
}

// InItem makes item of list k the current item, for the leaves added next.
func (o *Outline) InItem(k, item int) { o.list, o.item = k, item }

// CloseList records the mark after the items that list k built. The item
// that the list itself is in becomes the current item again.
func (o *Outline) CloseList(k int) {
	l := &o.Lists[k]
	o.list, o.item = l.Parent, l.Item
	l.Close = len(o.Marks)
	o.Marks = append(o.Marks, Mark{List: k, At: len(o.Leaves), Close: true})
}

// PlaceOf sets the items of p to those of the lists that leaf i is in.
func (o *Outline) PlaceOf(i int, p *Place) {
	n := 0
	for k := o.Leaves[i].List; k >= 0; k = o.Lists[k].Parent {
		n++
	}
	p.Nest = min(n, MaxNest)
	for k, j := o.Leaves[i].List, o.Leaves[i].Item; k >= 0; k, j = o.Lists[k].Parent, o.Lists[k].Item {
		n--
		if n < MaxNest {
			p.Items[n] = Item{List: o.Lists[k].Path, Index: j}
		}
	}
}

// findList returns the index of the list at path, or -1.
func (o *Outline) findList(path uint64) int {
	for i := range o.Lists {
		if o.Lists[i].Path == path {
			return i
		}
	}
	return -1
}

// StopOf returns where the end at p is. leaf is the index of the end's leaf,
// or -1 when the leaf is not in the outline.
//
// When the leaf is not in the outline, the end is at the mark of the
// outermost of its lists that did not build the item it is in. Only the
// lists from level on are checked.
func (o *Outline) StopOf(p *Place, leaf, level int) Stop {
	switch p.Edge {
	case -1:
		return Stop{Kind: StopBegin}
	case 1:
		return Stop{Kind: StopEnd}
	}
	if leaf >= 0 {
		return Stop{Kind: StopLeaf, I: leaf}
	}
	for lv := level; lv < p.Nest; lv++ {
		it := p.Items[lv]
		k := o.findList(it.List)
		if k < 0 {
			return Stop{Kind: StopLost}
		}
		l := &o.Lists[k]
		switch {
		case it.Index >= l.Count:
			return Stop{Kind: StopLost}
		case it.Index < l.First:
			return Stop{Kind: StopMark, I: l.Open, Level: lv}
		case it.Index > l.Last:
			return Stop{Kind: StopMark, I: l.Close, Level: lv}
		}
	}
	return Stop{}
}

// stopKey orders positions among the leaves. A mark comes before the leaf it
// is at, and after any earlier mark at that leaf.
type stopKey struct{ at, sub int }

func (k stopKey) less(o stopKey) bool { return k.at < o.at || k.at == o.at && k.sub < o.sub }

func (o *Outline) key(s Stop) stopKey {
	switch s.Kind {
	case StopBegin:
		return stopKey{at: -1}
	case StopEnd:
		return stopKey{at: math.MaxInt, sub: math.MaxInt}
	case StopMark:
		return stopKey{at: o.Marks[s.I].At, sub: s.I}
	case StopNone, StopLeaf, StopLost:
	}
	return stopKey{at: s.I, sub: math.MaxInt}
}

// Before reports whether the end at p comes before the end at q, and whether
// their order is known. a is the stop of p, and b the stop of q.
//
// Two items of the same list are ordered by their indexes. The order is not
// known when both ends are in the same item and that item is not built. It
// is also not known when both are at the same leaf, and the caller then
// orders them by where they are in it.
func (o *Outline) Before(p *Place, a Stop, q *Place, b Stop) (before, known bool) {
	if a.Kind == StopLeaf && b.Kind == StopLeaf {
		return a.I < b.I, a.I != b.I
	}
	for k := range min(p.Nest, q.Nest) {
		x, y := p.Items[k], q.Items[k]
		if x.List != y.List {
			break
		}
		if x.Index != y.Index {
			return x.Index < y.Index, true
		}
	}
	ka, kb := o.key(a), o.key(b)
	return ka.less(kb), ka != kb
}

// FirstAfter returns the first leaf at or after stop s that is not inner.
// The result is past the last leaf when there is none. A stop at a leaf
// returns that leaf, even an inner one.
func (o *Outline) FirstAfter(s Stop) int {
	k := 0
	switch s.Kind {
	case StopLeaf:
		return s.I
	case StopMark:
		k = o.Marks[s.I].At
	case StopNone, StopBegin, StopEnd, StopLost:
	}
	for k < len(o.Leaves) && o.Leaves[k].Inner {
		k++
	}
	return k
}

func (o *Outline) LastBefore(s Stop) int {
	k := len(o.Leaves) - 1
	switch s.Kind {
	case StopLeaf:
		return s.I
	case StopMark:
		k = o.Marks[s.I].At - 1
	case StopNone, StopBegin, StopEnd, StopLost:
	}
	for k >= 0 && o.Leaves[k].Inner {
		k--
	}
	return k
}

// Walk visits everything from stop a to stop b, inclusive, in order. It
// calls leaf for each leaf and mark for each mark. When mark returns false,
// Walk stops and returns false. Otherwise it returns true.
func (o *Outline) Walk(a, b Stop, leaf func(i int), mark func(m int) bool) bool {
	l, m := 0, 0
	switch a.Kind {
	case StopLeaf:
		l = a.I
		for m < len(o.Marks) && o.Marks[m].At <= l {
			m++
		}
	case StopMark:
		l, m = o.Marks[a.I].At, a.I
	case StopNone, StopBegin, StopEnd, StopLost:
	}
	last := o.key(b)
	for {
		if m < len(o.Marks) && o.Marks[m].At <= l {
			if last.less(stopKey{at: o.Marks[m].At, sub: m}) {
				return true
			}
			if !mark(m) {
				return false
			}
			m++
			continue
		}
		if l >= len(o.Leaves) || last.less(stopKey{at: l, sub: math.MaxInt}) {
			return true
		}
		leaf(l)
		l++
	}
}

// Unbuilt returns the items, from from to to inclusive, that a selection
// takes at mark m and that the mark's list did not build. The selection runs
// from the end at pa, at stop a, to the end at pb, at stop b.
//
// The items are those before the first one built, or after the last one
// built. When the first end is at m, they start from its item, and in is
// true. When the last end is at m, they stop at its item, and out is true.
func (o *Outline) Unbuilt(m int, a Stop, pa *Place, b Stop, pb *Place) (from, to int, in, out bool) {
	mk := o.Marks[m]
	l := &o.Lists[mk.List]
	from, to = 0, l.First-1
	if mk.Close {
		from, to = l.Last+1, l.Count-1
	}
	in = a.Kind == StopMark && a.I == m
	out = b.Kind == StopMark && b.I == m
	if in {
		from = pa.Items[a.Level].Index
	}
	if out {
		to = pb.Items[b.Level].Index
	}
	return from, to, in, out
}

// LeafAt returns the leaf that the pointer at p selects in, and the position
// of p relative to the leaf's top-left. It ignores inner leaves, and picks
// the first of these that exists:
//
//  1. The leaf whose visible part is under p. The last one added wins.
//  2. The leaf that is laid out under p but out of sight there. The last one
//     added wins.
//  3. The nearest leaf before p in reading order, preferring one directly
//     above p. The position is then outside the leaf.
//  4. The first leaf, with a position on the row above it.
//
// It returns -1 when there are only inner leaves.
func (o *Outline) LeafAt(p image.Point) (int, image.Point) {
	for _, inSight := range [2]bool{true, false} {
		for i := len(o.Leaves) - 1; i >= 0; i-- {
			l := &o.Leaves[i]
			in := l.Rect
			if inSight {
				in = l.Clip
			}
			if !l.Inner && p.In(in) {
				return i, p.Sub(l.Rect.Min)
			}
		}
	}
	best, first := -1, -1
	for i := range o.Leaves {
		l := &o.Leaves[i]
		if l.Inner || l.Rect.Empty() {
			continue
		}
		if first < 0 {
			first = i
		}
		rows := p.Y >= l.Rect.Min.Y && p.Y < l.Rect.Max.Y
		if p.Y < l.Rect.Max.Y && (!rows || p.X < l.Rect.Min.X) {
			continue // the leaf is after p
		}
		if best < 0 || inColumn(l, p) || !inColumn(&o.Leaves[best], p) {
			best = i
		}
	}
	switch {
	case best >= 0:
		return best, p.Sub(o.Leaves[best].Rect.Min)
	case first >= 0:
		return first, image.Pt(0, -1)
	}
	return -1, image.Point{}
}

func inColumn(l *Leaf, p image.Point) bool { return p.X >= l.Rect.Min.X && p.X < l.Rect.Max.X }

// Endless is the extent of text whose size out of sight is not known.
var Endless = image.Rect(-math.MaxInt32, -math.MaxInt32, math.MaxInt32, math.MaxInt32)

// Extent returns the bounds of what is visible of the leaves, and the bounds
// of all of them as laid out. Inner leaves are ignored.
//
// all is [Endless] when a leaf is open. It is endless above when a list at
// the top of what is visible did not build its first items, or has one partly
// out of sight, and endless below when a list at the bottom did not build its
// last items, or has one partly out of sight.
func (o *Outline) Extent() (shown, all image.Rectangle) {
	for i := range o.Leaves {
		if l := &o.Leaves[i]; !l.Inner {
			shown, all = shown.Union(l.Clip), all.Union(l.Rect)
			if l.Open {
				all = Endless
			}
		}
	}
	for i := range o.Lists {
		l := &o.Lists[i]
		if (l.First > 0 || l.Above) && l.Rect.Min.Y <= shown.Min.Y {
			all.Min.Y = Endless.Min.Y
		}
		if (l.Last < l.Count-1 || l.Below) && l.Rect.Max.Y >= shown.Max.Y {
			all.Max.Y = Endless.Max.Y
		}
	}
	return shown, all
}
