// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"cmp"
	"fmt"
	"time"
)

// Date is a day in the calendar, without a time or a time zone. The zero Date
// is no day at all. Dates can be compared with ==, and can be the keys of
// a map.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// NewDate returns the date of a year, month and day. Like [time.Date], it
// takes values outside their usual ranges, so October 32 is November 1.
func NewDate(year int, month time.Month, day int) Date {
	return DateOf(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

// DateOf returns the date of t, in t's time zone.
func DateOf(t time.Time) Date {
	y, m, d := t.Date()
	return Date{Year: y, Month: m, Day: d}
}

// IsZero reports whether d is the zero Date.
func (d Date) IsZero() bool { return d == Date{} }

// In returns the time at which d starts in loc. Where the clocks change at
// midnight, that can be an hour off, as [time.Date] describes.
func (d Date) In(loc *time.Location) time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, loc)
}

// AddDays returns the date n days after d, or before it if n is negative.
func (d Date) AddDays(n int) Date { return NewDate(d.Year, d.Month, d.Day+n) }

// AddMonths returns the date n months after d, or before it if n is negative.
// If that month has no such day, it returns the month's last one. A month
// after January 31 is therefore the end of February.
func (d Date) AddMonths(n int) Date {
	first := NewDate(d.Year, d.Month+time.Month(n), 1)
	first.Day = min(d.Day, first.monthDays())
	return first
}

// Sub returns how many days d is after e. It's negative if d is before e.
func (d Date) Sub(e Date) int { return int(d.In(time.UTC).Sub(e.In(time.UTC)) / (24 * time.Hour)) }

// Compare returns -1 if d is before e, 1 if it's after e, and 0 if they are
// the same.
func (d Date) Compare(e Date) int {
	return cmp.Or(cmp.Compare(d.Year, e.Year), cmp.Compare(d.Month, e.Month), cmp.Compare(d.Day, e.Day))
}

// Before reports whether d is before e.
func (d Date) Before(e Date) bool { return d.Compare(e) < 0 }

// After reports whether d is after e.
func (d Date) After(e Date) bool { return d.Compare(e) > 0 }

// Weekday returns d's day of the week.
func (d Date) Weekday() time.Weekday { return d.In(time.UTC).Weekday() }

// Format returns d in a layout of [time.Time.Format], such as "2 Jan 2006".
func (d Date) Format(layout string) string { return d.In(time.UTC).Format(layout) }

// String returns d as in ISO 8601, for example "2026-11-10".
func (d Date) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day) }

// first returns the first day of d's month.
func (d Date) first() Date { d.Day = 1; return d }

// last returns the last day of d's month.
func (d Date) last() Date { d.Day = d.monthDays(); return d }

// monthDays returns how many days d's month has.
func (d Date) monthDays() int { return NewDate(d.Year, d.Month+1, 0).Day }

// monthsSince returns how many months d's month is after e's.
func (d Date) monthsSince(e Date) int { return (d.Year-e.Year)*12 + int(d.Month-e.Month) }

// Range is the days from one date to another, both included. The zero Range
// has no days.
type Range struct {
	From, To Date
}

// NewRange returns the range between a and b, whichever is first.
func NewRange(a, b Date) Range {
	if b.Before(a) {
		a, b = b, a
	}
	return Range{From: a, To: b}
}

// IsZero reports whether r is the zero Range.
func (r Range) IsZero() bool { return r == Range{} }

// Contains reports whether d is in r.
func (r Range) Contains(d Date) bool { return !r.IsZero() && !d.Before(r.From) && !d.After(r.To) }

// Days returns how many days are in r, with both ends counted.
func (r Range) Days() int {
	if r.IsZero() {
		return 0
	}
	return r.To.Sub(r.From) + 1
}

// Nights returns how many nights are between the ends of r, for example of
// a stay in a hotel.
func (r Range) Nights() int { return max(r.Days()-1, 0) }
