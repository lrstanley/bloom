// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"io"
	"iter"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Pos is a place in the text of a store's lines, between two glyphs or at an
// end of the text. Col is a byte of the line's text, not of the line as it
// was given: the text is what [PlainText] returns with ansi.GraphemeWidth,
// which has no styles, and in which a tab is one byte.
type Pos struct{ Line, Col int }

// Before reports whether p comes before q.
func (p Pos) Before(q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col }

// TextEdit is a change to the text of a store. It replaces the text from
// From up to To with Text.
type TextEdit struct {
	From, To Pos
	Text     string
}

// textMethod is the method for cutting a line's text into glyphs. A [Pos]
// counts the bytes of the text that [PlainText] returns with it.
const textMethod = ansi.GraphemeWidth

// textBytes returns how many bytes of the line's text the glyph that sc just
// found takes. A tab is found as several spaces: the first counts as the tab,
// and the others as nothing.
func textBytes(sc *scanner) int {
	switch {
	case sc.first:
		return len(sc.raw)
	case sc.part:
		return 0
	}
	return len(sc.g)
}

// textCol converts byte col of the text of line s to a byte of s, raw. It
// also returns at, which is col moved back to the start of the glyph it
// falls in, or to the end of the text when col is past it.
//
// raw is just after the glyph before col, and before any escape sequences
// between that glyph and the next. Text put there is therefore drawn in the
// style of the text before it.
func textCol(s string, method ansi.Method, col int) (raw, at int) {
	if col <= 0 {
		return 0, 0
	}
	if simpleLine(s) {
		col = min(col, len(s))
		return col, col
	}
	return textColFrom(s, method, col, checkpoint{})
}

// textColFrom is textCol for a line that is not only printable ASCII. It
// scans from checkpoint from, which must be at or before col.
func textColFrom(s string, method ansi.Method, col int, from checkpoint) (raw, at int) {
	raw, at = from.i, from.t
	sc := scanner{s: s, i: from.i, x: from.x, method: method}
	for k := sc.next(); k != glyphEnd; k = sc.next() {
		n := textBytes(&sc)
		if k != glyphText || n == 0 {
			continue
		}
		if col < at+n {
			return raw, at
		}
		at += n
		raw = sc.at + n
		if at == col {
			break
		}
	}
	return raw, at
}

// colOf converts byte raw of line s to a byte of the line's text. It returns
// the start of the glyph that raw falls in. When raw falls before a glyph,
// for example in an escape sequence, it returns the start of that glyph.
func colOf(s string, method ansi.Method, raw int) int {
	if simpleLine(s) {
		return min(max(raw, 0), len(s))
	}
	at := 0
	sc := newScanner(s, method)
	for k := sc.next(); k != glyphEnd; k = sc.next() {
		n := textBytes(&sc)
		if k != glyphText || n == 0 {
			continue
		}
		if raw < sc.at+n {
			return at
		}
		at += n
	}
	return at
}

// textLen returns the length in bytes of the text of line s, as [PlainText]
// gives it.
func textLen(s string, method ansi.Method) int {
	if method&Literal != 0 || simpleLine(s) {
		return len(s)
	}
	n := 0
	sc := newScanner(s, method)
	for k := sc.next(); k != glyphEnd; k = sc.next() {
		if k == glyphText {
			n += textBytes(&sc)
		}
	}
	return n
}

// Clamp returns the place in the store's text nearest to p:
//
//   - For a line before the first, the start of the text.
//   - For a line past the last, the end of the text.
//   - For a byte past the end of its line, the end of the line.
//   - For a byte inside a glyph, the start of the glyph. A glyph may be a
//     character of many bytes or a grapheme cluster.
func (t *Store) Clamp(p Pos) Pos {
	n := t.Len()
	switch {
	case n == 0 || p.Line < 0:
		return Pos{}
	case p.Line >= n:
		return t.End()
	case p.Col <= 0:
		return Pos{Line: p.Line}
	}
	s := t.Line(p.Line)
	if t.plain(p.Line, s) {
		return Pos{Line: p.Line, Col: min(p.Col, len(s))}
	}
	// Scan a long line from the checkpoint before the byte, because a caret
	// far along the line is clamped in every frame it is drawn in.
	_, col := textColFrom(s, t.text(), p.Col, t.textFrom(p.Line, s, textMethod, p.Col))
	return Pos{Line: p.Line, Col: col}
}

