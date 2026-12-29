// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import "bloomfx.dev/bloom/key"

// KeyMap is the keys of a [Float] or a [Popover]. They work while it is open.
type KeyMap struct {
	// Close closes the float, and gives the focus back to what had it when
	// the float opened.
	Close key.Binding
}

// DefaultKeyMap returns the float's default keys, where esc closes it.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Close: key.New("overlay.close", "close", "esc"),
	}
}

// DialogKeyMap is the keys of a [Dialog]. They work while the dialog is
// open. The keys of its actions are set with [Dialog.Action].
type DialogKeyMap struct {
	// Close backs out of the dialog. It's shown on the button that does.
	Close key.Binding
	// Submit presses the main action from the dialog's input, whose own
	// submit key does too. Where neither the input nor a button has the
	// focus, it presses the button that the focus starts on.
	Submit key.Binding
	// Prev and Next move the focus between the buttons, while one has it.
	Prev, Next key.Binding
	// Up, Down, PageUp and PageDown scroll the text, if it doesn't all fit.
	Up, Down, PageUp, PageDown key.Binding
}

// DefaultDialogKeyMap returns the dialog's default keys.
func DefaultDialogKeyMap() DialogKeyMap {
	return DialogKeyMap{
		Close:    key.New("dialog.close", "close", "esc"),
		Submit:   key.New("dialog.submit", "submit", "enter"),
		Prev:     key.New("dialog.prev", "previous button", "left").WithHidden(),
		Next:     key.New("dialog.next", "next button", "right").WithHidden(),
		Up:       key.New("dialog.up", "scroll up", "up").WithGroup("scroll"),
		Down:     key.New("dialog.down", "scroll down", "down").WithGroup("scroll"),
		PageUp:   key.New("dialog.page-up", "scroll up a page", "pgup").WithHidden(),
		PageDown: key.New("dialog.page-down", "scroll down a page", "pgdown").WithHidden(),
	}
}

var (
	_ = key.Register(DefaultKeyMap())
	_ = key.Register(DefaultDialogKeyMap())
)
