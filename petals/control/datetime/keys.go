// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import "bloomfx.dev/bloom/key"

// CalendarKeyMap holds the keys that a [Calendar] handles.
type CalendarKeyMap struct {
	// Left and Right move the cursor by a day, and Up and Down by a week.
	Left, Right, Up, Down key.Binding
	// WeekStart and WeekEnd move the cursor to the first and the last day of
	// its week.
	WeekStart, WeekEnd key.Binding
	// PrevMonth and NextMonth turn to another month, and PrevYear and NextYear
	// to another year. The cursor stays on the same day of the month.
	PrevMonth, NextMonth, PrevYear, NextYear key.Binding
	// Today moves the cursor to today.
	Today key.Binding
	// RangeStart and RangeEnd move the cursor to either end of the range, in
	// a calendar of ranges that has one.
	RangeStart, RangeEnd key.Binding
	// Pick picks the date under the cursor. In a calendar of ranges, it first
	// picks one end and then the other.
	Pick key.Binding
	// Cancel drops the first end of a range while the other isn't picked yet.
	// At other times, the key is left to the nodes around the calendar.
	Cancel key.Binding
}

// DefaultCalendarKeyMap returns the arrows and h, j, k and l to move by day and
// week, home and end to move in the week, pgup and pgdown to turn months, and
// with shift (or < and >) years. The key t goes to today, [ and ] to the ends
// of the range, enter and space pick, and esc cancels.
func DefaultCalendarKeyMap() CalendarKeyMap {
	return CalendarKeyMap{
		Left:       key.New("calendar.left", "previous day", "left", "h").WithHelp("←/h").WithGroup("day").WithOrder(-1),
		Right:      key.New("calendar.right", "next day", "right", "l").WithHelp("→/l").WithGroup("day").WithOrder(-1),
		Up:         key.New("calendar.up", "previous week", "up", "k").WithHelp("↑/k").WithGroup("week").WithOrder(-1),
		Down:       key.New("calendar.down", "next week", "down", "j").WithHelp("↓/j").WithGroup("week").WithOrder(-1),
		WeekStart:  key.New("calendar.week-start", "start of the week", "home").WithSecondary(),
		WeekEnd:    key.New("calendar.week-end", "end of the week", "end").WithSecondary(),
		PrevMonth:  key.New("calendar.prev-month", "previous month", "pgup").WithGroup("month"),
		NextMonth:  key.New("calendar.next-month", "next month", "pgdown").WithGroup("month"),
		PrevYear:   key.New("calendar.prev-year", "previous year", "<", "shift+pgup").WithSecondary(),
		NextYear:   key.New("calendar.next-year", "next year", ">", "shift+pgdown").WithSecondary(),
		Today:      key.New("calendar.today", "today", "t"),
		RangeStart: key.New("calendar.range-start", "start of the range", "[").WithSecondary(),
		RangeEnd:   key.New("calendar.range-end", "end of the range", "]").WithSecondary(),
		Pick:       key.New("calendar.pick", "pick", "enter", "space"),
		Cancel:     key.New("calendar.cancel", "cancel", "esc"),
	}
}

// PickerKeyMap holds the keys of a [Picker]'s field, and Close, which is for
// its popover. The other keys of the popover are the calendar's.
type PickerKeyMap struct {
	// Open opens the calendar, with the cursor on the date picked.
	Open key.Binding
	// Close closes the calendar without picking.
	Close key.Binding
	// Clear clears the value of a [Picker.Clearable] picker, while the calendar
	// is closed.
	Clear key.Binding
}

// DefaultPickerKeyMap returns enter, space, down and alt+down to open the
// calendar, esc to close it, and backspace and delete to clear.
func DefaultPickerKeyMap() PickerKeyMap {
	return PickerKeyMap{
		Open:  key.New("datepicker.open", "open", "enter", "space", "down", "alt+down"),
		Close: key.New("datepicker.close", "close", "esc"),
		Clear: key.New("datepicker.clear", "clear", "backspace", "delete"),
	}
}

// Registering the keys lets a [key.Map] recognize their IDs.
var (
	_ = key.Register(DefaultCalendarKeyMap())
	_ = key.Register(DefaultPickerKeyMap())
)
