// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package heatmap

import (
	"image"
	"math"
	"strings"
	"time"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/petals/control/datetime"
	"github.com/charmbracelet/x/ansi"
)

// Data is what a [Model] shows: a [Matrix] or [Days].
type Data interface {
	// size returns how many columns and rows there are.
	size() image.Point
	// at returns the value of a cell. It reports false if there's no such cell.
	at(c image.Point) (v float64, ok bool)
	// cell returns what a program is told about a cell that's there.
	cell(c image.Point) Cell
	// row returns the label of a row, and column that of a column. With first, nothing
	// is before the column. Either can be "".
	row(i int) string
	column(i int, first bool) string
	// heads reports whether the label of column i is that of c too.
	heads(i int, c image.Point) bool
	// sparse reports whether each label of a column is needed, rather than one now and
	// then to count from.
	sparse() bool

	// near returns the cell nearest to c.
	near(c image.Point) image.Point
	// step returns the cell that's by from c, or c if there's none.
	step(c, by image.Point) image.Point
	// page returns the cell a page before c or after it, by the sign of n, for a page
	// of n rows.
	page(c image.Point, n int) image.Point

	scale() Scale
}

// Cell is a cell of a heatmap.
type Cell struct {
	// Row and Column are where it is, from 0.
	Row, Column int
	// Value is its value. It's not a number if there is none.
	Value float64
	// Date is the day it's for, in a heatmap of [Days].
	Date datetime.Date
	// Label names it, such as "Wed, Oct 8" or "api · 06".
	Label string
}

// Row is a row of a [Matrix].
type Row struct {
	Label string
	// Values has the value of each column. One that's not a number (see [math.NaN]), or
	// that's missing at the end, leaves its cell empty.
	Values []float64
}

// Matrix is a table of values. Make one with [NewMatrix].
type Matrix struct {
	rows    []Row
	columns []string
	width   int
}

// NewMatrix returns a table with rows, from top to bottom.
//
// It doesn't copy the values. To change them later, give the heatmap the matrix again
// with [Model.SetData], which works out the colors for them.
func NewMatrix(rows ...Row) *Matrix {
	m := &Matrix{rows: make([]Row, len(rows))}
	for i, r := range rows {
		m.rows[i] = Row{Label: clean(r.Label), Values: r.Values}
		m.width = max(m.width, len(r.Values))
	}
	return m
}

// Columns sets the labels of the columns, from left to right. If there's no room for all
// of them, every second one shows, or every third, and so on. To choose which show, leave
// the others empty.
func (m *Matrix) Columns(labels ...string) *Matrix {
	m.columns = make([]string, len(labels))
	for i, l := range labels {
		m.columns[i] = clean(l)
	}
	return m
}

// clean returns s as plain text on one line.
func clean(s string) string {
	return strings.Join(strings.Fields(ansi.Strip(canvas.Sanitize(s))), " ")
}

func (m *Matrix) size() image.Point { return image.Pt(m.width, len(m.rows)) }

func (m *Matrix) at(c image.Point) (v float64, ok bool) {
	if !c.In(image.Rectangle{Max: m.size()}) {
		return 0, false
	}
	if in := m.rows[c.Y].Values; c.X < len(in) {
		return in[c.X], true
	}
	return math.NaN(), true
}

func (m *Matrix) cell(c image.Point) Cell {
	v, _ := m.at(c)
	out := Cell{Row: c.Y, Column: c.X, Value: v, Label: m.row(c.Y)}
	if name := m.column(c.X, false); name != "" {
		if out.Label != "" {
			out.Label += " · "
		}
		out.Label += name
	}
	return out
}

func (m *Matrix) row(i int) string { return m.rows[i].Label }

func (m *Matrix) column(i int, _ bool) string {
	if i < len(m.columns) {
		return m.columns[i]
	}
	return ""
}

func (*Matrix) heads(i int, c image.Point) bool { return i == c.X }
func (*Matrix) sparse() bool                    { return false }

func (m *Matrix) near(c image.Point) image.Point {
	return image.Pt(max(min(c.X, m.width-1), 0), max(min(c.Y, len(m.rows)-1), 0))
}

func (m *Matrix) step(c, by image.Point) image.Point { return m.near(c.Add(by)) }
func (m *Matrix) page(c image.Point, n int) image.Point {
	return m.near(c.Add(image.Pt(0, n)))
}
func (*Matrix) scale() Scale { return Continuous() }

