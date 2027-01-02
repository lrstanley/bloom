// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"sort"
	"strings"

	"bloomfx.dev/bloom"
	"github.com/charmbracelet/x/ansi"
)

// The sides of an item: the text before, and the one after.
const (
	before = 0
	after  = 1
)

// kind is what an item shows.
type kind uint8

const (
	codeRow kind = iota
	// fileRow has the name of a file, and hunkRow the lines of a hunk. gapRow stands for
	// lines that didn't change.
	fileRow
	hunkRow
	gapRow
	// noteRow says something about a file without hunks.
	noteRow
)

// spans reports whether an item of this kind goes across both sides.
func (k kind) spans() bool { return k != codeRow }

// item is what the view shows from top to bottom: a header, a line, or two lines that are
// side by side. Each takes a row, or more for a line that wraps.
type item struct {
	kind kind
	op   Op
	file int
	// part is which part of the file the item is in: 2*i is what's before hunk i, and
	// 2*i+1 is hunk i. The items of the file itself are in part -1.
	part int
	row  int // the first of its rows
	// cells are the lines that it shows of the text before and after. If both are in one
	// column, both can have a number, and their text is the same.
	cells [2]cell
}

// hunk returns the index of the hunk that the item is in, or -1.
func (it *item) hunk() int {
	if it.part >= 0 && it.part%2 == 1 {
		return it.part / 2
	}
	return -1
}

// side returns the one whose text shows in one column.
func (it *item) side() int {
	if it.cells[after].number == 0 {
		return before
	}
	return after
}

// main returns the line on that side.
func (it *item) main() *cell { return &it.cells[it.side()] }

// cell is a line of one of the texts.
type cell struct {
	// number is the number of the line, or 0 if there's none.
	number int
	// line is its index in the hunk, or in a gap, how many lines of the gap are before it.
	line int
	// at is its index in the buffer. If there's no line, it's that of the last one above,
	// or -1.
	at int
}

// table is what a view shows.
type table struct {
	items []item
	cols  []column // one, or one for each side
	split bool
	rev   int // what of the view it was made for
	// sel is what's selected on each side. In one column, that's the one after.
	sel [2]bloom.Range

	// rows is how many rows the items have. wrap is the columns that lines are wrapped to,
	// or 0, and method how they're measured.
	rows, wrap int
	method     ansi.Method

	// sought is the last place that was looked for, and found the item there.
	sought place
	found  int
	// lines has the item of each line of a hunk, once [table.itemOf] was asked for one.
	lines map[hunkLine]int

	size    bloom.Size // that of the view when it was last laid out
	columns int        // how many of them a line has on each side
	widest  int        // how many the widest line needs
}

// hunkLine is a line of a hunk.
type hunkLine struct{ file, hunk, line int }

// column is the lines of a side, or those of both in one column.
type column struct {
	// buf has the lines, and after them a hidden one that's as wide as the widest of both
	// sides, so that both can be scrolled as far.
	buf  *bloom.Buffer
	hide []bloom.Fold
	of   []int // the item that each line is in
	// spaces are between the lines: where a header goes across, and where the other side
	// has more rows. at says which.
	spaces []bloom.Inset
	at     []space
}

// space is where a space is: its first row, and the first item that it's for.
type space struct{ row, item int }

// col returns the column that has the lines of a side.
func (t *table) col(side int) *column { return &t.cols[min(side, len(t.cols)-1)] }

// item returns the one that a line of a side's column is in, or nil.
func (t *table) item(side, line int) *item {
	if of := t.col(side).of; line >= 0 && line < len(of) {
		return &t.items[of[line]]
	}
	return nil
}

// at returns the index of the item that has a row.
func (t *table) at(row int) int {
	if t.rows == len(t.items) {
		return row
	}
	return sort.Search(len(t.items), func(i int) bool { return t.items[i].row > row }) - 1
}

// rowOf returns the first row of item i, or for the one after the last, how many rows there
// are.
func (t *table) rowOf(i int) int {
	if i < len(t.items) {
		return t.items[i].row
	}
	return t.rows
}

