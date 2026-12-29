// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treetable

import (
	"cmp"
	"math"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/feedback"
	"charm.land/lipgloss/v2"
)

// New returns a table with columns cols, whose first column draws the tree.
// children returns the rows inside a row, or none (see
// [table.Model.Children]).
func New[T any](children func(row T) []T, cols ...table.Column[T]) *table.Model[T] {
	return table.New(cols...).Children(children)
}

// Number is a type that [Sum] and [Share] can add up.
type Number interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64
}

// Sum returns a column with a number for each row: the row's own, plus those
// of all the rows inside it. own returns a row's own number, without what's
// inside it, so it's usually 0 for a branch. format returns the text for a
// total. If it's nil, totals are drawn with [feedback.Number].
//
// The column is aligned right, sorts by the totals, and shows the total of the
// rows shown in the table's footer. It doesn't shrink as the table narrows,
// because a number that's cut reads as another one. Its methods change any of
// that.
//
// Totals are added up when the table's rows are set or read again, not when
// they're drawn. Each row must be a different value of T, as pointers are, and
// the table's children must return the same values each time.
func Sum[T comparable, N Number](title string, own func(row T) N, format func(total N) string) table.Column[T] {
	if format == nil {
		format = func(n N) string { return feedback.Number(float64(n)) }
	}
	t := &totals[T, N]{own: own}
	return table.NewColumn(title, func(row T) string { return format(t.of[row]) }).
		Prepare(t.add).
		Align(lipgloss.Right).
		Min(math.MaxInt).
		Sort(t.compare).
		Footer(func(rows []T) string { return format(t.shown(rows)) })
}

// shareWidth is the width of a [Share] column's bar at 100%, and shareMin what
// that can shrink to.
const shareWidth, shareMin = 10, 4

// Share returns a column with a bar for how much of its parent's total each
// row takes up. At the top level, it's how much of all the rows. Totals are
// those that [Sum] shows for the same own, and the rows and the table's children
// must be as they are for it.
//
// tone returns the bar's tone for a share from 0 to 1. If it's nil, bars are in
// [style.Primary]. A tone set with [table.Column.Tone] is used instead of
// either.
//
// The bar is 10 cells wide at 100%, unless [table.Column.Width] says otherwise,
// and shrinks to 4 as the table narrows. The column's value, which a filter matches, is the share as a percent, such as
// "45%". To show it in place of the bar, call [table.Column.Render] with nil.
func Share[T comparable, N Number](title string, own func(row T) N, tone func(share float64) style.Tone) table.Column[T] {
	t := &totals[T, N]{own: own}
	return table.NewColumn(title, func(row T) string { return percent(t.share(row)) }).
		Prepare(t.add).
		Width(shareWidth).
		Min(shareMin).
		Sort(t.compare).
		Render(func(c table.Cell[T]) bloom.Child {
			share := t.share(c.Row)
			in, ok := c.Tone()
			switch {
			case ok:
			case tone != nil:
				in = tone(share)
			default:
				in = style.Primary
			}
			return bloom.Text(bar(share, c.Width)).Style(c.ToneStyle(in)).NoWrap()
		})
}

// totals adds up a number over a tree of rows.
type totals[T comparable, N Number] struct {
	own func(row T) N
	// of is the total of each row, and whole that of all the rows.
	of    map[T]N
	whole N
	// parent is the row each row is inside. Rows at the top level have none.
	parent map[T]T
}

// add adds up rows and everything inside them. It's the column's
// [table.Column.Prepare].
func (t *totals[T, N]) add(rows []T, children func(T) []T) {
	t.of, t.parent, t.whole = make(map[T]N, max(len(rows), len(t.of))), make(map[T]T, len(t.parent)), 0
	var sum func(row T) N
	sum = func(row T) N {
		n := t.own(row)
		if children != nil {
			for _, kid := range children(row) {
				t.parent[kid] = row
				n += sum(kid)
			}
		}
		t.of[row] = n
		return n
	}
	for _, row := range rows {
		t.whole += sum(row)
	}
}

func (t *totals[T, N]) compare(a, b T) int { return cmp.Compare(t.of[a], t.of[b]) }

// share returns how much of its parent's total row takes up, from 0 to 1.
func (t *totals[T, N]) share(row T) float64 {
	all := t.whole
	if p, ok := t.parent[row]; ok {
		all = t.of[p]
	}
	if all == 0 {
		return 0
	}
	return min(max(float64(t.of[row])/float64(all), 0), 1)
}

// shown returns the total of rows, which are the rows a filter shows. A row
// inside another of them is already in that row's total.
func (t *totals[T, N]) shown(rows []T) N {
	if len(rows) == len(t.of) {
		return t.whole
	}
	in := make(map[T]bool, len(rows))
	for _, row := range rows {
		in[row] = true
	}
	var n N
	for _, row := range rows {
		p, ok := t.parent[row]
		for ok && !in[p] {
			p, ok = t.parent[p]
		}
		if !ok {
			n += t.of[row]
		}
	}
	return n
}

// percent formats share, from 0 to 1, as a percent. A share too small for a
// whole percent is "<1%", so that it doesn't read as nothing.
func percent(share float64) string {
	if share > 0 && share < 0.01 {
		return "<1%"
	}
	return strconv.Itoa(int(math.Round(share*100))) + "%"
}

// bar draws share, from 0 to 1, as a bar that is w cells wide at 1. Its end
// moves in eighths of a cell, and anything above 0 shows at least one.
func bar(share float64, w int) string {
	g := &feedback.BlockBar
	steps := len(g.Partial) + 1
	n := int(math.Round(share * float64(w*steps)))
	if share > 0 && w > 0 {
		n = max(n, 1)
	}
	out := strings.Repeat(g.Full, n/steps)
	if part := n % steps; part > 0 {
		out += g.Partial[part-1]
	}
	return out
}
