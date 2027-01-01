// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func labels(ts []Tick) string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Label)
	}
	return strings.Join(out, " ")
}

func at(s string) float64 {
	t, err := time.Parse(time.DateTime, s)
	if err != nil {
		panic(err)
	}
	return Unix(t)
}

func TestTicks(t *testing.T) {
	t.Parallel()
	utc := Time().In(time.UTC)
	for _, tt := range []struct {
		name   string
		s      Scale
		lo, hi float64
		n      int
		want   string
	}{
		{"numbers", Linear(), 0, 100, 5, "0 50 100"},
		{"more numbers", Linear(), 0, 100, 6, "0 20 40 60 80 100"},
		{"decimals", Linear(), 0, 0.5, 6, "0 0.1 0.2 0.3 0.4 0.5"},
		{"around zero", Linear(), -1, 1, 5, "-1 -0.5 0 0.5 1"},
		{"thousands", Linear(), 0, 20_000, 5, "0 5k 10k 15k 20k"},
		{"far from zero", Linear(), 1_000_000, 1_000_004, 5, "1000000 1000001 1000002 1000003 1000004"},
		{"millions", Linear(), 1_200_000, 1_400_000, 5, "1.2M 1.25M 1.3M 1.35M 1.4M"},
		{"one", Linear(), 3, 17, 1, "10"},
		{"log", Log(), 1, 10_000, 5, "1 10 100 1k 10k"},
		{"log with room", Log(), 1, 100, 9, "1 2 5 10 20 50 100"},
		{"log with little room", Log(), 1, 1e8, 3, "1 1k 1M"},
		{"log below one", Log(), 0.001, 1, 4, "0.001 0.01 0.1 1"},
		{"log of less than a decade", Log(), 20, 60, 5, "20 30 40 50 60"},
		{"log of more than a decade", Log(), 1200, 70_000, 6, "2k 5k 10k 20k 50k"},
		{"durations", Duration(), 0, 120, 5, "0s 30s 1m 1m30s 2m"},
		{"short durations", Duration(), 0, 0.02, 5, "0s 5ms 10ms 15ms 20ms"},
		{"close durations", Duration(), 1.2203, 1.2213, 6, "1.2204s 1.2206s 1.2208s 1.221s 1.2212s"},
		{"days", Duration(), 0, 4 * day, 5, "0s 1d 2d 3d 4d"},
		{"minutes", utc, at("2026-03-09 10:07:00"), at("2026-03-09 11:03:00"), 4, "10:15 10:30 10:45 11:00"},
		{"seconds", utc, at("2026-03-09 10:07:00"), at("2026-03-09 10:07:20"), 5, "10:07:00 10:07:05 10:07:10 10:07:15 10:07:20"},
		{"over midnight", utc, at("2026-03-09 20:00:00"), at("2026-03-10 04:00:00"), 5, "20:00 22:00 Mar 10 02:00 04:00"},
		{"days of a month", utc, at("2026-02-27 12:00:00"), at("2026-03-02 12:00:00"), 4, "Feb 28 Mar 1 Mar 2"},
		{"months", utc, at("2025-11-20 00:00:00"), at("2026-03-02 00:00:00"), 5, "Dec 2026 Feb Mar"},
		{"years", utc, at("1990-06-01 00:00:00"), at("2030-06-01 00:00:00"), 5, "2000 2010 2020 2030"},
	} {
		s := tt.s.Range(tt.lo, tt.hi)
		got := s.Ticks(tt.n)
		if labels(got) != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, labels(got), tt.want)
		}
	}
	if got := Linear().Fit(Extent{}).Ticks(5); got != nil {
		t.Errorf("ticks without data: %v", got)
	}
	name := Linear().Range(0, 2).Format(func(v float64) string { return string(rune('a' + int(v))) })
	if got := labels(name.Ticks(3)); got != "a b c" {
		t.Errorf("format: got %s", got)
	}
}

