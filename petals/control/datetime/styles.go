// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/overlay"
	"charm.land/lipgloss/v2"
)

// CalendarStyles holds how a [Calendar] looks. Make them from a theme with
// [DefaultCalendarStyles].
type CalendarStyles struct {
	// Title styles the name of each month, Weekday the names of the days over
	// its columns, and WeekNumber the numbers of [Calendar.WeekNumbers].
	Title, Weekday, WeekNumber lipgloss.Style

	// Prev and Next are the buttons that turn the month, each one cell wide.
	// They're drawn in Button, in ButtonHover under the pointer, and in
	// ButtonDisabled when there's no month to turn to.
	Prev, Next                          string
	Button, ButtonHover, ButtonDisabled lipgloss.Style

	// Day styles a day, and DayHover one under the pointer that can be picked.
	Day, DayHover lipgloss.Style
	// Today styles today, and Disabled a day that can't be picked. Each is
	// drawn onto the fill of the range the day is in. On a picked day, only
	// their attributes show, such as an underline.
	Today, Disabled lipgloss.Style
	// Picked styles the date picked, or the two ends of the range picked.
	// InRange styles the days between them.
	Picked, InRange lipgloss.Style
	// Link goes between the days of a range, in InRange. It's one cell wide. It
	// makes the range show where InRange has no fill.
	Link string

	// CursorOpen and CursorClose go on either side of the cursor's day while the
	// calendar has focus, each one cell wide, in Cursor.
	CursorOpen, CursorClose string
	Cursor                  lipgloss.Style

	// Dot goes after a day that has something on it (see [Calendar.Events]), in
	// DotStyle. It's one cell wide.
	Dot      string
	DotStyle lipgloss.Style

	// Note styles what's said about the cursor's day, on the line under the
	// months. Summary styles how long the range is, at the end of that line.
	Note, Summary lipgloss.Style

	// MonthGap is how many cells are between months.
	MonthGap int
}

// DefaultCalendarStyles returns the styles of a calendar for drawing on sc.
func DefaultCalendarStyles(sc style.Scope) CalendarStyles {
	s := CalendarStyles{
		Title:      sc.Heading(),
		Weekday:    sc.Subtle(),
		WeekNumber: sc.Subtle(),

		Prev: "‹", Next: "›",
		Button:         sc.Muted(),
		ButtonHover:    sc.Text().Bold(true),
		ButtonDisabled: sc.Subtle().Faint(true),

		Day:      sc.Text(),
		DayHover: sc.Row(style.Hover),
		Today:    sc.ToneText(style.Warning).Bold(true).Underline(true),
		Disabled: sc.Subtle().Strikethrough(true),
		Picked:   sc.Tone(style.Primary, style.Solid, style.Idle),
		InRange:  sc.Tone(style.Primary, style.Soft, style.Idle),
		Link:     " ",

		CursorOpen: "[", CursorClose: "]",
		Cursor: sc.ToneText(style.Primary).Bold(true),

		Dot:      "•",
		DotStyle: sc.ToneText(style.Info),

		Note:     sc.Muted().Italic(true),
		Summary:  sc.Muted(),
		MonthGap: 2,
	}
	if sc.SoftShaded(style.Primary, style.Idle) {
		// The fill shows the range, so its days keep the color of text.
		s.InRange = sc.Text().Background(s.InRange.GetBackground())
	} else {
		s.Link = "─"
	}
	return s
}

// Look is how a picker's field is framed. The looks are those of a text input,
// so a picker matches an input beside it in a form.
type Look = input.Look

const (
	// Inset draws the field as a filled well. Where the well can't show, the
	// field's text is underlined.
	Inset = input.Inset
	// Boxed draws a line around the field, with the label on its top border.
	Boxed = input.Boxed
	// Underline draws a line under the field.
	Underline = input.Underline
	// Inline draws no frame, for a picker in a line of text.
	Inline = input.Inline
)

// PickerStyles holds how a [Picker] looks: its field, and the popover with its
// calendar. Make them from a theme with [DefaultPickerStyles] or
// [PickerStylesFor].
type PickerStyles struct {
	// FieldStyles styles the field as a text input's is (see
	// [input.FieldStyles]). Its Focused style is used while the picker has
	// focus or is open.
	input.FieldStyles

	// Value styles the date picked. It's drawn onto the field's fill.
	Value lipgloss.Style
	// Icon goes at the end of the field, in IconStyle. Empty draws none.
	Icon      string
	IconStyle lipgloss.Style
	// Arrow goes between the two dates of a range, with the space around it.
	Arrow string

	// Calendar styles the calendar in the popover.
	Calendar CalendarStyles
	// Float holds the popover's box, and how it opens and closes.
	Float overlay.Styles
}

