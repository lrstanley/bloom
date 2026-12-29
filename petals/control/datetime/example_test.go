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
	tea "charm.land/bubbletea/v2"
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

// A time on a 12-hour clock, in a time zone that the user can switch.
func ExampleTimeField() {
	eastern := time.FixedZone("Eastern", -5*60*60)
	start := datetime.NewTimeField().Look(datetime.Boxed).Label("Start").
		Hours12(true).Zones(eastern, time.UTC).
		Day(datetime.NewDate(2026, time.November, 27)).
		SetTime(datetime.NewTime(14, 30, 0))

	fmt.Println(show(bloom.Render(26, 4, start)))
	fmt.Println(start.When().UTC().Format(time.DateTime))
	// Output:
	// ╭─ Start ────────────────╮
	// │ 02:30 PM            ▲▼ │
	// ╰────────────────────────╯
	// Eastern UTC−5 [z]
	// 2026-11-27 19:30:00
}

// A duration is typed as text, and read back.
func ExampleDurationField() {
	ttl := datetime.NewDurationField().Look(datetime.Boxed).Label("TTL").Max(24 * time.Hour)
	for _, k := range "90m" {
		ttl.HandleKey(tea.KeyPressMsg{Code: k, Text: string(k)}, nil)
	}

	fmt.Println(show(bloom.Render(26, 4, ttl)))
	d, ok := ttl.Value()
	fmt.Println(d, ok)
	// Output:
	// ╭─ TTL ──────────────────╮
	// │ 90m                    │
	// ╰────────────────────────╯
	// ✓ 1h 30m = 5,400 s
	// 1h30m0s true
}

// A list of times to pick from, with a preset of the program's own.
func ExamplePresets() {
	now := func() time.Time { return time.Date(2026, time.November, 27, 14, 30, 0, 0, time.UTC) }
	hour := datetime.Preset{Label: "on the hour", At: func(now time.Time) time.Time {
		return now.Truncate(time.Hour).Add(time.Hour)
	}}
	nine := datetime.NewTime(9, 0, 0)
	list := datetime.NewPresets(
		datetime.In(15*time.Minute), hour, datetime.Today(nine), datetime.Tomorrow(nine),
		datetime.Next(time.Monday, nine),
	).Zone(time.UTC).Clock(now)

	fmt.Println(show(bloom.Render(36, 5, list)))
	// Output:
	// ▎ in 15m           14:45 today
	//   on the hour      15:00 today
	//   today 09:00      already past
	//   tomorrow 09:00   09:00 Sat
	//   Monday 09:00     09:00 Mon
}

func ExampleParseDuration() {
	for _, s := range []string{"90m", "1h30m", "1.5 hours", "2d", "90"} {
		d, err := datetime.ParseDuration(s)
		fmt.Println(datetime.FormatDuration(d), err)
	}
	_, err := datetime.ParseDuration("2 hrs 5x")
	fmt.Println(err)
	// Output:
	// 1h 30m <nil>
	// 1h 30m <nil>
	// 1h 30m <nil>
	// 2d <nil>
	// 1m 30s <nil>
	// try 1h30m, 90m or 2d
}
