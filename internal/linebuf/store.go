// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"iter"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/charmbracelet/x/ansi"
)

// Store holds the lines of a buffer, and caches what it computes about them,
// such as how wide each line is. Appending a line to a store of a million
// therefore costs about as much as appending one to a store of ten. A style
// left open at the end of a line carries on into the next.
//
// The lines are kept in a balanced tree. Each node keeps sums of its lines,
// such as how many rows they wrap to, so finding a line or a row reads one
// node per level. Each node also caches what was computed about its lines,
// so a change recomputes only the lines it changed.
//
// The zero value is an empty store, ready to use. A Store is not safe for
// use by more than one goroutine at a time.
type Store struct {
	root   *node
	tok    *token       // owns the nodes that may be changed in place
	rev    uint64       // counts changes
	fin    cursor       // the leaf last looked up, valid while finOK
	work   work         // scratch for computing what the nodes cache
	pool   []*work      // the same scratch, for each processor sharing the work
	todo   []*node      // scratch for listing the subtrees they share
	long   [4]*longLine // the long lines last shown, most recent first
	fold   [2]*Folds    // the folds last asked for, most recent first
	insets [2]*Insets   // and the insets
	rows   [2]rowKey    // how the rows last asked for were wrapped, most recent first

	// slab is the storage of the tree last built. spare is the storage of a
	// cleared tree, which the next tree built may reuse.
	slab, spare *slabs

	snapped *node // the root last shared with a snapshot

	// most is the most bytes the lines held before any edit since the tree
	// was last copied whole. Once most of those bytes are removed, the tree
	// is copied again. See compact.
	most int

	finOK bool

	// tab is how far apart the tab stops are, in the bits of a method. See SetTabWidth.
	tab ansi.Method
	// literal is set when every byte of the lines is text. See SetLiteral.
	literal bool
}

// longLine is what a store keeps about a line that a viewport shows and that
// is at least LongLineBytes long.
//
//   - cps are checkpoints along the line, measured with method. They reach
//     only as far as they were needed, or to the line's end once done is
//     set.
//   - starts are the cells its rows start at, as last wrapped to width in
//     mode.
//
// A longLine is found by the memory that the line's text is in, data and
// size, not by the line's index. It therefore stays valid while lines are
// added and removed before it. It must also match the style the line starts
// in, which is the style of its first checkpoint.
type longLine struct {
	data   *byte
	size   int
	method ansi.Method
	cps    []checkpoint
	done   bool
	width  int
	mode   Mode
	starts []int
}

// reach adds checkpoints to l, for line s, until one is within
// CheckpointEvery cells before cell a, or the line ends. It scans on from
// the last checkpoint rather than from the line's start. With byText set, a
// is a byte of the line's text rather than a cell, and checkpoints are added
// until one is past it.
func (l *longLine) reach(s string, a int, byText bool) {
	last := l.cps[len(l.cps)-1]
	enough := func(cp checkpoint) bool {
		if byText {
			return cp.t > a
		}
		return a < cp.x+CheckpointEvery
	}
	if l.done || enough(last) {
		return
	}
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	sc := last.scanner(s, l.method, p)
	// A checkpoint starts at the first command before its glyph, if there is
	// one. A trusted viewport then draws the command with the glyph.
	sc.pass = true
	cmd, cmdText := -1, 0
	var cmdPen pen
	next, text := last.x+CheckpointEvery, last.t
	for k := sc.next(); k != glyphEnd; k = sc.next() {
		if k == glyphPass && cmd < 0 {
			cmd, cmdPen, cmdText = sc.at, sc.pen, text
		}
		if k != glyphText {
			continue
		}
		if sc.x >= next && sc.w > 0 && (!sc.part || sc.first) {
			cp := checkpoint{x: sc.x, i: sc.at, t: text, pen: sc.pen}
			if cmd >= 0 {
				cp.i, cp.pen, cp.t = cmd, cmdPen, cmdText
			}
			l.cps = append(l.cps, cp)
			if enough(cp) {
				return
			}
			next = sc.x + CheckpointEvery
		}
		text += textBytes(&sc)
		if sc.w > 0 {
			cmd = -1
		}
	}
	l.done = true
}

