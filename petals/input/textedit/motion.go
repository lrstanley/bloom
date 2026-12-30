// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textedit

import "strconv"

// Motion is a way the caret moves.
type Motion uint8

const (
	Left      Motion = iota // one grapheme back, or from a line's start to the end of the line before
	Right                   // one grapheme on, or from a line's end to the start of the next line
	WordLeft                // to the start of the word or chip before the caret
	WordRight               // to the end of the word or chip after the caret
	LineStart               // to the line's first non-space, or if already there, to its start
	LineEnd                 // to the line's end
	Up                      // one row up, keeping to the column
	Down                    // one row down, keeping to the column
	PageUp                  // one page up (see [Model.PageSize])
	PageDown                // one page down (see [Model.PageSize])
	DocStart                // to the start of the text
	DocEnd                  // to the end of the text
)

var motionNames = [...]string{
	"left", "right", "word-left", "word-right", "line-start", "line-end", "up", "down",
	"page-up", "page-down", "doc-start", "doc-end",
}

// String returns the motion's name, such as "word-left".
func (mo Motion) String() string {
	if int(mo) < len(motionNames) {
		return motionNames[mo]
	}
	return "motion(" + strconv.Itoa(int(mo)) + ")"
}

func (mo Motion) vertical() bool {
	return mo == Up || mo == Down || mo == PageUp || mo == PageDown
}

// pageSize is how many rows PageUp and PageDown move unless [Model.PageSize]
// sets another number.
const pageSize = 10

// PageSize sets how many rows PageUp and PageDown move. The height of the
// editor showing the text is a good choice.
func (m *Model) PageSize(n int) *Model {
	m.page = max(n, 1)
	return m
}

// target returns the selection with its Head moved by motion and its Anchor
// unchanged.
func (m *Model) target(motion Motion) Range {
	sel := m.sel
	p := sel.Head
	line := m.Line(p.Line)
	switch motion {
	case Left:
		return sel.WithHead(m.past(p, m.buf.Prev(p)))
	case Right:
		return sel.WithHead(m.past(p, m.buf.Next(p)))
	case WordLeft:
		return sel.WithHead(m.past(p, m.buf.PrevWord(p)))
	case WordRight:
		return sel.WithHead(m.past(p, m.buf.NextWord(p)))
	case LineStart:
		indent := len(line) - len(trimLeftSpace(line))
		if p.Col != indent {
			return sel.WithHead(Pos{Line: p.Line, Col: indent})
		}
		return sel.WithHead(Pos{Line: p.Line})
	case LineEnd:
		return sel.WithHead(Pos{Line: p.Line, Col: len(line)})
	case Up, Down, PageUp, PageDown:
		return m.beside(m.vertical(motion), motion == Down || motion == PageDown)
	case DocStart:
		return sel.WithHead(Pos{})
	case DocEnd:
		return sel.WithHead(m.buf.End())
	}
	return sel
}

// vertical returns the selection with its Head moved up or down by rows. The
// caret keeps to the column it was in when it started moving up or down.
func (m *Model) vertical(motion Motion) Range {
	n := 1
	if motion == PageUp || motion == PageDown {
		n = m.page
		if n <= 0 {
			n = pageSize
		}
	}
	if motion == Up || motion == PageUp {
		n = -n
	}
	if m.rows != nil {
		if m.goal < 0 {
			m.goal = m.rows.Column(m.sel)
		}
		return m.rows.MoveRows(m.sel, n, m.goal)
	}
	if m.goal < 0 {
		m.goal = m.Column(m.sel.Head)
	}
	switch to := m.sel.Head.Line + n; {
	case to < 0:
		return m.sel.WithHead(Pos{})
	case to >= m.Len():
		return m.sel.WithHead(m.buf.End())
	default:
		return m.sel.WithHead(m.posBefore(to, m.goal))
	}
}

// beside returns r, a selection whose Head was moved up or down by rows, with
// the Head moved out of any chip it landed in. It goes to the chip's nearer end,
// unless that would leave the caret where it was or take it back. A chip wider
// than the text is drawn on several rows, and the caret would get stuck there.
func (m *Model) beside(r Range, down bool) Range {
	c := m.around(r.Head)
	if c == nil {
		return r
	}
	from, to := m.sel.Head, m.nearest(r.Head)
	switch {
	case down && !from.Before(to):
		to = c.To
	case !down && !to.Before(from):
		to = c.From
	}
	r.EndOfRow = r.Head.Before(to) // as in wholeRange
	r.Head = to
	return r
}

// posBefore returns the position on line at cell col. If a wide grapheme
// covers that cell, it returns the position before the grapheme.
func (m *Model) posBefore(line, col int) Pos {
	s := m.Line(line)
	x, i := 0, 0
	for i < len(s) {
		next := nextBoundary(s, i)
		x += cellWidth(s[i:next])
		if x > col {
			break
		}
		i = next
	}
	return Pos{Line: line, Col: i}
}

func trimLeftSpace(s string) string {
	for i, r := range s {
		if r != ' ' && r != '\t' {
			return s[i:]
		}
	}
	return ""
}
