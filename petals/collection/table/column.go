// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"cmp"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Column is a column of a table whose rows have type T. It defines both the
// header and the cells, so the two can't get out of step. Make one with
// [NewColumn] and configure it with its methods, each of which returns a
// changed copy.
type Column[T any] struct {
	title string
	value func(row T) string
	align lipgloss.Position

	width, min, max, grow, collapse int
	pinned                          bool

	compare  func(a, b T) int
	tone     func(row T) style.Tone
	render   func(c Cell[T]) bloom.Child
	footer   func(rows []T) string
	editable bool
	validate func(value string) error
	prepare  func(rows []T, children func(row T) []T)
}

// NewColumn returns a column titled title. Each of its cells shows what
// value returns for the cell's row. value must return plain text, without
// styles. The table's filter matches the same text.
func NewColumn[T any](title string, value func(row T) string) Column[T] {
	return Column[T]{title: title, value: value}
}

// Title returns the column's title.
func (c Column[T]) Title() string { return c.title }

// Align sets how values are aligned in their cells, and how the title is
// aligned in the header. It can be [lipgloss.Left], the default,
// [lipgloss.Center], or [lipgloss.Right], which suits numbers.
func (c Column[T]) Align(pos lipgloss.Position) Column[T] { c.align = pos; return c }

// Width fixes the column at n cells, padding not counted, instead of the
// width of its widest value. Dragging the column's edge and [Model.SetWidth]
// still change it.
func (c Column[T]) Width(n int) Column[T] { c.width = max(n, 0); return c }

// Min lets the column shrink to n cells, padding not counted, as the table
// narrows. Values that no longer fit are cut with "…".
//
// Without Min, the column shrinks no narrower than its title, or 3 cells if
// the title is shorter. A column fixed by [Column.Width] doesn't shrink
// without Min.
func (c Column[T]) Min(n int) Column[T] { c.min = max(n, 0); return c }

// Max caps the column's width at n cells, padding not counted.
func (c Column[T]) Max(n int) Column[T] { c.max = max(n, 0); return c }

// Grow sets the column's share of the room left over once every column has
// its width. The share is relative to the other columns' shares. The default
// is zero, which takes none.
func (c Column[T]) Grow(weight int) Column[T] { c.grow = max(weight, 0); return c }

// Collapse lets the column be left out when the table is too narrow. Columns
// are left out before any other column is cut, starting with the lowest
// priority. Between columns of the same priority, the last one goes first.
//
// Zero, the default, never leaves the column out. If the columns that can't
// be left out still don't fit, the table scrolls them sideways.
func (c Column[T]) Collapse(priority int) Column[T] { c.collapse = max(priority, 0); return c }

// Pin keeps the column in sight while the table scrolls sideways. Pinned
// columns go at the table's left edge, before the columns that aren't
// pinned.
func (c Column[T]) Pin() Column[T] { c.pinned = true; return c }

// Sort lets the table be sorted by the column, in the order compare gives.
// compare returns a negative number when a goes before b, a positive number
// when it goes after, and zero when they're equal. The user sorts by the
// column with a click on its title or the [KeyMap] Sort key.
func (c Column[T]) Sort(compare func(a, b T) int) Column[T] { c.compare = compare; return c }

// Sortable lets the table be sorted by the column's values, as text.
func (c Column[T]) Sortable() Column[T] {
	value := c.value
	return c.Sort(func(a, b T) int { return strings.Compare(value(a), value(b)) })
}

// Tone sets fn to return the tone of each row's cell, which sets the color
// of the cell's text. For example, a running service can be [style.Success]
// and one that's down [style.Danger]. [style.Neutral] draws the text muted.
func (c Column[T]) Tone(fn func(row T) style.Tone) Column[T] { c.tone = fn; return c }

// Render sets fn to draw the column's cells instead of the value's text, for
// example as a bar that shows how much of something is used. The column's
// value is still what the filter matches, what [Column.Sortable] sorts by,
// and what the column's width is measured from.
func (c Column[T]) Render(fn func(c Cell[T]) bloom.Child) Column[T] { c.render = fn; return c }

// Footer sets fn to return the column's text in the table's footer, for
// example a sum or an average. fn gets the rows the filter shows, in the
// order shown. With [Model.Children], those include the rows inside other
// rows, but not rows that show only for the matches inside them. The number
// of rows goes under the first column shown that has
// no footer.
func (c Column[T]) Footer(fn func(rows []T) string) Column[T] { c.footer = fn; return c }

// Editable lets the column's cells be edited in place. The [KeyMap] Edit
// key, or a double click on a cell, starts the edit. Enter commits what's
// typed and sends an [EditMsg], so the program can change the row. Esc
// restores the old value.
//
// validate checks what's typed before it's committed. Its error shows beside
// the cell, as the cell's tooltip. A nil validate accepts anything.
func (c Column[T]) Editable(validate func(value string) error) Column[T] {
	c.editable, c.validate = true, validate
	return c
}

// Prepare sets fn to run each time the table reads its rows, before it asks
// for any of the column's values. Use it for a column whose values depend on
// other rows, for example each row's share of the total.
//
// rows are the rows given to [Model.SetRows], and children is the function
// given to [Model.Children], or nil without one.
func (c Column[T]) Prepare(fn func(rows []T, children func(row T) []T)) Column[T] {
	c.prepare = fn
	return c
}

// Cell is a cell of a table as it's drawn. [Column.Render] receives one, and
// a program that draws the table itself gets one from [Row.Cell].
type Cell[T any] struct {
	// Row is the cell's row, and Key that row's key. Column is the index of the
	// cell's column in the columns given.
	Row    T
	Key    string
	Column int
	// Value is the column's value for the row. Matches is where the filter
	// matched it, as byte offsets into Value, for [collection.Highlight].
	Value   string
	Matches []int
	// Width is the cell's width, padding not counted, or 0 in a column that
	// isn't shown. With [Model.Children], the first column's cells don't count
	// the indent and the arrow.
	Width int
	// Cursor is set for every cell on the cursor's row. Current is set only for
	// the cell under a cell cursor. Focused is set while the table has focus,
	// Selected for a selected row, and Hovered while the pointer is over the
	// row.
	Cursor, Current, Focused, Selected, Hovered bool
	// Ink holds the styles for text drawn on the cell, already on the cell's
	// fill. When the program draws the table from [Model.Parts], Ink is empty,
	// and the program sets it before it calls [Cell.Content].
	Ink collection.RowText

	m    *Model[T]
	ent  entry
	fill lipgloss.Style // what the table draws the cell on
}

// trackFor returns the column's starting width, minimum and maximum, each
// with pad cells of padding on either side. natural is the width of its
// widest value. user is the width the user set, or 0 for none, and fixes all
// three. A maximum of 0 means there is none.
func (c *Column[T]) trackFor(natural, user, pad int, method ansi.Method) (basis, lo, hi int) {
	w := natural
	if c.width > 0 {
		w = c.width
	}
	if c.max > 0 {
		w = min(w, c.max)
	}
	if user > 0 {
		return user + 2*pad, user + 2*pad, user + 2*pad
	}
	lo = w
	switch {
	case c.min > 0:
		lo = min(c.min, w)
	case c.width == 0:
		lo = min(w, max(method.StringWidth(c.title), 3))
	}
	hi = 0
	if c.max > 0 {
		hi = c.max + 2*pad
	}
	if c.width > 0 {
		hi = cmp.Or(hi, w+2*pad)
		if c.grow > 0 {
			hi = 0
		}
	}
	return w + 2*pad, lo + 2*pad, hi
}