// longLine returns what the store keeps about line i, which must be a long
// line, measured with method. It is created the first time it is asked for.
func (b *Store) longLine(i int, method ansi.Method) *longLine {
	method = b.Method(method)
	s, start := b.Line(i), b.penOf(i)
	data := unsafe.StringData(s)
	for k, l := range b.long {
		if l != nil && l.data == data && l.size == len(s) && l.method == method && l.cps[0].pen.equal(&start) {
			copy(b.long[1:k+1], b.long[:k])
			b.long[0] = l
			return l
		}
	}
	l := &longLine{data: data, size: len(s), method: method, cps: []checkpoint{{pen: start}}}
	copy(b.long[1:], b.long[:len(b.long)-1])
	b.long[0] = l
	return l
}

// cutFrom returns the checkpoint to scan line i from to reach cell a,
// measured with method. It is the start of the line, or for a long line the
// last checkpoint at or before a.
func (b *Store) cutFrom(i int, method ansi.Method, a int) checkpoint {
	method = b.Method(method)
	s := b.Line(i)
	if len(s) < LongLineBytes || a < CheckpointEvery {
		return checkpoint{pen: b.penOf(i)}
	}
	l := b.longLine(i, method)
	l.reach(s, a, false)
	k, _ := slices.BinarySearchFunc(l.cps, a+1, func(cp checkpoint, x int) int { return cp.x - x })
	return l.cps[max(k-1, 0)]
}

// RowStarts returns the cells that the rows of line i start at, when wrapped
// to w with mode and measured with method. For a long line, the result is
// kept by the store and must not be changed. For any other line, it is
// computed in scratch.
func (b *Store) RowStarts(i int, method ansi.Method, w int, mode Mode, scratch *[]int) []int {
	method = b.Method(method)
	s := b.Line(i)
	if len(s) < LongLineBytes {
		_, *scratch = wrapLine(s, method, w, mode, (*scratch)[:0])
		return *scratch
	}
	l := b.longLine(i, method)
	if l.starts == nil || l.width != w || l.mode != mode {
		_, l.starts = wrapLine(s, method, w, mode, l.starts[:0])
		l.width, l.mode = w, mode
	}
	return l.starts
}

// changed records that the lines were changed.
func (b *Store) changed() {
	b.rev++
	b.finOK = false
}

// Clear removes every line.
func (b *Store) Clear() {
	if b.slab != nil {
		if b.slab.tok == b.tok {
			b.spare = b.slab
		}
		b.slab = nil
	}
	b.root, b.snapped, b.most = nil, nil, 0
	b.long = [4]*longLine{}
	b.changed()
}

// AppendText adds the lines of s, split at its newlines. An empty s adds one
// empty line. A newline at the end of s ends its last line, and does not
// start another.
func (b *Store) AppendText(s string) { b.AppendLines(s) }

// AppendLines adds the lines of each of texts in order, as
// [Store.AppendText] does. A few lines are added one at a time. Many lines
// are made into a tree of their own, which is joined to the end of the
// store's.
func (b *Store) AppendLines(texts ...string) {
	b.changed()
	count := 0
	for _, s := range texts {
		count += strings.Count(s, "\n") + 1
		if count > leafMax {
			break
		}
	}
	if count <= leafMax {
		for _, s := range texts {
			for line := range splitLines(s, b.literal) {
				b.appendLine(line)
			}
		}
		return
	}
	count = 0
	for _, s := range texts {
		count += strings.Count(s, "\n") + 1
	}
	lines := b.lineSlab(count)
	for _, s := range texts {
		for line := range splitLines(s, b.literal) {
			lines = append(lines, line)
		}
	}
	b.root = b.join(b.root, b.build(lines))
}

// splitLines returns the lines of s, split at its newlines. An empty s gives
// one empty line. A carriage return at the end of a line is dropped. A
// newline at the end of s ends its last line, and does not start another. The
// lines of a literal store keep their carriage returns.
func splitLines(s string, literal bool) iter.Seq[string] {
	return func(yield func(string) bool) {
		rest := strings.TrimSuffix(s, "\n")
		for {
			line, after, more := strings.Cut(rest, "\n")
			if !literal {
				line = strings.TrimSuffix(line, "\r")
			}
			if !yield(line) || !more {
				return
			}
			rest = after
		}
	}
}