// weekdays is how many rows a calendar has.
const weekdays = 7

// Days is a calendar with a column for each week, and a row for each day of the week.
// Make one with [NewDays].
type Days struct {
	from      datetime.Date
	first     time.Weekday // that of from
	values    []float64
	weekStart time.Weekday
}

// NewDays returns a calendar of the days in r, both ends included. It asks value once for
// each day, now. For a day without a value, return one that's not a number (see
// [math.NaN]).
//
// For a year up to today, with a count of each day in a map:
//
//	today := datetime.DateOf(time.Now())
//	year := datetime.Range{From: today.AddMonths(-12), To: today}
//	heatmap.NewDays(year, func(d datetime.Date) float64 { return commits[d] })
func NewDays(r datetime.Range, value func(d datetime.Date) float64) *Days {
	out := &Days{from: r.From, first: r.From.Weekday(), weekStart: time.Monday}
	out.values = make([]float64, max(r.Days(), 0))
	for i := range out.values {
		out.values[i] = value(r.From.AddDays(i))
	}
	return out
}

// WeekStart sets the day that weeks start on, which is the top row. The default is
// Monday. Set it before a heatmap has the calendar.
func (d *Days) WeekStart(day time.Weekday) *Days { d.weekStart = day; return d }

// lead returns how many days of the first week are before the first day.
func (d *Days) lead() int { return int(d.first-d.weekStart+weekdays) % weekdays }

// index returns which day a cell is, which may not be there.
func (d *Days) index(c image.Point) int { return c.X*weekdays + c.Y - d.lead() }

// place returns the cell of day i, or of the nearest one that's there.
func (d *Days) place(i int) image.Point {
	i = max(min(i, len(d.values)-1), 0) + d.lead()
	return image.Pt(i/weekdays, i%weekdays)
}

func (d *Days) date(c image.Point) datetime.Date { return d.from.AddDays(d.index(c)) }

func (d *Days) size() image.Point {
	if len(d.values) == 0 {
		return image.Point{}
	}
	return image.Pt(d.place(len(d.values)-1).X+1, weekdays)
}

func (d *Days) at(c image.Point) (v float64, ok bool) {
	i := d.index(c)
	if c.Y < 0 || c.Y >= weekdays || i < 0 || i >= len(d.values) {
		return 0, false
	}
	return d.values[i], true
}

// long reports whether a day and a month come more than once, and need their year.
func (d *Days) long() bool { return len(d.values) > 366 }

func (d *Days) cell(c image.Point) Cell {
	v, _ := d.at(c)
	date, layout := d.date(c), "Mon, Jan 2"
	if d.long() {
		layout = "Mon, Jan 2, 2006"
	}
	return Cell{Row: c.Y, Column: c.X, Value: v, Date: date, Label: date.Format(layout)}
}

// row labels every other day, since the ones between can be told from those.
func (d *Days) row(i int) string {
	day := (d.weekStart + time.Weekday(i)) % weekdays
	if day == time.Monday || day == time.Wednesday || day == time.Friday {
		return day.String()[:3]
	}
	return ""
}

// month returns the last day of a week, whose month is that of the week.
func (d *Days) month(week int) datetime.Date {
	return d.from.AddDays(min(d.index(image.Pt(week, weekdays-1)), len(d.values)-1))
}

func (d *Days) column(i int, first bool) string {
	m := d.month(i)
	if !first && i > 0 && d.month(i-1).Month == m.Month {
		return ""
	}
	if d.long() && m.Month == time.January {
		return m.Format("2006")
	}
	return m.Format("Jan")
}

func (d *Days) heads(i int, c image.Point) bool {
	a, b := d.month(i), d.date(c)
	return a.Month == b.Month && a.Year == b.Year
}

func (*Days) sparse() bool { return true }

func (d *Days) near(c image.Point) image.Point {
	c.Y = max(min(c.Y, weekdays-1), 0) // or it would be in another week
	return d.place(d.index(c))
}

// step goes from the end of a week to the start of the next.
func (d *Days) step(c, by image.Point) image.Point {
	if i := d.index(c) + by.X*weekdays + by.Y; i >= 0 && i < len(d.values) {
		return d.place(i)
	}
	return c
}

// page goes to the month before or after.
func (d *Days) page(c image.Point, n int) image.Point {
	by := 1
	if n < 0 {
		by = -1
	}
	return d.place(d.date(c).AddMonths(by).Sub(d.from))
}

func (*Days) scale() Scale { return Quantiles(5) }
