// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import "bloomfx.dev/bloom/key"

// ButtonKeyMap holds the keys a [Button] handles while it has focus. The key
// that presses the button from anywhere is separate: see [Button.Key].
type ButtonKeyMap struct {
	// Press presses the button. For a button with [Button.Hold] set, it
	// holds the button instead.
	Press key.Binding
}

// DefaultButtonKeyMap returns enter and space to press.
func DefaultButtonKeyMap() ButtonKeyMap {
	return ButtonKeyMap{
		Press: key.New("button.press", "press", "enter", "space"),
	}
}

// Registered so that a [key.Map] knows the button's IDs.
var _ = key.Register(DefaultButtonKeyMap())

// ChoiceKeyMap holds the keys a [Choice] handles while it has focus. Each
// option's own key is set on the option instead: see [Option.Key]. An
// option's key wins over these, so a "Logs" option with the key "l" takes l
// away from Right.
type ChoiceKeyMap struct {
	// Up and Left choose the option before the chosen one, and Down and
	// Right choose the option after it. They pass over disabled options.
	//
	// Radios and cards take the arrows of both directions, however they are
	// laid out, as radio buttons do. At the first or last option, they leave
	// the key to the nodes around the choice, for example a form that moves
	// to its next field.
	//
	// [Cycle] takes only Left and Right, which wrap around from the last
	// option to the first. It leaves Up and Down to the nodes around it, for
	// example a list of settings.
	Up, Down, Left, Right key.Binding
	// First and Last choose the first or last option that can be chosen.
	First, Last key.Binding
}

// DefaultChoiceKeyMap returns the arrows, and h, j, k and l, to choose the
// option before or after the one chosen, and home and end to choose the
// first or last.
func DefaultChoiceKeyMap() ChoiceKeyMap {
	return ChoiceKeyMap{
		Up:    key.New("choice.up", "previous option", "up", "k").WithGroup("choose").WithOrder(-1),
		Down:  key.New("choice.down", "next option", "down", "j").WithGroup("choose").WithOrder(-1),
		Left:  key.New("choice.left", "previous option", "left", "h").WithGroup("choose").WithOrder(-1),
		Right: key.New("choice.right", "next option", "right", "l").WithGroup("choose").WithOrder(-1),
		First: key.New("choice.first", "first option", "home").WithSecondary(),
		Last:  key.New("choice.last", "last option", "end").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the choice's IDs.
var _ = key.Register(DefaultChoiceKeyMap())

// ToggleKeyMap holds the keys a [Toggle] handles while it has focus.
type ToggleKeyMap struct {
	// Flip checks or unchecks the toggle, or turns a switch on or off.
	Flip key.Binding
}

// DefaultToggleKeyMap returns space to flip. Enter is left to the nodes
// around the toggle, for example a form that submits on it.
func DefaultToggleKeyMap() ToggleKeyMap {
	return ToggleKeyMap{
		Flip: key.New("toggle.flip", "toggle", "space"),
	}
}

// Registered so that a [key.Map] knows the toggle's IDs.
var _ = key.Register(DefaultToggleKeyMap())

// SliderKeyMap holds the keys a [Slider] handles while it has focus.
type SliderKeyMap struct {
	// Left and Right step a slider down and up. A [Slider.Vertical] one takes
	// Down and Up instead. The other two are left to the nodes around the
	// slider, for example a list of settings or the channels of a mixer.
	Left, Right, Down, Up key.Binding
	// BigLess and BigMore take a big step down or up (see [Slider.BigStep]).
	BigLess, BigMore key.Binding
	// Min and Max go to the smallest and the largest value.
	Min, Max key.Binding
	// Next goes on from the start of a range to its end, and Prev goes back.
	// The keys above then move that thumb. At other times, the keys of Next
	// and Prev are left to the program, where tab moves the focus.
	Next, Prev key.Binding
}

// DefaultSliderKeyMap returns the arrows, and h, j, k and l, to step, pgup
// and pgdown for a big step, and home and end to go to the ends. The arrows
// with shift are a big step too. Tab and shift+tab move between the thumbs
// of a range.
func DefaultSliderKeyMap() SliderKeyMap {
	step := func(id, label string, keys ...string) key.Binding {
		return key.New(id, label, keys...).WithGroup("step").WithOrder(-1)
	}
	return SliderKeyMap{
		Left:    step("slider.left", "less", "left", "h"),
		Right:   step("slider.right", "more", "right", "l"),
		Down:    step("slider.down", "less", "down", "j"),
		Up:      step("slider.up", "more", "up", "k"),
		BigLess: step("slider.big-less", "a lot less", "pgdown", "shift+left", "shift+down").WithSecondary(),
		BigMore: step("slider.big-more", "a lot more", "pgup", "shift+right", "shift+up").WithSecondary(),
		Min:     key.New("slider.min", "smallest", "home").WithSecondary(),
		Max:     key.New("slider.max", "largest", "end").WithSecondary(),
		Next:    key.New("slider.next", "end of the range", "tab"),
		Prev:    key.New("slider.prev", "start of the range", "shift+tab"),
	}
}

// Registered so that a [key.Map] knows the slider's IDs.
var _ = key.Register(DefaultSliderKeyMap())

// RatingKeyMap holds the keys a [Rating] handles while it has focus.
type RatingKeyMap struct {
	// Less and More take a step down and up. Up and down are left to the
	// nodes around the rating, for example a form.
	Less, More key.Binding
	// Set picks a score. Its first key is for 1, its second for 2, and so on.
	// Keys past the highest score do nothing.
	Set key.Binding
	// Clear goes back to no score, and Max to the highest.
	Clear, Max key.Binding
}

// DefaultRatingKeyMap returns left and right, and h and l, to step, the
// digits to pick a score, 0, home and backspace to clear it, and end for the
// highest.
func DefaultRatingKeyMap() RatingKeyMap {
	return RatingKeyMap{
		Less:  key.New("rating.less", "less", "left", "h").WithGroup("step").WithOrder(-1),
		More:  key.New("rating.more", "more", "right", "l").WithGroup("step").WithOrder(-1),
		Set:   key.New("rating.set", "rate", "1", "2", "3", "4", "5", "6", "7", "8", "9").WithOrder(-1),
		Clear: key.New("rating.clear", "clear", "0", "home", "backspace").WithSecondary(),
		Max:   key.New("rating.max", "highest", "end").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the rating's IDs.
var _ = key.Register(DefaultRatingKeyMap())
