// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/petals/input/textedit"

	"bloomfx.dev/bloom/key"
)

// TextKeyMap holds the keys that a [Text] handles.
type TextKeyMap struct {
	// Edit holds the keys that move the caret and edit (see
	// [textedit.DefaultKeyMap]).
	Edit textedit.KeyMap
	// Accept accepts the ghost text, while there is any. Edit's Right and
	// LineEnd accept it too when the caret is at the end of the value.
	Accept key.Binding
	// Submit checks the value, and sends a [SubmitMsg] if it's valid.
	Submit key.Binding
	// Clear empties a [Text.Clearable] input that has a value.
	Clear key.Binding
	// Older and Newer go back and forward through the values submitted before,
	// in an input with a [Text.History].
	Older, Newer key.Binding
}

// DefaultTextKeyMap returns the default editing keys, with tab to accept
// ghost text, enter to submit, esc to clear, and up and down to go through
// the history.
func DefaultTextKeyMap() TextKeyMap {
	return TextKeyMap{
		Edit:   textedit.DefaultKeyMap(),
		Accept: key.New("input.accept", "accept", "tab"),
		Submit: key.New("input.submit", "submit", "enter"),
		Clear:  key.New("input.clear", "clear", "esc"),
		Older:  key.New("input.older", "older", "up").WithGroup("history").WithSecondary(),
		Newer:  key.New("input.newer", "newer", "down").WithGroup("history").WithSecondary(),
	}
}

// Registering the keys lets a [key.Map] recognize the input's IDs.
var _ = key.Register(DefaultTextKeyMap())

// AreaKeyMap holds the keys that an [Area] handles.
type AreaKeyMap struct {
	// Edit holds the keys that move the caret and edit, including enter to
	// start a new line (see [textedit.DefaultKeyMap]).
	Edit textedit.KeyMap
	// Submit checks the value, and sends a [SubmitMsg] if it's valid. It comes
	// before Edit's keys. If it's bound to enter, enter no longer starts a new
	// line.
	Submit key.Binding
	// Older and Newer go back and forward through the values submitted before,
	// in an area with an [Area.History]. Older works only on the first row of
	// the text, and Newer only on the last. On other rows, their keys go to
	// Edit.
	Older, Newer key.Binding
}

// DefaultAreaKeyMap returns the default editing keys, with alt+enter to
// submit, and up and down to go through the history. Ctrl+enter submits too,
// in terminals that can tell it apart from enter.
func DefaultAreaKeyMap() AreaKeyMap {
	return AreaKeyMap{
		Edit:   textedit.DefaultKeyMap(),
		Submit: key.New("area.submit", "submit", "alt+enter", "ctrl+enter"),
		Older:  key.New("area.older", "older", "up").WithGroup("history").WithSecondary(),
		Newer:  key.New("area.newer", "newer", "down").WithGroup("history").WithSecondary(),
	}
}

// Registering the keys lets a [key.Map] recognize the area's IDs.
var _ = key.Register(DefaultAreaKeyMap())

// PINKeyMap holds the keys that a [PIN] handles.
type PINKeyMap struct {
	// Edit holds the keys that move between the cells and delete (see
	// [textedit.DefaultKeyMap]). A PIN has no selection, so the default
	// turns off its Select keys and Cut.
	Edit textedit.KeyMap
	// Submit checks the code, and sends a [SubmitMsg] if it's whole and valid.
	Submit key.Binding
}

// DefaultPINKeyMap returns the default editing keys, with those that select,
// cut or move by words turned off, and enter to submit.
func DefaultPINKeyMap() PINKeyMap {
	k := textedit.DefaultKeyMap()
	for _, b := range []*key.Binding{
		&k.WordLeft, &k.WordRight,
		&k.SelectLeft, &k.SelectRight, &k.SelectWordLeft, &k.SelectWordRight,
		&k.SelectLineStart, &k.SelectLineEnd, &k.SelectAll, &k.Cut,
	} {
		*b = b.WithDisabled(true)
	}
	return PINKeyMap{Edit: k, Submit: key.New("pin.submit", "submit", "enter")}
}

// Registering the keys lets a [key.Map] recognize the PIN's IDs.
var _ = key.Register(DefaultPINKeyMap())

// SecretKeyMap holds the keys that a [Secret] handles.
type SecretKeyMap struct {
	// Edit holds the keys that move the caret and edit (see
	// [textedit.DefaultKeyMap]). Those that move, select, undo and redo do
	// something only while the value is revealed.
	Edit textedit.KeyMap
	// Reveal shows the value, or hides it again.
	Reveal key.Binding
	// Copy copies the value of a [Secret.Copyable] input, revealed or not.
	Copy key.Binding
	// Submit checks the value, and sends a [SecretSubmitMsg] if it's valid.
	Submit key.Binding
	// Clear empties a [Secret.Clearable] input that has a value.
	Clear key.Binding
}

// DefaultSecretKeyMap returns the default editing keys, with ctrl+r to
// reveal and hide, alt+c to copy, enter to submit, and esc to clear. Submit
// and Clear have the same IDs as in [DefaultTextKeyMap], so rebinding one
// rebinds it for both.
func DefaultSecretKeyMap() SecretKeyMap {
	t := DefaultTextKeyMap()
	return SecretKeyMap{
		Edit:   t.Edit,
		Reveal: key.New("input.reveal", "show/hide", "ctrl+r"),
		Copy:   key.New("input.copy", "copy", "alt+c"),
		Submit: t.Submit,
		Clear:  t.Clear,
	}
}