// textFrom returns the checkpoint to scan line i, which is s, from to reach
// byte col of its text, measured with method. For a long line it is the last
// checkpoint at or before col, and otherwise the start of the line.
func (t *Store) textFrom(i int, s string, method ansi.Method, col int) checkpoint {
	if len(s) < LongLineBytes || col < CheckpointEvery {
		return checkpoint{}
	}
	l := t.longLine(i, method)
	l.reach(s, col, true)
	k, _ := slices.BinarySearchFunc(l.cps, col+1, func(cp checkpoint, at int) int { return cp.t - at })
	return l.cps[max(k-1, 0)]
}

// End returns the end of the store's text.
func (t *Store) End() Pos {
	n := t.Len()
	if n == 0 {
		return Pos{}
	}
	s := t.Line(n - 1)
	if t.plain(n-1, s) {
		return Pos{Line: n - 1, Col: len(s)}
	}
	return Pos{Line: n - 1, Col: textLen(s, t.text())}
}

// Text returns the text of line i without its styles and with its tabs, as
// [PlainText] gives it with ansi.GraphemeWidth. A line of only printable
// ASCII is returned as it is. Measuring a long line already found whether it
// is one, so the line is not read again.
func (t *Store) Text(i int) string {
	s := t.Line(i)
	if t.plain(i, s) {
		return s
	}
	return PlainText(s, t.text())
}

// plain reports whether line i, which is s, is only printable ASCII, so that
// each byte of its text is one cell. For a long line it uses what measuring
// the line found, which is cached until the line changes, rather than read
// the whole line again.
func (t *Store) plain(i int, s string) bool {
	if len(s) < LongLineBytes {
		return simpleLine(s)
	}
	return t.flags(i, textMethod)&plainLine != 0
}

// Offset returns the byte of [Store.String] that p is at. p must be a place
// that [Store.Clamp] returns.
func (t *Store) Offset(p Pos) int {
	if t.root == nil {
		return 0
	}
	raw, _ := textCol(t.Line(p.Line), t.text(), p.Col)
	return t.bytesBefore(p.Line) + raw
}

// PosOf returns the place in the text that byte off of [Store.String] is at.
// It returns the start of the glyph that the byte falls in, or of the next
// glyph when it falls in an escape sequence. For a newline it returns the
// end of the line, and past the text it returns the end of the text.
func (t *Store) PosOf(off int) Pos {
	if t.root == nil || off <= 0 {
		return Pos{}
	}
	if off >= t.root.bytes-1 {
		return t.End()
	}
	line, in := t.lineAtByte(off)
	return Pos{Line: line, Col: colOf(t.Line(line), t.text(), in)}
}

// bytesBefore returns how many bytes of [Store.String] come before line i.
func (t *Store) bytesBefore(i int) int {
	n, sum := t.root, 0
	for !n.leaf() {
		k := 0
		for last := len(n.kids) - 1; k < last && i >= n.kidLines[k]; k++ {
			i -= n.kidLines[k]
			sum += n.kidBytes[k]
		}
		n = n.kids[k]
	}
	for _, s := range n.lines[:i] {
		sum += len(s) + 1
	}
	return sum
}

// lineAtByte returns the line that byte off of [Store.String] is in, and the
// byte within that line. For the line's newline, that is the line's length.
// off must be before the end of the text.
func (t *Store) lineAtByte(off int) (line, in int) {
	n := t.root
	for !n.leaf() {
		k := 0
		for last := len(n.kids) - 1; k < last && off >= n.kidBytes[k]; k++ {
			off -= n.kidBytes[k]
			line += n.kidLines[k]
		}
		n = n.kids[k]
	}
	last := len(n.lines) - 1
	for j, s := range n.lines {
		if off <= len(s) || j == last {
			return line + j, min(off, len(s))
		}
		off -= len(s) + 1
	}
	return line, 0
}

