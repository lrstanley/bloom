// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"slices"

	"bloomfx.dev/bloom/flex"
	"github.com/charmbracelet/x/ansi"
)

// plan is where a layout places the columns that are shown, and whether more
// columns are scrolled off either side.
type plan struct {
	// width is the width of the rows. gutter is the width of the gutter left of
	// the cells.
	width, gutter int
	// cols are the columns shown, left to right, the pinned ones first. order
	// is every column the cursor can reach. It includes columns scrolled off,
	// but not columns left out for lack of room.
	cols  []slot
	order []int
	// hoff is the first column shown of those not pinned, as an index into
	// them. It has been adjusted to keep the cursor's column in sight. left and
	// right are set while columns are scrolled off that side.
	hoff        int
	left, right bool
}

// slot is a column as a layout places it. c is its index in the columns
// given, x is where it starts in the row, and w is its width, padding
// included.
type slot struct {
	c, x, w int
	pinned  bool
}

// find returns the slot of column c, or nil if the column isn't shown.
func (p *plan) find(c int) *slot {
	for i := range p.cols {
		if p.cols[i].c == c {
			return &p.cols[i]
		}
	}
	return nil
}

// order returns the columns in the order they're shown: the pinned columns
// first, then the rest. Each group is in the order given.
func (m *Model[T]) order() (pinned, rest []int) {
	for c := range m.cols {
		if m.cols[c].pinned {
			pinned = append(pinned, c)
		} else {
			rest = append(rest, c)
		}
	}
	return pinned, rest
}

// track returns the sizing of column c for package flex.
func (m *Model[T]) track(sz Sizes, c int) flex.Track {
	col := &m.cols[c]
	basis, lo, hi := col.trackFor(m.naturalOf(sz, c), m.widths[c], sz.Pad)
	if m.inTree(c) && col.min == 0 {
		lo = min(max(lo, treeText+2*sz.Pad)+sz.Branch, basis)
	}
	return flex.Track{Basis: basis, Min: lo, Max: hi, Grow: col.grow, Shrink: 1, Collapse: col.collapse}
}

// naturalOf returns column c's natural width: the width of its widest value
// or of its title, whichever is wider. A sortable column's title includes
// room for the sort mark, and the values of a column that draws a tree include
// room for the indent and the arrow.
func (m *Model[T]) naturalOf(sz Sizes, c int) int {
	w := ansi.StringWidth(m.cols[c].title)
	if m.cols[c].compare != nil {
		w += sz.Sort
	}
	if m.inTree(c) && m.cols[c].width == 0 {
		for depth, text := range m.nest.widths {
			w = max(w, depth*sz.Indent+sz.Branch+text)
		}
	}
	return max(w, m.natural[c])
}

// place works out where the columns go in rows width cells wide, with the
// room sz puts around their values.
//
// If they can, all the columns go in the width, shrunk as needed. If they
// don't fit without cutting one, the least important columns are left out
// first (see [fit]). If the columns that can't be left out still don't fit
// at their narrowest, the rest scroll. The pinned columns then stay,
// followed by as many of the others as fit from where they're scrolled to.
// The column of a cell cursor is kept in sight.
//
// When sz is Stacked, every column is placed, however wide they are
// together.
func (m *Model[T]) place(sz Sizes, width int) plan {
	p := plan{width: width, gutter: sz.Gutter}
	if len(m.cols) == 0 {
		return p
	}
	avail := max(width-p.gutter, 0)
	gap := sz.Gap
	pinned, rest := m.order()
	all := append(append(make([]int, 0, len(m.cols)), pinned...), rest...)

	tracks := make([]flex.Track, len(all))
	for i, c := range all {
		tracks[i] = m.track(sz, c)
	}
	var sizes []int
	if sz.Stacked {
		for _, t := range tracks {
			sizes = append(sizes, t.Basis)
		}
	} else {
		sizes = fit(tracks, avail, gap)
	}
	if sz.Stacked || !overflows(sizes, avail, gap) {
		p.lay(all, sizes, gap, len(pinned))
		for _, s := range p.cols {
			p.order = append(p.order, s.c)
		}
		return p
	}

	// The columns that can't be left out don't fit. The pinned ones keep their
	// room, at their narrowest. The rest scroll, except the ones that
	// collapsed, which stay out.
	var scroll []int
	for i, c := range all {
		if i >= len(pinned) && sizes[i] != flex.Collapsed {
			scroll = append(scroll, c)
		}
	}
	p.order = append(append(p.order, pinned...), scroll...)
	used := 0
	for _, c := range pinned {
		used += m.track(sz, c).Min + gap
	}
	room := max(avail-used, 0)
	p.hoff = m.reach(sz, scroll, room, gap)

	// Show as many columns from hoff as fit at their narrowest. The first of
	// them always shows, cut to the room there is.
	shown := append(make([]int, 0, len(all)), pinned...)
	left := room
	for i := p.hoff; i < len(scroll); i++ {
		need := m.track(sz, scroll[i]).Min
		if i > p.hoff {
			need += gap
		}
		if need > left && i > p.hoff {
			p.right = true
			break
		}
		shown = append(shown, scroll[i])
		left -= need
	}
	p.left = p.hoff > 0
	tracks = tracks[:len(shown)]
	for i, c := range shown {
		tracks[i] = m.track(sz, c)
	}
	sizes = flex.Split(sizes, avail, gap, tracks, flex.ShrinkByBasis)
	p.lay(shown, sizes, gap, len(pinned))
	return p
}