// appendLine adds one line at the end.
func (b *Store) appendLine(s string) {
	c := b.change(s)
	if b.root == nil {
		b.root = b.newLeaf(make([]string, 0, leafMax+1), nil)
	}
	root, split := b.push(b.root, s, c)
	if split != nil {
		root = b.newInner(append(make([]*node, 0, fanMax+1), root, split))
	}
	b.root = root
}

// Len returns the number of lines.
func (b *Store) Len() int {
	if b.root == nil {
		return 0
	}
	return b.root.n
}

// Line returns line i as it was given, with its styles.
func (b *Store) Line(i int) string {
	leaf, j := b.find(i)
	return leaf.lines[j]
}

// String returns the lines, joined with newlines.
func (b *Store) String() string { return joinLines(b.root) }

// Rev returns how many times the store has changed. Callers that keep
// results computed from the lines use it to tell when those are out of date.
func (b *Store) Rev() uint64 { return b.rev }

// CutRow returns the cells of line i from a up to end, measured with method,
// as a string that draws them on its own. st is what is drawn over them, as
// for [cutRow].
func (b *Store) CutRow(i int, method ansi.Method, a, end int, st *RowStyle) string {
	method = b.Method(method)
	leaf, j := b.find(i)
	s, flags := leaf.lines[j], measureNode(leaf, method, &b.work).w[j]
	return cutRow(s, b.cutFrom(i, method, a), flags, method, a, end, st)
}

// CellText returns the text of the glyphs of line i that start in the cells
// from a to end, inclusive, as [cellText] does.
func (b *Store) CellText(i int, method ansi.Method, a, end int) string {
	method = b.Method(method)
	return cellText(b.Line(i), b.cutFrom(i, method, a), method, a, end)
}

// cursor is a place in the tree of lines, for reading lines in order one
// leaf at a time. It holds a leaf, the path to it from the root, and the
// index of its first line in the tree. It may also hold the style that a
// line of the leaf starts in, computed from the lines before it. Moving to
// the next leaf carries that style on.
type cursor struct {
	path  [maxDepth]step
	depth int
	leaf  *node
	start int
	penAt int // the line that starts in pen, or -1 when pen is not set
	pen   pen
}

// step is a node on the path to a leaf, and the index of the child that the
// path takes.
type step struct {
	n *node
	k int
}

// seek moves c to the leaf that holds line i of the tree under root.
func (c *cursor) seek(root *node, i int) {
	c.depth, c.start, c.penAt = 0, 0, -1
	n := root
	for !n.leaf() {
		k, in := n.locate(i)
		c.path[c.depth] = step{n, k}
		c.depth++
		c.start += i - in
		i = in
		n = n.kids[k]
	}
	c.leaf = n
}

// next moves c to the next leaf, and reports whether there is one.
func (c *cursor) next() bool {
	d := c.depth - 1
	for d >= 0 && c.path[d].k+1 >= len(c.path[d].n.kids) {
		d--
	}
	if d < 0 {
		return false
	}
	if c.penAt >= 0 {
		// Compute the style that the next leaf starts in.
		if c.leaf.pens != nil {
			for _, p := range c.leaf.pens[c.penAt-c.start:] {
				p.apply(&c.pen)
			}
		}
		c.penAt = c.start + len(c.leaf.lines)
	}
	c.start += len(c.leaf.lines)
	c.path[d].k++
	n := c.path[d].n.kids[c.path[d].k]
	for d++; d < c.depth; d++ {
		c.path[d] = step{n, 0}
		n = n.kids[0]
	}
	c.leaf = n
	return true
}

// find returns the leaf that holds line i, and the line's index in the leaf.
// When the line is in the leaf last looked up, or is the first of the leaf
// after it, find does not search from the root.
func (b *Store) find(i int) (leaf *node, j int) {
	c := &b.fin
	if b.finOK {
		if k := i - c.start; k >= 0 && k < len(c.leaf.lines) {
			return c.leaf, k
		}
		if i == c.start+len(c.leaf.lines) && c.next() {
			return c.leaf, i - c.start
		}
	}
	c.seek(b.root, i)
	b.finOK = true
	return c.leaf, i - c.start
}