// Replace makes edits to the store's text, all at once, as one change. Each
// edit replaces the text from its From up to its To with its Text.
//
// Text is split into lines at its newlines, and a carriage return before a
// newline is dropped. A newline at the end of Text starts an empty line.
// Text is put in as given, and may hold escape sequences of its own, as an
// appended line may.
//
// The places of the edits must be as [Store.Clamp] returns them, for the
// text before any of the edits. Each From must be at or before its To. The
// edits must be in order, and must not overlap, though they may touch. A
// store with no lines takes edits as though it held one empty line.
//
// The text after an edit keeps the style it was drawn in before. The escape
// sequences of the removed text are replaced by ones that set the style they
// leave, unless that style is already in force there.
//
// Each edit recomputes only the lines it adds. An edit within one leaf of
// the tree changes the nodes on the path to that leaf, and what they cache,
// in place, or copies those that a snapshot shares. Measuring the store
// again then costs one node per level.
func (t *Store) Replace(edits ...TextEdit) {
	if len(edits) == 0 {
		return
	}
	if t.root == nil {
		t.splice(0, 0, []string{""})
	}
	t.most = max(t.most, t.root.bytes)
	if len(edits) == 1 {
		ra, rb := t.rawOf(&edits[0])
		t.replace(&edits[0], ra, rb)
		t.compact()
		t.changed()
		return
	}
	// Find the bytes that each edit is at before making any. The edits are
	// made last first, which does not move the bytes before each. But an
	// edit may join the text after an earlier one into a glyph that spans
	// the earlier one's place, for example by putting a combining mark where
	// the earlier one ends.
	raws := make([][2]int, len(edits))
	for i := range edits {
		raws[i][0], raws[i][1] = t.rawOf(&edits[i])
	}
	for i := len(edits) - 1; i >= 0; i-- {
		t.replace(&edits[i], raws[i][0], raws[i][1])
	}
	t.compact()
	t.changed()
}

// compactFrom is the least bytes that a store's lines must have held for the
// store to be copied once most of them are removed.
const compactFrom = 1 << 20

// compact copies the tree and its lines once they hold a quarter or less of
// the bytes they once did, so that the rest can be freed. Without the copy,
// the few lines left would keep all of it alive: the lines and nodes of a
// built tree share their storage, and the lines share the text they were
// split from.
//
// The copy keeps what the tree has cached, such as how wide the lines are. A
// snapshot taken before still keeps everything it shares alive, as it must.
func (t *Store) compact() {
	if t.most < compactFrom || t.root == nil || t.root.bytes > t.most/4 {
		return
	}
	// Drop everything else that refers to the old tree, because it would
	// keep the tree alive. Also drop the scratch, which was sized for the
	// old tree.
	t.slab, t.spare, t.snapped = nil, nil, nil
	t.fin, t.finOK = cursor{}, false
	t.long = [4]*longLine{}
	t.work, t.pool, t.todo = work{}, nil, nil
	t.root = t.copyTree(t.root)
	t.most = t.root.bytes
}

// copyTree returns a copy of the tree under n, with copies of its lines.
func (t *Store) copyTree(n *node) *node {
	c := t.copyNode(n)
	for i, s := range c.lines {
		c.lines[i] = strings.Clone(s)
	}
	for i, kid := range c.kids {
		c.kids[i] = t.copyTree(kid)
	}
	return c
}

// rawOf returns the byte that edit e starts at in its first line, and the
// byte it ends before in its last line. Both count the bytes of the line as
// given, with its escape sequences.
func (t *Store) rawOf(e *TextEdit) (ra, rb int) {
	if t.literal {
		return e.From.Col, e.To.Col // its text is the line itself
	}
	first := t.Line(e.From.Line)
	last := first
	if e.To.Line != e.From.Line {
		last = t.Line(e.To.Line)
	}
	ra, _ = textCol(first, t.text(), e.From.Col)
	rb, _ = textCol(last, t.text(), e.To.Col)
	return ra, rb
}