// fit splits avail cells between tracks, gap apart, as [flex.Split] does.
// Before it cuts a column that can't be left out below its full width, it
// leaves out the columns that can be. The least important goes first, and
// the last of those that are equally important.
func fit(tracks []flex.Track, avail, gap int) []int {
	sizes := flex.Split(nil, avail, gap, tracks, flex.ShrinkByBasis)
	for {
		cut := false
		for i, t := range tracks {
			if sizes[i] != flex.Collapsed && !t.Empty() && sizes[i] < min(t.Basis, max(t.Max, t.Basis)) && t.Collapse == 0 {
				cut = true
				break
			}
		}
		if !cut {
			return sizes
		}
		// Find the least important column still shown, or the last one if tied.
		drop := -1
		for i, t := range tracks {
			if t.Collapse > 0 && !t.Empty() && sizes[i] != flex.Collapsed &&
				(drop < 0 || t.Collapse <= tracks[drop].Collapse) {
				drop = i
			}
		}
		if drop < 0 {
			return sizes
		}
		dropped := slices.Clone(tracks)
		dropped[drop] = flex.Track{}
		tracks = dropped
		sizes = flex.Split(sizes, avail, gap, tracks, flex.ShrinkByBasis)
		sizes[drop] = flex.Collapsed
	}
}

// reach returns the index of the first column to show, of the columns
// scroll, which are gap apart in room cells. That's where the columns are
// scrolled to already, moved as little as possible to show the column of a
// cell cursor whole.
func (m *Model[T]) reach(sz Sizes, scroll []int, room, gap int) int {
	hoff := min(max(m.hoff, 0), max(len(scroll)-1, 0))
	if m.cursor != CursorCell {
		return hoff
	}
	at := -1
	for i, c := range scroll {
		if c == m.col {
			at = i
		}
	}
	if at < 0 {
		return hoff
	}
	if at < hoff {
		return at
	}
	// Scroll on until everything from hoff to the cursor's column fits.
	for hoff < at {
		need := 0
		for i := hoff; i <= at; i++ {
			need += m.track(sz, scroll[i]).Min
			if i > hoff {
				need += gap
			}
		}
		if need <= room {
			break
		}
		hoff++
	}
	return hoff
}

// lay places the columns cols at the widths sizes, gap apart, after the
// gutter. The first pinned of them are pinned.
func (p *plan) lay(cols, sizes []int, gap, pinned int) {
	x := p.gutter
	first := true
	for i, c := range cols {
		w := sizes[i]
		if w == flex.Collapsed || w <= 0 {
			continue
		}
		if !first {
			x += gap
		}
		p.cols = append(p.cols, slot{c: c, x: x, w: w, pinned: i < pinned})
		x += w
		first = false
	}
}

// overflows reports whether columns of the given sizes, gap apart, are wider
// than width.
func overflows(sizes []int, width, gap int) bool {
	total, shown := 0, 0
	for _, w := range sizes {
		if w != flex.Collapsed && w > 0 {
			total += w
			shown++
		}
	}
	return total+gap*max(shown-1, 0) > width
}
