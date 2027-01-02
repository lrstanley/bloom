// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"errors"
	"testing"
	"time"

	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// beside draws c as wide as it wants to be, so that a change of its width shows.
func beside(c bloom.Child) func() bloom.Child {
	return func() bloom.Child { return bloom.Row(bloom.Auto(c), bloom.Text("|").NoWrap()) }
}

func TestCalendarWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{60, 26} {
		widthtest.Check(t, w, 9, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			m := NewRangeCalendar().Clock(clock).Months(2).WeekNumbers(true).
				SetRange(Range{From: nov(3), To: nov(6)}).
				Events(func(Date) string { return heart + " a day" }).
				Summary(func(Range) string { return heart + " nights" }).
				StylesFunc(func(sc style.Scope) CalendarStyles {
					st := DefaultCalendarStyles(sc)
					st.Prev, st.Next, st.CursorOpen, st.CursorClose, st.Dot = heart, heart, heart, heart, heart
					return st
				})
			m.Focus()
			return beside(m), nil
		})
	}
}

func TestPickerWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Inset, Boxed, Underline, Inline} {
		for _, state := range []string{"empty", "picked", "open"} {
			for _, w := range []int{70, 30} {
				widthtest.Check(t, w, 14, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					m := NewPicker(NewRangeCalendar().Clock(clock)).SetID("date").Clearable(true).
						Label(heart + " Stay").Placeholder("Pick " + heart + " dates").Format("2 Jan " + heart).
						StylesFunc(func(sc style.Scope) PickerStyles {
							st := still(PickerStylesFor(sc, look))
							st.Icon, st.Clear, st.Arrow = heart, heart+"x", " "+heart+" "
							return st
						})
					switch state {
					case "picked":
						m.SetRange(Range{From: nov(3), To: nov(6)})
					case "open":
						m.Open()
					}
					return beside(m), func(msg tea.Msg) tea.Cmd { cmd, _ := m.Update(msg, nil); return cmd }
				})
			}
		}
	}
}

func TestPresetsWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{60, 24} {
		widthtest.Check(t, w, 4, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			m := NewPresets(In(time.Hour), Tomorrow(NewTime(9, 0, 0)).Named(heart+heart+" tomorrow, early")).
				Zone(time.UTC).Clock(clock)
			return func() bloom.Child { return m }, nil
		})
	}
}

func TestTimeFieldWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Inset, Boxed, Underline, Inline} {
		for _, w := range []int{50, 18} {
			widthtest.Check(t, w, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				m := NewTimeField().Label(heart+" At").Look(look).Clock(clock).SetTime(NewTime(9, 0, 0)).
					Zones(time.FixedZone(heart+" home", 3600), time.UTC)
				return beside(m), nil
			})
		}
	}
}

func TestDurationFieldWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Inset, Boxed, Underline, Inline} {
		for _, invalid := range []bool{false, true} {
			for _, w := range []int{50, 18} {
				widthtest.Check(t, w, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					m := NewDurationField().Label(heart + " For").SetDuration(time.Hour).
						Describe(func(time.Duration) string { return heart + " long" }).
						StylesFunc(func(sc style.Scope) DurationFieldStyles {
							st := DurationFieldStylesFor(sc, look)
							st.Valid = heart + "!"
							return st
						})
					if invalid {
						m.Validate(func(time.Duration) error { return errors.New(heart + " too long") }).Clear().SetDuration(time.Hour)
						_ = m.Check()
					}
					return func() bloom.Child { return m }, nil
				})
			}
		}
	}
}
