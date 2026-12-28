// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// PINStyles holds how a [PIN] looks. Make one from a theme with
// [PINStylesFor].
type PINStyles struct {
	// FieldStyles styles the cells, the label and the error. Field, Focused,
	// Invalid, InvalidFocused and Disabled are each the box around one cell.
	// The focused ones are for the current cell, while the input has focus.
	//
	// The label goes above the cells, and Mark after the last one. Placeholder
	// styles what [PIN.Placeholder] puts in each empty cell. The styles of the
	// clear button aren't used.
	FieldStyles

	// Width is how many cells of the terminal the inside of each cell takes.
	// Its character is in the middle.
	Width int
	// Gap is how many columns are between the cells, and around a separator.
	Gap int
	// Mask is shown in place of each character of a [PIN.Mask] input.
	Mask string
	// Separator goes between the groups of [PIN.Group], in SeparatorStyle.
	Separator      string
	SeparatorStyle lipgloss.Style

	// Shake is how the cells shake when a code is turned away. They clear when
	// it ends. If it may not move, the cells stay still for as long, in their
	// invalid style. If it's the zero value, they clear at once.
	Shake style.Transition

	// Cursor sets the shape, blink and color of the terminal's own cursor,
	// which is shown in the current cell while the input has focus. A nil color
	// uses the terminal's. The input sets the position itself.
	Cursor tea.Cursor
}

// PINStylesFor returns the styles of a [PIN] for drawing on sc, with each
// cell in the given look:
//
//   - [Inset] is a filled well.
//   - [Boxed] is a box, three rows tall.
//   - [Underline] is a line under the character, on a row of its own.
//   - [Inline] is an underlined slot, one row tall.
func PINStylesFor(sc style.Scope, look Look) PINStyles {
	base := StylesFor(sc, look)
	s := PINStyles{
		FieldStyles:    base.FieldStyles,
		Width:          3,
		Gap:            1,
		Mask:           "•",
		Separator:      "–",
		SeparatorStyle: sc.Subtle(),
		Shake:          sc.Theme().Motion(style.MotionFeedback),
		Cursor:         base.Cursor,
	}
	// The code that was turned away shows until the shake ends. Take twice as
	// long as other feedback, so that it can be seen.
	s.Shake.Duration *= 2
	s.Placeholder = sc.Subtle()
	if look == Boxed {
		s.Width = 1
	}
	for _, box := range []*lipgloss.Style{&s.Field, &s.Focused, &s.Invalid, &s.InvalidFocused, &s.Disabled} {
		*box = box.Padding(0)
		if look == Inline {
			*box = box.Underline(true)
		}
	}
	if look == Inline {
		// The slot's line takes the color that a border would have.
		primary, danger := sc.ToneText(style.Primary).GetForeground(), sc.ToneText(style.Danger).GetForeground()
		s.Focused = s.Focused.UnderlineColor(primary)
		s.Invalid, s.InvalidFocused = s.Invalid.UnderlineColor(danger), s.InvalidFocused.UnderlineColor(danger)
	}
	return s
}
