// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"slices"

	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// passCmd passes an event on to what the collection is in.
var passCmd = on.Pass

// Row is a row of a collection as it's drawn. It holds an item, its
// position, and its state, such as whether it's selected.
type Row struct {
	// Item is the row's item, and Key is the item's key.
	Item Item
	Key  string
	// Index is the item's position in Source. Source is the collection's
	// source, or for a child in a tree, its parent's Children.
	Index  int
	Source Source
	// At is the row's position among the rows shown, from 0. A filter and
	// collapsed branches change it. Use it, for example, to shade every
	// other row.
	At int
	// Depth is how many ancestors the item has in a tree. It is 0 at the top
	// level.
	Depth int
	// Branch is set for an item that has children, or may have. Expanded is
	// set for a branch that shows its children.
	Branch, Expanded bool
	// Cursor is set for the row under the cursor, and Selected for a
	// selected item. Hovered is set while the pointer is over the row, and
	// Focused while the collection has focus. While the highlight glides
	// between rows (see [Styles.Glide]), [Model.Render] can get a row twice,
	// with Cursor and without, and the two are mixed.
	Cursor, Selected, Hovered, Focused bool
	// Inside is how many items inside a branch are marked, in a multiple
	// selection. Partial is set for a branch that isn't marked but has
	// marked items inside it. It is set only while [Model.Cascade] is on,
	// which marks a branch once everything inside it is marked.
	Inside  int
	Partial bool
	// Matches are where the filter matched the item's text, as byte offsets
	// into it, in order. Draw them with [Highlight]. Ancestor is set for a
	// row that the filter didn't match, and that shows only because of the
	// matches under it.
	Matches  []int
	Ancestor bool
	// Stuck is set while the row is drawn at the top, over the rows scrolled
	// beneath it, rather than in its usual place (see [Model.Sticky]). A row
	// from [Model.Row] never has it set.
	Stuck bool
	// Ink is the styles for the row's text, already drawn onto its fill. The
	// cursor's row has its own while the collection has focus. Ink is set
	// only for [Model.Render], and is empty from [Model.Row].
	Ink RowText
	// Fill is the row's fill, which the collection draws under what
	// [Model.Render] returns. It depends on whether the row is under the
	// cursor or the pointer, or neither. Fill is set only for
	// [Model.Render], and is empty from [Model.Row].
	Fill lipgloss.Style

	// lines has bit d set if a tree's line at depth d goes on below the row
	// (see [Row.Continues]).
	lines uint64
}

// Continues reports whether a tree's line at depth goes on below the row,
// for drawing guides. At the row's own depth, that is whether the row has a
// sibling shown after it. At a lesser depth, it is whether the row's
// ancestor at that depth has one. It is always false past a depth of 63.
func (r Row) Continues(depth int) bool {
	return depth >= 0 && depth < 64 && r.lines&(1<<depth) != 0
}

// Last reports whether the row is the last of its siblings that are shown.
func (r Row) Last() bool { return !r.Continues(r.Depth) }

// State returns the row's state for use with the styles of a theme. It is a
// combination of [style.Selected] under the cursor, [style.Focus] while the
// collection has focus, [style.Hover] under the pointer, and
// [style.Disabled] for a disabled item.
func (r Row) State() style.State {
	var st style.State
	if r.Cursor {
		st |= style.Selected
	}
	if r.Focused {
		st |= style.Focus
	}
	if r.Hovered {
		st |= style.Hover
	}
	if r.Item.Disabled {
		st |= style.Disabled
	}
	return st
}

// TextStyle returns the style of the row's item text. That is Ink's Disabled
// for a disabled item, Danger for a dangerous one, and Text otherwise.
func (r Row) TextStyle() lipgloss.Style {
	switch {
	case r.Item.Disabled:
		return r.Ink.Disabled
	case r.Item.Danger:
		return r.Ink.Danger
	}
	return r.Ink.Text
}

// rowFlags says what kind of row a row is, and its state.
type rowFlags uint8

const (
	rowBranch rowFlags = 1 << iota
	rowExpanded
	rowInert
	rowDisabled
	rowMatched  // matched by the filter
	rowAncestor // shown only for the matches under it
	rowHeading  // an inert row with text
)

// takesItems reports whether items can be moved into the item with flags f.
// It must be a branch, and not disabled.
func (f rowFlags) takesItems() bool {
	return f&(rowBranch|rowInert|rowDisabled) == rowBranch
}

