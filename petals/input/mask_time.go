// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"strconv"
	"strings"
	"time"
)

// DateMask returns the mask of a date such as 2026-11-28. It's the
// [TimeMask] of [time.DateOnly].
func DateMask() Mask { return TimeMask(time.DateOnly) }

// TimeMask returns the mask of a date or a time of day, written as a layout
// of the time package. The value can be read with [time.Parse] and the same
// layout. For example:
//
//	15:04               14:30
//	15:04:05            14:30:00
//	03:04 PM            02:30 PM
//	02/01/2006          28/11/2026
//	01/02/2006          11/28/2026
//	02 Jan 2006         28 Nov 2026
//	2006-01-02 15:04    2026-11-28 14:30
//	15:04 -07:00        14:30 +05:30
//
// A layout with Z07:00, such as [time.RFC3339], writes UTC as +00:00.
//
// The days follow the month and the year. AM and PM, the names of months and
// the sign of an offset are picked from a list, so typing "p" is enough for
// PM. Stepping an empty segment starts from the current time.
//
// Text pasted in another common form is rewritten to match, if it can be read
// in only one way: 2026-11-28, 28 Nov 2026, 14:30, 2:30 PM, or a date and
// time such as 2026-11-28T14:30:00Z. What the layout leaves out is dropped.
// The time isn't moved to another zone.
//
// TimeMask panics if the layout has a part it can't make a segment of: the
// day of the week or of the year, the name of a zone, fractions of a second,
// or a number padded with a space.
func TimeMask(layout string) Mask {
	m, has := timeSegments(layout)
	// Check the mask against the time package, which knows every part that
	// a layout can have. None of this time's parts look like their layout.
	ref := time.Date(2026, time.November, 28, 15, 42, 37, 123456789, time.FixedZone("XYZ", 5*3600+30*60+15)).Format(layout)
	if values, ok := m.read(ref); !ok || m.format(values) != ref {
		panic("input: a mask can't be made from the layout " + strconv.Quote(layout))
	}
	// UTC is written as +00:00, not Z.
	written := strings.Replace(layout, "Z07", "-07", 1)
	m.strict = true
	m.Parse = func(s string) ([]string, bool) {
		t, ok := parseTime(layout, has, s)
		if !ok {
			return nil, false
		}
		return m.read(t.Format(written))
	}
	return m
}

// timeParts is a set of the parts of a date and time.
type timeParts uint8

const (
	hasYear timeParts = 1 << iota
	hasMonth
	hasDay
	hasHour
	hasMinute
	hasSecond
	hasOffset
	hasHalf // AM or PM

	hasDate  = hasYear | hasMonth | hasDay
	hasClock = hasHour | hasMinute
)

// layoutParts are the parts of a layout that [TimeMask] knows. One that starts
// with another is before it.
var layoutParts = []struct {
	text string
	has  timeParts
}{
	{"January", hasMonth},
	{"Jan", hasMonth},
	{"2006", hasYear},
	{"-07:00", hasOffset},
	{"-0700", hasOffset},
	{"-07", hasOffset},
	{"Z07:00", hasOffset},
	{"Z0700", hasOffset},
	{"Z07", hasOffset},
	{"01", hasMonth},
	{"02", hasDay},
	{"03", hasHour},
	{"04", hasMinute},
	{"05", hasSecond},
	{"06", hasYear},
	{"15", hasHour},
	{"PM", hasHalf},
	{"pm", hasHalf},
	{"1", hasMonth},
	{"2", hasDay},
	{"3", hasHour},
	{"4", hasMinute},
	{"5", hasSecond},
}

// timeSegments returns the mask of a layout, and the parts it has.
func timeSegments(layout string) (m Mask, has timeParts) {
	now := time.Now()
	year, month := -1, -1 // their segments
	number := func(name, part, placeholder string, low, high, start int) Segment {
		return Segment{
			Name: name, Width: 2, MinWidth: len(part), Placeholder: placeholder,
			Low: low, High: high, Start: start, Wrap: true, Pad: true,
		}
	}
next:
	for layout != "" {
		for _, p := range layoutParts {
			rest, ok := strings.CutPrefix(layout, p.text)
			if !ok {
				continue
			}
			layout = rest
			has |= p.has
			var seg Segment
			switch p.text {
			case "2006":
				seg = Segment{Name: "year", Width: 4, Placeholder: "yyyy", Low: 1, High: 9999, Start: now.Year()}
				year = len(m.Segments)
			case "06":
				seg = number("year", p.text, "yy", 0, 99, now.Year()%100)
				year = len(m.Segments)
			case "January", "Jan":
				seg = Segment{Name: "month", Placeholder: "mmm", Choices: monthNames(p.text), Start: int(now.Month()) - 1, Wrap: true}
				month = len(m.Segments)
			case "01", "1":
				seg = number("month", p.text, "mm", 1, 12, int(now.Month()))
				month = len(m.Segments)
			case "02", "2":
				seg = number("day", p.text, "dd", 0, 0, now.Day())
				seg.Range = func(values []string) (low, high int) { return 1, lastDay(m.Segments, values, year, month) }
			case "15":
				seg = number("hour", p.text, "hh", 0, 23, now.Hour())
			case "03", "3":
				seg = number("hour", p.text, "hh", 1, 12, (now.Hour()+11)%12+1)
			case "04", "4":
				seg = number("minute", p.text, "mm", 0, 59, now.Minute())
			case "05", "5":
				seg = number("second", p.text, "ss", 0, 59, now.Second())
			case "PM":
				seg = Segment{Name: "half", Placeholder: "--", Choices: []string{"AM", "PM"}, Start: now.Hour() / 12, Wrap: true}
			case "pm":
				seg = Segment{Name: "half", Placeholder: "--", Choices: []string{"am", "pm"}, Start: now.Hour() / 12, Wrap: true}
			default: // an offset from UTC
				hours := number("offset hours", "07", "hh", 0, 14, 0)
				m.Segments = append(m.Segments, Segment{Name: "offset sign", Placeholder: "±", Choices: []string{"+", "-"}, Wrap: true})
				if len(p.text) == len("-07") {
					seg = hours
					break
				}
				if strings.Contains(p.text, ":") {
					hours.After = ":"
				}
				m.Segments = append(m.Segments, hours)
				seg = number("offset minutes", "00", "mm", 0, 59, 0)
			}
			m.Segments = append(m.Segments, seg)
			continue next
		}
		if n := len(m.Segments); n > 0 {
			m.Segments[n-1].After += layout[:1]
		} else {
			m.Prefix += layout[:1]
		}
		layout = layout[1:]
	}
	return m, has
}