// replace makes edit e as [Store.Replace] does, but does not record the
// change. The edit starts at byte ra of its first line, and ends before byte
// rb of its last.
func (t *Store) replace(e *TextEdit, ra, rb int) {
	if e.From == e.To && e.Text == "" {
		return
	}
	a, b := e.From.Line, e.To.Line
	first := t.Line(a)
	last := first
	if b != a {
		last = t.Line(b)
	}
	tail := t.tailOf(a, first, ra, b, last, rb, e.Text)
	if strings.IndexByte(e.Text, '\n') < 0 {
		s := first[:ra] + e.Text + tail
		switch {
		case a == b && s == first:
			return
		case ra == 0 && e.Text == "" && tail == last:
			// Whole lines are removed, and the last line is kept as it is.
			t.splice(a, b, nil)
			return
		}
		t.splice(a, b+1, []string{s})
		return
	}
	lines := make([]string, 0, strings.Count(e.Text, "\n")+1)
	rest := e.Text
	for {
		seg, after, more := strings.Cut(rest, "\n")
		if !more {
			lines = append(lines, seg+tail)
			break
		}
		if !t.literal {
			seg = strings.TrimSuffix(seg, "\r")
		}
		if len(lines) == 0 {
			seg = first[:ra] + seg
		}
		lines = append(lines, seg)
		rest = after
	}
	// Keep the first and last lines when they are unchanged, rather than
	// measure them again. An example is a newline put in at the start or end
	// of a line.
	lo, hi := a, b+1
	if lines[0] == first {
		lines[0] = first
		lines, lo = lines[1:], lo+1
	}
	if lo <= b && lines[len(lines)-1] == last {
		lines, hi = lines[:len(lines)-1], hi-1
	}
	t.splice(lo, hi, lines)
}

// tailOf returns what goes after the text that an edit puts in. The edit
// replaces the text from byte ra of line a, first, up to byte rb of line b,
// last. The tail is an escape sequence that sets the style the rest of last
// was drawn in, and then the rest of last. The sequence is left out when
// that style is already in force at ra.
//
// When an edit removes text, the rest of last may hold only escape sequences
// and no text. It is then replaced by a sequence that sets the style they
// leave. Removing the end of a styled line therefore leaves no sequences
// that do nothing. This is not done when text has sequences of its own.
func (t *Store) tailOf(a int, first string, ra, b int, last string, rb int, text string) string {
	rest := last[rb:]
	if t.literal || a == b && ra == rb {
		// There are no styles, or nothing is removed.
		return rest
	}
	removed := first[ra:]
	if a == b {
		removed = first[ra:rb]
	}
	restSeqs := strings.IndexByte(rest, ansi.ESC) >= 0
	if !restSeqs && (t.root.pen == nil || a == b && strings.IndexByte(removed, ansi.ESC) < 0) {
		// No line sets a style, or the removed text does not change it.
		return rest
	}
	from := penAfter(first[:ra], t.penOf(a))
	var to pen
	if a == b {
		to = penAfter(removed, from)
	} else {
		to = penAfter(last[:rb], t.penOf(b))
	}
	if restSeqs && strings.IndexByte(text, ansi.ESC) < 0 && textLen(rest, textMethod) == 0 {
		return styleTo(from, penAfter(rest, to))
	}
	return styleTo(from, to) + rest
}

// styleTo returns the escape sequences that change the style and hyperlink
// from from to to. It returns "" when they are the same.
func styleTo(from, to pen) string {
	var s string
	if !sameSGR(&from.style, &to.style) {
		s = ansi.ResetStyle
		if !ZeroStyle(&to.style) {
			s += to.style.String()
		}
	}
	if from.link != to.link {
		if to.link.URL == "" {
			s += ansi.ResetHyperlink()
		} else {
			s += ansi.SetHyperlink(to.link.URL, to.link.Params)
		}
	}
	return s
}