// row is a row shown. It is item i of src, with its place in the tree. The
// filter's matches in it are the npos entries of the view's pos that start
// at pos.
type row struct {
	src       Source
	i         int
	parent    int // the row of its parent, or -1 at the top level
	depth     int
	score     int
	pos, npos int
	flags     rowFlags
	lines     uint64 // see [Row.Continues]
}

func (r row) has(f rowFlags) bool { return r.flags&f != 0 }

// view is the rows shown, worked out from the source. They are its items,
// with the children of expanded branches, after any filter. A flat source
// without a filter is shown directly, with no row structs, however many
// items it has.
type view struct {
	rows []row
	pos  []int
	// direct is set while the rows are the source's own items, and n is how
	// many there are.
	direct bool
	n      int
	// matched is how many items the filter matched.
	matched int
	// headings makes a filter keep the headings of the groups it matches in.
	headings bool
	flat     bool // no item is a branch
	src      Source
	inert    []int   // the inert rows, in order, while flat is set
	later    []bool  // scratch space for the lines method
	aboves   []int   // which row each row is under; empty until the above method needs it
	last     []int   // scratch space for the group method
	runs     [2]runs // what the runsOf method last returned, the latest first
}

// count returns how many rows there are.
func (v *view) count() int {
	if v.direct {
		return v.n
	}
	return len(v.rows)
}

// rowAt returns row j.
func (v *view) rowAt(j int) row {
	if !v.direct {
		return v.rows[j]
	}
	r := row{src: v.src, i: j, parent: -1}
	it := v.src.Item(j)
	r.flags = flagsOf(&it)
	return r
}

func flagsOf(it *Item) rowFlags {
	var f rowFlags
	if it.Inert {
		f |= rowInert
		if it.Text != "" {
			f |= rowHeading
		}
	}
	if it.Disabled {
		f |= rowDisabled
	}
	if it.branch() {
		f |= rowBranch
	}
	return f
}

// flatSource is a source that can say that no item has others in it or is inert. It's
// for those with so many items that going through them takes a while.
type flatSource interface{ Flat() bool }

// build works out the rows from src. expanded says which branches are
// expanded. If match isn't nil, it filters the rows. If rank is set too and
// src is flat, the best matches go first. While headings are kept, the
// matches are ranked within each heading's group.
func (v *view) build(src Source, match MatchFunc, expanded map[string]bool, rank bool) {
	v.rows, v.pos, v.src, v.direct, v.n, v.matched = v.rows[:0], v.pos[:0], src, false, 0, 0
	v.inert, v.aboves, v.runs[0].cols, v.runs[1].cols = v.inert[:0], v.aboves[:0], 0, 0
	v.flat = true
	if src == nil {
		v.direct, v.src = true, Items(nil)
		return
	}
	if match != nil {
		// The filter finds whether src is flat as it reads it.
		v.filter(src, 0, -1, match, expanded, false)
		if rank && v.flat {
			// Sort each heading's group on its own, because the headings
			// stay in place.
			byScore := func(a, b row) int { return b.score - a.score }
			from := 0
			for j := range v.rows {
				if v.rows[j].has(rowInert) {
					slices.SortStableFunc(v.rows[from:j], byScore)
					from = j + 1
				}
			}
			slices.SortStableFunc(v.rows[from:], byScore)
		}
		if !v.flat {
			v.lines()
			return
		}
		for j := range v.rows {
			if v.rows[j].has(rowInert) {
				v.inert = append(v.inert, j)
			}
		}
		return
	}
	n := src.Len()
	if f, ok := src.(flatSource); ok && f.Flat() {
		n = 0 // nothing to look for
	}
	for i := range n {
		it := src.Item(i)
		if it.branch() {
			v.flat = false
			break
		}
		if it.Inert {
			v.inert = append(v.inert, i)
		}
	}
	if v.flat {
		v.direct, v.n = true, src.Len()
		v.rows = nil // a direct view needs none, so free what may be a big slice
		return
	}
	v.walk(src, 0, -1, expanded)
	v.lines()
}

// group works out which row each row is under. That is the last heading
// before it among its siblings, unless a separator comes between, and
// otherwise its parent.
func (v *view) group() {
	// last[p+1] is one more than the row of the heading that the children of
	// row p are under now, or 0 for none.
	v.last = slices.Grow(v.last[:0], len(v.rows)+1)[:len(v.rows)+1]
	clear(v.last)
	for j := range v.rows {
		r := &v.rows[j]
		last, above := &v.last[r.parent+1], r.parent
		switch {
		case r.has(rowHeading):
			*last = j + 1
		case r.has(rowInert):
			*last = 0
		case *last > 0:
			above = *last - 1
		}
		v.aboves = append(v.aboves, above)
	}
}

