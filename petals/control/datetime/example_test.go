// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime_test

import (
	"fmt"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/control/datetime"
	"github.com/charmbracelet/x/ansi"
)

// show returns s without its styles, and without the spaces at the ends of
// its lines.
func show(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// A field with the range of dates picked. Enter or a click opens its calendar.
func Example() {
	stay := datetime.NewPicker(datetime.NewRangeCalendar().Months(2)).Label("Stay").
		SetRange(datetime.NewRange(
			datetime.NewDate(2026, time.November, 10),
			datetime.NewDate(2026, time.November, 24),
		))

	fmt.Println(show(bloom.Render(40, 1, stay)))
	fmt.Println(stay.Range().Nights(), "nights")
	// Output:
	// Stay  10 Nov 2026 → 24 Nov 2026       ▦
	// 14 nights
}

// A calendar with a dot at each day that has something on it. The line under it
// says what's on the cursor's day.
func ExampleCalendar_Events() {
	events := map[datetime.Date]string{
		datetime.NewDate(2026, time.November, 4):  "release",
		datetime.NewDate(2026, time.November, 19): "2 meetings",
	}
	cal := datetime.NewCalendar().WeekNumbers(true).
		Events(func(d datetime.Date) string { return events[d] }).
		MoveTo(datetime.NewDate(2026, time.November, 19))

	fmt.Println(show(bloom.Render(25, 9, cal)))
	// Output:
	//     ‹  November 2026   ›
	//     Mo Tu We Th Fr Sa Su
	// 44                     1
	// 45   2  3  4• 5  6  7  8
	// 46   9 10 11 12 13 14 15
	// 47  16 17 18[19]20 21 22
	// 48  23 24 25 26 27 28 29
	// 49  30
	//     2 meetings
}

// Public holidays can't be picked, and say why.
func ExampleCalendar_Disable() {
	holidays := map[datetime.Date]string{
		datetime.NewDate(2026, time.December, 25): "Christmas Day",
	}
	cal := datetime.NewCalendar().
		Disable(func(d datetime.Date) (string, bool) { why, ok := holidays[d]; return why, ok }).
		MoveTo(datetime.NewDate(2026, time.December, 25))

	fmt.Println(show(bloom.Render(22, 9, cal)))
	// Output:
	//  ‹  December 2026   ›
	//  Mo Tu We Th Fr Sa Su
	//      1  2  3  4  5  6
	//   7  8  9 10 11 12 13
	//  14 15 16 17 18 19 20
	//  21 22 23 24[25]26 27
	//  28 29 30 31
	//
	//  Christmas Day
}
