// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"fmt"
	"testing"
	"time"
)

func TestFormats(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	for _, tt := range []struct {
		name string
		f    Format
		d    time.Duration
		up   string // rounded down
		down string // rounded up
	}{
		{"clock", Clock, 0, "00:00", "00:00"},
		{"clock", Clock, time.Millisecond, "00:00", "00:01"},
		{"clock", Clock, 252 * time.Second, "04:12", "04:12"},
		{"clock", Clock, time.Hour - time.Millisecond, "59:59", "1:00:00"},
		{"clock", Clock, 27*time.Hour + 61*time.Second, "27:01:01", "27:01:01"},
		{"tenths", Tenths, 252345 * time.Millisecond, "04:12.3", "04:12.4"},
		{"units", Units, 42 * time.Second, "42s", "42s"},
		{"units", Units, 59*time.Second + 1, "59s", "1m 00s"},
		{"units", Units, 728 * time.Second, "12m 08s", "12m 08s"},
		{"units", Units, 125 * time.Minute, "2h 05m", "2h 05m"},
		{"units", Units, 3*day + 4*time.Hour, "3d 04h", "3d 04h"},
		{"zero", Format{}, 1500 * time.Millisecond, "00:01", "00:02"},
	} {
		eq(t, fmt.Sprint(tt.name, " up ", tt.d), tt.f.text(tt.f.floor(tt.d)), tt.up)
		eq(t, fmt.Sprint(tt.name, " down ", tt.d), tt.f.text(tt.f.ceil(tt.d)), tt.down)
	}
}

// TestUntil checks when the text of a time changes: that it's the same until then, and
// that it's not asked for too often where it stays the same for long.
func TestUntil(t *testing.T) {
	t.Parallel()
	for name, f := range map[string]Format{"clock": Clock, "tenths": Tenths, "units": Units} {
		for _, d := range []time.Duration{
			1, 999 * time.Millisecond, time.Second, 59*time.Second + 1, time.Minute, 61500 * time.Millisecond,
			time.Hour, time.Hour + 30*time.Second, 5*time.Hour + 59*time.Minute + 59*time.Second, 50 * time.Hour,
		} {
			what := fmt.Sprintf("%s at %v", name, d)
			n := f.untilUp(d)
			if n <= 0 || n > time.Minute {
				t.Errorf("%s: up changes in %v", what, n)
			}
			eq(t, what+", just before", f.text(f.floor(d+n-1)), f.text(f.floor(d)))
			n = f.untilDown(d)
			if n <= 0 || n > time.Minute+time.Second {
				t.Errorf("%s: down changes in %v", what, n)
			}
			eq(t, what+", just before", f.text(f.ceil(max(d-n+1, 1))), f.text(f.ceil(d)))
		}
	}
	// Hours and minutes are only looked at once a minute.
	eq(t, "units up", Units.untilUp(2*time.Hour+10*time.Second), 50*time.Second)
	eq(t, "units down", Units.untilDown(2*time.Hour+10*time.Second), 11*time.Second)
}

func TestDelta(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		f    Format
		d    time.Duration
		want string
	}{
		{Tenths, 4200 * time.Millisecond, "+4.2s"},
		{Tenths, -42600 * time.Millisecond, "-42.6s"},
		{Tenths, 62400 * time.Millisecond, "+1:02.4"},
		{Tenths, 0, "+0.0s"},
		{Clock, -5 * time.Second, "-5s"},
		{Clock, 12*time.Minute + 5*time.Second, "+12:05"},
		{Units, 65 * time.Second, "+1m 05s"},
	} {
		eq(t, tt.d.String(), tt.f.delta(tt.d), tt.want)
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		v    fmt.Stringer
		want string
	}{
		{Ready, "ready"},
		{Done, "done"},
		{Done + 1, "state(4)"},
		{Inline, "inline"},
		{Ring, "ring"},
		{Ring + 1, "look(3)"},
	} {
		eq(t, fmt.Sprintf("%T", tt.v), tt.v.String(), tt.want)
	}
}