// above returns the row that row j is under (see [view.group]), or -1. It
// doesn't go through the rows between, which can be many. Only
// [Model.Sticky] needs it, so rows that aren't direct are grouped the first
// time it's called.
func (v *view) above(j int) int {
	if !v.direct {
		if len(v.aboves) == 0 {
			v.group()
		}
		return v.aboves[j]
	}
	i, inert := slices.BinarySearch(v.inert, j)
	if inert || i == 0 {
		return -1
	}
	// The source can change before the rows are built again, so read the item.
	h := v.inert[i-1]
	if it := v.src.Item(h); flagsOf(&it)&rowHeading == 0 {
		return -1
	}
	return h
}

// lines works out which of a tree's lines go on below each row. These are
// the lines of its parent, and the row's own line if a sibling is shown
// after it.
func (v *view) lines() {
	n := len(v.rows)
	if cap(v.later) < n+1 {
		v.later = make([]bool, n+1)
	}
	later := v.later[:n+1]
	clear(later)
	// later[p+1] is set once a child of row p has been seen. Going back to
	// front, a row whose parent is already marked has a sibling after it, so
	// the row's own line goes on past it.
	for j := n - 1; j >= 0; j-- {
		r := &v.rows[j]
		r.lines = 0
		if later[r.parent+1] && r.depth < 64 {
			r.lines = 1 << r.depth
		}
		later[r.parent+1] = true
	}
	// Going front to back, each parent's lines are complete before its
	// children need them. They go on past the children too.
	for j := range v.rows {
		if r := &v.rows[j]; r.parent >= 0 {
			r.lines |= v.rows[r.parent].lines
		}
	}
}

// walk adds the items of src, at depth, and the children of each expanded
// branch.
func (v *view) walk(src Source, depth, parent int, expanded map[string]bool) {
	for i := range src.Len() {
		it := src.Item(i)
		r := row{src: src, i: i, parent: parent, depth: depth, flags: flagsOf(&it)}
		open := r.has(rowBranch) && expanded[it.key()]
		if open {
			r.flags |= rowExpanded
		}
		v.rows = append(v.rows, r)
		if open && it.Children != nil {
			v.walk(it.Children, depth+1, len(v.rows)-1, expanded)
		}
	}
}

// filter adds the items of src, at depth, that match. It also adds the items
// with a match under them, expanded to show it whatever was expanded before.
// It reports whether it added any.
//
// With all set, it adds every item except inert ones, and still matches
// them. That is how the children of an expanded branch show if the branch
// matched, or is itself among such children.
//
// With the view's headings set, a heading stays above the items added after
// it, up to the next inert row. Separators don't stay.
func (v *view) filter(src Source, depth, parent int, match MatchFunc, expanded map[string]bool, all bool) bool {
	start := len(v.rows)
	// head is the row of the last heading added while no item has been added
	// after it, or -1. A heading with nothing under it is removed again.
	head := -1
	for i := range src.Len() {
		it := src.Item(i)
		if depth == 0 && it.branch() {
			v.flat = false
		}
		if it.Inert {
			if head >= 0 {
				v.rows = v.rows[:head]
			}
			head = -1
			if v.headings && it.Text != "" {
				head = len(v.rows)
				v.rows = append(v.rows, row{src: src, i: i, parent: parent, depth: depth, flags: flagsOf(&it)})
			}
			continue
		}
		at, pat := len(v.rows), len(v.pos)
		score, pos, ok := match(it.Text, v.pos)
		v.pos = pos
		r := row{src: src, i: i, parent: parent, depth: depth, score: score, pos: pat, npos: len(pos) - pat, flags: flagsOf(&it)}
		if ok {
			r.flags |= rowMatched
			v.matched++
		}
		v.rows = append(v.rows, r)
		every := (ok || all) && r.has(rowBranch) && expanded[it.key()]
		kids := it.Children != nil && v.filter(it.Children, depth+1, at, match, expanded, every)
		switch {
		case every:
			v.rows[at].flags |= rowExpanded
		case kids:
			v.rows[at].flags |= rowExpanded
			if !ok && !all {
				v.rows[at].flags |= rowAncestor
			}
		case !ok && !all:
			v.rows, v.pos = v.rows[:at], v.pos[:pat]
		}
		if len(v.rows) > at {
			head = -1
		}
	}
	if head >= 0 {
		v.rows = v.rows[:head]
	}
	return len(v.rows) > start
}
