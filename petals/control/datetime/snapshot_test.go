// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"testing"

	"bloomfx.dev/bloom"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true.

func TestCalendarFrames(t *testing.T) {
	t.Parallel()

	for name, sc := range depths() {
		// Everything at once: a range, holidays, events, today, and the cursor
		// inside the range.
		t.Run(name+"-range", func(t *testing.T) {
			t.Parallel()
			m := NewRangeCalendar().Clock(clock).Months(2).WeekNumbers(true).Disable(holidays).Events(events).
				Styles(DefaultCalendarStyles(sc)).SetRange(NewRange(nov(10), nov(24))).MoveTo(nov(18))
			snapshot.RequireEqual(t, bloom.New().Render(54, 9, m))
		})
		t.Run(name+"-single", func(t *testing.T) {
			t.Parallel()
			m := NewCalendar().Clock(clock).Min(nov(9)).Styles(DefaultCalendarStyles(sc)).SetDate(nov(28)).MoveTo(nov(5))
			snapshot.RequireEqual(t, bloom.New().Render(24, 9, m))
		})
		t.Run(name+"-disabled", func(t *testing.T) {
			t.Parallel()
			m := NewCalendar().Clock(clock).Styles(DefaultCalendarStyles(sc)).SetDate(nov(12)).Disabled(true)
			snapshot.RequireEqual(t, bloom.New().Render(24, 8, m))
		})
	}
	t.Run("narrow", func(t *testing.T) {
		t.Parallel()
		m := NewRangeCalendar().Clock(clock).Months(2).WeekNumbers(true).SetRange(NewRange(nov(10), dec(3)))
		snapshot.RequireEqual(t, bloom.New().Render(30, 9, m))
	})
	t.Run("short", func(t *testing.T) {
		t.Parallel()
		m := NewCalendar().Clock(clock)
		snapshot.RequireEqual(t, bloom.New().Render(24, 4, m))
	})
}

// fields lays out a picker in each state worth drawing, one per row.
func fields(st PickerStyles) bloom.Child {
	var f bloom.Focus
	pick := func(label string) *Picker {
		return NewPicker(nil).Styles(st).Label(label).SetDate(nov(10)).FocusFrom(&f)
	}
	focused := pick("Focused")
	f.Set(focused.ID())
	required := pick("Required").Clear().Required(true)
	_ = required.Check()
	rows := []bloom.Child{
		pick("Picked"), focused, pick("Empty").Clear(), pick("Clearable").Clearable(true),
		NewPicker(NewRangeCalendar()).Styles(st).Label("Range").SetRange(NewRange(nov(10), nov(24))).FocusFrom(&f),
		pick("Disabled").Disabled(true), required,
	}
	for i, r := range rows {
		rows[i] = bloom.Auto(r)
	}
	return bloom.Column(rows...).Gap(1)
}

func TestPickerLooks(t *testing.T) {
	t.Parallel()

	for name, sc := range depths() {
		for _, look := range []Look{Inset, Boxed, Underline, Inline} {
			t.Run(name+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.New().Render(40, 28, fields(PickerStylesFor(sc, look))))
			})
		}
	}
}

func TestPickerOpen(t *testing.T) {
	t.Parallel()

	for name, sc := range depths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := NewPicker(NewRangeCalendar().Clock(clock).Months(2).Disable(holidays)).
				Styles(PickerStylesFor(sc, Inset)).SetDate(nov(10))
			// One end is picked, and the other would be the cursor's.
			r := newRig(p).keys("enter", "enter", "down")
			snapshot.RequireEqual(t, r.draw())
		})
	}
}
