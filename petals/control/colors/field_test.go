// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"errors"
	"image"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/petals/input"
)

func TestFieldOpen(t *testing.T) {
	t.Parallel()

	recent := NewRecent()
	f := NewField(NewPicker().Recent(recent)).SetValue(RGB{255, 0, 0})
	r := newRig(t, f)
	r.click("███")
	if !f.IsOpen() || !r.focus.Is("field/picker/square") || !f.Focused() {
		t.Fatalf("open: %v, the focus is on %q", f.IsOpen(), r.focus.Current())
	}
	// The field follows the picker, and esc goes back.
	r.keys("shift+left").want(RGB{255, 25, 25}, true)
	r.keys("esc").want(RGB{255, 0, 0}, true)
	if f.IsOpen() || !r.focus.Is("field") || f.picker.Value() != (RGB{255, 0, 0}) || len(recent.Colors()) > 0 {
		t.Fatalf("open: %v, the focus is on %q, recent: %v", f.IsOpen(), r.focus.Current(), recent.Colors())
	}

	// Enter keeps the color.
	r.keys("space", "shift+left", "enter").want(RGB{255, 25, 25}, true)
	if f.IsOpen() || !r.focus.Is("field") || !slices.Equal(recent.Colors(), []RGB{{255, 25, 25}}) {
		t.Fatalf("open: %v, the focus is on %q, recent: %v", f.IsOpen(), r.focus.Current(), recent.Colors())
	}

	// So does a click outside, which takes the focus.
	r.keys("space", "shift+left").click("other").want(RGB{255, 51, 51}, true)
	if f.IsOpen() || !r.focus.Is("other") || len(recent.Colors()) != 2 {
		t.Fatalf("open: %v, the focus is on %q, recent: %v", f.IsOpen(), r.focus.Current(), recent.Colors())
	}

	// The sample closes what it opened.
	r.click("███").click("███")
	if f.IsOpen() || len(r.sent) > 0 {
		t.Errorf("open: %v, sent %v", f.IsOpen(), r.sent)
	}
}

func TestFieldTyping(t *testing.T) {
	t.Parallel()

	f := NewField(nil)
	r := newRig(t, f)
	f.Focus()
	r.draw()
	r.keys("7", "a", "a", "2").want(RGB{}) // not a color yet
	r.keys("f", "7").want(blue, true, true)
	if f.picker.Value() != blue {
		t.Errorf("the picker has %v", f.picker.Value())
	}
	r.keys("backspace", "backspace")
	if n := len(r.sent); n != 2 || r.sent[1].OK {
		t.Errorf("sent %v", r.sent)
	}
	// While the popover is open, the field can still be typed in, and esc there
	// cancels as well.
	r.keys("f", "7", "space")
	r.focus.Set("field")
	r.sent = nil
	r.draw()
	r.keys("f", "f", "6", "f", "9", "1")
	if got, _ := f.Value(); got != pink || !f.IsOpen() || f.picker.Value() != pink {
		t.Errorf("open: %v, the color is %v", f.IsOpen(), got)
	}
	r.sent = nil
	r.keys("esc").want(blue, true)
	if f.IsOpen() {
		t.Error("still open")
	}
}

func TestFieldEmpty(t *testing.T) {
	t.Parallel()

	f := NewField(nil).Clearable(true)
	r := newRig(t, f)
	if got := screen(r.draw()); !strings.Contains(got, emptySwatch) {
		t.Errorf("got:\n%s", got)
	}
	// Esc leaves it empty, whatever was picked.
	f.Focus()
	r.draw()
	r.keys("space", "shift+left", "esc")
	if _, ok := f.Value(); ok || len(r.sent) != 2 || r.sent[1].OK {
		t.Errorf("sent %v", r.sent)
	}
	// Enter picks the color that the picker opened with.
	r.sent = nil
	was := f.picker.Value()
	r.keys("space", "enter").want(was, true)

	r.keys("esc")
	if _, ok := f.Value(); ok || len(r.sent) != 1 || r.sent[0].OK {
		t.Errorf("sent %v", r.sent)
	}
	f.SetValue(pink).Clear()
	if f.was != (RGB{}) || f.wasOK {
		t.Error("not cleared")
	}
}