// DefaultPickerStyles returns the styles of a picker in the [Inset] look, for
// drawing on sc.
func DefaultPickerStyles(sc style.Scope) PickerStyles { return PickerStylesFor(sc, Inset) }

// PickerStylesFor returns the styles of a picker whose field is in look, for
// drawing on sc. The popover is on the [style.Overlay] layer, whose shade
// sets it apart. Where the shade can't show, it has a line around it.
func PickerStylesFor(sc style.Scope, look Look) PickerStyles {
	over := sc.Theme().On(style.Overlay)
	float := overlay.DefaultStyles(sc.Theme())
	if blend.Same(over.Fill().GetBackground(), sc.Fill().GetBackground()) {
		// The field is on the overlay layer itself, for example in a dialog.
		float.Box = over.Frame(style.Neutral, style.Idle)
	}
	return PickerStyles{
		FieldStyles: input.StylesFor(sc, look).FieldStyles,
		Value:       lipgloss.NewStyle(),
		Icon:        "▦",
		IconStyle:   sc.Muted(),
		Arrow:       " → ",
		Calendar:    DefaultCalendarStyles(over),
		Float:       float,
	}
}

// TimeFieldStyles holds how a [TimeField] looks. Make them from a theme with
// [DefaultTimeFieldStyles] or [TimeFieldStylesFor].
type TimeFieldStyles struct {
	// Styles styles the field, as that of an [input.Masked]. Its buttons that step
	// are StepUp and StepDown.
	input.Styles

	// Zone styles the time zone under the field, and ZoneHover the zone under the
	// pointer while there's another to switch to. Offset styles how far it is from
	// UTC.
	Zone, ZoneHover, Offset lipgloss.Style
	// ZoneKey draws the key that switches the zone.
	ZoneKey key.Kbd
}

// DefaultTimeFieldStyles returns the styles of a time field in the [Inset] look,
// for drawing on sc.
func DefaultTimeFieldStyles(sc style.Scope) TimeFieldStyles { return TimeFieldStylesFor(sc, Inset) }

// TimeFieldStylesFor returns the styles of a time field in look, for drawing on
// sc.
func TimeFieldStylesFor(sc style.Scope, look Look) TimeFieldStyles {
	return TimeFieldStyles{
		Styles:    input.StylesFor(sc, look),
		Zone:      sc.Muted(),
		ZoneHover: sc.Text().Underline(true),
		Offset:    sc.Subtle(),
		ZoneKey:   key.Chips(sc, style.Idle),
	}
}

// DurationFieldStyles holds how a [DurationField] looks. Make them from a theme
// with [DefaultDurationFieldStyles] or [DurationFieldStylesFor].
type DurationFieldStyles struct {
	// Styles styles the field, as that of an [input.Text]. With [ReadoutInside],
	// Suffix styles the readout.
	input.Styles

	// Valid goes before the readout under the field while the duration is valid,
	// in ValidStyle. Empty draws none.
	Valid      string
	ValidStyle lipgloss.Style
	// Value styles the duration in the readout, and Detail what goes after it (see
	// [DurationField.Describe]).
	Value, Detail lipgloss.Style
	// Help styles what goes there instead while there's no duration.
	Help lipgloss.Style
}

// DefaultDurationFieldStyles returns the styles of a duration field in the
// [Inset] look, for drawing on sc.
func DefaultDurationFieldStyles(sc style.Scope) DurationFieldStyles {
	return DurationFieldStylesFor(sc, Inset)
}

// DurationFieldStylesFor returns the styles of a duration field in look, for
// drawing on sc.
func DurationFieldStylesFor(sc style.Scope, look Look) DurationFieldStyles {
	return DurationFieldStyles{
		Styles:     input.StylesFor(sc, look),
		Valid:      "✓",
		ValidStyle: sc.ToneText(style.Success),
		Value:      sc.Text().Bold(true),
		Detail:     sc.Muted(),
		Help:       sc.Subtle(),
	}
}
