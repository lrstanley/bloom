// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"strconv"
	"time"

	"bloomfx.dev/petals/control/datetime"
	"github.com/charmbracelet/x/ansi"
)

// Scale is how much time a cell of the chart is.
type Scale uint8

const (
	// Week has a cell for each day, and a label for each week.
	Week Scale = iota
	// Day has three cells for each day, each with its label.
	Day
	// Month has a cell for every three days, and a label for each month.
	Month
)

var scaleNames = [...]string{"week", "day", "month"}

// String returns the scale's name, such as "week".
func (s Scale) String() string {
	if int(s) < len(scaleNames) {
		return scaleNames[s]
	}
	return "scale(" + strconv.Itoa(int(s)) + ")"
}

// Scales returns every scale, from the one with the most detail to the one with the least.
func Scales() []Scale { return []Scale{Day, Week, Month} }

// ratio returns how many cells there are to how many days.
func (s Scale) ratio() (cells, days int) {
	switch s {
	case Day:
		return 3, 1
	case Month:
		return 1, 3
	case Week:
	}
	return 1, 1
}

// column returns the cell that a day starts at, counted from that of day 0. The ends of two
// bars that touch are at the same one, whatever the scale.
func (s Scale) column(day int) int {
	cells, days := s.ratio()
	return floorDiv(2*day*cells+days, 2*days)
}

// day returns the day that a cell is in the middle of.
func (s Scale) day(column int) int {
	cells, days := s.ratio()
	return floorDiv(column*days, cells)
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// dayOf returns the number of a date, and dateOf the date of a number. Day 0 is the first
// one of 1970.
func dayOf(d datetime.Date) int { return floorDiv(int(d.In(time.UTC).Unix()), 24*60*60) }

func dateOf(day int) datetime.Date { return datetime.NewDate(1970, time.January, 1+day) }

// tick is a label on the axis, at a column of the chart.
type tick struct {
	x     int
	day   int
	label string
}

// periods returns the labels of the upper line of the axis, for w cells from column off: the
// months, or with [Month], the years. The one that's under way at the left edge stays there as
// long as there's room before the next.
func (s Scale) periods(off, w int) []tick {
	months, layout := 1, "January"
	if s == Month {
		months, layout = 12, "2006"
	}
	first := dateOf(s.day(off))
	first.Day = 1
	if s == Month {
		first.Month = time.January
	}
	var out []tick
	for d := first; ; d = d.AddMonths(months) {
		day := dayOf(d)
		x := s.column(day) - off
		if x >= w {
			break
		}
		label := d.Format(layout)
		if s != Month && (len(out) == 0 || d.Month == time.January) {
			label = d.Format("January 2006")
		}
		if len(out) == 1 && out[0].x <= 0 {
			// The first label only has the room up to this one.
			if out[0].x = 0; ansi.StringWidth(out[0].label) >= x {
				out = out[:0]
				if s != Month {
					label = d.Format("January 2006")
				}
			}
		}
		out = append(out, tick{x: x, day: day, label: label})
	}
	if len(out) == 1 {
		out[0].x = max(out[0].x, 0)
	}
	return out
}

// ticks returns the labels of the lower line: the days, the first days of the weeks, or the
// months.
func (s Scale) ticks(off, w int, weekStart time.Weekday) []tick {
	var out []tick
	day := s.day(off)
	switch s {
	case Month:
		d := dateOf(day)
		d.Day = 1
		for ; ; d = d.AddMonths(1) {
			day = dayOf(d)
			x := s.column(day) - off
			if x >= w {
				return out
			}
			out = append(out, tick{x: x, day: day, label: d.Format("Jan")})
		}
	case Week:
		day -= int(dateOf(day).Weekday()-weekStart+7) % 7
	case Day:
	}
	step := 1
	if s == Week {
		step = 7
	}
	for ; ; day += step {
		x := s.column(day) - off
		if x >= w {
			return out
		}
		out = append(out, tick{x: x, day: day, label: strconv.Itoa(dateOf(day).Day)})
	}
}