// penOf returns the style line i starts in.
func (b *Store) penOf(i int) pen {
	if b.root == nil || b.root.pen == nil {
		return pen{}
	}
	leaf, j := b.find(i)
	c := &b.fin
	if c.penAt >= c.start && c.penAt <= i {
		if leaf.pens != nil {
			for _, p := range leaf.pens[c.penAt-c.start : j] {
				p.apply(&c.pen)
			}
		}
	} else {
		root := b.root.pen
		var acc penChange
		penBefore(b.root, i, &acc, root.set, root.attrs)
		c.pen = acc.pen
	}
	c.penAt = i
	return c.pen
}

// penBefore fills in acc with the combined change to the style of the lines
// before line i of the tree under n. It adds the latest line first, because
// a later change wins over an earlier one. It stops and returns true once
// acc sets every field and attribute bit named by set and attrs.
//
// set and attrs must name every one that some line of the store sets, so
// that no earlier line can matter after that. The style line i starts in is
// acc applied to the zero pen, once penBefore returns true or has added
// every line before i.
func penBefore(n *node, i int, acc *penChange, set, attrs uint8) bool {
	if n.leaf() {
		if n.pens == nil {
			return false
		}
		for k := i - 1; k >= 0; k-- {
			if acc.fill(n.pens[k]) && acc.covers(set, attrs) {
				return true
			}
		}
		return false
	}
	k, in := n.locate(i)
	if penBefore(n.kids[k], in, acc, set, attrs) {
		return true
	}
	if n.kidPens == nil {
		return false
	}
	for k--; k >= 0; k-- {
		if acc.fill(n.kidPens[k]) && acc.covers(set, attrs) {
			return true
		}
	}
	return false
}

// Measure is how wide the lines of a store are, measured with a width
// method. It describes the store as it was when the Measure was made.
type Measure struct {
	s      *Store
	method ansi.Method
	Widest int
}

// Measure returns how wide the store's lines are with method. It measures
// only the lines that are not measured yet. The first time that is all of
// them, which are measured in parallel.
func (b *Store) Measure(method ansi.Method) Measure {
	method = b.Method(method)
	m := Measure{s: b, method: method}
	if b.root != nil {
		m.Widest = b.measureAll(method).widest
	}
	return m
}

// Width returns how many cells line i takes.
func (m Measure) Width(i int) int { return int(m.s.flags(i, m.method) & widthMask) }

// flags returns how many cells line i takes, measured with method, with the
// flags of [measureLine] in the bits above widthMask.
func (b *Store) flags(i int, method ansi.Method) int32 {
	method = b.Method(method)
	leaf, j := b.find(i)
	return measureNode(leaf, method, &b.work).w[j]
}

// Index is how many rows the lines of a store take when wrapped to a width
// with a mode. It also finds the positions in the text that cells of the
// rows show, and the cells that positions are drawn at. It describes the
// store as it was when the Index was made.
//
// Rows are counted from 0 over all of the wrapped lines. The cells of a row
// are counted from its first.
type Index struct {
	s       *Store
	key     rowKey
	n       int // lines
	total   int // rows
	uniform bool
	folds   *Folds  // nil without folds
	insets  *Insets // nil without insets
}

// Index returns how many rows the store's lines take when wrapped to width
// with mode and measured with method. It computes only the lines that are
// not computed yet for those settings. The first time that is all of them,
// which are computed in parallel.
func (b *Store) Index(method ansi.Method, mode Mode, width int) Index {
	method = b.Method(method)
	m := b.Measure(method)
	x := Index{s: b, key: rowKey{method: method, mode: mode, width: width}, n: b.Len()}
	if mode == None || width <= 0 || m.Widest <= width {
		// Every line takes one row, so nothing needs to be cached.
		x.uniform, x.total = true, x.n
		return x
	}
	if b.rows[0] != x.key {
		b.rows[1], b.rows[0] = b.rows[0], x.key
	}
	x.total = b.rowsAll(x.key)
	return x
}

// rowsKept returns the key of the rows most recently asked for, other than
// those described by k. A node that makes room for rows wrapped as described
// by k keeps those other rows. Two viewports can then show one store while
// one of them changes width, without the rows of the other being computed
// again and again.
func (b *Store) rowsKept(k rowKey) rowKey {
	if b.rows[0] == k {
		return b.rows[1]
	}
	return b.rows[0]
}

