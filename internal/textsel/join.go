// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textsel

import (
	"image"
	"strings"
	"time"

	"bloomfx.dev/bloom/internal/linebuf"
	uv "github.com/charmbracelet/ultraviolet"
)

// Joiner joins the text of the leaves of a selection, read leaf by leaf in
// order. A leaf on the same row as the leaf before it is joined with a
// space, for example a table cell beside its label. Any other leaf goes on a
// line of its own.
type Joiner struct {
	b       strings.Builder
	started bool
	row     int // the last row of the leaf added last
	// Apart is set to put the next leaf on a line of its own. It is for a
	// leaf in an item of a list, or after one, because the item has its rows
	// to itself.
	Apart bool
}

// Add adds the text of a leaf after the leaf before it. top is the leaf's
// first row, and bottom its last.
func (j *Joiner) Add(text string, top, bottom int) {
	if j.started {
		if top == j.row && !j.Apart {
			j.b.WriteByte(' ')
		} else {
			j.b.WriteByte('\n')
		}
	}
	j.b.WriteString(text)
	j.started, j.Apart, j.row = true, false, bottom
}

// String returns the joined text, without the line breaks at its end.
func (j *Joiner) String() string { return strings.TrimRight(j.b.String(), "\n") }

// SpanText returns the text of the cells from from to to in reading order,
// in an area w cells wide. The spaces at the end of each row are left out.
// Each row is joined to the next by its entry in joins, or by a line break
// when joins has no entry for it.
func SpanText(cell func(x, y int) *uv.Cell, w int, from, to image.Point, joins []Join) string {
	var b strings.Builder
	for y := from.Y; y <= to.Y; y++ {
		x0, x1 := RowSpan(from, to, y, w)
		b.WriteString(strings.TrimRight(RowText(cell, x0, x1, y), " "))
		if y < to.Y {
			j := JoinBreak
			if y < len(joins) {
				j = joins[y]
			}
			switch j {
			case JoinBreak:
				b.WriteByte('\n')
			case JoinSpace:
				b.WriteByte(' ')
			case JoinNone:
			}
		}
	}
	return b.String()
}

// RectText returns the text of the cells in area, with one line for each
// row. The spaces at the end of each row, and the empty rows at the end, are
// left out.
func RectText(cell func(x, y int) *uv.Cell, area image.Rectangle) string {
	var b strings.Builder
	for y := area.Min.Y; y < area.Max.Y; y++ {
		if y > area.Min.Y {
			b.WriteByte('\n')
		}
		b.WriteString(strings.TrimRight(RowText(cell, area.Min.X, area.Max.X-1, y), " "))
	}
	return strings.TrimRight(b.String(), "\n")
}

// Corners returns the rectangle of cells with p and q at opposite corners.
func Corners(p, q image.Point) image.Rectangle {
	return image.Rect(min(p.X, q.X), min(p.Y, q.Y), max(p.X, q.X)+1, max(p.Y, q.Y)+1)
}

// Unit is what a selection extends by. A double click selects whole words,
// and a triple click whole lines.
type Unit uint8

const (
	UnitCell Unit = iota
	UnitWord
	UnitLine
)

// Clicks counts presses that are close enough together in time and place to
// be a double or triple click.
type Clicks struct {
	unit Unit
	ok   bool
	at   image.Point
	time time.Time
}

// Next reports whether a press at p at time now continues the click before
// it. The press must be on the same row, within slop columns and within d of
// the last press. A triple click cannot be continued.
func (c *Clicks) Next(p image.Point, now time.Time, slop int, d time.Duration) bool {
	return c.ok && Near(c.at, p, slop) && c.unit < UnitLine && now.Sub(c.time) <= d
}

// Near reports whether two clicks, at a and b, are close enough together to be
// a double click: on the same row, and within slop columns.
func Near(a, b image.Point, slop int) bool { return a.Y == b.Y && abs(a.X-b.X) <= slop }

// Press records a press at p at time now, and returns the unit it selects.
// next is whether the press continues the last one, as [Clicks.Next]
// reports.
func (c *Clicks) Press(next bool, p image.Point, now time.Time) Unit {
	unit := UnitCell
	if next {
		unit = c.unit + 1
	}
	*c = Clicks{unit: unit, ok: true, at: p, time: now}
	return unit
}

// Reset forgets the presses, so that the next press counts as the first.
func (c *Clicks) Reset() { c.ok = false }

// Time returns the time of the last press.
func (c *Clicks) Time() time.Time { return c.time }

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Memo keeps the text of the last selection read, so that reading it again
// is cheap. The text is valid only for the same key, and only while every
// store it was read from is at the revision it was read at. Memo reuses its
// storage from one read to the next.
type Memo[K comparable] struct {
	ok   bool
	key  K
	text string
	revs []StoreRev
}

// StoreRev is a store that text was read from, at the revision it was read.
type StoreRev struct {
	S   *linebuf.Store
	Rev uint64
}

// Get returns the text kept for key, and whether it is still what a new read
// would return.
func (m *Memo[K]) Get(key K) (string, bool) {
	if !m.ok || m.key != key {
		return "", false
	}
	for _, r := range m.revs {
		if r.S.Rev() != r.Rev {
			return "", false
		}
	}
	return m.text, true
}

// Reset forgets the kept text.
func (m *Memo[K]) Reset() {
	clear(m.revs)
	*m = Memo[K]{revs: m.revs[:0]}
}

// Read starts a read, and forgets the kept text. It returns an empty slice
// that reuses the memo's storage. Add each store that is read from to it
// with [NoteStore], and pass it to [Memo.Done].
func (m *Memo[K]) Read() []StoreRev {
	m.Reset()
	return m.revs
}

// Done ends a read. text is what was read for key, and revs are the stores
// it was read from. The text is kept only if keep is set.
func (m *Memo[K]) Done(key K, text string, revs []StoreRev, keep bool) {
	if !keep {
		clear(revs)
		*m = Memo[K]{revs: revs[:0]}
		return
	}
	*m = Memo[K]{ok: true, key: key, text: text, revs: revs}
}

// NoteStore adds s, at its current revision, to the stores in revs. It does
// nothing when s is the store added last.
func NoteStore(revs []StoreRev, s *linebuf.Store) []StoreRev {
	if len(revs) > 0 && revs[len(revs)-1].S == s {
		return revs
	}
	return append(revs, StoreRev{S: s, Rev: s.Rev()})
}
