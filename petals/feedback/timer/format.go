// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"fmt"
	"strings"
	"time"
)

// Format is how a [Timer] writes its time. Use one of the package's, or make one:
//
//	minutes := timer.Format{
//		Every: time.Minute,
//		Text:  func(d time.Duration) string { return fmt.Sprintf("%d min", d/time.Minute) },
//	}
type Format struct {
	// Every is what the time is rounded to, such as a second. The time is rounded
	// down, or up for a countdown, before it's given to Text. Zero is for a
	// second.
	Every time.Duration
	// Width is the least width in cells of the time in an [Inline] timer with a
	// bar. A time that's shorter is moved to the right, so that the bar stays in
	// its place.
	Width int
	// Text writes the time, which is never less than zero. Nil writes it as
	// [Clock] does.
	Text func(d time.Duration) string
}

// Formats.
var (
	// Clock writes minutes and seconds, such as "04:12", and hours once there are
	// any, such as "1:04:12".
	Clock = Format{Every: time.Second, Width: 5, Text: clockText}
	// Tenths is a [Clock] with tenths of a second, such as "04:12.3".
	Tenths = Format{Every: time.Second / 10, Width: 7, Text: func(d time.Duration) string {
		return clockText(d) + fmt.Sprintf(".%d", d%time.Second/(time.Second/10))
	}}
	// Units writes the two largest units, such as "3d 04h", "2h 05m", "12m 08s"
	// or "42s".
	Units = Format{Every: time.Second, Width: 7, Text: unitsText}
)

func clockText(d time.Duration) string {
	h, m, s := d/time.Hour, d/time.Minute%60, d/time.Second%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func unitsText(d time.Duration) string {
	const day = 24 * time.Hour
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", d/time.Second)
	case d < time.Hour:
		return fmt.Sprintf("%dm %02ds", d/time.Minute, d/time.Second%60)
	case d < day:
		return fmt.Sprintf("%dh %02dm", d/time.Hour, d/time.Minute%60)
	}
	return fmt.Sprintf("%dd %02dh", d/day, d/time.Hour%24)
}

func (f *Format) every() time.Duration {
	if f.Every <= 0 {
		return time.Second
	}
	return f.Every
}

func (f *Format) text(d time.Duration) string {
	if f.Text == nil {
		return clockText(d)
	}
	return f.Text(d)
}

func (f *Format) floor(d time.Duration) time.Duration { return d.Truncate(f.every()) }

func (f *Format) ceil(d time.Duration) time.Duration {
	if down := f.floor(d); down < d {
		return down + f.every()
	}
	return d
}

// untilUp returns how long until the text of a time that goes up changes. If it's
// the same until the next minute, it's no sooner than that.
func (f *Format) untilUp(d time.Duration) time.Duration {
	at := f.floor(d)
	if last := at.Truncate(time.Minute) + time.Minute - f.every(); last > at && f.text(last) == f.text(at) {
		at = last
	}
	return at + f.every() - d
}

// untilDown is untilUp for a time that goes down.
func (f *Format) untilDown(d time.Duration) time.Duration {
	at := f.ceil(d)
	if last := at.Truncate(time.Minute); last < at && f.text(last) == f.text(at) {
		at = last
	}
	return d - (at - f.every())
}

// delta writes how much longer a lap took than another, such as "+4.2s" or
// "-1:02.4".
func (f *Format) delta(d time.Duration) string {
	sign := "+"
	if d < 0 {
		sign, d = "-", -d
	}
	switch {
	case d >= time.Minute:
		return sign + strings.TrimPrefix(f.text(d), "0")
	case f.every() < time.Second:
		return sign + fmt.Sprintf("%.1fs", d.Seconds())
	}
	return sign + fmt.Sprintf("%ds", d/time.Second)
}
