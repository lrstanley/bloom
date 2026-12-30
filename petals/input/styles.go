// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"image/color"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Styles holds how a [Text], an [Area] or a [Masked] looks, and is a part of
// how a [Secret] does. Each uses the fields that apply to it. Build one from
// a theme with [DefaultStyles] or [StylesFor].
//
// The look of the selection isn't here, nor that of the band that sweeps
// across text as it's copied. Bloom draws both, as it does for any other
// text.
type Styles struct {
	// FieldStyles styles the field, its label and its error.
	//
	// A field with a top border has the label and the counter on it. Otherwise,
	// a Text's label goes before the field and its counter inside it, and an
	// Area's label goes above the field and its counter below it. A Text's Mark
	// goes inside its field, and an Area's beside its counter.
	FieldStyles

	// Ghost styles the ghost text, the part of a suggested value after what's
	// typed. It's drawn onto the field's fill (see [style.Onto]).
	Ghost lipgloss.Style

	// Prefix and Suffix style the text before and after the value, for example
	// an icon or a unit.
	Prefix, Suffix lipgloss.Style

	// Counter styles the count of the value's characters. CounterFull styles it
	// once the value is at its limit.
	Counter, CounterFull lipgloss.Style

	// Hint draws the key that accepts ghost text. If AcceptHint is set, the key
	// shows at the end of the field while there is ghost text to accept.
	Hint       key.Kbd
	AcceptHint bool

	// LineNumber styles the line numbers of an [Area] with [Area.LineNumbers].
	// LineNumberCurrent styles the number of the caret's line while the area
	// has focus. Prompt styles what [Area.Prompt] puts before each row. Each is
	// drawn onto the field's fill.
	LineNumber, LineNumberCurrent, Prompt lipgloss.Style

	// Chip styles a [textedit.Chip] in the text of an [Area], and ChipDisabled
	// one while the area is disabled. A chip has a space on either side, which
	// is styled too. Each is drawn over the field's fill.
	Chip, ChipDisabled lipgloss.Style

	// Literal styles the literal text of a [Masked], and Slot its empty slots.
	// SegmentActive styles the segment that keys go to while the input has
	// focus. SegmentInvalid styles a segment that's out of its range, and
	// SegmentActiveInvalid one that keys go to as well. Each is drawn onto the
	// field's fill.
	Literal, Slot                                       lipgloss.Style
	SegmentActive, SegmentInvalid, SegmentActiveInvalid lipgloss.Style

	// StepUp and StepDown are the text of the buttons of a [Masked.Stepper],
	// with the space around it. They're drawn in StepButton, and in
	// StepButtonHover under the pointer.
	StepUp, StepDown            string
	StepButton, StepButtonHover lipgloss.Style

	// Scrollbar styles an Area's scrollbar, which shows while the text doesn't
	// all fit. It's on the field's right border, or in the last column if the
	// field has none. ScrollbarHover styles it under the pointer.
	//
	// A thumb with no color of its own takes the current color of the field's
	// border, so it looks like part of the border.
	Scrollbar, ScrollbarHover bloom.ScrollbarStyle

	// Cursor sets the shape, blink and color of the terminal's own cursor,
	// which is shown at the caret while the input has focus. A nil color uses
	// the terminal's. The input sets the position itself.
	Cursor tea.Cursor
}

// FieldStyles holds how a field looks. The inputs use it, and so can another
// kind of field that should match them in a form, for example a select.
type FieldStyles struct {
	// These style the box around the value and the parts beside it. Field is
	// the box at rest, Focused while it has focus, Invalid while it shows an
	// error, InvalidFocused while it has focus and shows an error, and Disabled
	// while it's disabled. A box with a top border has the label on it.
	//
	// Their frames should be the same size, so that nothing moves when the
	// state changes.
	Field, Focused, Invalid, InvalidFocused, Disabled lipgloss.Style

	// Placeholder styles the text shown while there's no value. It's drawn onto
	// the field's fill (see [style.Onto]).
	Placeholder lipgloss.Style

	// Clear is the text of the button that clears the value. It's drawn in
	// ClearStyle, or in ClearHover under the pointer.
	Clear                  string
	ClearStyle, ClearHover lipgloss.Style

	// Mark goes at the end of a field that shows an error, in MarkStyle, so
	// that the error can be seen without color. Empty draws no mark.
	Mark      string
	MarkStyle lipgloss.Style

	// Label styles the field's label, LabelFocused while the field has focus,
	// LabelInvalid while it shows an error, and LabelDisabled while it's
	// disabled.
	Label, LabelFocused, LabelInvalid, LabelDisabled lipgloss.Style

	// Error styles the error under the field. The error wraps to the field's
	// width.
	Error lipgloss.Style
}