// splice replaces lines a up to b with a copy of lines. When the replaced
// lines are all in one leaf, it changes that leaf. Otherwise it splits the
// tree at a and b, and joins the parts again around a tree of the new lines.
// Removing a lot of lines therefore drops whole subtrees.
func (t *Store) splice(a, b int, lines []string) {
	if a == b && len(lines) == 0 {
		return
	}
	t.finOK = false
	if t.root == nil {
		t.root = t.treeOf(lines)
		return
	}
	if len(lines) <= leafMax && t.spliceLeaf(a, b, lines) {
		return
	}
	l, rest := t.split(t.root, a)
	_, r := t.split(rest, b-a)
	t.root = t.join(t.join(l, t.treeOf(lines)), r)
}

// treeOf returns a tree of a copy of lines, or nil for no lines.
func (t *Store) treeOf(lines []string) *node {
	switch {
	case len(lines) == 0:
		return nil
	case len(lines) > leafMax:
		return t.build(slices.Clone(lines))
	}
	n := &node{own: t.token(), lines: append(make([]string, 0, leafMax+1), lines...)}
	for k, s := range n.lines {
		if c := t.change(s); c != nil {
			if n.pens == nil {
				n.pens = make([]*penChange, len(n.lines), leafMax+1)
			}
			n.pens[k] = c
		}
	}
	n.sumLeaf()
	return n
}

// spliceLeaf is [Store.splice] for lines a up to b that are all in one leaf.
// It also handles a == b at the start or end of a leaf. For any other lines,
// it changes nothing and returns false.
//
// It changes the leaf and the nodes on the path to it in place, but copies
// those that a snapshot shares. A node that ends up holding too much is
// split, and one that holds too little is merged with a neighbor. Each node
// on the path then updates what it keeps about the nodes that changed, so
// the root's cache stays valid.
func (t *Store) spliceLeaf(a, b int, lines []string) bool {
	var path [maxDepth]step
	depth, n, i := 0, t.root, a
	for !n.leaf() {
		k, in := n.locate(i)
		if in+b-a > n.kidLines[k] {
			return false
		}
		path[depth] = step{n, k}
		depth++
		n, i = n.kids[k], in
	}
	n = t.mut(t.root)
	t.root = n
	for d := range depth {
		path[d].n = n
		kid := t.mut(n.kids[path[d].k])
		n.kids[path[d].k] = kid
		n = kid
	}
	t.leafReplace(n, i, i+b-a, lines)
	for d := depth - 1; d >= 0; d-- {
		t.settle(path[d].n, path[d].k)
	}
	t.settleRoot()
	return true
}

// leafReplace replaces lines j up to e of leaf n with lines. The store must
// own n, and lines must be no more than a leaf holds. It computes the
// entries for the new lines in each valid cache slot of n.
func (t *Store) leafReplace(n *node, j, e int, lines []string) {
	var changes [leafMax]*penChange
	styled := false
	for k, s := range lines {
		changes[k] = t.change(s)
		styled = styled || changes[k] != nil
	}
	if styled && n.pens == nil {
		n.pens = make([]*penChange, len(n.lines), leafMax+1)
	}
	if n.pens != nil {
		n.pens = reslice(n.pens, j, e, len(lines))
		copy(n.pens[j:], changes[:len(lines)])
	}
	old := len(n.lines)
	n.lines = reslice(n.lines, j, e, len(lines))
	copy(n.lines[j:], lines)
	n.sumLeaf()
	for k := range n.m {
		ms := &n.m[k]
		if !ms.ok {
			continue
		}
		ms.w = reslice(ms.w, j, e, len(lines))
		for x, s := range lines {
			ms.w[j+x] = measureLine(s, ms.method)
		}
		ms.widest = widestOf(ms.w)
	}
	for k := range n.r {
		rs := &n.r[k]
		if !rs.ok {
			continue
		}
		ms := n.findM(rs.key.method)
		if ms == nil {
			rs.ok = false
			continue
		}
		if len(rs.r) == 0 {
			rs.r = ones(rs.r, old)
		}
		rs.r = reslice(rs.r, j, e, len(lines))
		for x, s := range lines {
			rs.r[j+x] = int32(lineRows(s, ms.w[j+x], rs.key, &t.work.starts)) //nolint:gosec // A line has far fewer rows than 1<<31.
		}
		rs.r, rs.total = leafRows(rs.r, len(n.lines))
	}
}