// scrolled returns where the viewport of a side is with a row at the top. Both sides then
// show the same rows, whatever lines they have there.
func (t *table) scrolled(side, row int) bloom.ViewportPos {
	if len(t.items) == 0 {
		return bloom.ViewportPos{}
	}
	line := t.items[t.at(row)].cells[side].at
	if line <= 0 {
		return bloom.ViewportPos{Row: row} // what's above the first line counts as its rows
	}
	return bloom.ViewportPos{Line: line, Row: row - t.item(side, line).row}
}

// top returns the row at the top of a side's viewport that's at p.
func (t *table) top(side int, p bloom.ViewportPos) int {
	switch it := t.item(side, p.Line); {
	case it == nil:
		return t.rows
	case p.Line > 0:
		return it.row + p.Row
	}
	return p.Row
}

// place is a row that can be found again in another table, after lines were wrapped or
// folded.
type place struct {
	kind             kind
	file, part, line int
	// It's row sub of the rows that the item had.
	sub, rows int
	// item is where the item was. It's usually still there, and doesn't have to be looked
	// for then.
	item int
}

// place returns the place of a row.
func (t *table) place(row int) place {
	if row < 0 || row >= t.rows {
		return place{}
	}
	i := t.at(row)
	it := &t.items[i]
	p := place{kind: it.kind, file: it.file, part: it.part, sub: row - it.row, rows: t.rowOf(i+1) - it.row, item: i}
	if it.kind == codeRow {
		p.line = it.main().line
	}
	return p
}

// find returns the row at a place, or the nearest one before it.
func (t *table) find(p place) int {
	i := p.item
	if i >= len(t.items) || !p.is(&t.items[i]) {
		if t.sought != p {
			t.sought, t.found = p, t.look(p)
		}
		i = t.found
	}
	row := t.rowOf(i)
	if p.sub > 0 && i < len(t.items) && t.items[i].kind == p.kind {
		row += p.sub * (t.rowOf(i+1) - row) / p.rows
	}
	return row
}

// is reports whether p is in an item.
func (p *place) is(it *item) bool {
	return it.kind == p.kind && it.file == p.file && it.part == p.part &&
		(it.kind != codeRow || it.main().line == p.line)
}

// look returns the item of a place, or the nearest one before it.
func (t *table) look(p place) int {
	from := t.search(p.file, p.part)
	best := max(from-1, 0) // the header that the part is folded in
	for i := from; i < len(t.items); i++ {
		it := &t.items[i]
		if it.file != p.file || it.part != p.part {
			break
		}
		ok := i == from
		switch {
		case it.kind != codeRow:
			ok = ok || it.kind == p.kind || p.kind == codeRow
		case p.kind == codeRow:
			ok = ok || it.main().line < p.line
			for _, c := range it.cells {
				if c.number != 0 && c.line == p.line {
					return i
				}
			}
		}
		if ok {
			best = i
		}
	}
	return best
}

// itemOf returns the item that has a line of a hunk, or the nearest one before it. Unlike
// [table.look], it's for asking for many lines of one table.
func (t *table) itemOf(file, hunk, line int) int {
	if t.lines == nil {
		t.lines = make(map[hunkLine]int, len(t.items))
		for i := range t.items {
			it := &t.items[i]
			if it.kind != codeRow || it.hunk() < 0 {
				continue
			}
			for _, c := range it.cells {
				if c.number != 0 {
					t.lines[hunkLine{it.file, it.hunk(), c.line}] = i
				}
			}
		}
	}
	if i, ok := t.lines[hunkLine{file, hunk, line}]; ok {
		return i
	}
	return t.look(place{file: file, part: 2*hunk + 1, line: line})
}

// search returns the first item that's at or after a part of a file.
func (t *table) search(file, part int) int {
	return sort.Search(len(t.items), func(i int) bool {
		it := &t.items[i]
		return it.file > file || it.file == file && it.part >= part
	})
}

// spanOf returns the rows of a hunk, or for hunk -1, those of what's above the hunks of a
// file.
func (t *table) spanOf(at At) (from, to int) {
	part := 2*at.Hunk + 1
	return t.rowOf(t.search(at.File, part)), t.rowOf(t.search(at.File, part+1))
}

