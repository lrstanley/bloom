// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"strconv"
	"testing"

	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom"
	"getsteep.dev/steep/snapshot"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true.

// requireFrame compares a frame. Shades and full blocks are kept, although spinners
// have them too.
func requireFrame(t *testing.T, frame string) {
	t.Helper()
	snapshot.RequireEqual(t, frame, snapshot.WithSpinners(true))
}

// drawn returns a picker with everything in it, in the styles of a depth.
func drawn(st PickerStyles) *Picker {
	return NewPicker().Styles(st).Recent(NewRecent(blue, pink)).SetValue(pink)
}

func TestPickerFrames(t *testing.T) {
	t.Parallel()

	for name, sc := range depths() {
		st := DefaultPickerStyles(sc)
		for _, look := range Looks() {
			t.Run(name+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				requireFrame(t, bloom.New().Render(66, 14, drawn(st).Look(look)))
			})
		}
		t.Run(name+"-disabled", func(t *testing.T) {
			t.Parallel()
			requireFrame(t, bloom.New().Render(66, 14, drawn(st).Disabled(true)))
		})
		// The cursor is among the swatches, away from the picker's color.
		t.Run(name+"-cursor", func(t *testing.T) {
			t.Parallel()
			var f bloom.Focus
			m := drawn(st).Look(Grid).FocusFrom(&f)
			f.Set(m.swatchesID())
			bloom.New(bloom.WithFocus(&f)).Render(66, 14, m)
			m.moveCursor(-2, -1)
			requireFrame(t, bloom.New(bloom.WithFocus(&f)).Render(66, 14, m))
		})
	}
	for _, size := range []bloom.Size{{W: 34, H: 22}, {W: 34, H: 13}, {W: 20, H: 12}, {W: 66, H: 7}} {
		t.Run(strconv.Itoa(size.W)+"x"+strconv.Itoa(size.H), func(t *testing.T) {
			t.Parallel()
			requireFrame(t, bloom.New().Render(size.W, size.H, drawn(DefaultPickerStyles(depths()["truecolor"]))))
		})
	}
}

// fields lays out a field in each state worth drawing, one per row.
func fields(st FieldStyles) bloom.Child {
	var f bloom.Focus
	field := func(label string) *Field { return NewField(nil).Styles(st).Label(label).SetValue(pink).FocusFrom(&f) }
	focused := field("Focused")
	f.Set(focused.ID())
	required := field("Required").Clear().Required(true)
	_ = required.Check()
	rows := []bloom.Child{
		field("Filled"), focused, field("Empty").Clear(), field("Clearable").Clearable(true),
		field("Disabled").Disabled(true), required,
	}
	for i := range rows {
		rows[i] = bloom.Auto(rows[i])
	}
	return bloom.Column(rows...).Gap(1)
}

func TestFieldLooks(t *testing.T) {
	t.Parallel()

	for name, sc := range depths() {
		for _, look := range []input.Look{input.Inset, input.Boxed, input.Underline, input.Inline} {
			t.Run(name+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				requireFrame(t, bloom.New().Render(36, 25, fields(FieldStylesFor(sc, look))))
			})
		}
	}
}

func TestFieldOpenFrames(t *testing.T) {
	t.Parallel()

	for name, sc := range depths() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := NewField(nil).SetValue(blue).Styles(FieldStylesFor(sc, input.Boxed)).Label("Accent")
			r := newRig(t, f)
			f.Focus()
			r.draw()
			requireFrame(t, r.keys("space", "shift+down").draw())
		})
	}
}