// State returns the styles for a field that is or isn't focused, showing an
// error, or disabled. box is the field's box. ink is the colors and
// attributes of the box's fill, without its frame, for what's drawn inside
// the box. label is the style of the field's label.
func (s *FieldStyles) State(focused, invalid, disabled bool) (box, ink, label lipgloss.Style) {
	switch {
	case disabled:
		box, label = s.Disabled, s.LabelDisabled
	case invalid && focused:
		box, label = s.InvalidFocused, s.LabelInvalid
	case invalid:
		box, label = s.Invalid, s.LabelInvalid
	case focused:
		box, label = s.Focused, s.LabelFocused
	default:
		box, label = s.Field, s.Label
	}
	return box, inkOf(box), label
}

// inkOf returns the colors and attributes of box's fill, without its frame.
func inkOf(box lipgloss.Style) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(box.GetForeground()).Background(box.GetBackground()).
		Bold(box.GetBold()).Italic(box.GetItalic()).Faint(box.GetFaint()).
		Underline(box.GetUnderline()).UnderlineColor(box.GetUnderlineColor()).Reverse(box.GetReverse())
}

// Look sets how an input's field is framed.
type Look uint8

const (
	// Inset draws the field as a filled well, set into what it's on. Where the
	// well's fill can't show, its text is underlined.
	Inset Look = iota
	// Boxed draws a line around the field, with the label and the counter
	// on its top edge.
	Boxed
	// Underline draws a line under the field.
	Underline
	// Inline draws no frame, for an input within a line of text, for example a
	// prompt.
	Inline
)

var lookNames = [...]string{"inset", "boxed", "underline", "inline"}

// String returns the look's name, such as "boxed".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// DefaultStyles returns the styles for drawing on sc, in the [Inset] look.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Inset) }

