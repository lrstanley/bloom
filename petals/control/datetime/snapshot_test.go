// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"strconv"
	"testing"
	"time"

	"bloomfx.dev/petals/collection/list"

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
	return stacked(
		pick("Picked"), focused, pick("Empty").Clear(), pick("Clearable").Clearable(true),
		NewPicker(NewRangeCalendar()).Styles(st).Label("Range").SetRange(NewRange(nov(10), nov(24))).FocusFrom(&f),
		pick("Disabled").Disabled(true), required,
	)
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

// timeFields lays out a time field in each state worth drawing, one per row.
func timeFields(st TimeFieldStyles) bloom.Child {
	var f bloom.Focus
	field := func(label string) *TimeField {
		return NewTimeField().Styles(st).Label(label).Clock(clock).SetTime(NewTime(14, 30, 0)).FocusFrom(&f)
	}
	cet := time.FixedZone("CET", 3600)
	focused := field("Focused").Seconds(true).Zones(cet, time.UTC)
	f.Set(focused.ID())
	wrong := field("Wrong").Between(NewTime(9, 0, 0), NewTime(12, 0, 0)).Zones(cet)
	_ = wrong.Check()
	return stacked(
		field("Filled"), focused, field("Empty").Clear().Hours12(true),
		field("12 hours").Hours12(true).Clearable(true), field("Disabled").Disabled(true).Zones(cet, time.UTC), wrong,
	)
}

// durationFields lays out a duration field in each state worth drawing.
func durationFields(st DurationFieldStyles) bloom.Child {
	var f bloom.Focus
	field := func(label string) *DurationField {
		return NewDurationField().Styles(st).Label(label).SetDuration(90 * time.Minute).FocusFrom(&f)
	}
	focused := field("Focused")
	focused.Input().SetValue("90m")
	f.Set(focused.ID())
	wrong := field("Wrong")
	wrong.Input().SetValue("2 hrs 5x")
	_ = wrong.Check()
	return stacked(
		focused, field("Empty").Clear(), field("Inside").Readout(ReadoutInside),
		field("Hidden").Readout(ReadoutHidden).Clearable(true), field("Disabled").Disabled(true), wrong,
	)
}

func stacked(children ...bloom.Child) bloom.Child {
	rows := make([]bloom.Child, len(children))
	for i, c := range children {
		rows[i] = bloom.Auto(c)
	}
	return bloom.Column(rows...).Gap(1)
}

func TestFieldLooks(t *testing.T) {
	t.Parallel()

	for name, sc := range depths() {
		for _, look := range []Look{Inset, Boxed, Underline, Inline} {
			t.Run("time-"+name+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.New().Render(40, 28, timeFields(TimeFieldStylesFor(sc, look))))
			})
			t.Run("duration-"+name+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				snapshot.RequireEqual(t, bloom.New().Render(40, 28, durationFields(DurationFieldStylesFor(sc, look))))
			})
		}
	}
	// With little room, the key goes first, and then the offset.
	for _, width := range []int{24, 18, 12} {
		t.Run("narrow-"+strconv.Itoa(width), func(t *testing.T) {
			t.Parallel()
			at := NewTimeField().Look(Boxed).Clock(clock).SetTime(NewTime(14, 30, 0)).
				Zones(time.FixedZone("Europe/Berlin", 3600), time.UTC)
			long := NewDurationField().Look(Boxed).SetDuration(90 * time.Minute)
			snapshot.RequireEqual(t, bloom.New().Render(width, 14, stacked(
				at, long, NewDurationField().Look(Boxed).Readout(ReadoutInside).SetDuration(90*time.Minute),
			)))
		})
	}
}

func TestPresetsFrames(t *testing.T) {
	t.Parallel()

	presets := func() *Presets {
		return NewPresets(
			In(15*time.Minute), In(time.Hour), Today(NewTime(9, 0, 0)), Today(NewTime(20, 0, 0)).Named("tonight"),
			Tomorrow(NewTime(9, 0, 0)), Next(time.Monday, NewTime(9, 0, 0)), In(240*time.Hour),
		).Zone(time.UTC).Clock(clock)
	}
	for name, sc := range depths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := presets()
			m.List().Styles(list.DefaultStyles(sc))
			typed(m, "down")
			snapshot.RequireEqual(t, bloom.New().Render(36, 7, m))
		})
	}
	t.Run("narrow", func(t *testing.T) {
		t.Parallel()
		snapshot.RequireEqual(t, bloom.New().Render(20, 4, presets()))
	})
}
