// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"slices"
	"strings"
)

// Compare returns -1 when p comes before q, 1 when it comes after, and 0
// when they are the same.
func (p Pos) Compare(q Pos) int {
	switch {
	case p.Before(q):
		return -1
	case q.Before(p):
		return 1
	}
	return 0
}

// Edit makes edits at once, as one change, and returns the change. The
// positions of every edit are in the text as it was before any of them. The
// edits may be given in any order, and are sorted in place.
//
// Each edit is clamped, and its ends are swapped when From comes after To.
// When two edits overlap, rather than only touch, the one given later is
// dropped. When several put text in at the same place, the text goes in in
// the order given.
//
// Edit reports whether the text changed. It did not when every edit replaces
// nothing with nothing, in a store with lines. A store without lines takes
// the change as though it held one empty line.
func (t *Store) Edit(edits ...TextEdit) (Change, bool) {
	switch len(edits) {
	case 0:
		return Change{}, false
	case 1:
		e := edits[0]
		from, to := t.Clamp(e.From), t.Clamp(e.To)
		if to.Before(from) {
			from, to = to, from
		}
		c := Change{one: edited{from: from, to: to, nfrom: from, nend: t.endOf(from, e.Text)}}
		if t.Len() > 0 && from == to && e.Text == "" {
			return c, false
		}
		t.Replace(TextEdit{From: from, To: to, Text: e.Text})
		return c, true
	}
	// The edits that are kept go, in order, at the start of edits. None of
	// the edits still to be looked at are in that part.
	kept := edits[:0]
	for _, e := range edits {
		from, to := t.Clamp(e.From), t.Clamp(e.To)
		if to.Before(from) {
			from, to = to, from
		}
		te := TextEdit{From: from, To: to, Text: e.Text}
		// Find the edit's place among those kept, after any it ties with.
		i, _ := slices.BinarySearchFunc(kept, te, func(k, e TextEdit) int {
			if c := k.From.Compare(e.From); c != 0 {
				return c
			}
			if c := k.To.Compare(e.To); c != 0 {
				return c
			}
			return -1
		})
		if i > 0 && overlaps(kept[i-1], te) || i < len(kept) && overlaps(te, kept[i]) {
			continue
		}
		kept = slices.Insert(kept, i, te)
	}
	changed := make([]edited, len(kept))
	noop := t.Len() > 0
	for i, e := range kept {
		nfrom := e.From
		if i > 0 {
			nfrom = changed[i-1].shift(e.From)
		}
		changed[i] = edited{from: e.From, to: e.To, nfrom: nfrom, nend: t.endOf(nfrom, e.Text)}
		noop = noop && e.From == e.To && e.Text == ""
	}
	c := Change{one: changed[len(changed)-1], more: changed}
	if noop {
		return c, false
	}
	t.Replace(kept...)
	return c, true
}

// SetLast replaces the last line with line, which has no newline and is kept
// as it is, and returns the change. Unlike [Store.Edit], it can add to a line
// that ends in an escape sequence, or in the start of one. The store must
// have a line.
func (t *Store) SetLast(line string) Change {
	i := t.Len() - 1
	was, to := t.Line(i), t.End()
	end := Pos{Line: i, Col: textLen(line, t.text())}
	from := Pos{Line: i}
	if strings.HasPrefix(line, was) {
		// The start of an escape sequence can count as text until the rest of
		// it is there.
		from.Col = min(to.Col, end.Col)
	}
	t.most = max(t.most, t.root.bytes)
	t.splice(i, i+1, []string{line})
	t.compact()
	t.changed()
	return Change{one: edited{from: from, to: to, nfrom: from, nend: end}}
}

// overlaps reports whether edits a and b share more than a place where they
// touch. a must not come after b.
func overlaps(a, b TextEdit) bool { return a.From.Before(b.To) && b.From.Before(a.To) }

// endOf returns where text ends once it is put in at at.
func (t *Store) endOf(at Pos, text string) Pos {
	_, last, ok := strings.CutLast(text, "\n")
	if !ok {
		return Pos{Line: at.Line, Col: at.Col + textLen(text, t.text())}
	}
	return Pos{Line: at.Line + strings.Count(text, "\n"), Col: textLen(last, t.text())}
}

// Change is what [Store.Edit] did to a store's text. Use it to follow
// positions through the edit. Its methods take positions in the text before
// the change, and return positions in the text after it. The zero value is a
// change that moves no position.
type Change struct {
	one  edited   // the last edit
	more []edited // every edit in order, when there are more than one
}

// edited is one edit of a change. In the text before the change, the edit
// replaced from from up to to. In the text after it, the edit's own text is
// from nfrom up to nend.
type edited struct {
	from, to, nfrom, nend Pos
}

