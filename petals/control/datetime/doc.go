// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package datetime holds the petals for dates, times and durations.
//
// A [Calendar] is a grid of the days in a month, to pick a date or a range of
// dates from. A [Picker] is a field that shows what's picked, and opens
// a calendar in a popover:
//
//	due := datetime.NewPicker(nil).Label("Due").FocusFrom(&m.focus)
//
//	stay := datetime.NewPicker(datetime.NewRangeCalendar().Months(2).Min(today)).
//		Label("Stay").FocusFrom(&m.focus)
//
//	agenda := datetime.NewCalendar().Events(m.eventsOn).FocusFrom(&m.focus)
//
// A [TimeField] is for a time of day, and a [DurationField] for how long
// something takes. [Presets] is a list of times to pick from, such as "in 15m":
//
//	start := datetime.NewTimeField().Label("Start").Zones(berlin, time.UTC).FocusFrom(&m.focus)
//
//	ttl := datetime.NewDurationField().Label("TTL").Max(24 * time.Hour).FocusFrom(&m.focus)
//
//	soon := datetime.NewPresets(
//		datetime.In(15*time.Minute),
//		datetime.Tomorrow(datetime.NewTime(9, 0, 0)),
//	).FocusFrom(&m.focus)
//
// A [Date] is a day without a time or a time zone, and a [Range] is the days from
// one date to another, both included. A [Time] is a time of day without a date.
// [Time.On] puts the two together.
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
// # Times
//
// A [TimeField] has a segment for the hour, one for the minute, and with
// [TimeField.Seconds] and [TimeField.Hours12] one for the seconds and one for AM
// or PM. Left and right move between them, digits type over the one the caret is
// in, and up, down, the wheel and the buttons at the end of the field step it. It
// has the keys of an [input.Masked], which it's made of:
//
//	╭─ Start ──────────────╮
//	│ 14:30:00          ▲▼ │
//	╰──────────────────────╯
//	Europe/Berlin UTC+1 [z]
//
// [TimeField.Zones] shows the time zone under the field. A click on it, or its
// key, switches to the next, which keeps the time that's typed and changes the
// moment it stands for. [TimeField.When] returns that moment, today or on
// [TimeField.Day].
//
// [TimeField.Between] bounds the time, also past midnight.
//
// # Durations
//
// A [DurationField] takes text such as 90m, 1h30m or "1.5 hours" (see
// [ParseDuration]), and says under it what that amounts to. [DurationField.Readout]
// puts that in the field instead, or leaves it out, and [DurationField.Describe]
// changes what it says:
//
//	╭─ TTL ────────────────╮
//	│ 90m                  │
//	╰──────────────────────╯
//	✓ 1h 30m = 5,400 s
//
// Up, down and the wheel step the number at the caret, within
// [DurationField.Min] and [DurationField.Max].
//
// # Presets
//
// [Presets] lists times by how they relate to now, each beside the time and the
// day that it works out to. [In], [Today], [Tomorrow] and [Next] make them, and
// [Preset] makes any other:
//
//	▎ in 15m           14:45 today
//	  tonight          20:00 today
//	  tomorrow 09:00   09:00 Sat
//
// Picking one sends a [PresetMsg], with the time as of then. Give that to
// a [TimeField], or use the list in a popover of its own. [Presets.Start] keeps
// the times that are shown up to date.
//
// The fields and the list need every message that the program gets, after the
// Root has had it:
//
//	cmd, _ := m.start.Update(msg, m.ui.Frame())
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
// These are the time field's bindings in [DefaultTimeFieldKeyMap], beside those of
// its input in [input.DefaultMaskedKeyMap]:
//
//	timefield.next-zone  z  the next time zone
//	timefield.prev-zone  Z  the previous time zone
//
// These are the duration field's bindings in [DefaultDurationFieldKeyMap], beside
// those of its input in [input.DefaultTextKeyMap]:
//
//	durationfield.up        up                  add 1 to the number at the caret
//	durationfield.down      down                take 1 from it
//	durationfield.big-up    shift+up, pgup      add 10 to it
//	durationfield.big-down  shift+down, pgdown  take 10 from it
//
// [Presets] have the keys of a list (see [bloomfx.dev/petals/collection/list]).
//
// [bloom.WithTooltips]: https://pkg.go.dev/bloomfx.dev/bloom#WithTooltips
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
package datetime