// flow works out the rows of the items, with lines wrapped to columns if that isn't 0, and
// the spaces between the lines of each side.
func (t *table) flow(columns int) {
	t.wrap, t.rows = columns, 0
	for c := range t.cols {
		t.cols[c].spaces, t.cols[c].at = nil, nil
	}
	for i := range t.items {
		it := &t.items[i]
		it.row = t.rows
		var has [2]int // how many rows each column has a line in
		rows := 1
		for c := range t.cols {
			col, at := &t.cols[c], it.cells[c].at
			if at < 0 || col.of[at] != i {
				continue
			}
			if has[c] = 1; columns > 0 {
				has[c] = col.buf.RowsOf(at, columns, bloom.WrapWords, t.method)
				rows = max(rows, has[c])
			}
		}
		for c := range t.cols {
			if more := rows - has[c]; more > 0 {
				t.space(c, i, has[c], more)
			}
		}
		t.rows += rows
	}
}

// space adds rows to column c for item i, which are after the first skip of its rows. What's
// beside one hunk is one space.
func (t *table) space(c, i, skip, rows int) {
	col, it := &t.cols[c], &t.items[i]
	line := it.cells[c].at
	if n := len(col.spaces) - 1; n >= 0 && col.spaces[n].After == line {
		if was := &t.items[col.at[n].item]; was.file == it.file && was.part == it.part && was.kind == it.kind {
			col.spaces[n].Rows += rows
			return
		}
	}
	col.spaces = append(col.spaces, bloom.Inset{After: line, Rows: rows})
	col.at = append(col.at, space{row: it.row + skip, item: i})
}

// textOf returns the text of a line of an item.
func (f *file) textOf(it *item, side int) string {
	c := &it.cells[side]
	if h := it.hunk(); h >= 0 {
		return f.clean(f.Hunks[h].Lines[c.line].Text)
	}
	lines := f.text.before
	if side == after {
		lines = f.text.after
	}
	return f.clean(lines[c.number-1].Text)
}

// clean returns a line without the "\r" that every line of the file has.
func (f *file) clean(s string) string {
	if f.crlf {
		return strings.TrimSuffix(s, "\r")
	}
	return s
}

// unended reports whether a line of an item has no newline.
func (f *file) unended(it *item, side int) bool {
	c := &it.cells[side]
	if h := it.hunk(); h >= 0 {
		return f.Hunks[h].Lines[c.line].NoNewline
	}
	return f.text.before[it.cells[before].number-1].NoNewline
}

// gap returns the lines before hunk i that aren't in one: the index of the first in each
// text, and how many there are. known is false if the file doesn't have them.
func (f *file) gap(i int) (a, b, n int, known bool) {
	if i > 0 {
		h := &f.sizes[i-1]
		a, b = h.start[before]+h.lines[before], h.start[after]+h.lines[after]
	}
	if i < len(f.Hunks) {
		return a, b, f.sizes[i].start[before] - a, f.text != nil
	}
	if f.text == nil {
		return a, b, 0, false
	}
	return a, b, len(f.text.before) - a, true
}

// builder makes the items of a table.
type builder struct {
	v     *View
	t     *table
	lines [2][]string // of each column
}

// build returns what the view shows with the lines side by side or not. The rows are still
// to be worked out.
func (v *View) build(split bool, method ansi.Method) *table {
	t := &table{split: split, method: method, rev: v.rev, cols: make([]column, 1, 2)}
	if split {
		t.cols = t.cols[:2]
	}
	b := builder{v: v, t: t}
	for i := range v.files {
		b.file(i)
	}
	for c := range t.cols {
		col := &t.cols[c]
		if last := len(t.items) - 1; len(col.of) == 0 && last >= 0 {
			// A viewport without lines has no spaces either, so there's an empty one.
			b.put(c, last, "")
			for side := range t.items[last].cells {
				if t.col(side) == col {
					t.items[last].cells[side].at = 0
				}
			}
		}
		col.buf = v.buffer()
		col.buf.SetLines(b.lines[c]...)
		t.widest = max(t.widest, col.buf.Widest(method))
	}
	pad := strings.Repeat(" ", t.widest)
	for c := range t.cols {
		if col := &t.cols[c]; len(col.of) > 0 {
			col.buf.Append(pad)
			col.hide = []bloom.Fold{{From: len(col.of) - 1, To: len(col.of)}}
		}
	}
	return t
}

