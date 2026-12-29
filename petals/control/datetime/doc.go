// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package datetime holds the petals for picking dates. A [Calendar] is a grid of
// the days in a month, to pick a date or a range of dates from. A [Picker] is
// a field that shows what's picked, and opens a calendar in a popover:
//
//	due := datetime.NewPicker(nil).Label("Due").FocusFrom(&m.focus)
//
//	stay := datetime.NewPicker(datetime.NewRangeCalendar().Months(2).Min(today)).
//		Label("Stay").FocusFrom(&m.focus)
//
//	agenda := datetime.NewCalendar().Events(m.eventsOn).FocusFrom(&m.focus)
//
// A [Date] is a day without a time or a time zone, and a [Range] is the days from
// one date to another, both included.
//
// # Picking
//
// The cursor moves through the days with the arrows or h, j, k and l, and enter
// or space picks the one it's on. A click picks a day too. The cursor starts at
// what's picked, or at today.
//
// In a [NewRangeCalendar], the first pick is one end of the range and the second
// is the other, in either order. In between, the range follows the cursor or the
// pointer, and esc drops the first end. A drag across the days picks a range in
// one go.
//
// Pgup and pgdown turn the month, as do the arrows beside its name, and the wheel
// while the calendar has focus. With shift, the keys turn the year. So does
// a click on an arrow with ctrl, alt or shift held.
//
// # Days
//
// [Calendar.Min] and [Calendar.Max] bound the dates that can be picked, and
// [Calendar.Disable] turns off others, such as public holidays, each with
// a reason. A range can't have such dates in it, unless [Calendar.Gaps] allows
// it. The cursor can still rest on them, to see why they can't be picked.
//
// [Calendar.Events] puts a dot at the days that have something on them.
//
// The reason and the events of the cursor's day show on a line under the months,
// beside the length of the range (see [Calendar.Summary]). They are in the day's
// tooltip too, in a program with tooltips on (see [bloom.WithTooltips]).
//
// # Months
//
// [Calendar.Months] shows more than one month, side by side.
// [Calendar.WeekNumbers] puts the week's number before each week, and
// [Calendar.WeekStart] sets the day that weeks start on:
//
//	    ‹    November 2026                December 2026   ›
//	    Mo Tu We Th Fr Sa Su          Mo Tu We Th Fr Sa Su
//	44                     1      49      1  2  3  4  5  6
//	45   2  3  4• 5  6  7  8      50   7  8  9•10 11 12 13
//	46   9[10]11 12 13 14 15      51  14 15 16 17 18 19 20
//
// A calendar keeps the same size as its months are turned. In a space too
// narrow for it, the week numbers go first, and then months. In one too short,
// the line under the months goes first, and then the weeks far from the cursor.
//
// # Pickers
//
// The calendar given to [NewPicker] decides what the picker picks. The picker
// adds the field: its [Picker.Label], its [Picker.Look], which is one of those of
// a text input, and how it writes a date (see [Picker.Format]).
//
// Picking a date closes the popover, as does picking the second end of a range.
// Esc, a click outside, and moving the focus away close it without a pick. For
// that, the picker needs every message:
//
//	cmd, _ := m.stay.Update(msg, m.ui.Frame())
//
// A Calendar on its own has no Update. [bloom.Root.Update] gives it its keys and
// the mouse.
//
// Both send a [ChangeMsg] when the user picks something else. OnChange replaces
// that message with a function.
//
// # Keys
//
// These are the calendar's bindings in [DefaultCalendarKeyMap], by ID:
//
//	calendar.left         left, h           the day before
//	calendar.right        right, l          the day after
//	calendar.up           up, k             the week before
//	calendar.down         down, j           the week after
//	calendar.week-start   home              the first day of the week
//	calendar.week-end     end               the last day of the week
//	calendar.prev-month   pgup              the month before
//	calendar.next-month   pgdown            the month after
//	calendar.prev-year    <, shift+pgup     the year before
//	calendar.next-year    >, shift+pgdown   the year after
//	calendar.today        t                 today
//	calendar.pick         enter, space      pick the day under the cursor
//
// A calendar of ranges has these too:
//
//	calendar.range-start  [                 the first day of the range
//	calendar.range-end    ]                 the last day of the range
//	calendar.cancel       esc               drop the first end that was picked
//
// These are the picker's bindings in [DefaultPickerKeyMap]:
//
//	datepicker.open   enter, space, down, alt+down  open the calendar
//	datepicker.close  esc                           close it without picking
//	datepicker.clear  backspace, delete             clear a clearable picker
//
// [bloom.WithTooltips]: https://pkg.go.dev/bloomfx.dev/bloom#WithTooltips
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package datetime
