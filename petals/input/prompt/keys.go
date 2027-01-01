// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"

	"bloomfx.dev/bloom/key"
)

// KeyMap holds the keys of a [Model].
type KeyMap struct {
	// Edit holds the keys that move the caret and edit (see
	// [textedit.DefaultKeyMap]). Its Newline starts a line, since enter sends.
	Edit textedit.KeyMap
	// Submit sends the message, or while the program is busy, queues it. With
	// nothing to send, it sends the first message of a paused queue.
	Submit key.Binding
	// Stop asks the program to stop, while it's busy.
	Stop key.Binding
	// Mode goes to the next of the [Model.Modes].
	Mode key.Binding
	// Badge does what a click on the badge does (see [Model.OnBadge]).
	Badge key.Binding
	// Detach removes the last attachment, with the caret at the start of the text.
	Detach key.Binding
	// EditQueued takes the last message back out of the queue, while there's
	// nothing else in the composer.
	EditQueued key.Binding
	// Older and Newer go back and forward through the messages sent before (see
	// [Model.History]), from the first and the last row of the text.
	Older, Newer key.Binding

	// Next and Prev move the menu's cursor, while it's open.
	Next, Prev key.Binding
	// Accept takes the suggestion under the menu's cursor. Submit does too, and
	// then sends a command that needs nothing else.
	Accept key.Binding
	// Close closes the menu, until another word is typed.
	Close key.Binding
}

// DefaultKeyMap returns the default editing keys, with enter to send, and shift+enter,
// alt+enter or ctrl+j to start a line. Not all terminals can tell shift+enter apart
// from enter.
func DefaultKeyMap() KeyMap {
	area := input.DefaultAreaKeyMap()
	area.Edit.Newline = key.New("prompt.newline", "newline", "shift+enter", "alt+enter", "ctrl+j")
	menu := func(id, label string, keys ...string) key.Binding {
		return key.New(id, label, keys...).WithGroup("suggestions").WithOrder(-1)
	}
	return KeyMap{
		Edit:       area.Edit,
		Submit:     key.New("prompt.submit", "send", "enter"),
		Stop:       key.New("prompt.stop", "stop", "esc").WithWeight(1),
		Mode:       key.New("prompt.mode", "mode", "shift+tab"),
		Badge:      key.New("prompt.badge", "model", "alt+p").WithSecondary(),
		Detach:     key.New("prompt.detach", "remove attachment", "backspace").WithSecondary(),
		EditQueued: key.New("prompt.edit-queued", "edit queued", "up"),
		Older:      area.Older,
		Newer:      area.Newer,
		Next:       menu("prompt.next", "next", "down", "ctrl+n"),
		Prev:       menu("prompt.prev", "previous", "up", "ctrl+p"),
		Accept:     key.New("prompt.accept", "accept", "tab"),
		Close:      key.New("prompt.close", "close", "esc"),
	}
}

// Registering the keys lets a [key.Map] recognize the IDs.
var _ = key.Register(DefaultKeyMap())
