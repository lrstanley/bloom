// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package colors holds the petals for picking a color.
//
// A [Picker] is a panel with everything to pick a color with. A [Field] is one line
// to type a color in, and opens a picker in a popover:
//
//	brush := colors.NewPicker().SetValue(colors.RGB{R: 0xff, G: 0x6f, B: 0x91}).FocusFrom(&m.focus)
//
//	accent := colors.NewField(nil).Label("Accent").FocusFrom(&m.focus)
//
// A color is an [RGB], which can be given to a Lip Gloss style as it is. [Parse]
// reads one from text, and [Of] makes one of any other color.
//
// # Looks
//
// [Picker.Look] sets what the picker picks with. A [Square] has every saturation
// and brightness of one hue, over a strip with the hues. [Sliders] are a strip for
// each of red, green and blue. A [Grid] is only swatches: those of
// [Picker.Palette], or every hue in several shades.
//
// Each cell of a square or a strip has two colors. A press or a drag changes the
// color to the one under the pointer. The arrows change it in small steps, and
// with shift in large ones. The wheel works too, once the part has the focus.
//
// # Parts
//
// [Picker.Parts] sets what else shows:
//
//   - [Swatches] are the colors of the theme or of [Picker.Palette], and under them
//     those picked last (see [Picker.Recent]).
//   - [Inputs] are the color in hexadecimal, as RGB and as HSL, to type or paste
//     in.
//   - [Readable] is how well text in the color can be read on the page, or on the
//     background of [Picker.Against], as the ratio and the grade of WCAG.
//   - [Depths] are what the color becomes in terminals with 256 colors and with 16,
//     and how different that looks (ΔE), up to 100. Below 2, nobody can tell.
//
// They all follow the color, whichever part changes it. They go beside the look,
// or under it where there's too little room.
//
// # Changes
//
// A [ChangeMsg] follows each change. During a drag its Done is false, so that slow
// work can wait for the end. Enter picks the color, which sends a [PickMsg] and
// adds it to the [Recent] colors. So does a click on a swatch of a Grid. OnChange
// and OnPick replace the messages with functions.
//
// Each part of a picker takes the focus on its own, so tab moves between them.
// That needs the model's focus, from [Picker.FocusFrom]. The picker and the field
// also need every message that the program gets, after the Root has had it:
//
//	cmd, _ := m.brush.Update(msg, m.ui.Frame())
//
// # Fields
//
// A click on the sample at the end of a [Field] opens its popover, and so does
// space. The field follows the picker while it's open. Enter, a click outside, and
// moving the focus away keep the color. Esc goes back to the one from before:
//
//	╭─ Accent ─────────────╮
//	│ #ff6f91          ███ │
//	╰──────────────────────╯
//
// The picker given to [NewField] decides what's in the popover. [Field.Validate]
// can turn colors away, for example those with too little [Contrast].
//
// # Fewer colors
//
// The terminal shows the nearest colors it has, so with 16 the square is in
// bands. The inputs and the thumb still tell exactly what the color is. Without
// colors, the square and the swatches are gray blocks that are as bright as
// their colors (see [PickerStyles]).
//
// # Keys
//
// These are the picker's bindings in [DefaultPickerKeyMap], by ID. They're beside
// those of its inputs in [input.DefaultMaskedKeyMap]:
//
//	colorpicker.left       left, h         less saturation, a lower value in a strip, or the swatch before
//	colorpicker.right      right, l        more saturation, a higher value in a strip, or the swatch after
//	colorpicker.up         up, k           brighter, or the swatch above
//	colorpicker.down       down, j         darker, or the swatch below
//	colorpicker.big-left   shift+left, H   a large step left
//	colorpicker.big-right  shift+right, L  a large step right
//	colorpicker.big-up     shift+up, K     a large step up
//	colorpicker.big-down   shift+down, J   a large step down
//	colorpicker.first      home            the start of a strip, or the first swatch
//	colorpicker.last       end             the end of a strip, or the last swatch
//	colorpicker.hue-less   [               turn the hue back, from the square
//	colorpicker.hue-more   ]               turn the hue on, from the square
//	colorpicker.take       space           take the color of the swatch
//	colorpicker.pick       enter           pick the color, or that of the swatch
//
// These are the field's bindings in [DefaultFieldKeyMap], beside those of its input:
//
//	colorfield.open    space, alt+down  open the picker, or close it
//	colorfield.cancel  esc              close it and go back to the color before
package colors