// Kept reports whether the store has cached how wide its lines are, measured
// with method, and how many rows they take, wrapped to width with mode.
// [Store.Measure] and [Store.Index] then take constant time.
func (b *Store) Kept(method ansi.Method, mode Mode, width int) bool {
	method = b.Method(method)
	if b.root == nil {
		return true
	}
	ms := b.root.findM(method)
	return ms != nil && (mode == None || width <= 0 || ms.widest <= width || b.root.findR(rowKey{method, mode, width}) != nil)
}

// rowsBefore returns how many rows the lines before line i take, with those that are
// folded.
func (x Index) rowsBefore(i int) int {
	if x.uniform {
		return i
	}
	w := &x.s.work
	rows, n := 0, x.s.root
	for {
		rs := rowSlotOf(n, x.key, x.s.rowsKept(x.key), w)
		if rs == nil {
			// Every line of n takes one row.
			return rows + i
		}
		if n.leaf() {
			if len(rs.r) == 0 {
				return rows + i
			}
			for _, r := range rs.r[:i] {
				rows += int(r)
			}
			return rows
		}
		k := 0
		for last := len(n.kids) - 1; k < last && i >= n.kidLines[k]; k++ {
			i -= n.kidLines[k]
			rows += rs.rk[k]
		}
		n = n.kids[k]
	}
}

// RowsOf returns how many rows line i takes. One that's folded is on the last row of the
// line that stands for it, so that takes one.
func (x Index) RowsOf(i int) int {
	if x.uniform || x.folds != nil && x.folds.hides(i) {
		return 1
	}
	leaf, j := x.s.find(i)
	rs := rowSlotOf(leaf, x.key, x.s.rowsKept(x.key), &x.s.work)
	if rs == nil || len(rs.r) == 0 {
		return 1
	}
	return int(rs.r[j])
}

// Total returns how many rows all the lines take.
func (x Index) Total() int { return x.total - x.folds.all() + x.insets.all() }

// Uniform reports whether every line takes one row.
func (x Index) Uniform() bool { return x.uniform }

// lineAt is [Index.LineAt] for a row that's counted with those that are folded.
func (x Index) lineAt(row int) (line, sub int) {
	if x.uniform {
		return row, 0
	}
	if row >= x.total {
		return x.n, row - x.total
	}
	w := &x.s.work
	n := x.s.root
	for {
		rs := rowSlotOf(n, x.key, x.s.rowsKept(x.key), w)
		if rs == nil {
			return line + row, 0
		}
		if n.leaf() {
			if len(rs.r) == 0 {
				return line + row, 0
			}
			for _, r := range rs.r {
				if row < int(r) {
					return line, row
				}
				row -= int(r)
				line++
			}
			return line, row
		}
		k := 0
		for last := len(n.kids) - 1; k < last && row >= rs.rk[k]; k++ {
			row -= rs.rk[k]
			line += n.kidLines[k]
		}
		n = n.kids[k]
	}
}

// rowSlotOf returns the row counts of n's lines wrapped as described by k,
// computing them if n has not cached them. It returns nil when every line of
// n takes one row. keep is as for [node.takeR].
func rowSlotOf(n *node, k, keep rowKey, w *work) *rowSlot {
	if rs := n.findR(k); rs != nil {
		return rs
	}
	if measureNode(n, k.method, w).widest <= k.width {
		return nil
	}
	rowsNode(n, k, keep, w)
	return n.findR(k)
}

// measureAll returns the widths of the root's lines measured with method. It
// first measures, in parallel, the subtrees that have not cached them.
func (b *Store) measureAll(method ansi.Method) *measureSlot {
	if ms := b.root.findM(method); ms != nil {
		return ms
	}
	if !b.parallel(
		func(n *node) bool { return n.findM(method) == nil },
		func(n *node, w *work) { measureNode(n, method, w) }) {
		b.work.reserve(b.root.n)
	}
	return measureNode(b.root, method, &b.work)
}

