// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"testing"
	"time"
)

func TestDate(t *testing.T) {
	t.Parallel()

	if got, want := NewDate(2026, time.October, 32), NewDate(2026, time.November, 1); got != want {
		t.Errorf("October 32 = %v, want %v", got, want)
	}
	for _, tt := range []struct {
		from Date
		n    int
		want string
	}{
		{NewDate(2026, time.January, 31), 1, "2026-02-28"},
		{NewDate(2028, time.January, 31), 1, "2028-02-29"},
		{NewDate(2026, time.March, 31), -1, "2026-02-28"},
		{NewDate(2026, time.November, 10), 14, "2028-01-10"},
		{NewDate(2026, time.January, 10), -13, "2024-12-10"},
	} {
		if got := tt.from.AddMonths(tt.n).String(); got != tt.want {
			t.Errorf("%v and %d months = %s, want %s", tt.from, tt.n, got, tt.want)
		}
	}
	a, b := NewDate(2026, time.December, 31), NewDate(2027, time.January, 1)
	if a.Sub(b) != -1 || b.Sub(a) != 1 || !a.Before(b) || !b.After(a) || a.Compare(NewDate(a.Year, a.Month, a.Day)) != 0 {
		t.Errorf("%v and %v aren't in order", a, b)
	}
	if got := a.AddDays(1); got != b {
		t.Errorf("the day after %v = %v", a, got)
	}
	// The date is the one in the time's own zone.
	zone := time.FixedZone("", 13*60*60)
	if got := DateOf(time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC).In(zone)); got != b {
		t.Errorf("DateOf = %v, want %v", got, b)
	}
	if !(Date{}).IsZero() || a.IsZero() {
		t.Error("IsZero is wrong")
	}
}

func TestRange(t *testing.T) {
	t.Parallel()

	a, b := NewDate(2026, time.November, 24), NewDate(2026, time.November, 10)
	r := NewRange(a, b)
	if r.From != b || r.To != a || r.Days() != 15 || r.Nights() != 14 {
		t.Errorf("NewRange = %v, %d days, %d nights", r, r.Days(), r.Nights())
	}
	for d, want := range map[Date]bool{a: true, b: true, a.AddDays(1): false, b.AddDays(-1): false, b.AddDays(3): true} {
		if got := r.Contains(d); got != want {
			t.Errorf("Contains(%v) = %v, want %v", d, got, want)
		}
	}
	var none Range
	if none.Days() != 0 || none.Nights() != 0 || none.Contains(Date{}) || !none.IsZero() {
		t.Error("the zero Range has days")
	}
	if one := NewRange(a, a); one.Days() != 1 || one.Nights() != 0 {
		t.Errorf("a range of one day has %d days", one.Days())
	}
}
