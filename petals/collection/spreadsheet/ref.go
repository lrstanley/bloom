// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"fmt"
	"strconv"
	"strings"
)

// maxCols and maxRows are how large a sheet can be. Most spreadsheets have the same limits.
const (
	maxCols = 1 << 14 // up to column XFD
	maxRows = 1 << 20
)

// Ref is where a cell is. Both of its numbers start from 0, so B3 is Ref{Col: 1, Row: 2}.
type Ref struct{ Col, Row int }

// ParseRef reads the name of a cell, such as "B3". It can be in lower case, and have the $
// signs of a formula.
func ParseRef(name string) (Ref, error) {
	r, n, ok := scanRef(name)
	if !ok || n != len(name) {
		return Ref{}, fmt.Errorf("spreadsheet: %q isn't a cell", name)
	}
	if !r.valid() {
		return Ref{}, fmt.Errorf("spreadsheet: %q is past the end of a sheet", name)
	}
	return r.Ref, nil
}

// At is [ParseRef] for a name in the source of a program. It panics if there's no such cell.
func At(name string) Ref {
	r, err := ParseRef(name)
	if err != nil {
		panic(err)
	}
	return r
}

// String returns the name of the cell, such as "B3".
func (r Ref) String() string { return ColumnName(r.Col) + strconv.Itoa(r.Row+1) }

func (r Ref) valid() bool { return r.Col >= 0 && r.Col < maxCols && r.Row >= 0 && r.Row < maxRows }

// add returns the cell that's some columns and rows away.
func (r Ref) add(cols, rows int) Ref { return Ref{r.Col + cols, r.Row + rows} }

// ColumnName returns the letters of a column, counted from 0: A, B, and after Z, AA.
func ColumnName(col int) string {
	var b [8]byte
	i := len(b)
	for n := col + 1; n > 0 && i > 0; n = (n - 1) / 26 {
		i--
		b[i] = byte('A' + (n-1)%26) //nolint:gosec // it's a letter
	}
	return string(b[i:])
}

// Range is a rectangle of cells. Both of its corners are in it.
type Range struct{ From, To Ref }

// ParseRange reads the name of a range, such as "B3:D5", or that of a single cell.
func ParseRange(name string) (Range, error) {
	from, to, both := strings.Cut(name, ":")
	a, err := ParseRef(from)
	if err != nil || !both {
		return Range{a, a}, err
	}
	b, err := ParseRef(to)
	return span(a, b), err
}

// span returns the range with two cells in opposite corners.
func span(a, b Ref) Range {
	return Range{
		From: Ref{min(a.Col, b.Col), min(a.Row, b.Row)},
		To:   Ref{max(a.Col, b.Col), max(a.Row, b.Row)},
	}
}

// String returns the name of the range, such as "B3:D5", or that of its only cell.
func (r Range) String() string {
	if r.From == r.To {
		return r.From.String()
	}
	return r.From.String() + ":" + r.To.String()
}

// Size returns how many columns and rows the range has.
func (r Range) Size() (cols, rows int) { return r.To.Col - r.From.Col + 1, r.To.Row - r.From.Row + 1 }

// Has reports whether a cell is in the range.
func (r Range) Has(c Ref) bool {
	return c.Col >= r.From.Col && c.Col <= r.To.Col && c.Row >= r.From.Row && c.Row <= r.To.Row
}

// formulaRef is a cell as it's written in a formula. What has a $ before it stays as it is when the
// formula is copied to another cell.
type formulaRef struct {
	Ref

	fixedCol, fixedRow bool
}

func (r formulaRef) String() string {
	var b strings.Builder
	if r.fixedCol {
		b.WriteByte('$')
	}
	b.WriteString(ColumnName(r.Col))
	if r.fixedRow {
		b.WriteByte('$')
	}
	b.WriteString(strconv.Itoa(r.Row + 1))
	return b.String()
}

// moved returns what r is in a copy of its formula.
func (r formulaRef) moved(cols, rows int) formulaRef {
	if !r.fixedCol {
		r.Col += cols
	}
	if !r.fixedRow {
		r.Row += rows
	}
	return r
}

// scanRef reads the cell that s starts with, and returns how many bytes it has. The cell can be
// outside of a sheet.
func scanRef(s string) (r formulaRef, n int, ok bool) {
	dollar := func() bool {
		if n < len(s) && s[n] == '$' {
			n++
			return true
		}
		return false
	}
	r.fixedCol = dollar()
	from := n
	for ; n < len(s) && n-from < 4 && isLetter(s[n]); n++ {
		r.Col = r.Col*26 + int(s[n]|0x20-'a') + 1
	}
	if n == from || n-from > 3 {
		return r, 0, false
	}
	r.fixedRow = dollar()
	from = n
	for ; n < len(s) && isDigit(s[n]); n++ {
		r.Row = min(r.Row*10+int(s[n]-'0'), maxRows+1)
	}
	if n == from || n < len(s) && (isLetter(s[n]) || s[n] == '_') {
		return r, 0, false
	}
	r.Col--
	r.Row--
	return r, n, true
}

func isLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
