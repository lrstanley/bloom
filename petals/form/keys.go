// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package form

import (
	"strings"

	"bloomfx.dev/bloom/key"
)

// KeyMap holds the keys that a [Form] handles. They work while the focus is in
// the form, after the keys of the control that has it.
type KeyMap struct {
	// Advance checks the field and moves on to the next one. At the last one it
	// goes to the next page, or submits. A control that uses the key itself, such
	// as a select that opens with it, keeps it.
	Advance key.Binding
	// Submit goes to the next page, or submits the form, from any field.
	Submit key.Binding
	// NextPage and PrevPage turn the pages of a wizard. NextPage checks the page
	// first.
	NextPage key.Binding
	PrevPage key.Binding
	// Cancel leaves the form. If it has changes, it asks first, and pressing
	// Cancel again then goes back to editing.
	Cancel key.Binding
	// Discard answers that question, and drops the changes.
	Discard key.Binding
}

// DefaultKeyMap returns the default keys: enter advances, ctrl+s submits, pgup
// and pgdown turn the pages, esc cancels, and d discards when asked.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Advance:  key.New("form.advance", "next field", "enter"),
		Submit:   key.New("form.submit", "submit", "ctrl+s"),
		NextPage: key.New("form.next-page", "next page", "pgdown").WithSecondary(),
		PrevPage: key.New("form.prev-page", "previous page", "pgup").WithSecondary(),
		Cancel:   key.New("form.cancel", "cancel", "esc"),
		Discard:  key.New("form.discard", "discard", "d"),
	}
}

// Registering the keys lets a [key.Map] recognize the form's IDs.
var _ = key.Register(DefaultKeyMap())

// advancing is the lookup of a control whose submit key goes to the next field. It
// has help say so. The other keys are those of the lookup in it, which can be nil.
type advancing struct {
	key.Lookup

	form *Form
}

// Resolve implements [key.Lookup].
func (a advancing) Resolve(b key.Binding) key.Binding {
	if a.Lookup != nil {
		b = a.Lookup.Resolve(b)
	}
	if strings.HasSuffix(b.ID, ".submit") {
		b.Label = a.form.keys.Get().Advance.Label
	}
	return b
}

// Version implements [key.Lookup].
func (a advancing) Version() uint64 {
	if a.Lookup == nil {
		return 0
	}
	return a.Lookup.Version()
}