// TestFieldDragCanceled checks that what was typed comes back, which the picker has
// no color for.
func TestFieldDragCanceled(t *testing.T) {
	t.Parallel()

	for _, typed := range []string{"", "#12"} {
		f := NewField(nil)
		r := newRig(t, f)
		f.Input().SetValue(typed)
		was := f.Input().Value()
		f.Focus()
		r.draw()
		r.keys("space")
		sq, ok := r.ui.Frame().Rect(f.picker.id.Sub("square"))
		if !ok {
			t.Fatal("the popover has no square")
		}
		at := sq.Min.Sub(image.Pt(rigX, rigY))
		r.send(down(at.X+2, at.Y+2), move(at.X+6, at.Y+3))
		if _, ok = f.Value(); !ok {
			t.Fatal("the drag changed nothing")
		}
		r.keys("esc")
		if got := f.Input().Value(); got != was || !f.IsOpen() {
			t.Errorf("the field has %q, want %q; open: %v", got, was, f.IsOpen())
		}
		if last := r.sent[len(r.sent)-1]; last.OK || !last.Done {
			t.Errorf("sent %v", r.sent)
		}
	}
}

var errDull = errors.New("too dull")

func TestFieldChecks(t *testing.T) {
	t.Parallel()

	f := NewField(nil).Required(true).Validate(func(c RGB) error {
		if c == c.gray() {
			return errDull
		}
		return nil
	})
	if err := f.Check(); err != input.ErrRequired { //nolint:errorlint // it's documented to be that
		t.Errorf("got %v", err)
	}
	if err := f.SetValue(RGB{9, 9, 9}).Check(); err != errDull || !f.ShowsErr() { //nolint:errorlint // it's the one above
		t.Errorf("got %v", err)
	}
	if err := f.SetValue(pink).Check(); err != nil {
		t.Errorf("got %v", err)
	}
	if err := f.Validate(nil).SetValue(RGB{9, 9, 9}).Check(); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestFieldDisabled(t *testing.T) {
	t.Parallel()

	f := NewField(nil).SetValue(pink)
	r := newRig(t, f)
	f.Focus()
	r.keys("space")
	f.Disabled(true)
	r.draw()
	if f.IsOpen() || f.Focused() || !f.IsDisabled() {
		t.Errorf("open: %v, focused: %v", f.IsOpen(), f.Focused())
	}
	r.click("███").want(pink)
	f.Open()
	if f.IsOpen() {
		t.Error("a disabled field opened")
	}
}

// Without the model's focus, the program gives the field its keys.
func TestFieldHandleKey(t *testing.T) {
	t.Parallel()

	f := NewField(nil).SetValue(RGB{255, 0, 0})
	f.Focus()
	for _, k := range []string{"space", "shift+left"} {
		if _, used := f.HandleKey(press(k), nil); !used {
			t.Errorf("%q wasn't used", k)
		}
	}
	if got, _ := f.Value(); got != (RGB{255, 25, 25}) {
		t.Errorf("got %v", got)
	}
	if _, used := f.HandleKey(press("esc"), nil); !used || f.IsOpen() {
		t.Errorf("used: %v, open: %v", used, f.IsOpen())
	}
}

// Esc without a change leaves the field as it was, with its error or what's typed
// in part.
func TestFieldCancelUnchanged(t *testing.T) {
	t.Parallel()

	taken := errors.New("taken")
	f := NewField(nil).SetValue(pink).SetErr(taken)
	r := newRig(t, f)
	f.Focus()
	r.draw()
	r.keys("space", "esc").want(pink)
	if f.Err() != taken || !f.ShowsErr() { //nolint:errorlint // it's the one above
		t.Errorf("the error is %v", f.Err())
	}

	f.Clear()
	was := f.picker.Value()
	r.keys("7", "a", "space", "esc").want(RGB{})
	if got := screen(r.draw()); !strings.Contains(got, "#7a") {
		t.Errorf("got:\n%s", got)
	}
	// The picker goes back too, although the field had no color.
	f.Clear()
	r.keys("space", "shift+left", "esc")
	if f.picker.Value() != was {
		t.Errorf("the picker has %v, not %v", f.picker.Value(), was)
	}
}

// A color that's picked shows its error once the popover closes, as one that's
// typed does.
func TestFieldPickedErr(t *testing.T) {
	t.Parallel()

	f := NewField(nil).SetValue(pink).Validate(func(RGB) error { return errDull })
	r := newRig(t, f)
	f.Focus()
	r.draw()
	r.keys("space", "esc")
	if f.ShowsErr() {
		t.Error("the error shows, although nothing was picked")
	}
	r.keys("space", "shift+left")
	if f.ShowsErr() {
		t.Error("the error shows before the color is settled on")
	}
	r.keys("enter")
	if !f.ShowsErr() {
		t.Error("the error doesn't show")
	}
	// A color that's fine doesn't make later errors show early.
	f.Validate(nil).SetValue(pink).HideErr()
	r.keys("space", "shift+left", "enter", "backspace")
	if f.Err() == nil || f.ShowsErr() {
		t.Errorf("%v shows while typing: %v", f.Err(), f.ShowsErr())
	}
}
