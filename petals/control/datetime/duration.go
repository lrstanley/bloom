// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/internal/decimal"
)

// day is how long a day is in a duration. A day on which the clocks change is
// longer or shorter, which a duration can't know.
const day = 24 * time.Hour

// ErrDuration is the error of text that isn't a duration. It says what is one.
var ErrDuration = errors.New("try 1h30m, 90m or 2d")

// units are the units of a duration, from the largest to the smallest, with
// what each can be written as. The first is what [FormatDuration] writes. It
// writes no weeks, as 14d is as clear as 2w.
var units = []struct {
	size  time.Duration
	names []string
}{
	{7 * day, []string{"w", "wk", "wks", "week", "weeks"}},
	{day, []string{"d", "day", "days"}},
	{time.Hour, []string{"h", "hr", "hrs", "hour", "hours"}},
	{time.Minute, []string{"m", "min", "mins", "minute", "minutes"}},
	{time.Second, []string{"s", "sec", "secs", "second", "seconds"}},
	{time.Millisecond, []string{"ms", "msec", "millisecond", "milliseconds"}},
	{time.Microsecond, []string{"µs", "μs", "us"}}, // the micro sign, and the Greek letter
	{time.Nanosecond, []string{"ns"}},
}

// unitOf returns the unit called name, or 0 if there's none.
func unitOf(name string) time.Duration {
	for _, u := range units {
		for _, n := range u.names {
			if strings.EqualFold(n, name) {
				return u.size
			}
		}
	}
	return 0
}

// unitUnder returns the next unit smaller than u, or 0 for seconds and smaller.
func unitUnder(u time.Duration) time.Duration {
	if u > time.Second {
		for _, v := range units {
			if v.size < u {
				return v.size
			}
		}
	}
	return 0
}

// amount is a number in the text of a duration, from start to end in bytes, and
// what it counts.
type amount struct {
	start, end int
	unit       time.Duration
}

// ParseDuration reads a duration. It reads all that [time.ParseDuration] does,
// and these too:
//
//	2d, 1w         days of 24 hours, and weeks
//	1h 30m         spaces and commas between the parts
//	1h30           a number without a unit after one with a unit: 30 minutes
//	2 hours 5 min  the units in full, in either case
//	90             a number on its own, which is seconds
//
// The error is [ErrDuration], or says that the duration is too long.
func ParseDuration(s string) (time.Duration, error) {
	d, _, err := readDuration(s, time.Second)
	return d, err
}

var errTooLong = errors.New("too long")

// readDuration is [ParseDuration], with a number on its own counting bare. It
// returns where the numbers are too.
func readDuration(s string, bare time.Duration) (d time.Duration, amounts []amount, err error) {
	at, negative := 0, false
	skip := func(in func(r rune) bool) string {
		from := at
		for at < len(s) {
			r, size := utf8.DecodeRuneInString(s[at:])
			if !in(r) {
				break
			}
			at += size
		}
		return s[from:at]
	}
	between := func(r rune) bool { return unicode.IsSpace(r) || r == ',' }

	skip(unicode.IsSpace)
	if at < len(s) && (s[at] == '-' || s[at] == '+') {
		negative = s[at] == '-'
		at++
		skip(unicode.IsSpace)
	}
	// The sum is kept below zero, where there's room for one more nanosecond, so
	// that the least duration can be read too.
	var sum time.Duration
	for at < len(s) {
		a := amount{start: at}
		num := skip(func(r rune) bool { return r >= '0' && r <= '9' || r == '.' })
		a.end = at
		skip(unicode.IsSpace)
		name := skip(unicode.IsLetter)
		switch {
		case name != "":
			a.unit = unitOf(name)
		case at < len(s): // two numbers in a row, or something that isn't one
		case len(amounts) == 0:
			a.unit = bare
		default:
			a.unit = unitUnder(amounts[len(amounts)-1].unit)
		}
		if a.unit == 0 {
			return 0, nil, ErrDuration
		}
		var n time.Duration
		if n, err = times(num, a.unit); err != nil {
			return 0, nil, err
		}
		if sum < math.MinInt64+n {
			return 0, nil, errTooLong
		}
		sum -= n
		amounts = append(amounts, a)
		skip(between)
	}
	switch {
	case len(amounts) == 0:
		return 0, nil, ErrDuration
	case negative:
		return sum, amounts, nil
	case sum == math.MinInt64:
		return 0, nil, errTooLong
	}
	return -sum, amounts, nil
}

// times returns the number num of unit. num has only digits and points.
func times(num string, unit time.Duration) (time.Duration, error) {
	whole, frac, _ := strings.Cut(num, ".")
	if whole+frac == "" || strings.Contains(frac, ".") {
		return 0, ErrDuration
	}
	var n int64
	if whole != "" {
		var err error
		if n, err = strconv.ParseInt(whole, 10, 64); err != nil || n > math.MaxInt64/int64(unit) {
			return 0, errTooLong
		}
	}
	d := time.Duration(n) * unit
	if frac != "" {
		f, _ := strconv.ParseFloat("0."+frac, 64)
		part := time.Duration(math.Round(f * float64(unit)))
		if d > math.MaxInt64-part {
			return 0, errTooLong
		}
		d += part
	}
	return d, nil
}

// FormatDuration writes d in as few parts as it takes, such as "1h 30m", "2d" or
// "1s 500ms". A day is 24 hours. [ParseDuration] reads it back as d.
func FormatDuration(d time.Duration) string {
	if d == 0 {
		return "0s"
	}
	var b strings.Builder
	left := uint64(d) //nolint:gosec // the sign is taken off next
	if d < 0 {
		b.WriteByte('-')
		left = -left
	}
	for _, u := range units[1:] {
		size := uint64(u.size) //nolint:gosec // it's positive
		if n := left / size; n > 0 {
			if b.Len() > 1 || b.Len() == 1 && d > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(strconv.FormatUint(n, 10))
			b.WriteString(u.names[0])
			left %= size
		}
	}
	return b.String()
}

// inSeconds returns how many seconds d is, such as "= 5,400 s". It's empty for
// less than a minute, which FormatDuration already writes in seconds.
func inSeconds(d time.Duration) string {
	if d > -time.Minute && d < time.Minute {
		return ""
	}
	return "= " + decimal.Group(strconv.FormatFloat(d.Seconds(), 'f', -1, 64), ",") + " s"
}
