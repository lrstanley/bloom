// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"errors"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPickerPicks(t *testing.T) {
	t.Parallel()

	p := NewPicker(NewCalendar().Clock(clock))
	r := newRig(p)
	r.keys("down", "left")
	if !p.IsOpen() || !p.Date().IsZero() {
		t.Fatalf("open: %v, picked %v", p.IsOpen(), p.Date())
	}
	r.keys("enter")
	if p.IsOpen() || p.Date() != nov(27) || !p.Focused() {
		t.Errorf("open: %v, picked %v, focused: %v", p.IsOpen(), p.Date(), p.Focused())
	}
	// The change comes from the picker, not from its calendar.
	if len(r.sent) != 1 || r.sent[0] != (ChangeMsg{ID: "date", Range: NewRange(nov(27), nov(27))}) {
		t.Errorf("sent %v", r.sent)
	}
	if s := screen(r.draw()); !strings.Contains(s, "27 Nov 2026") {
		t.Errorf("the field doesn't show the date:\n%s", s)
	}

	// Esc keeps the date, and the calendar next opens at it.
	r.sent = nil
	r.keys("enter", "pgdown", "esc")
	if p.IsOpen() || p.Date() != nov(27) {
		t.Errorf("after esc, open: %v, picked %v", p.IsOpen(), p.Date())
	}
	r.keys("enter")
	if got := p.Calendar().Cursor(); got != nov(27) {
		t.Errorf("opened at %v", got)
	}
	// Picking the same date closes it, and sends nothing.
	r.keys("enter")
	if p.IsOpen() || len(r.sent) > 0 {
		t.Errorf("open: %v, sent %v", p.IsOpen(), r.sent)
	}
}

func TestPickerPicksRange(t *testing.T) {
	t.Parallel()

	p := NewPicker(NewRangeCalendar().Clock(clock)).SetRange(NewRange(nov(3), nov(5)))
	r := newRig(p)
	r.keys("enter", "enter")
	if s := screen(r.draw()); !p.IsOpen() || !strings.Contains(s, "3 Nov 2026 → …") {
		t.Errorf("one end picked:\n%s", s)
	}
	// The first esc drops the end that was picked, and the second closes.
	r.keys("esc")
	if _, ok := p.Calendar().Pending(); ok || !p.IsOpen() {
		t.Errorf("after esc, pending: %v, open: %v", ok, p.IsOpen())
	}
	r.keys("enter", "down", "enter")
	if p.IsOpen() || p.Range() != NewRange(nov(3), nov(10)) || len(r.sent) != 1 {
		t.Errorf("open: %v, picked %v, sent %v", p.IsOpen(), p.Range(), r.sent)
	}
	// Closing with one end picked drops it.
	r.keys("enter", "enter")
	p.Close()
	r.keys("enter")
	if _, ok := p.Calendar().Pending(); ok || p.Range() != NewRange(nov(3), nov(10)) {
		t.Errorf("reopened with %v, pending: %v", p.Range(), ok)
	}
}

func TestPickerClears(t *testing.T) {
	t.Parallel()

	p := NewPicker(nil).SetDate(nov(3))
	r := newRig(p)
	r.keys("backspace")
	if p.Date().IsZero() {
		t.Error("cleared a picker that isn't clearable")
	}
	p.Clearable(true).Required(true)
	r.keys("backspace")
	if !p.Date().IsZero() || len(r.sent) != 1 || !r.sent[0].IsZero() {
		t.Errorf("picked %v, sent %v", p.Date(), r.sent)
	}
	// The error shows only once it's checked.
	if p.ShowsErr() || !errors.Is(p.Check(), ErrRequired) || !p.ShowsErr() {
		t.Error("the error is wrong")
	}
	if s := screen(r.draw()); !strings.Contains(s, "required") {
		t.Errorf("the error doesn't show:\n%s", s)
	}
	p.SetDate(nov(4))
	if p.ShowsErr() {
		t.Error("the error still shows with a date")
	}
}

func TestPickerCloses(t *testing.T) {
	t.Parallel()

	p := NewPicker(NewCalendar().Clock(clock))
	r := newRig(p)
	r.keys("enter")
	r.focus.Set("other")
	r.do(nil)
	if p.IsOpen() || !r.focus.Is("other") {
		t.Errorf("open: %v, focus on %q", p.IsOpen(), r.focus.Current())
	}
	p.Focus()
	r.keys("enter")
	p.Disabled(true)
	if p.IsOpen() || p.Focused() {
		t.Error("disabling it left it open or focused")
	}
	p.Open()
	if p.IsOpen() {
		t.Error("opened while disabled")
	}
}

func TestPickerHandleKey(t *testing.T) {
	t.Parallel()

	// A program that routes keys itself.
	p := NewPicker(NewCalendar().Clock(clock)).OnChange(func(ChangeMsg) tea.Cmd { return nil })
	for _, k := range []string{"enter", "h", "enter"} {
		if _, used := p.HandleKey(press(k), nil); !used {
			t.Errorf("%q isn't used", k)
		}
	}
	if p.Date() != nov(27) || p.IsOpen() {
		t.Errorf("picked %v, open: %v", p.Date(), p.IsOpen())
	}
	if _, used := p.HandleKey(press("h"), nil); used {
		t.Error("used a calendar's key while closed")
	}
}

func TestPickerMeasure(t *testing.T) {
	t.Parallel()

	// The field's natural width fits any date, so it doesn't change with one.
	p := NewPicker(nil).Format("Monday 2 January 2006")
	w := p.Measure(bloom.Size{W: 80, H: 5}).W
	for i := range 366 {
		p.SetDate(NewDate(2028, 1, 1+i))
		if s := screen(bloom.Render(w, 1, p)); strings.Contains(s, "…") {
			t.Fatalf("%v is cut: %q", p.Date(), s)
		}
	}
}

// Inside a pane that can take the focus, the open calendar still shows its
// cursor, though the pane doesn't have the focus: the picker does.
func TestPickerInPane(t *testing.T) {
	t.Parallel()

	r := newRig(NewPicker(NewCalendar().Clock(clock)))
	r.keys("enter")
	s := ansi.Strip(r.ui.Render(60, 18, bloom.Box(lipgloss.NewStyle(), r.p).ID("pane").Focusable()))
	if !strings.Contains(s, "[28]") {
		t.Errorf("no cursor:\n%s", s)
	}
}

// A popover that closes gives the focus back to the field, which Blur takes it from.
func TestPickerBlurOpen(t *testing.T) {
	t.Parallel()

	var f bloom.Focus
	m := NewPicker(nil).FocusFrom(&f)
	m.Focus()
	m.Open()
	m.Blur()
	if m.IsOpen() || !f.Current().IsZero() {
		t.Fatalf("open %v, with the focus on %q", m.IsOpen(), f.Current())
	}
}
