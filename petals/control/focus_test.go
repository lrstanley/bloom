// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"testing"

	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
)

// inPane draws c in a pane that can take the focus. focused says whether the
// pane has it.
func inPane(c bloom.Child, focused bool) string {
	var f bloom.Focus
	if focused {
		f.Set("pane")
	}
	r := bloom.New(bloom.WithFocus(&f))
	return r.Render(30, 3, bloom.Box(lipgloss.NewStyle(), c).ID("pane").Focusable())
}

func TestOwnFocusInPane(t *testing.T) {
	t.Parallel()

	// A control that keeps its own focus looks focused only while the pane
	// around it has the model's focus, because its keys reach it through
	// the pane.
	for _, c := range []struct {
		name        string
		make        func() bloom.Child
		focus, blur func(bloom.Child)
	}{
		{
			"button", func() bloom.Child { return NewButton("Save") },
			func(c bloom.Child) { c.(*Button).Focus() }, func(c bloom.Child) { c.(*Button).Blur() },
		},
		{
			"choice", func() bloom.Child {
				return NewChoice(Option[string]{Value: "a", Label: "A"}, Option[string]{Value: "b", Label: "B"})
			},
			func(c bloom.Child) { c.(*Choice[string]).Focus() }, func(c bloom.Child) { c.(*Choice[string]).Blur() },
		},
		{
			"checkbox", func() bloom.Child { return NewCheckbox("Email me") },
			func(c bloom.Child) { c.(*Toggle).Focus() }, func(c bloom.Child) { c.(*Toggle).Blur() },
		},
		{
			"slider", func() bloom.Child { return NewSlider().Label("Volume") },
			func(c bloom.Child) { c.(*Slider).Focus() }, func(c bloom.Child) { c.(*Slider).Blur() },
		},
		{
			"rating", func() bloom.Child { return NewRating() },
			func(c bloom.Child) { c.(*Rating).Focus() }, func(c bloom.Child) { c.(*Rating).Blur() },
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			focused, blurred := c.make(), c.make()
			c.focus(focused)
			c.blur(blurred)
			if inPane(focused, true) == inPane(blurred, true) {
				t.Fatal("focused and blurred look the same")
			}
			if inPane(focused, false) != inPane(blurred, true) {
				t.Fatal("drawn focused in a pane without the focus")
			}
		})
	}
}

func TestSharedFocusInPane(t *testing.T) {
	t.Parallel()

	// A button that takes the model's focus is drawn focused while it has
	// that focus, even though the pane around it then doesn't. It looks the
	// same as a button with its own focus in a pane that has the model's.
	var f bloom.Focus
	shared := NewButton("Save").FocusFrom(&f)
	f.Set(shared.ID())
	r := bloom.New(bloom.WithFocus(&f))
	got := r.Render(30, 3, bloom.Box(lipgloss.NewStyle(), shared).ID("pane").Focusable())

	own := NewButton("Save")
	own.Focus()
	if got != inPane(own, true) {
		t.Fatal("a button with the model's focus isn't drawn focused in a pane without it")
	}
}