// TestTicksHold checks what is true of all ticks: they are in order, on the
// scale, and no more than asked for, on scales of every size.
func TestTicksHold(t *testing.T) {
	t.Parallel()
	for name, scale := range map[string]Scale{"linear": Linear(), "log": Log(), "duration": Duration(), "time": Time().In(time.UTC)} {
		for _, from := range []float64{-1e300, -5e9, -1, 0, 1e-300, 0.3, 1, 1.7e9, 1e300} {
			for _, size := range []float64{0, 1e-9, 1e-3, 0.7, 13, 3600, 1e6, 3e9, 1e299, math.MaxFloat64} {
				s := scale.Range(from, from+size)
				lo, hi := s.Domain()
				for _, n := range []int{0, 1, 2, 3, 7, 50} {
					ts := s.Ticks(n)
					if len(ts) > n {
						t.Errorf("%s %g to %g: %d ticks for %d", name, lo, hi, len(ts), n)
					}
					if !slices.IsSortedFunc(ts, func(a, b Tick) int {
						if a.Value < b.Value {
							return -1
						}
						return 1
					}) {
						t.Errorf("%s %g to %g: ticks out of order: %v", name, lo, hi, ts)
					}
					for _, tick := range ts {
						if at := s.At(tick.Value); at < -1e-6 || at > 1+1e-6 || math.IsNaN(at) {
							t.Errorf("%s %g to %g: tick %g is at %g", name, lo, hi, tick.Value, at)
						}
						if tick.Label == "" {
							t.Errorf("%s %g to %g: tick %g has no label", name, lo, hi, tick.Value)
						}
					}
				}
				if nlo, nhi := s.Nice(5).Domain(); nlo > lo+(hi-lo)*1e-6 || nhi < hi-(hi-lo)*1e-6 {
					t.Errorf("%s %g to %g: Nice leaves out some: %g to %g", name, lo, hi, nlo, nhi)
				}
			}
		}
	}
}

// TestTicksSummerTime checks that clocks that change leave ticks at round
// times, and don't give one twice.
func TestTicksSummerTime(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	from := func(m time.Month, d, h int) float64 { return Unix(time.Date(2026, m, d, h, 0, 0, 0, loc)) }
	for _, tt := range []struct {
		name   string
		lo, hi float64
		n      int
		want   string
	}{
		{"skipped hour", from(3, 8, 0), from(3, 8, 5), 6, "Mar 8 01:00 03:00 04:00 05:00"},
		{"hour that comes twice", from(11, 1, 0), from(11, 1, 3), 6, "Nov 1 01:00 01:00 02:00 03:00"},
		{"by six hours", from(3, 7, 12), from(3, 9, 0), 7, "12:00 18:00 Mar 8 06:00 12:00 18:00 Mar 9"},
		{"by days", from(3, 6, 0), from(3, 10, 0), 5, "Mar 6 Mar 7 Mar 8 Mar 9 Mar 10"},
	} {
		if got := labels(Time().In(loc).Range(tt.lo, tt.hi).Ticks(tt.n)); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
}

// TestTicksMidnightSkipped has a day that starts at 1:00.
func TestTicksMidnightSkipped(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/Havana")
	if err != nil {
		t.Skip(err)
	}
	from := time.Date(2026, time.March, 6, 0, 0, 0, 0, loc)
	got := labels(Time().In(loc).Range(Unix(from), Unix(from.AddDate(0, 0, 4))).Ticks(6))
	if want := "Mar 6 Mar 7 Mar 8 Mar 9 Mar 10"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestNice(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		s                Scale
		lo, hi, lo2, hi2 float64
	}{
		{Linear(), 3, 97, 0, 100},
		{Linear(), 0, 100, 0, 100},
		{Linear(), -0.3, 0.42, -0.5, 0.5},
		{Log(), 3, 97, 1, 100},
		{Duration(), 0, 100, 0, 120},
	} {
		if lo, hi := tt.s.Range(tt.lo, tt.hi).Nice(5).Domain(); lo != tt.lo2 || math.Abs(hi-tt.hi2) > 1e-9 {
			t.Errorf("%g to %g: got %g to %g", tt.lo, tt.hi, lo, hi)
		}
	}
}

// Zero is a tick between the ends, so two of them are never enough.
func TestNiceAcrossZero(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ lo, hi, lo2, hi2 float64 }{
		{-5, 5, -5, 5},
		{-3, 4, -5, 5},
		{-1, 30, -50, 50},
		{-5, 0, -5, 0},
	} {
		for _, n := range []int{2, 3} {
			if lo, hi := Linear().Range(tt.lo, tt.hi).Nice(n).Domain(); lo != tt.lo2 || hi != tt.hi2 {
				t.Errorf("%g to %g with %d: got %g to %g", tt.lo, tt.hi, n, lo, hi)
			}
		}
	}
}