// buffer returns an empty buffer for lines.
func (v *View) buffer() *bloom.Buffer {
	buf := &bloom.Buffer{}
	buf.SetLiteral(true)
	buf.SetWordChars("_")
	buf.SetTabWidth(v.tab)
	return buf
}

// file adds the items of a file.
func (b *builder) file(i int) {
	f := &b.v.files[i]
	if b.v.headed() {
		b.add(item{kind: fileRow, file: i, part: -1})
		if b.v.foldedFile(i) {
			return
		}
	}
	if len(f.Hunks) == 0 {
		b.add(item{kind: noteRow, file: i, part: -1})
		return
	}
	for h := range f.Hunks {
		b.gap(i, h)
		b.hunk(i, h)
	}
	b.gap(i, len(f.Hunks))
}

// gap adds the header for the lines before a hunk, and the lines if it's open.
func (b *builder) gap(i, h int) {
	f := &b.v.files[i]
	x, y, n, known := f.gap(h)
	if n <= 0 || !known && (!b.v.noHeaders || h == 0) {
		return
	}
	b.add(item{kind: gapRow, file: i, part: 2 * h})
	if !known || !b.v.openGap(i, h) {
		return
	}
	for k := range n {
		it := item{file: i, part: 2 * h}
		it.cells[before] = cell{number: x + k + 1, line: k}
		it.cells[after] = cell{number: y + k + 1, line: k}
		b.code(f, it)
	}
}

// hunk adds the items of a hunk.
func (b *builder) hunk(i, at int) {
	f := &b.v.files[i]
	h := &f.Hunks[at]
	of := item{file: i, part: 2*at + 1}
	if !b.v.noHeaders {
		b.add(item{kind: hunkRow, file: i, part: of.part})
		if b.v.foldedHunk(i, at) {
			return
		}
	}
	x, y := f.sizes[at].start[before], f.sizes[at].start[after]
	put := func(it item, lines ...int) {
		for _, n := range lines {
			if n < 0 {
				continue
			}
			op := h.Lines[n].Op
			if op != Added {
				x++
				it.cells[before] = cell{number: x, line: n}
			}
			if op != Removed {
				y++
				it.cells[after] = cell{number: y, line: n}
			}
		}
		b.code(f, it)
	}
	if !b.t.split {
		for n := range h.Lines {
			it := of
			it.op = h.Lines[n].Op
			put(it, n)
		}
		return
	}
	for n := 0; n < len(h.Lines); {
		if h.Lines[n].Op == Same {
			put(of, n)
			n++
			continue
		}
		it := of
		it.op = Removed
		n = beside(h, f.detail(at).pair, n, func(left, right int) { put(it, left, right) })
	}
}

// beside calls put with the lines that go beside each other in the change that starts at line n,
// where -1 is for none, and returns the line after it. Lines that are a pair go
// together, and those between two pairs go beside each other as far as there are any.
func beside(h *Hunk, pair []int, n int, put func(left, right int)) int {
	mid, to := h.change(n)
	for i, j := n, mid; i < mid || j < to; {
		p, q := i, j
		for p < mid && pair[p] < 0 {
			p++
		}
		for q < to && pair[q] < 0 {
			q++
		}
		for i < p || j < q {
			left, right := -1, -1
			if i < p {
				left = i
				i++
			}
			if j < q {
				right = j
				j++
			}
			put(left, right)
		}
		if p < mid && q < to {
			put(p, q)
			i, j = p+1, q+1
		}
	}
	return to
}

// code adds the item of a line, or of two that are side by side.
func (b *builder) code(f *file, it item) {
	n := len(b.t.items)
	if b.t.split {
		for side := range it.cells {
			if it.cells[side].number != 0 {
				b.put(side, n, f.textOf(&it, side))
			}
		}
	} else {
		b.put(0, n, f.textOf(&it, it.side()))
	}
	b.add(it)
}

// put adds a line of item i to a column.
func (b *builder) put(col, i int, s string) {
	b.lines[col] = append(b.lines[col], s)
	b.t.cols[col].of = append(b.t.cols[col].of, i)
}

func (b *builder) add(it item) {
	for side := range it.cells {
		it.cells[side].at = len(b.t.col(side).of) - 1
	}
	b.t.items = append(b.t.items, it)
}