// reslice returns s with s[j:e] replaced by n values, which the caller must
// then set. It uses the storage of s when that has room.
func reslice[T any](s []T, j, e, n int) []T {
	old := len(s)
	size := old - (e - j) + n
	if size > cap(s) {
		s = slices.Grow(s, size-old)
	}
	full := s[:max(old, size)]
	copy(full[j+n:], full[e:old])
	if size < old {
		clear(full[size:old])
	}
	return full[:size]
}

// settle makes child k of inner node n hold an allowed number of lines or
// children again after an edit under it. The store must own n. A child that
// holds too much is split in two. A child that holds too little is merged
// with a neighbor, and the result is split if it holds too much. settle then
// updates what n keeps about the children it changed.
func (t *Store) settle(n *node, k int) {
	kid := n.kids[k]
	most := leafMax
	if !kid.leaf() {
		most = fanMax
	}
	switch {
	case kid.size() > most:
		r := t.splitAt(kid, kid.size()/2)
		t.refresh(n, k)
		t.insertKid(n, k+1, r)
		return
	case kid.okChild():
		t.refresh(n, k)
		return
	}
	l := k
	if k+1 == len(n.kids) {
		l = k - 1
	}
	left := t.mut(n.kids[l])
	n.kids[l] = left
	t.absorb(left, n.kids[l+1])
	t.removeKid(n, l+1)
	if left.size() <= most {
		t.refresh(n, l)
		return
	}
	r := t.splitAt(left, left.size()/2)
	t.refresh(n, l)
	t.insertKid(n, l+1, r)
}

// settleRoot makes the root hold an allowed number of lines or children
// again after an edit. A root that holds too much is split in two under a
// new root. A root with only one child is replaced by that child. A root
// with no lines becomes nil.
func (t *Store) settleRoot() {
	n := t.root
	most := leafMax
	if !n.leaf() {
		most = fanMax
	}
	switch {
	case n.size() > most:
		r := t.splitAt(n, n.size()/2)
		t.root = t.newInner(append(make([]*node, 0, fanMax+1), n, r))
	case n.leaf() && len(n.lines) == 0:
		t.root = nil
	default:
		for !n.leaf() && len(n.kids) == 1 {
			n = n.kids[0]
		}
		t.root = n
	}
}

// splitAt moves the lines or children of n from index at on to a new node,
// and returns it. The new node belongs after n. The store must own n.
func (t *Store) splitAt(n *node, at int) *node {
	if n.leaf() {
		return t.splitLeaf(n, at)
	}
	return t.splitInner(n, at)
}

// absorb adds the lines or children of r to the end of n. Both must have the
// same height, and the store must own n. The cache slots of n take the
// entries for them from r's. A slot of n that r has no match for is dropped.
func (t *Store) absorb(n, r *node) {
	size := n.size()
	if n.leaf() {
		n.lines = append(n.lines, r.lines...)
		if n.pens != nil || r.pens != nil {
			if n.pens == nil {
				n.pens = make([]*penChange, size, len(n.lines)+1)
			}
			n.pens = appendPens(n.pens, r.pens, len(r.lines))
		}
		n.sumLeaf()
	} else {
		n.kids = append(n.kids, r.kids...)
		n.sumInner()
	}
	for k := range n.m {
		ms := &n.m[k]
		if !ms.ok {
			continue
		}
		rm := r.findM(ms.method)
		if rm == nil {
			ms.ok = false
			continue
		}
		ms.w = append(ms.w, rm.w...)
		ms.widest = max(ms.widest, rm.widest)
	}
	for k := range n.r {
		rs := &n.r[k]
		if !rs.ok {
			continue
		}
		rr := r.findR(rs.key)
		if rr == nil {
			rs.ok = false
			continue
		}
		if n.leaf() {
			if len(rs.r) > 0 || len(rr.r) > 0 {
				if len(rs.r) == 0 {
					rs.r = ones(rs.r, size)
				}
				rs.r = appendRows(rs.r, rr.r, len(r.lines))
			}
		} else {
			rs.rk = append(rs.rk, rr.rk...)
		}
		rs.total += rr.total
	}
}