// StylesFor returns the styles for drawing on sc in the given look.
func StylesFor(sc style.Scope, look Look) Styles {
	danger := sc.ToneText(style.Danger)
	s := Styles{
		Clear:         "×",
		Mark:          "✗",
		Counter:       sc.Subtle(),
		CounterFull:   sc.ToneText(style.Warning),
		MarkStyle:     danger.Bold(true),
		Label:         sc.Muted(),
		LabelFocused:  sc.Text().Bold(true),
		LabelInvalid:  danger,
		LabelDisabled: sc.Subtle(),
		Error:         danger,
		Hint:          key.Chips(sc, style.Idle),
		AcceptHint:    true,
		Cursor:        tea.Cursor{Shape: tea.CursorBar, Blink: true},
	}

	switch look {
	case Boxed:
		field := func(st style.State) lipgloss.Style {
			return sc.Frame(style.Neutral, st).Foreground(textOf(sc, st)).Padding(0, 1)
		}
		s.Field, s.Focused = field(style.Idle), field(style.Focus)
		s.Invalid, s.InvalidFocused = field(style.Invalid), field(style.Invalid|style.Focus)
		s.Disabled = field(style.Idle).BorderForeground(sc.Line().GetForeground()).Foreground(sc.Subtle().GetForeground())
	case Underline:
		field := func(st style.State) lipgloss.Style {
			line := sc.Field(st).GetBorderTopForeground()
			return sc.Fill().Foreground(textOf(sc, st)).
				Border(lipgloss.NormalBorder(), false, false, true, false).
				BorderForeground(line).BorderBackground(sc.Fill().GetBackground())
		}
		s.Field, s.Focused = field(style.Idle), field(style.Focus)
		s.Invalid, s.InvalidFocused = field(style.Invalid), field(style.Invalid|style.Focus)
		s.Disabled = field(style.Idle).Foreground(sc.Subtle().GetForeground())
	case Inline:
		field := func(st style.State) lipgloss.Style { return sc.Fill().Foreground(textOf(sc, st)) }
		s.Field, s.Focused = field(style.Idle), field(style.Focus)
		s.Invalid, s.InvalidFocused = field(style.Invalid), field(style.Invalid|style.Focus)
		s.Disabled = field(style.Idle).Foreground(sc.Subtle().GetForeground())
	case Inset:
		field := func(st style.State) lipgloss.Style { return sc.Field(st).Padding(0, 1) }
		s.Field, s.Focused = field(style.Idle), field(style.Focus)
		s.Invalid, s.InvalidFocused = field(style.Invalid), field(style.Invalid|style.Focus)
		s.Disabled = field(style.Disabled)
		// A keycap's soft fill doesn't show on the well, so put the key in
		// brackets.
		s.Hint = key.Brackets(sc.Theme().On(style.Inset), style.Idle)
	}

	s.Placeholder = sc.Subtle().Italic(true)
	s.Ghost = sc.Subtle()
	s.Prefix, s.Suffix = sc.Muted(), sc.Muted()
	s.LineNumber, s.LineNumberCurrent, s.Prompt = sc.Subtle(), sc.Text(), sc.Muted()
	s.Literal, s.Slot = sc.Subtle(), sc.Subtle()
	s.Chip, s.ChipDisabled = chipStyles(sc, look)
	s.SegmentActive = sc.Tone(style.Primary, style.Solid, style.Idle).Bold(true)
	s.SegmentInvalid = danger.Bold(true).Underline(true)
	s.SegmentActiveInvalid = sc.Tone(style.Danger, style.Solid, style.Idle).Bold(true)
	if look == Inset && !style.HasColor(sc.ToneText(style.Primary).GetForeground()) {
		// Without color, a focused well is in reverse video, which would hide a
		// segment or a chip that's reversed too.
		s.Chip = s.Chip.Underline(true)
		s.SegmentActive = s.SegmentActive.Underline(true)
		s.SegmentActiveInvalid = s.SegmentActiveInvalid.Underline(true)
	}
	s.ScrollbarHover = bloom.ScrollbarStyle{ThumbStyle: sc.Text()}
	s.ClearStyle, s.ClearHover = sc.Subtle(), sc.Text().Bold(true)
	s.StepUp, s.StepDown = " ▲", "▼"
	s.StepButton, s.StepButtonHover = sc.Subtle(), sc.Text().Bold(true)
	return s
}

// chipStyles returns the styles of a chip in a field on sc, at rest and
// disabled.
func chipStyles(sc style.Scope, look Look) (chip, disabled lipgloss.Style) {
	on, st := sc, style.Idle
	if look == Inset {
		on, st = sc.Theme().On(style.Inset), style.Active // on the well's fill
	}
	if on.SoftShaded(style.Primary, st) {
		chip = on.Tone(style.Primary, style.Soft, st)
		if look == Inset {
			// A focused well can be as strong as a soft fill at rest, which would
			// hide the chip. The stronger fill takes plain text, since the tone's
			// own text is too faint on it.
			chip = chip.Foreground(on.Text().GetForeground())
		}
		return chip, on.Tone(style.Primary, style.Soft, style.Disabled)
	}
	// Without a soft fill, only a solid one sets the chip apart from the text.
	return on.Tone(style.Primary, style.Solid, style.Idle), on.Subtle().Reverse(true)
}

// textOf returns the color of the text of a field in state st, on sc's fill.
func textOf(sc style.Scope, st style.State) color.Color {
	if st.Has(style.Invalid) {
		return sc.ToneText(style.Danger).GetForeground()
	}
	return sc.Text().GetForeground()
}
