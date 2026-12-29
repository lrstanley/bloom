// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

func TestPresetTimes(t *testing.T) {
	t.Parallel()

	at := func(d Date, h, m int) time.Time { return NewTime(h, m, 0).On(d, time.UTC) }
	nine := NewTime(9, 0, 0)
	for _, tt := range []struct {
		p     Preset
		label string
		want  time.Time
	}{
		{In(15 * time.Minute), "in 15m", at(nov(28), 15, 15)},
		{In(90 * time.Minute), "in 1h 30m", at(nov(28), 16, 30)},
		{Today(NewTime(18, 0, 0)), "today 18:00", at(nov(28), 18, 0)},
		{Today(NewTime(20, 0, 0)).Named("tonight"), "tonight", at(nov(28), 20, 0)},
		{Tomorrow(nine), "tomorrow 09:00", at(nov(29), 9, 0)},
		{Next(time.Monday, nine), "Monday 09:00", at(nov(30), 9, 0)},
		{Next(time.Friday, nine), "Friday 09:00", at(dec(4), 9, 0)},
		// It's Saturday at 15:00 now.
		{Next(time.Saturday, NewTime(16, 0, 0)), "Saturday 16:00", at(nov(28), 16, 0)},
		{Next(time.Saturday, NewTime(15, 0, 0)), "Saturday 15:00", at(dec(5), 15, 0)},
	} {
		if got := tt.p.text(clockLayout(false, false)); got != tt.label {
			t.Errorf("the label is %q, want %q", got, tt.label)
		}
		if got := tt.p.At(clock()); !got.Equal(tt.want) {
			t.Errorf("%s is %v, want %v", tt.label, got, tt.want)
		}
	}
}

func TestDayFrom(t *testing.T) {
	t.Parallel()

	for d, want := range map[Date]string{
		nov(28): "today", nov(29): "Sun", dec(4): "Fri", dec(5): "Sat 5 Dec",
		nov(27): "Fri 27 Nov", NewDate(2027, time.January, 9): "9 Jan 2027",
	} {
		if got := dayFrom(nov(28), d); got != want {
			t.Errorf("dayFrom(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestPresetsPick(t *testing.T) {
	t.Parallel()

	now := clock()
	m := NewPresets(In(15*time.Minute), Today(NewTime(9, 0, 0)), Tomorrow(NewTime(9, 0, 0))).
		Zone(time.UTC).Clock(func() time.Time { return now })
	if got := screen(bloom.Render(40, 3, m)); !strings.Contains(got, "in 15m           15:15 today") ||
		!strings.Contains(got, "already past") || !strings.Contains(got, "09:00 Sun") {
		t.Errorf("drew\n%s", got)
	}

	// The time is the one as of the pick, not of the drawing.
	now = now.Add(time.Hour)
	msgs := typed(m, "enter")
	if want := (PresetMsg{ID: m.ID(), Time: now.Add(15 * time.Minute), Label: "in 15m"}); len(msgs) != 1 || msgs[0] != want {
		t.Errorf("enter sent %v, want %v", msgs, want)
	}

	// The cursor steps over the one that's past.
	msgs = typed(m, "down", "enter")
	if len(msgs) != 1 || msgs[0].(PresetMsg).Index != 2 {
		t.Errorf("down and enter sent %v", msgs)
	}

	var got PresetMsg
	m.OnPick(func(msg PresetMsg) tea.Cmd { got = msg; return nil })
	if msgs = typed(m, "enter"); len(msgs) != 0 || got.Index != 2 {
		t.Errorf("with OnPick, enter sent %v, and called it with %v", msgs, got)
	}

	// It isn't on one to begin with either.
	first := NewPresets(Today(NewTime(9, 0, 0)), In(time.Hour)).Zone(time.UTC).Clock(clock)
	if msgs = typed(first, "enter"); len(msgs) != 1 || msgs[0].(PresetMsg).Index != 1 {
		t.Errorf("with the first one past, enter sent %v", msgs)
	}

	// Nor does it stay on one that passes.
	due := clock()
	first = NewPresets(Today(NewTime(15, 30, 0)), In(time.Hour)).Zone(time.UTC).Clock(func() time.Time { return due })
	due = due.Add(time.Hour)
	first.Start()
	if cmd, used := first.Update(presetTick{first, first.ticks}, nil); cmd == nil || !used {
		t.Error("a tick doesn't lead to the next one")
	}
	if cmd, _ := first.Update(presetTick{first, first.ticks - 1}, nil); cmd != nil {
		t.Error("a tick from before the last Start goes on")
	}
	if msgs = typed(first, "enter"); len(msgs) != 1 || msgs[0].(PresetMsg).Index != 1 {
		t.Errorf("after the first one passed, enter sent %v", msgs)
	}

	// A preset can return its time in any zone. It's shown and sent in the list's.
	utc := NewPresets(Preset{Label: "late", At: func(time.Time) time.Time {
		return time.Date(2026, time.November, 28, 23, 30, 0, 0, time.UTC)
	}}).Zone(time.FixedZone("CET", 3600)).Clock(clock)
	if got := screen(bloom.Render(40, 1, utc)); !strings.Contains(got, "00:30 Sun") {
		t.Errorf("a time in another zone draws %q", got)
	}
	if msgs = typed(utc, "enter"); len(msgs) != 1 || TimeOf(msgs[0].(PresetMsg).Time) != NewTime(0, 30, 0) {
		t.Errorf("a time in another zone sent %v", msgs)
	}

	m.Hours12(true)
	if got := screen(bloom.Render(40, 3, m)); !strings.Contains(got, "tomorrow 09:00 AM   09:00 AM Sun") {
		t.Errorf("on a 12-hour clock, drew\n%s", got)
	}
}

func TestPresetsMouse(t *testing.T) {
	t.Parallel()

	m := NewPresets(In(15*time.Minute), Today(NewTime(9, 0, 0)), In(time.Hour)).Zone(time.UTC).Clock(clock)
	r := newFieldRig(func(f *bloom.Focus) bloom.Child { return m.FocusFrom(f) })
	r.click(4, 1)
	if len(r.msgs) != 0 {
		t.Errorf("a click on a time that's past sent %v", r.msgs)
	}
	r.click(4, 2)
	if len(r.msgs) != 1 || r.msgs[0].(PresetMsg).Index != 2 {
		t.Errorf("a click on a preset sent %v", r.msgs)
	}
}
