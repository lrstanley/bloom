// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Stepper sets which buttons of a [Number] step it, and where they go.
type Stepper uint8

const (
	// Sides puts a − button before the number and a + button after it, with the
	// number centered between them.
	Sides Stepper = iota
	// Stacked puts ▲ over ▼ after the number. They go on the field's border
	// where it has one. Otherwise the field is two rows tall.
	Stacked
	// Arrows puts the number between ‹ and ›, centered, for example for a row
	// in a list of settings. The left and right keys step it, and up and down
	// are left to the list.
	Arrows
	// Bare has no buttons. A ↕ after the number shows that it can be stepped.
	Bare
)

var stepperNames = [...]string{"sides", "stacked", "arrows", "bare"}

// String returns the stepper's name, such as "stacked".
func (s Stepper) String() string {
	if int(s) < len(stepperNames) {
		return stepperNames[s]
	}
	return "stepper(" + strconv.Itoa(int(s)) + ")"
}

// NumberStyles holds how a [Number] looks. Make one from a theme with
// [NumberStylesFor].
type NumberStyles struct {
	// FieldStyles styles the field, its label and its error. The buttons are
	// inside the field. Mark goes after it. The styles of the placeholder and
	// the clear button aren't used.
	FieldStyles

	// Stepper is where the buttons go.
	Stepper Stepper
	// Less and More are the text of the buttons, with the space around it. A
	// click anywhere on that space counts.
	Less, More string
	// Button styles the buttons, ButtonHover under the pointer, ButtonActive
	// while held down, and ButtonDisabled at a bound or while the input is
	// disabled. Each is drawn onto the field's fill.
	Button, ButtonHover, ButtonActive, ButtonDisabled lipgloss.Style
	// Hint goes at the end of the field, in HintStyle. Empty draws none.
	Hint      string
	HintStyle lipgloss.Style

	// Value styles the number. ValueFocused styles it while the input has focus
	// and the number isn't being edited, when typing replaces it. Each is drawn
	// onto the field's fill.
	Value, ValueFocused lipgloss.Style
	// Suffix styles the text after the number.
	Suffix lipgloss.Style
	// Align is where the number and its suffix go in a field that's wider than
	// they are.
	Align lipgloss.Position
	// Indent is how many cells go before the number, on top of that.
	Indent int
	// MinWidth is the least width of a number that has no [Number.Width] and
	// isn't bounded on both sides.
	MinWidth int

	// TrackDone and TrackRest are the characters that [Number.Track] is drawn
	// with, before and after Knob. Each is one cell wide.
	TrackDone, TrackRest, Knob                string
	TrackDoneStyle, TrackRestStyle, KnobStyle lipgloss.Style

	// Cursor sets the shape, blink and color of the terminal's own cursor,
	// which is shown at the caret while the number is being edited. A nil color
	// uses the terminal's. The input sets the position itself.
	Cursor tea.Cursor
}

// NumberStylesFor returns the styles of a [Number] for drawing on sc, with
// the field in the given look, and the given buttons.
func NumberStylesFor(sc style.Scope, look Look, stepper Stepper) NumberStyles {
	base := StylesFor(sc, look)
	tone := sc.ToneText(style.Primary)
	s := NumberStyles{
		FieldStyles: base.FieldStyles,
		Stepper:     stepper,
		HintStyle:   sc.Subtle(),
		Suffix:      base.Suffix,
		Indent:      1,
		MinWidth:    8,

		TrackDone:      "━",
		TrackRest:      "─",
		Knob:           "●",
		TrackDoneStyle: tone,
		TrackRestStyle: sc.Line(),
		KnobStyle:      sc.Text().Bold(true),
		Cursor:         base.Cursor,
	}
	// The buttons go right up to the frame.
	for _, box := range []*lipgloss.Style{&s.Field, &s.Focused, &s.Invalid, &s.InvalidFocused, &s.Disabled} {
		*box = box.Padding(0)
	}

	// In a well, the buttons have a fill of their own.
	v := style.Ghost
	if look == Inset {
		v = style.Solid
	}
	button := func(st style.State) lipgloss.Style { return sc.Tone(style.Neutral, v, st) }
	switch stepper {
	case Sides:
		s.Less, s.More = " − ", " + "
		s.Align = lipgloss.Center
	case Stacked:
		s.Less, s.More = " ▼ ", " ▲ "
	case Arrows:
		s.Less, s.More = " ‹", "› "
		s.Align = lipgloss.Center
		button = func(st style.State) lipgloss.Style {
			switch {
			case st.Has(style.Disabled):
				return sc.Subtle()
			case st.Has(style.Hover), st.Has(style.Active):
				return tone.Bold(true)
			}
			return tone
		}
	case Bare:
		s.Hint = "↕ "
	}
	if look == Inline {
		s.MinWidth = 1
		s.Less, s.More, s.Hint = strings.TrimSpace(s.Less), strings.TrimSpace(s.More), strings.TrimSpace(s.Hint)
		if stepper == Stacked || stepper == Bare {
			s.Indent = 0
		}
	}
	s.Button, s.ButtonHover = button(style.Idle), button(style.Hover)
	s.ButtonActive, s.ButtonDisabled = button(style.Active), button(style.Disabled)

	if stepper == Arrows {
		// Only the left and right keys are taken, so it's marked as other
		// controls are, rather than as text about to be replaced.
		s.Value = lipgloss.NewStyle().Bold(true)
		s.ValueFocused = style.Focused(s.Value)
		return s
	}
	s.ValueFocused = sc.Row(style.Selected | style.Focus)
	if !style.HasColor(s.ValueFocused.GetBackground()) {
		s.ValueFocused = lipgloss.NewStyle().Reverse(true)
	}
	return s
}