// removeKid removes child k of inner node n, and what n keeps about it. The
// store must own n.
func (t *Store) removeKid(n *node, k int) {
	n.n -= n.kidLines[k]
	n.bytes -= n.kidBytes[k]
	n.kids = slices.Delete(n.kids, k, k+1)
	n.kidLines = slices.Delete(n.kidLines, k, k+1)
	n.kidBytes = slices.Delete(n.kidBytes, k, k+1)
	if n.kidPens != nil {
		n.kidPens = slices.Delete(n.kidPens, k, k+1)
		n.pen = composeAll(n.kidPens)
	}
	for s := range n.m {
		if ms := &n.m[s]; ms.ok {
			ms.w = slices.Delete(ms.w, k, k+1)
			ms.widest = widestOf(ms.w)
		}
	}
	for s := range n.r {
		if rs := &n.r[s]; rs.ok {
			rs.total -= rs.rk[k]
			rs.rk = slices.Delete(rs.rk, k, k+1)
		}
	}
}

// ByteAt returns the byte of line i's text, as [PlainText] gives it, where
// the glyph drawn at cell x starts, measured with method. Every cell of a
// wide glyph or a tab gives the glyph's first byte. A cell past the line's
// last glyph gives the end of the text. A long line is scanned from the
// checkpoint before x.
func (t *Store) ByteAt(i int, method ansi.Method, x int) int {
	method = t.Method(method)
	s := t.Line(i)
	switch {
	case x <= 0:
		return 0
	case t.plain(i, s):
		return min(x, len(s))
	}
	var from checkpoint
	if len(s) >= LongLineBytes && x >= CheckpointEvery {
		from = t.cutFrom(i, method, x)
	}
	at, tab := from.t, 0
	sc := scanner{s: s, i: from.i, x: from.x, method: method}
	for k := sc.next(); k != glyphEnd; k = sc.next() {
		switch {
		case k != glyphText:
			continue
		case sc.part && !sc.first:
			if sc.x == x {
				return tab
			}
			continue
		case sc.w > 0 && x < sc.x+sc.w:
			return at
		case sc.first:
			tab = at
		}
		at += textBytes(&sc)
	}
	return at
}

// CellOf returns the cell that byte col of line i's text, as [PlainText]
// gives it, is drawn at, measured with method. It returns the first cell of
// the glyph that the byte is in. For a combining mark drawn on another
// glyph, it returns the cell of that glyph. For the end of the text, it
// returns the cell after the last glyph. A long line is scanned from the
// checkpoint before col.
func (t *Store) CellOf(i int, method ansi.Method, col int) int {
	method = t.Method(method)
	s := t.Line(i)
	switch {
	case col <= 0:
		return 0
	case t.plain(i, s):
		return min(col, len(s))
	}
	from := t.textFrom(i, s, method, col)
	at, base := from.t, from.x
	sc := scanner{s: s, i: from.i, x: from.x, method: method}
	for k := sc.next(); k != glyphEnd; k = sc.next() {
		n := textBytes(&sc)
		if k != glyphText || n == 0 {
			continue
		}
		if sc.w > 0 {
			base = sc.x
		}
		if col < at+n {
			return base
		}
		at += n
	}
	return sc.x
}