// rowsAll returns how many rows the root's lines take when wrapped as
// described by k. It first computes, in parallel, the subtrees that have not
// cached them.
func (b *Store) rowsAll(k rowKey) int {
	if rs := b.root.findR(k); rs != nil {
		return rs.total
	}
	keep := b.rowsKept(k)
	if !b.parallel(
		func(n *node) bool {
			ms := n.findM(k.method)
			return n.findR(k) == nil && (ms == nil || ms.widest > k.width)
		},
		func(n *node, w *work) { rowsNode(n, k, keep, w) }) {
		b.work.reserve(b.root.n)
	}
	return rowsNode(b.root, k, keep, &b.work)
}

// measureNode returns the widths of n's lines measured with method. If n has
// not cached them, it measures them, and those of any children that have not
// cached theirs.
func measureNode(n *node, method ansi.Method, w *work) *measureSlot {
	if ms := n.findM(method); ms != nil {
		return ms
	}
	ms := n.takeM(method)
	if n.leaf() {
		ms.w = w.int32s(ms.w, len(n.lines))
		measureLines(n.lines, method, ms.w)
	} else {
		ms.w = w.int32s(ms.w, len(n.kids))
		for k, kid := range n.kids {
			ms.w[k] = int32(measureNode(kid, method, w).widest) //nolint:gosec // Bounded by widthMask.
		}
	}
	ms.widest, ms.ok = widestOf(ms.w), true
	return ms
}

// rowsNode returns how many rows n's lines take when wrapped as described by
// k. If n has not cached them, it computes them, and those of any children
// that have not cached theirs. Nothing is cached when every line of n takes
// one row. A node with no room for the new rows drops others, but never
// those wrapped as described by keep.
func rowsNode(n *node, k, keep rowKey, w *work) int {
	if rs := n.findR(k); rs != nil {
		return rs.total
	}
	ms := measureNode(n, k.method, w)
	if ms.widest <= k.width {
		return n.n
	}
	widths := ms.w
	rs := n.takeR(k, keep)
	if n.leaf() {
		rows := w.int32s(rs.r, len(n.lines))
		countRowsInto(n.lines, widths, k, rows, &w.starts)
		rs.r, rs.total = leafRows(rows, len(n.lines))
	} else {
		rs.rk = w.ints(rs.rk, len(n.kids))
		rs.total = 0
		for i, kid := range n.kids {
			rs.rk[i] = rowsNode(kid, k, keep, w)
			rs.total += rs.rk[i]
		}
	}
	rs.ok = true
	return rs.total
}

// work is scratch for computing what nodes cache. Each goroutine that does
// so has its own. It also hands out storage to the nodes, which it allocates
// in large pieces.
type work struct {
	starts []int
	i32    []int32
	i64    []int
	// want32 and want64 are the most storage to allocate at once. made32 and
	// made64 are how much was allocated last. Each allocation is twice the
	// last, up to the most.
	want32, want64 int
	made32, made64 int
}

// reserve prepares w to hand out storage for the nodes of a tree of n lines.
// w allocates it as it is needed, in larger and larger slabs, up to enough
// for all of the nodes.
func (w *work) reserve(n int) {
	w.want32, w.want64 = n+n/leafMax, n/leafMax+fanMax
	w.made32, w.made64 = 0, 0
}

// int32s returns storage for n values. It is s's own when s has room, or
// otherwise a part of w's that no other node has.
func (w *work) int32s(s []int32, n int) []int32 {
	if cap(s) >= n {
		return s[:n]
	}
	if len(w.i32) < n {
		w.made32 = max(n, min(2*w.made32, w.want32), 4*leafMax)
		w.i32 = make([]int32, w.made32)
	}
	s = w.i32[:n:n]
	w.i32 = w.i32[n:]
	return s
}

// ints is [work.int32s] for ints.
func (w *work) ints(s []int, n int) []int {
	if cap(s) >= n {
		return s[:n]
	}
	if len(w.i64) < n {
		w.made64 = max(n, min(2*w.made64, w.want64), 4*fanMax)
		w.i64 = make([]int, w.made64)
	}
	s = w.i64[:n:n]
	w.i64 = w.i64[n:]
	return s
}

