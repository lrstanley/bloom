// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"image/color"
	"slices"
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/overlay"
	"charm.land/lipgloss/v2"
)

// Look is what a [Picker] picks the color with.
type Look uint8

const (
	// Square is a square of every saturation and value of one hue, over a strip of
	// the hues.
	Square Look = iota
	// Sliders is a strip for each of red, green and blue.
	Sliders
	// Grid is only swatches: those of [Picker.Palette], or without one, every hue
	// in several shades. A click on one picks it.
	Grid
)

var lookNames = [...]string{"square", "sliders", "grid"}

// String returns the look's name, such as "square".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, from [Square] to [Grid].
func Looks() []Look { return []Look{Square, Sliders, Grid} }

// Part is a part of a [Picker] beside what its [Look] picks with.
type Part uint8

const (
	// Swatches is the palette and the recent colors.
	Swatches Part = iota
	// Inputs is the color in hexadecimal, as RGB and as HSL, to type in.
	Inputs
	// Readable is how well text in the color can be read on the background, as
	// the contrast ratio and the grade of WCAG.
	Readable
	// Depths is what the color becomes in terminals with 256 colors and with 16.
	Depths
)

const allParts = 1<<Swatches | 1<<Inputs | 1<<Readable | 1<<Depths

// PickerStyles holds how a [Picker] looks. Make them from a theme with
// [DefaultPickerStyles].
type PickerStyles struct {
	// Thumb marks the color in the square and the strips, and ThumbFocused marks
	// it in the one that has the focus. Each is one cell wide. It's drawn on the
	// color itself, in black or white.
	Thumb, ThumbFocused string
	// Shaded draws each color as the shade of gray blocks that's as bright, for
	// terminals without colors.
	Shaded bool

	// Swatches is the palette of a picker without [Picker.Palette], unless it's
	// a [Grid].
	Swatches []RGB
	// Page is the background that the contrast is measured against without
	// [Picker.Against], or nil if it isn't known.
	Page color.Color

	// Check marks the swatch of the picker's color. It's one cell wide.
	Check string
	// CursorOpen and CursorClose go on either side of the swatch that the cursor
	// is on, each one cell wide, in Cursor. They show while the swatches have the
	// focus.
	CursorOpen, CursorClose string
	Cursor                  lipgloss.Style

	// Label styles the names of the strips, of the inputs and of the other parts,
	// LabelFocused the name of what has the focus, and LabelDisabled all of them
	// while the picker is disabled.
	Label, LabelFocused, LabelDisabled lipgloss.Style
	// Value styles the number beside a strip, and Note what the color becomes with
	// fewer colors.
	Value, Note lipgloss.Style
	// Pass, Partial and Fail style the grade of the contrast: readable, readable
	// only if it's large, and not readable.
	Pass, Partial, Fail lipgloss.Style

	// Input styles the inputs.
	Input input.Styles
	// Gap is how many cells there are between the two columns.
	Gap int
}

// DefaultPickerStyles returns the styles of a picker for drawing on sc.
func DefaultPickerStyles(sc style.Scope) PickerStyles {
	p := sc.Theme().Palette()
	return PickerStyles{
		Thumb: "○", ThumbFocused: "◉",
		Shaded:   p.Depth == style.DepthNone,
		Swatches: toneSwatches(sc),
		Page:     pageOf(&p),

		Check:      "✓",
		CursorOpen: "[", CursorClose: "]",
		Cursor: sc.ToneText(style.Primary).Bold(true),

		Label:         sc.Muted(),
		LabelFocused:  style.Focused(sc.Text()),
		LabelDisabled: sc.Subtle(),
		Value:         sc.Text(),
		Note:          sc.Muted(),
		Pass:          sc.ToneText(style.Success),
		Partial:       sc.ToneText(style.Warning),
		Fail:          sc.ToneText(style.Danger),

		Input: input.StylesFor(sc, input.Inset),
		Gap:   3,
	}
}

// toneSwatches returns the colors of the theme's tones. If the theme has only the
// terminal's 16 colors, whose values aren't known, they're one row of [spectrum].
func toneSwatches(sc style.Scope) []RGB {
	tones := blend.Tones(sc, style.Tones())
	if !blend.Mixable(tones...) {
		return spectrum[3*gridColumns : 4*gridColumns]
	}
	var out []RGB
	for _, c := range tones {
		if c := Of(c); !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// pageOf returns the color of the page's background, or nil if it isn't known.
func pageOf(p *style.Palette) color.Color {
	for _, c := range []color.Color{p.Background.Fill.Color, p.Page} {
		if style.HasColor(c) && blend.Mixable(c) {
			return c
		}
	}
	return nil
}

// FieldStyles holds how a [Field] looks: its input, and the popover with its
// picker. Make them from a theme with [DefaultFieldStyles] or [FieldStylesFor].
type FieldStyles struct {
	// Styles styles the field, as that of an [input.Masked]. Its Focused style is
	// used while the field has the focus or is open.
	input.Styles

	// Picker styles the picker in the popover.
	Picker PickerStyles
	// Float holds the popover's box, and how it opens and closes.
	Float overlay.Styles
}

// DefaultFieldStyles returns the styles of a field in the [input.Inset] look, for
// drawing on sc.
func DefaultFieldStyles(sc style.Scope) FieldStyles { return FieldStylesFor(sc, input.Inset) }

// FieldStylesFor returns the styles of a field in look, for drawing on sc. The
// popover is on the [style.Overlay] layer, whose shade sets it apart. Where the
// shade can't show, it has a line around it.
func FieldStylesFor(sc style.Scope, look input.Look) FieldStyles {
	over := sc.Theme().On(style.Overlay)
	float := overlay.DefaultStyles(sc.Theme())
	if blend.Same(over.Fill().GetBackground(), sc.Fill().GetBackground()) {
		// The field is on the overlay layer itself, for example in a dialog.
		float.Box = over.Frame(style.Neutral, style.Idle)
	}
	float.Box = float.Box.Padding(0, 1)
	return FieldStyles{
		Styles: input.StylesFor(sc, look),
		Picker: DefaultPickerStyles(over),
		Float:  float,
	}
}
