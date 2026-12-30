// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import "bloomfx.dev/bloom/key"

// PickerKeyMap holds the keys that a [Picker] handles, beside those of its inputs
// (see [bloomfx.dev/petals/input.MaskedKeyMap]). They go to the part of the picker
// that has the focus.
type PickerKeyMap struct {
	// Left, Right, Up and Down change the color in the square by one percent.
	// In a strip, Left and Right change it by one degree, or by one of the 256
	// values of a channel. Among the swatches, they move the cursor.
	Left, Right, Up, Down key.Binding
	// BigLeft, BigRight, BigUp and BigDown go ten times as far, or by 16 in
	// a channel.
	BigLeft, BigRight, BigUp, BigDown key.Binding
	// First and Last go to the ends of a strip, or to the first and the last
	// swatch.
	First, Last key.Binding
	// HueLess and HueMore turn the hue from the square, without going to the
	// strip.
	HueLess, HueMore key.Binding
	// Take takes the color of the swatch under the cursor.
	Take key.Binding
	// Pick settles on the color. On a swatch, it takes its color first. It closes
	// the popover of a [Field].
	Pick key.Binding
}

// DefaultPickerKeyMap returns the arrows and h, j, k and l to change the color,
// and with shift in large steps, home and end for the ends, [ and ] for the hue,
// space to take a swatch, and enter to pick.
func DefaultPickerKeyMap() PickerKeyMap {
	return PickerKeyMap{
		Left:     key.New("colorpicker.left", "less", "left", "h").WithHelp("←/h").WithGroup("change").WithOrder(-1),
		Right:    key.New("colorpicker.right", "more", "right", "l").WithHelp("→/l").WithGroup("change").WithOrder(-1),
		Up:       key.New("colorpicker.up", "up", "up", "k").WithHelp("↑/k").WithGroup("change").WithOrder(-1),
		Down:     key.New("colorpicker.down", "down", "down", "j").WithHelp("↓/j").WithGroup("change").WithOrder(-1),
		BigLeft:  key.New("colorpicker.big-left", "a lot less", "shift+left", "H").WithSecondary(),
		BigRight: key.New("colorpicker.big-right", "a lot more", "shift+right", "L").WithSecondary(),
		BigUp:    key.New("colorpicker.big-up", "a lot brighter", "shift+up", "K").WithSecondary(),
		BigDown:  key.New("colorpicker.big-down", "a lot darker", "shift+down", "J").WithSecondary(),
		First:    key.New("colorpicker.first", "first", "home").WithSecondary(),
		Last:     key.New("colorpicker.last", "last", "end").WithSecondary(),
		HueLess:  key.New("colorpicker.hue-less", "previous hue", "[").WithGroup("hue"),
		HueMore:  key.New("colorpicker.hue-more", "next hue", "]").WithGroup("hue"),
		Take:     key.New("colorpicker.take", "take the swatch", "space"),
		Pick:     key.New("colorpicker.pick", "pick", "enter"),
	}
}

// FieldKeyMap holds the keys of a [Field] that it handles before those of its
// input (see [bloomfx.dev/petals/input.MaskedKeyMap]), and Cancel, which is for
// its popover. The other keys of the popover are the picker's.
type FieldKeyMap struct {
	// Open opens the picker.
	Open key.Binding
	// Cancel closes the picker, and goes back to the color from before.
	Cancel key.Binding
}

// DefaultFieldKeyMap returns space and alt+down to open the picker, and esc to
// cancel.
func DefaultFieldKeyMap() FieldKeyMap {
	return FieldKeyMap{
		Open:   key.New("colorfield.open", "pick a color", "space", "alt+down"),
		Cancel: key.New("colorfield.cancel", "cancel", "esc"),
	}
}

// Registering the keys lets a [key.Map] recognize their IDs.
var (
	_ = key.Register(DefaultPickerKeyMap())
	_ = key.Register(DefaultFieldKeyMap())
)