// Snapshot is the lines of a store as they were when [Store.Snapshot] took
// it. The lines stay the same while the store goes on changing. The zero
// value holds no lines.
//
// The methods of a Snapshot may be called from any goroutine while the store
// is changed. They read only the content of the tree's nodes, not what the
// nodes cache, and that content is never written again once a snapshot
// shares it.
type Snapshot struct {
	root    *node
	literal bool
}

// Snapshot returns the store's lines as they are now, in constant time. The
// snapshot shares the nodes of the store's tree. Later changes to the store
// copy the nodes they touch rather than change them in place.
func (t *Store) Snapshot() Snapshot {
	if t.root != nil && t.root != t.snapped {
		t.snapped = t.snapshot()
	}
	return Snapshot{root: t.root, literal: t.literal}
}

// Restore sets the store's lines back to those of snapshot s, in constant
// time. The store shares the nodes of s and what they cache, such as how
// wide each line is, so nothing is measured again.
//
// A snapshot of another store may also be restored. The two stores then
// share what the nodes cache, which is safe only while one goroutine uses
// both.
func (t *Store) Restore(s Snapshot) {
	t.root, t.literal = s.root, s.literal
	// The tree last built may now be shared with a snapshot, so its storage
	// must not be reused once it is cleared.
	t.slab = nil
	t.snapped = s.root
	// The store shares these lines with the snapshot, so they are not the
	// store's to free.
	t.most = 0
	t.changed()
}

// Len returns the number of lines.
func (s Snapshot) Len() int {
	if s.root == nil {
		return 0
	}
	return s.root.n
}

// Line returns line i, which must be one of the snapshot's.
func (s Snapshot) Line(i int) string {
	n := s.root
	for !n.leaf() {
		var k int
		k, i = n.locate(i)
		n = n.kids[k]
	}
	return n.lines[i]
}

// Text returns the text of line i, as [Store.Text] does.
func (s Snapshot) Text(i int) string {
	if s.literal {
		return s.Line(i)
	}
	return PlainText(s.Line(i), textMethod)
}

// String returns the lines, joined with newlines.
func (s Snapshot) String() string { return joinLines(s.root) }

// writeSize is about how many bytes [Snapshot.WriteTo] writes at a time.
const writeSize = 32 << 10

// WriteTo writes the lines to w, joined with newlines, many to a write.
func (s Snapshot) WriteTo(w io.Writer) (n int64, err error) {
	if s.root == nil {
		return 0, nil
	}
	buf := make([]byte, 0, min(s.root.bytes, writeSize))
	flush := func() error {
		k, werr := w.Write(buf)
		n += int64(k)
		if werr == nil && k < len(buf) {
			werr = io.ErrShortWrite
		}
		buf = buf[:0]
		return werr
	}
	for i, line := range s.Lines(0) {
		if len(buf) > 0 && len(buf)+1+len(line) > writeSize {
			if werr := flush(); werr != nil {
				return n, werr
			}
		}
		if i > 0 {
			buf = append(buf, '\n')
		}
		buf = append(buf, line...)
	}
	if len(buf) > 0 {
		err = flush()
	}
	return n, err
}

// Lines returns an iterator over the lines, starting at line from, with the
// index of each.
func (s Snapshot) Lines(from int) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		if s.root == nil || from >= s.root.n {
			return
		}
		from = max(from, 0)
		var c cursor
		c.seek(s.root, from)
		for j := from - c.start; ; j = 0 {
			for ; j < len(c.leaf.lines); j++ {
				if !yield(c.start+j, c.leaf.lines[j]) {
					return
				}
			}
			if !c.next() {
				return
			}
		}
	}
}

// joinLines returns the lines of the tree under root, joined with newlines.
func joinLines(root *node) string {
	if root == nil {
		return ""
	}
	var s strings.Builder
	s.Grow(root.bytes - 1)
	var c cursor
	c.seek(root, 0)
	for {
		for k, line := range c.leaf.lines {
			if k > 0 || c.start > 0 {
				s.WriteByte('\n')
			}
			s.WriteString(line)
		}
		if !c.next() {
			return s.String()
		}
	}
}