// parallel calls fn, in parallel, for the subtrees that need reports true
// for, and reports whether it did. It does so only when there are a lot of
// lines to compute. The subtrees are small enough to share between the
// processors. The nodes above them are few, and are left to the caller.
func (b *Store) parallel(need func(*node) bool, fn func(n *node, w *work)) bool {
	workers := runtime.GOMAXPROCS(0)
	if b.root.n < parallelLines || workers < 2 {
		return false
	}
	grain := max(b.root.n/(4*workers), leafMax)
	tasks := gather(b.root, grain, need, b.todo[:0])
	b.todo = tasks
	defer clear(tasks)
	lines := 0
	for _, n := range tasks {
		lines += n.n
	}
	if lines < parallelLines || len(tasks) < 2 {
		return false
	}
	workers = min(workers, len(tasks))
	for len(b.pool) < workers {
		b.pool = append(b.pool, &work{})
	}
	var wg sync.WaitGroup
	for from, done, g := 0, 0, 1; from < len(tasks); g++ {
		// Each worker takes tasks until it has its share of the lines.
		to, got := from, 0
		for to < len(tasks) && (done+got < lines*g/workers || to == from) {
			got += tasks[to].n
			to++
		}
		part, w := tasks[from:to], b.pool[g-1]
		w.reserve(got)
		wg.Go(func() {
			for _, n := range part {
				fn(n, w)
			}
		})
		from, done = to, done+got
	}
	wg.Wait()
	return true
}

// gather appends to out, in order, the subtrees under n that need reports
// true for. Each is the largest that holds grain lines or fewer, or is a
// single leaf.
func gather(n *node, grain int, need func(*node) bool, out []*node) []*node {
	if !need(n) {
		return out
	}
	if n.leaf() || n.n <= grain {
		return append(out, n)
	}
	for _, kid := range n.kids {
		out = gather(kid, grain, need, out)
	}
	return out
}

// measureLines sets widths to the width of each of lines, measured with
// method, as [measureLine] returns it.
func measureLines(lines []string, method ansi.Method, widths []int32) {
	for i, s := range lines {
		widths[i] = measureLine(s, method)
	}
}

// parallelLines is how many lines there must be before measuring them, or
// counting their rows, is shared between the processors. Sharing is worth it
// for a buffer that is set, or wrapped again at a new width, for example
// while its pane animates. It is not worth it for a few lines appended.
const parallelLines = 16 << 10

// inParallel calls fn for spans of lines, from lo up to hi, that together
// cover all n. When there are a lot of lines, the spans are shared between
// the processors.
func inParallel(n int, fn func(lo, hi int)) {
	workers := min(runtime.GOMAXPROCS(0), n/(parallelLines/4))
	if n < parallelLines || workers < 2 {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	for lo := 0; lo < n; lo += chunk {
		hi := min(lo+chunk, n)
		wg.Go(func() { fn(lo, hi) })
	}
	wg.Wait()
}

// countRowsOf sets rows to how many rows each of lines takes when wrapped to
// width with mode. widths are the lines' widths, as [measureLine] returns
// them.
func countRowsOf(lines []string, widths []int32, method ansi.Method, width int, mode Mode, rows []int32) {
	var starts []int
	countRowsInto(lines, widths, rowKey{method: method, mode: mode, width: width}, rows, &starts)
}

// countRowsInto is [countRowsOf] for lines wrapped as described by k. It
// uses scratch for the starts of the rows.
func countRowsInto(lines []string, widths []int32, k rowKey, rows []int32, scratch *[]int) {
	for i, s := range lines {
		rows[i] = int32(lineRows(s, widths[i], k, scratch)) //nolint:gosec // A line has far fewer rows than 1<<31.
	}
}

// lineRows returns how many rows line s takes when wrapped as described by
// k. w is the line's width, as [measureLine] returns it. scratch is used for
// the starts of the rows.
func lineRows(s string, w int32, k rowKey, scratch *[]int) int {
	if int(w&widthMask) <= k.width || k.mode == None || k.width <= 0 {
		return 1
	}
	if k.mode == Chars && w&wideLine == 0 {
		return (int(w&widthMask) + k.width - 1) / k.width
	}
	n, starts := wrapLine(s, k.method, k.width, k.mode, (*scratch)[:0])
	*scratch = starts
	return n
}
