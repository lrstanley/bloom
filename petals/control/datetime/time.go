// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"cmp"
	"fmt"
	"time"
)

// Time is a time of day, such as 14:30:00, without a date or a time zone. The
// zero Time is midnight. Two are the same time if they're ==.
type Time struct {
	Hour, Minute, Second int
}

// NewTime returns the time of day with the given parts. Parts out of their
// range carry over, as in [time.Date], and a time past midnight starts the next
// day over. 25:00 is therefore 01:00.
func NewTime(hour, minute, second int) Time {
	return TimeOf(time.Date(2000, time.January, 1, hour, minute, second, 0, time.UTC))
}

// TimeOf returns the time of day that t is in its own zone, without the
// fraction of its second.
func TimeOf(t time.Time) Time {
	h, m, s := t.Clock()
	return Time{Hour: h, Minute: m, Second: s}
}

// On returns the time t on the date d in loc. If loc's clocks skip t on that
// date, or show it twice, it's one of the two that [time.Date] says.
func (t Time) On(d Date, loc *time.Location) time.Time {
	return time.Date(d.Year, d.Month, d.Day, t.Hour, t.Minute, t.Second, 0, loc)
}

// Compare returns -1 if t is before u in the day, 1 if it's after it, and 0 if
// they're the same.
func (t Time) Compare(u Time) int {
	return cmp.Or(cmp.Compare(t.Hour, u.Hour), cmp.Compare(t.Minute, u.Minute), cmp.Compare(t.Second, u.Second))
}

// Before reports whether t is before u in the day.
func (t Time) Before(u Time) bool { return t.Compare(u) < 0 }

// After reports whether t is after u in the day.
func (t Time) After(u Time) bool { return t.Compare(u) > 0 }

// Format returns the time written as layout, as [time.Time.Format] does.
func (t Time) Format(layout string) string {
	return t.On(NewDate(2000, time.January, 1), time.UTC).Format(layout)
}

// String returns the time as 14:30:00.
func (t Time) String() string { return fmt.Sprintf("%02d:%02d:%02d", t.Hour, t.Minute, t.Second) }

// within reports whether t is from from to to, both included. If to is before
// from, that goes past midnight.
func (t Time) within(from, to Time) bool {
	if to.Before(from) {
		return !t.Before(from) || !t.After(to)
	}
	return !t.Before(from) && !t.After(to)
}

// clockLayout returns the layout of a time of day, on a 12-hour clock or
// a 24-hour one.
func clockLayout(hours12, seconds bool) string {
	switch {
	case hours12 && seconds:
		return "03:04:05 PM"
	case hours12:
		return "03:04 PM"
	case seconds:
		return time.TimeOnly
	}
	return "15:04"
}

// offsetOf returns how far t's zone is from UTC at t, such as "UTC+1",
// "UTC−3:30" or "UTC".
func offsetOf(t time.Time) string {
	_, sec := t.Zone()
	if sec == 0 {
		return "UTC"
	}
	sign := "+"
	if sec < 0 {
		sign, sec = "−", -sec
	}
	s := fmt.Sprintf("UTC%s%d", sign, sec/3600)
	if m := sec / 60 % 60; m > 0 {
		s += fmt.Sprintf(":%02d", m)
	}
	return s
}
