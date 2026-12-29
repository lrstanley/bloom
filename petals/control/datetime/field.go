// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"errors"

	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom"
)

// formField is what [labeled] needs to know of the input in a field.
type formField interface {
	ShowsErr() bool
	IsDisabled() bool
}

// labeled lays out a field with its label and note, a line under it, or nil for
// none. The label is on the field's top border if st has one, and otherwise
// before the field, in line with it and not with the note. in is the field's
// input. field returns the field, given the label for its border.
func labeled(
	in formField, label string, st *input.FieldStyles, focused bool, field func(label string) bloom.Child, note bloom.Child,
) bloom.Child {
	box, _, labelStyle := st.State(focused, in.ShowsErr(), in.IsDisabled())
	edged := box.GetBorderTopSize() > 0
	onEdge := ""
	if edged {
		onEdge = label
	}
	rows := []bloom.Child{bloom.Auto(field(onEdge))}
	if note != nil {
		rows = append(rows, bloom.Auto(note))
	}
	out := bloom.Column(rows...)
	if label == "" || edged {
		return out
	}
	return bloom.Row(bloom.Auto(bloom.Text(label).Style(labelStyle).NoWrap()), bloom.Fill(out)).Gap(1)
}

// rangeError returns the error of a value that isn't from low to high.
func rangeError(low, high string) error { return errors.New("must be " + low + " to " + high) }