// Registering the keys lets a [key.Map] recognize the secret's IDs.
var _ = key.Register(DefaultSecretKeyMap())

// NumberKeyMap holds the keys that a [Number] handles.
type NumberKeyMap struct {
	// Up and Down add and take away a step, and BigUp and BigDown a big step
	// (see [Number.BigStep]).
	//
	// With the [Arrows] stepper, Left, Right, BigLeft and BigRight do so
	// instead, unless a number is being typed. Up and Down are then left to the
	// nodes around the input, for example a list of settings.
	Up, Down, BigUp, BigDown       key.Binding
	Left, Right, BigLeft, BigRight key.Binding
	// Submit ends an edit and checks the number, and sends a [NumberSubmitMsg]
	// if it's valid.
	Submit key.Binding
	// Cancel ends an edit and brings back the number from before it. At other
	// times, the key is left to the nodes around the input.
	Cancel key.Binding
	// Edit holds the keys that move the caret and edit (see
	// [textedit.DefaultKeyMap]).
	Edit textedit.KeyMap
}

// DefaultNumberKeyMap returns the arrows to step, with shift for a big step,
// enter to submit, esc to cancel, and the default editing keys. Pgup and
// pgdown are a big step too.
func DefaultNumberKeyMap() NumberKeyMap {
	step := func(id, label string, keys ...string) key.Binding {
		return key.New(id, label, keys...).WithGroup("step").WithOrder(-1)
	}
	return NumberKeyMap{
		Up:       step("number.up", "more", "up"),
		Down:     step("number.down", "less", "down"),
		BigUp:    step("number.big-up", "a lot more", "shift+up", "pgup").WithSecondary(),
		BigDown:  step("number.big-down", "a lot less", "shift+down", "pgdown").WithSecondary(),
		Left:     step("number.left", "less", "left"),
		Right:    step("number.right", "more", "right"),
		BigLeft:  step("number.big-left", "a lot less", "shift+left").WithSecondary(),
		BigRight: step("number.big-right", "a lot more", "shift+right").WithSecondary(),
		Submit:   key.New("number.submit", "submit", "enter"),
		Cancel:   key.New("number.cancel", "cancel", "esc"),
		Edit:     textedit.DefaultKeyMap(),
	}
}

// Registering the keys lets a [key.Map] recognize the number's IDs.
var _ = key.Register(DefaultNumberKeyMap())

// MaskedKeyMap holds the keys that a [Masked] handles.
type MaskedKeyMap struct {
	// Edit holds the keys that move between segments and edit them. Those that
	// move by a character or a word move by a segment, and those that delete a
	// word empty one. The keys that cut or extend a selection, and those of
	// a multiline text, do nothing here, except SelectAll.
	Edit textedit.KeyMap
	// Up and Down add 1 to the number in the segment and take 1 away, or go to
	// the next and the previous of its Choices. BigUp and BigDown step by 10.
	// A segment with neither a range nor Choices leaves their keys to the
	// program.
	Up, Down, BigUp, BigDown key.Binding
	// Submit checks the value, and sends a [SubmitMsg] if it's valid.
	Submit key.Binding
	// Clear empties a [Masked.Clearable] input that has a segment filled in.
	Clear key.Binding
}

// DefaultMaskedKeyMap returns the default editing keys, with up and down to
// step a segment, with shift to step it by 10, enter to submit, and esc to
// clear. Pgup and pgdown step by 10 too.
func DefaultMaskedKeyMap() MaskedKeyMap {
	step := func(id, label string, keys ...string) key.Binding {
		return key.New(id, label, keys...).WithGroup("step").WithOrder(-1)
	}
	return MaskedKeyMap{
		Edit:    textedit.DefaultKeyMap(),
		Up:      step("masked.up", "more", "up"),
		Down:    step("masked.down", "less", "down"),
		BigUp:   step("masked.big-up", "a lot more", "shift+up", "pgup").WithSecondary(),
		BigDown: step("masked.big-down", "a lot less", "shift+down", "pgdown").WithSecondary(),
		Submit:  key.New("masked.submit", "submit", "enter"),
		Clear:   key.New("masked.clear", "clear", "esc"),
	}
}

// Registering the keys lets a [key.Map] recognize the masked input's IDs.
var _ = key.Register(DefaultMaskedKeyMap())

// EditableKeyMap holds the keys that an [Editable] handles.
type EditableKeyMap struct {
	// Start starts an edit.
	Start key.Binding
	// Submit ends an edit and takes the new value, if it's valid.
	Submit key.Binding
	// Cancel ends an edit and leaves the value as it was.
	Cancel key.Binding
	// Edit holds the keys that move the caret and edit (see
	// [textedit.DefaultKeyMap]).
	Edit textedit.KeyMap
}

// DefaultEditableKeyMap returns enter and f2 to start an edit, enter to submit
// it, esc to cancel it, and the default editing keys.
func DefaultEditableKeyMap() EditableKeyMap {
	return EditableKeyMap{
		Start:  key.New("editable.start", "edit", "enter", "f2"),
		Submit: key.New("editable.submit", "save", "enter"),
		Cancel: key.New("editable.cancel", "cancel", "esc"),
		Edit:   textedit.DefaultKeyMap(),
	}
}

// Registering the keys lets a [key.Map] recognize the editable's IDs.
var _ = key.Register(DefaultEditableKeyMap())