// monthNames returns the names of the months, written as in layout.
func monthNames(layout string) []string {
	out := make([]string, 12)
	for i := range out {
		out[i] = time.Date(2000, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC).Format(layout)
	}
	return out
}

// lastDay returns the last day of the month in segment month of values, in
// the year in segment year. Either is -1 if there's no such segment. Until
// they're known, it's the last day they could have.
func lastDay(segs []Segment, values []string, year, month int) int {
	if month < 0 {
		return 31
	}
	n := segs[month].number(values[month])
	if len(segs[month].Choices) > 0 {
		n++
	}
	if n < 1 || n > 12 {
		return 31
	}
	y := 2000 // a leap year
	if year >= 0 && len(values[year]) == segs[year].Width {
		y, _ = strconv.Atoi(values[year])
		if segs[year].Width == 2 {
			y += 2000 // 69 to 99 are read as in the 1900s, which have the same leap years
		}
	}
	return time.Date(y, time.Month(n)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// timeForm is a form that a pasted date or time can have.
type timeForm struct {
	layout string
	has    timeParts
}

// dateForms, clockForms and zoneForms are the forms that [parseTime] knows,
// for each of its parts. None is read differently in different places, as
// 01/02/2006 is.
var (
	dateForms = []timeForm{
		{"", 0},
		{"2006-1-2", hasDate},
		{"20060102", hasDate},
		{"2006/1/2", hasDate},
		{"2 Jan 2006", hasDate},
		{"2 January 2006", hasDate},
		{"Jan 2, 2006", hasDate},
		{"January 2, 2006", hasDate},
	}
	clockForms = []timeForm{
		{"", 0},
		{"15:04:05", hasClock | hasSecond},
		{"15:04", hasClock},
		{"3:04:05 PM", hasClock | hasSecond | hasHalf},
		{"3:04:05PM", hasClock | hasSecond | hasHalf},
		{"3:04 PM", hasClock | hasHalf},
		{"3:04PM", hasClock | hasHalf},
	}
	zoneForms = []timeForm{
		{"", 0},
		{"Z07:00", hasOffset},
		{" Z07:00", hasOffset},
		{"Z0700", hasOffset},
		{" Z0700", hasOffset},
		{"Z07", hasOffset},
		{" Z0700 MST", hasOffset}, // as time.Time's String writes it
		{" MST", 0},               // which doesn't tell the offset
	}
)

// parseTime reads s as a date or a time that has every part in want. It
// accepts layout, and then the common forms.
func parseTime(layout string, want timeParts, s string) (time.Time, bool) {
	if len(s) > len(layout)+64 {
		return time.Time{}, false // a time.Parse of each form would copy a big paste
	}
	if t, err := time.Parse(layout, s); err == nil {
		return t, true
	}
	half := want&hasHalf != 0
	want &^= hasHalf
	s = strings.ToUpper(s) // the names of months are read in either case, but not PM
	for _, date := range dateForms {
		for _, clock := range clockForms {
			for _, zone := range zoneForms {
				has := date.has | clock.has | zone.has
				if want&^has != 0 || clock.has == 0 && zone.layout != "" {
					continue
				}
				for _, sep := range []string{" ", "T"} {
					if date.has == 0 || clock.has == 0 {
						sep = ""
					}
					t, err := time.Parse(date.layout+sep+clock.layout+zone.layout, s)
					if err != nil {
						continue
					}
					// On its own, 2:30 could be either half of the day.
					if half && date.has == 0 && has&hasHalf == 0 && t.Hour() >= 1 && t.Hour() <= 12 {
						return time.Time{}, false
					}
					return t, true
				}
			}
		}
	}
	return time.Time{}, false
}

// DurationMask returns the mask of a duration of up to 999 hours, such as
// 1h30m00s. Any part can be left out. The value can be read with
// [time.ParseDuration].
//
// Text pasted in another form that ParseDuration reads, such as "90m", is
// rewritten to match, without fractions of a second. A plain number is taken
// as seconds.
func DurationMask() Mask {
	return Mask{
		Segments: []Segment{
			{Name: "hours", Width: 3, MinWidth: 1, After: "h", Default: "0", High: 999},
			{Name: "minutes", Width: 2, After: "m", Default: "00", High: 59, Wrap: true, Pad: true},
			{Name: "seconds", Width: 2, After: "s", Default: "00", High: 59, Wrap: true, Pad: true},
		},
		Parse: parseDuration,
	}
}

func parseDuration(s string) ([]string, bool) {
	s = strings.Join(strings.Fields(s), "")
	if _, err := strconv.ParseUint(s, 10, 64); err == nil {
		s += "s"
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return nil, false
	}
	n := int64(d / time.Second)
	return []string{
		strconv.FormatInt(n/3600, 10), strconv.FormatInt(n/60%60, 10), strconv.FormatInt(n%60, 10),
	}, true
}