func TestScales(t *testing.T) {
	t.Parallel()
	for name, s := range map[string]Scale{
		"linear": Linear().Range(-4, 12), "log": Log().Range(0.1, 1e4), "backward": Linear().Range(5, 1),
	} {
		for _, at := range []float64{0, 0.25, 1, 1.5} {
			if got := s.At(s.Value(at)); math.Abs(got-at) > 1e-9 {
				t.Errorf("%s: %g comes back as %g", name, at, got)
			}
		}
	}
	if got := Log().Range(1, 10).At(0); !math.IsNaN(got) {
		t.Errorf("zero is at %g on a log scale", got)
	}

	e := Log().Extent()
	e.Add(-1, 0, math.NaN(), math.Inf(1), 5, 50)
	if lo, hi, ok := e.Range(); lo != 5 || hi != 50 || !ok {
		t.Errorf("extent: got %g to %g, %v", lo, hi, ok)
	}
	e = Linear().Extent()
	e.Add(5, 50)
	if lo, hi := Linear().Include(0).Fit(e).Domain(); lo != 0 || hi != 50 {
		t.Errorf("include: got %g to %g", lo, hi)
	}
	if lo, hi := Linear().Range(1, 2).Fit(e).Domain(); lo != 1 || hi != 2 {
		t.Errorf("a fixed range changed to %g to %g", lo, hi)
	}
	// All of the data is at one value.
	one := Linear().Extent()
	one.Add(20)
	if lo, hi := Linear().Fit(one).Domain(); lo >= 20 || hi <= 20 {
		t.Errorf("one value: got %g to %g", lo, hi)
	}
}

func TestText(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		s    Scale
		v    float64
		want string
	}{
		{Linear().Range(0, 1000), 324.4, "324"},
		{Linear().Range(0, 1), 0.12345, "0.123"},
		{Linear().Range(0, 1), math.NaN(), "–"},
		{Linear().Range(0, 1e6), 1_234_567, "1.235M"},
		{Linear().Range(-1, 1), -0.00001, "0"},
		{Log().Range(1e-3, 1e3), 0.00123, "0.00123"},
		{Duration(), 0.0000004, "400ns"},
		{Duration(), 0.25, "250ms"},
		{Duration(), 0.9999, "1s"},
		{Duration(), 59.99, "1m"},
		{Duration(), 90, "1m30s"},
		{Duration(), 3599.8, "1h"},
		{Duration(), -5400, "-1h30m"},
		{Duration(), 2.5 * day, "2d12h"},
		{Time().In(time.UTC).Range(at("2026-03-09 10:00:00"), at("2026-03-09 11:00:00")), at("2026-03-09 10:07:30"), "10:07:30"},
		{Time().In(time.UTC).Range(at("2026-03-01 00:00:00"), at("2026-03-09 11:00:00")), at("2026-03-09 10:07:30"), "Mar 9 10:07"},
	} {
		if got := tt.s.Text(tt.v); got != tt.want {
			t.Errorf("%g: got %q, want %q", tt.v, got, tt.want)
		}
	}
}