// past reports whether p is past edit e, so that e shifts p along with the
// text after it. That is so when p is after the end of e, or at the end of
// text that e replaced. It is also so when p is where e put text in without
// replacing any, but only with after set.
func (e *edited) past(p Pos, after bool) bool {
	c := p.Compare(e.to)
	return c > 0 || c == 0 && (e.from != e.to || after)
}

// shift returns p moved as edit e moves the text after it. p must be past e.
func (e *edited) shift(p Pos) Pos {
	if p.Line == e.to.Line {
		return Pos{Line: e.nend.Line, Col: e.nend.Col + p.Col - e.to.Col}
	}
	return Pos{Line: p.Line + e.nend.Line - e.to.Line, Col: p.Col}
}

// at returns where edit e moves p, which must not be past e, and whether p
// is at the start of e or inside it. A p before e is not moved. A p at the
// start of e goes to the start of e's text. A p within the text that e
// replaced goes to the end of e's text.
func (e *edited) at(p Pos) (Pos, bool) {
	switch {
	case p.Before(e.from):
		return p, false
	case p == e.from:
		return e.nfrom, true
	}
	return e.nend, true
}

// Map returns where position p of the text before the change is after it. A
// position before the changed text stays the same, and one after it moves
// with the text around it. A position within replaced text goes to the end
// of the text put in.
//
// A position where text was put in stays before that text. With after set,
// it goes after that text instead, like a caret where text is typed.
func (c Change) Map(p Pos, after bool) Pos {
	if c.more == nil {
		if c.one.past(p, after) {
			return c.one.shift(p)
		}
		p, _ = c.one.at(p)
		return p
	}
	// The edits that p is past come first.
	i, _ := slices.BinarySearchFunc(c.more, p, func(e edited, p Pos) int {
		if e.past(p, after) {
			return -1
		}
		return 1
	})
	if i < len(c.more) {
		if q, in := c.more[i].at(p); in {
			return q
		}
	}
	if i == 0 {
		return p
	}
	return c.more[i-1].shift(p)
}

// MapSpan returns where the run of text between a and b is after the change.
// a and b may be in either order. Text put in at either end is left out of
// the run. An empty run is mapped as [Change.Map] maps a position with after
// false.
func (c Change) MapSpan(a, b Pos) (from, to Pos) {
	switch {
	case a == b:
		p := c.Map(b, false)
		return p, p
	case a.Before(b):
		return c.Map(a, true), c.Map(b, false)
	}
	return c.Map(a, false), c.Map(b, true)
}

// End returns where the text put in by the change's last edit ends, in the
// text after the change. This is where a caret goes after typing.
func (c Change) End() Pos { return c.one.nend }

// Span returns the text that the change replaced, as from and to in the text
// before it, and where the text put there ends, in the text after it. With more
// than one edit, it's from the first to the last, with the text between them.
func (c Change) Span() (from, to, end Pos) {
	if len(c.more) > 0 {
		return c.more[0].from, c.one.to, c.one.nend
	}
	return c.one.from, c.one.to, c.one.nend
}

// logSize is how many changes a [ChangeLog] keeps.
const logSize = 32

// ChangeLog keeps the last few changes that edits made to a store, each with
// the [Store.Rev] it made. Use it to follow positions from one revision to a
// later one. The zero value is ready to use.
type ChangeLog struct {
	ring [logSize]logged
	n    int    // changes added; the last is at ring[(n-1)%logSize]
	lost uint64 // the revision of the last change no longer kept
	cut  uint64 // the revision of a change that positions cannot be followed through, such as setting the text
}

type logged struct {
	rev uint64
	c   Change
}

// Add records change c, which made revision rev.
func (l *ChangeLog) Add(rev uint64, c Change) {
	if l.n >= logSize {
		l.lost = l.ring[l.n%logSize].rev
	}
	l.ring[l.n%logSize] = logged{rev: rev, c: c}
	l.n++
}

// Reset records a change at revision rev that positions cannot be followed
// through. It drops the changes before it.
func (l *ChangeLog) Reset(rev uint64) { *l = ChangeLog{cut: rev} }

// Since returns the changes made after revision rev, up to revision now, in
// order. It returns false when positions cannot be followed from rev to now,
// either because the log was reset since, or because more changes were made
// than it keeps. Appending lines moves no position, so it needs no change in
// the log.
func (l *ChangeLog) Since(rev, now uint64) ([]Change, bool) {
	switch {
	case rev > now || rev < l.cut || rev < l.lost:
		return nil, false
	case rev == now:
		return nil, true
	}
	first := l.n - min(l.n, logSize)
	for first < l.n && l.ring[first%logSize].rev <= rev {
		first++
	}
	out := make([]Change, 0, l.n-first)
	for i := first; i < l.n; i++ {
		out = append(out, l.ring[i%logSize].c)
	}
	return out, true
}
