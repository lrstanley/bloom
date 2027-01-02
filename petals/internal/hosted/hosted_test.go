// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hosted

import (
	"strings"
	"testing"

	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"
)

// size is a type of number of a program's own.
type size uint8

// TestBind checks that a variable of another type than the control's value follows it, and
// gives it what it holds.
func TestBind(t *testing.T) {
	t.Parallel()
	n := size(9)
	in := input.NewNumber()
	c := New(in)
	b := c.Bind("test", &n)
	if !b.Load() || in.Value() != 9 {
		t.Errorf("loaded %v", in.Value())
	}
	in.SetValue(12)
	if !b.Store() || n != 12 {
		t.Errorf("stored %v", n)
	}
	if got := b.Convert(c.Value()); got != size(12) {
		t.Errorf("converted to %v (%T)", got, got)
	}
	in.SetValue(300)
	if b.Store() || n != 12 {
		t.Errorf("300 was stored as %v", n)
	}
}

func TestAs(t *testing.T) {
	t.Parallel()
	in := input.NewNumber().SetValue(3)
	c := New(in)
	if got := c.As("test", 7); got.V != 7.0 || !got.OK {
		t.Errorf("got %+v", got)
	}
	if in.Value() != 3 {
		t.Errorf("the control has %v", in.Value())
	}
	defer func() {
		if got, _ := recover().(string); !strings.Contains(got, `test: a *input.Number can't have the value "x"`) {
			t.Errorf("panicked with %q", got)
		}
	}()
	c.As("test", "x")
}

func TestLabel(t *testing.T) {
	t.Parallel()
	c := New(dropdown.New(dropdown.Option[int]{Label: "one", Value: 1}, dropdown.Option[int]{Value: 2}))
	for v, want := range map[int]string{1: "one", 2: "2", 3: ""} {
		if got, ok := c.Label(Value{V: v, OK: true}); got != want || ok != (want != "") {
			t.Errorf("%d: %q, %v", v, got, ok)
		}
	}
	if _, ok := New(control.NewSwitch("")).Label(Value{V: true, OK: true}); ok {
		t.Error("a switch has a label for its value")
	}
}

// TestKinds checks what's told apart about petals of each kind.
func TestKinds(t *testing.T) {
	t.Parallel()
	opt := dropdown.Option[string]{Value: "a"}
	for name, tt := range map[string]struct {
		c            *Control
		fills, steps bool
		picks        int
	}{
		"text":   {New(input.NewText()), true, false, 0},
		"number": {New(input.NewNumber()), false, true, 0},
		"slider": {New(control.NewSlider()), true, true, 0},
		"rating": {New(control.NewRating()), false, true, 0},
		"switch": {New(control.NewSwitch("")), false, false, 0},
		"choice": {New(control.NewChoice(control.Option[int]{}, control.Option[int]{Value: 1})), false, true, 2},
		"select": {New(dropdown.New(opt)), false, true, 1},
		"multi":  {New(dropdown.NewMultiSelect(opt)), false, false, 0},
	} {
		picks := 0
		if tt.c.Picks != nil {
			picks = tt.c.Picks()
		}
		if steps := tt.c.StepBy != nil; tt.c.Fills != tt.fills || steps != tt.steps || picks != tt.picks {
			t.Errorf("%s: fills %v, steps %v, picks one of %d", name, tt.c.Fills, steps, picks)
		}
	}
}
