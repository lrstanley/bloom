// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	t.Parallel()

	for s, want := range map[string]time.Duration{
		"1h30m":                  90 * time.Minute,
		"1h 30m":                 90 * time.Minute,
		"90m":                    90 * time.Minute,
		"1h30":                   90 * time.Minute,
		"1d 12":                  36 * time.Hour,
		"1m30":                   90 * time.Second,
		"90":                     90 * time.Second,
		"2d":                     48 * time.Hour,
		"1w":                     7 * 24 * time.Hour,
		"1.5h":                   90 * time.Minute,
		".5h":                    30 * time.Minute,
		"1,5m":                   0, // a comma goes between parts, so this is a number without a unit
		"2 Hours, 5 min":         125 * time.Minute,
		"  10 secs ":             10 * time.Second,
		"250µs":                  250 * time.Microsecond,
		"250us":                  250 * time.Microsecond,
		"-1h30m":                 -90 * time.Minute,
		"+5s":                    5 * time.Second,
		"0":                      0,
		"9223372036854775807ns":  math.MaxInt64,
		"-9223372036854775808ns": 0, // the number itself doesn't fit
	} {
		got, err := ParseDuration(s)
		if want == 0 && s != "0" {
			if err == nil {
				t.Errorf("%q: got %v, want an error", s, got)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("%q: got %v, %v, want %v", s, got, err, want)
		}
	}
	for _, s := range []string{"", " ", "-", "h", "2 hrs 5x", "1s30", "5 3m", "1..5h", ".h", "1h-5m", "1mo", "abc", "1h 30m!"} {
		if got, err := ParseDuration(s); !errors.Is(err, ErrDuration) {
			t.Errorf("%q: got %v, %v, want ErrDuration", s, got, err)
		}
	}
	for _, s := range []string{"99999999w", "106751d 24h", "99999999999999999999s", "106751.99999d"} {
		if got, err := ParseDuration(s); err == nil || errors.Is(err, ErrDuration) {
			t.Errorf("%q: got %v, %v, want that it's too long", s, got, err)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	t.Parallel()

	for want, d := range map[string]time.Duration{
		"0s":       0,
		"1h 30m":   90 * time.Minute,
		"1d 12h":   36 * time.Hour,
		"14d":      14 * day,
		"1s 500ms": 1500 * time.Millisecond,
		"-1h 30m":  -90 * time.Minute,
		"1h 1ns":   time.Hour + 1,
		"250µs":    250 * time.Microsecond,
	} {
		if got := FormatDuration(d); got != want {
			t.Errorf("%v: got %q, want %q", d, got, want)
		}
	}
	// Each is read back as itself.
	r := rand.New(rand.NewPCG(1, 2))
	ds := []time.Duration{math.MaxInt64, math.MinInt64, math.MinInt64 + 1}
	for range 2000 {
		ds = append(ds, time.Duration(r.Int64()>>r.IntN(63)), -time.Duration(r.Int64()>>r.IntN(63)))
	}
	for _, d := range ds {
		if got, err := ParseDuration(FormatDuration(d)); err != nil || got != d {
			t.Fatalf("%q was read as %v, %v, want %v", FormatDuration(d), got, err, d)
		}
	}
}

func TestInSeconds(t *testing.T) {
	t.Parallel()

	for want, d := range map[string]time.Duration{
		"": 59 * time.Second, "= 60 s": time.Minute, "= 5,400 s": 90 * time.Minute,
		"= 1,209,600 s": 14 * day, "= 61.5 s": 61500 * time.Millisecond, "= -3,600 s": -time.Hour,
	} {
		if got := inSeconds(d); got != want {
			t.Errorf("%v: got %q, want %q", d, got, want)
		}
	}
}

// FuzzParseDuration checks that ParseDuration reads all that the time package
// does, as the same duration.
func FuzzParseDuration(f *testing.F) {
	for _, s := range []string{"1h30m", "1.5h", "-3us", "100000h", "1h1h", "5"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got, err := ParseDuration(s)
		want, wantErr := time.ParseDuration(s)
		if wantErr != nil || want.Abs() > 1<<52 { // where a fraction is rounded differently
			return
		}
		if diff := got - want; err != nil || diff.Abs() > 1 {
			t.Errorf("%q: got %v, %v, want %v", s, got, err, want)
		}
	})
}

func TestTime(t *testing.T) {
	t.Parallel()

	if got := NewTime(25, 61, 0); got != (Time{Hour: 2, Minute: 1}) {
		t.Errorf("25:61 is %v", got)
	}
	berlin := time.FixedZone("Berlin", 3600)
	at := NewTime(14, 30, 5).On(nov(28), berlin)
	if want := time.Date(2026, 11, 28, 14, 30, 5, 0, berlin); !at.Equal(want) || TimeOf(at) != NewTime(14, 30, 5) {
		t.Errorf("got %v, want %v", at, want)
	}
	if s := NewTime(14, 30, 5).Format(time.Kitchen); s != "2:30PM" {
		t.Errorf("got %q", s)
	}
	nine, five, late := NewTime(9, 0, 0), NewTime(17, 0, 0), NewTime(22, 0, 0)
	for _, tt := range []struct {
		t, from, to Time
		want        bool
	}{
		{nine, nine, five, true},
		{five, nine, five, true},
		{late, nine, five, false},
		{late, late, nine, true},
		{Time{}, late, nine, true},
		{five, late, nine, false},
	} {
		if got := tt.t.within(tt.from, tt.to); got != tt.want {
			t.Errorf("%v within %v to %v: got %v", tt.t, tt.from, tt.to, got)
		}
	}
	for sec, want := range map[int]string{0: "UTC", 3600: "UTC+1", -12600: "UTC−3:30", 20700: "UTC+5:45"} {
		if got := offsetOf(at.In(time.FixedZone("", sec))); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
