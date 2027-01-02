// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"regexp"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/seek"
	"github.com/charmbracelet/x/ansi"
)

// Flow shows files as a part of something longer that scrolls, such as a conversation. Make
// one with [View.Flow].
type Flow struct {
	v *View
	// found are the matches of a search up to the last one that was asked for, and read how
	// far that has looked.
	found []match
	read  place
	// w is how wide it was last measured for, and method how the terminal measures
	// characters, as of the last frame.
	w      int
	method ansi.Method
}

// Flow returns what shows files in the way that v is set to when it's called. It has only the
// lines, without a frame, a title or a scrollbar. It doesn't scroll by itself, and has no keys.
// What's selected in one column can go on in what's around it, if that is selectable.
//
// All those of one view share its styles. So for many, make one view, and a Flow for each.
func (v *View) Flow() *Flow {
	f := *v
	f.id, f.buttons = bloom.NewID("diff"), nil
	f.foldedFiles, f.foldedHunks, f.open = map[string]struct{}{}, map[uint64]struct{}{}, map[gap]struct{}{}
	f.styles, f.shared, f.drawn = nil, v.styles.Share(), drawn{}
	f.focused, f.focus, f.reading = false, nil, nil
	return (&Flow{v: &f, w: 1}).SetFiles()
}

// SetFiles shows other files.
func (f *Flow) SetFiles(files ...File) *Flow {
	f.v.SetFiles(files...)
	f.found, f.read = nil, place{}
	return f
}

// Rows returns how many rows [Flow.Part] has in all in w columns. It measures text as the
// terminal did when a Part was last laid out (see [bloom.Context.WidthMethod]), and with
// [ansi.WcWidth] before that.
func (f *Flow) Rows(w int) int {
	f.w = max(w, 1)
	t, _, _ := f.table()
	return t.rows
}

// table returns what's shown in the width that it was measured for, whether both texts are
// side by side there, and what the lines are wrapped to, or 0.
func (f *Flow) table() (t *table, split bool, columns int) {
	split = f.v.splits(f.w)
	_, _, _, _, columns = f.v.columns(f.w, split)
	return f.v.table(split, columns, f.method), split, columns
}

// Part returns the rows from one up to another, counted from 0, in as many columns as it was
// last measured for (see [Flow.Rows]). Only those are laid out.
func (f *Flow) Part(from, to int) bloom.Child {
	v := f.v
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		f.method = ctx.WidthMethod()
		if to <= from {
			return bloom.Fixed(0, nil)
		}
		t, split, _ := f.table()
		v.at, v.top = At{File: -1, Hunk: -1}, t.place(from) // no header is the current one
		rows := to - from
		// A layout can try other widths, and the lines would be wrapped again for each.
		return bloom.Fixed(rows, bloom.Row(bloom.Fixed(f.w, v.body(ctx, v.restyled(ctx), split, bloom.Size{W: f.w, H: rows}))))
	})
}

// Mark marks every match of re in the lines, and match at as the current one. They're counted
// from 0, from the first line of the first file to the last of the last one. A line that's on
// both sides counts once. Pass -1 for none of them to be current, and nil to end the search.
func (f *Flow) Mark(re *regexp.Regexp, at int) {
	h := &f.v.hits
	if h.re != re {
		f.found, f.read = nil, place{}
	}
	h.re, h.at = re, match{}
	if m, ok := f.match(at); ok {
		h.at = m
	}
}

// RowOf returns the row that match i of [Flow.Mark] starts on, in the width that it was last
// measured for.
func (f *Flow) RowOf(i int) int {
	m, ok := f.match(i)
	if !ok {
		return 0
	}
	t, _, columns := f.table()
	row := t.rowOf(t.itemOf(m.file, m.hunk, m.line))
	if columns == 0 {
		return row
	}
	file := &f.v.files[m.file]
	return row + seek.Row(f.v.buffer(), file.clean(file.Hunks[m.hunk].Lines[m.line].Text), m.start, columns, f.method)
}

// match returns match i. It looks no further than that one.
func (f *Flow) match(i int) (match, bool) {
	re, at := f.v.hits.re, &f.read
	if re == nil || i < 0 {
		return match{}, false
	}
	for ; at.file < len(f.v.files) && i >= len(f.found); at.file, at.part = at.file+1, 0 {
		file := &f.v.files[at.file]
		for ; at.part < len(file.Hunks) && i >= len(f.found); at.part, at.line = at.part+1, 0 {
			lines := file.Hunks[at.part].Lines
			for ; at.line < len(lines) && i >= len(f.found); at.line++ {
				for _, m := range re.FindAllStringIndex(file.clean(lines[at.line].Text), -1) {
					if m[1] > m[0] { // an empty match can't be seen
						f.found = append(f.found, match{at.file, at.part, at.line, m[0], true})
					}
				}
			}
			if at.line < len(lines) {
				break
			}
		}
		if at.part < len(file.Hunks) {
			break
		}
	}
	if i >= len(f.found) {
		return match{}, false
	}
	return f.found[i], true
}

// splits reports whether both texts are side by side in w columns.
func (v *View) splits(w int) bool { return v.mode == Split || v.mode == Auto && w >= v.splitFrom }

// carets reports whether the lines have a caret, and so a selection of their own. In one
// column that's a part of something else, they're selected with what's around them. Side by
// side, each has its own, since a selection of both would mix them.
func (v *View) carets(split bool) bool { return v.shared == nil || split }
