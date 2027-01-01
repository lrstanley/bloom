// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// board is a calendar in a Root on a 54×12 screen, for the mouse.
type board struct {
	t    *testing.T
	ui   *bloom.Root
	m    *Calendar
	draw func() string
}

func newBoard(t *testing.T, m *Calendar) *board {
	t.Helper()
	b := &board{t: t, ui: bloom.New(), m: m}
	b.draw = func() string { return b.ui.Render(54, 12, m) }
	b.draw()
	return b
}

// at returns the cell of s on screen, in the month that's n-th from the left. It
// doesn't look for a day in the month's name, which has the year.
func (b *board) at(s string, n int) (x, y int) {
	b.t.Helper()
	const stride = gridWidth + 2
	for y, line := range strings.Split(ansi.Strip(b.draw()), "\n") {
		if before, _, ok := strings.Cut(ansi.Cut(line, n*stride, n*stride+gridWidth), s); ok && (y > 0 || s == "‹" || s == "›") {
			return n*stride + ansi.StringWidth(before), y
		}
	}
	b.t.Fatalf("no %q on screen:\n%s", s, screen(b.draw()))
	return 0, 0
}

func (b *board) send(msg tea.Msg) []ChangeMsg {
	out := run(b.ui.Update(msg), nil)
	b.draw()
	return out
}

func (b *board) click(x, y int, mod tea.KeyMod) []ChangeMsg {
	out := b.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod})
	return append(out, b.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: mod})...)
}

func TestMousePicksDate(t *testing.T) {
	t.Parallel()

	b := newBoard(t, NewCalendar().Clock(clock).Months(2).Disable(holidays))
	b.m.Blur()
	x, y := b.at("12", 0)
	if sent := b.click(x, y, 0); len(sent) != 1 || sent[0].From != nov(12) || !b.m.Focused() {
		t.Errorf("sent %v, focused: %v", sent, b.m.Focused())
	}
	// The space after the number is a part of the day.
	if sent := b.click(x+2, y, 0); len(sent) > 0 || b.m.Date() != nov(12) {
		t.Errorf("beside the number: sent %v", sent)
	}
	x, y = b.at("12", 1)
	b.click(x, y, 0)
	if b.m.Date() != dec(12) {
		t.Errorf("in the second month: picked %v", b.m.Date())
	}
	// A click on a holiday only moves the cursor, which shows why.
	x, y = b.at("26", 0)
	if sent := b.click(x, y, 0); len(sent) > 0 || b.m.Cursor() != nov(26) {
		t.Errorf("on a holiday: sent %v, cursor on %v", sent, b.m.Cursor())
	}
	if s := screen(b.draw()); !strings.Contains(s, "Thanksgiving") {
		t.Errorf("doesn't say why:\n%s", s)
	}
	// The cells without a day do nothing.
	if sent := b.click(1, 2, 0); len(sent) > 0 || b.m.Cursor() != nov(26) {
		t.Errorf("beside the days: sent %v, cursor on %v", sent, b.m.Cursor())
	}
}

func TestMousePicksRange(t *testing.T) {
	t.Parallel()

	b := newBoard(t, NewRangeCalendar().Clock(clock).Months(2))
	x, y := b.at("10", 0)
	b.click(x, y, 0)
	// The range follows the pointer, until that leaves the days.
	x, y = b.at("19", 0)
	b.send(tea.MouseMotionMsg{X: x, Y: y})
	if got := b.m.shown(); got != NewRange(nov(10), nov(19)) {
		t.Errorf("under the pointer: shows %v", got)
	}
	b.send(tea.MouseMotionMsg{X: 0, Y: 11})
	if got := b.m.shown(); got != NewRange(nov(10), nov(10)) {
		t.Errorf("away from the days: shows %v", got)
	}
	if sent := b.click(x, y, 0); len(sent) != 1 || sent[0].Range != NewRange(nov(10), nov(19)) {
		t.Errorf("sent %v", sent)
	}
}

// Picking the days of a range doesn't click what's around the calendar.
func TestMouseRangeTakesClick(t *testing.T) {
	t.Parallel()

	b, row := newBoard(t, NewRangeCalendar().Clock(clock)), 0
	b.draw = func() string {
		return b.ui.Render(54, 12, bloom.Row(b.m).On(
			on.Click(func() tea.Cmd { row++; return nil }),
			on.DoubleClick(func() tea.Cmd { row++; return nil }),
		))
	}
	x, y := b.at("10", 0)
	b.click(x, y, 0)
	if sent := b.click(x, y, 0); len(sent) != 1 || row != 0 {
		t.Errorf("sent %v, and the row was clicked %d times, want 0", sent, row)
	}
}

func TestMouseDragsRange(t *testing.T) {
	t.Parallel()

	b := newBoard(t, NewRangeCalendar().Clock(clock).Months(2).Disable(holidays))
	drag := func(from string, n int, to string, m int) []ChangeMsg {
		x, y := b.at(from, n)
		x2, y2 := b.at(to, m)
		out := b.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		out = append(out, b.send(tea.MouseMotionMsg{X: x2, Y: y2, Button: tea.MouseLeft})...)
		return append(out, b.send(tea.MouseReleaseMsg{X: x2, Y: y2, Button: tea.MouseLeft})...)
	}
	// It can go backward, and from one month to the other.
	if sent := drag("16", 0, "12", 0); len(sent) != 1 || sent[0].Range != NewRange(nov(12), nov(16)) {
		t.Errorf("sent %v", sent)
	}
	if sent := drag("28", 0, "12", 1); len(sent) != 1 || sent[0].Range != NewRange(nov(28), dec(12)) {
		t.Errorf("across months: sent %v", sent)
	}
	// It can't start on a holiday. One that crosses a holiday isn't picked, but
	// its first end is kept, for another try.
	if sent := drag("26", 0, "28", 0); len(sent) > 0 || !b.m.anchor.IsZero() {
		t.Errorf("from a holiday: sent %v, pending: %v", sent, !b.m.anchor.IsZero())
	}
	if sent := drag("24", 0, "28", 0); len(sent) > 0 || b.m.anchor.IsZero() || b.m.anchor != nov(24) {
		t.Errorf("across a holiday: sent %v, pending: %v", sent, !b.m.anchor.IsZero())
	}
	if sent := drag("23", 0, "20", 0); len(sent) != 1 || sent[0].Range != NewRange(nov(20), nov(24)) {
		t.Errorf("another try: sent %v", sent)
	}
}

// A click on a day isn't one on the pane around the calendar.
func TestMouseClickStays(t *testing.T) {
	t.Parallel()

	for name, m := range map[string]*Calendar{"date": NewCalendar(), "range": NewRangeCalendar()} {
		clicks := 0
		b := newBoard(t, m.Clock(clock))
		b.draw = func() string {
			return b.ui.Render(54, 12, bloom.Box(lipgloss.NewStyle(), m).On(on.Click(func() tea.Cmd { clicks++; return nil })))
		}
		x, y := b.at("10", 0)
		b.click(x, y, 0)
		if clicks > 0 || m.Cursor() != nov(10) {
			t.Errorf("%s: the pane got %d clicks, cursor on %v", name, clicks, m.Cursor())
		}
	}
}

// left sends the left button's press, a move to x, y with it held, or its release.
func left(kind, x, y int) tea.Msg {
	return []tea.Msg{
		tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft},
	}[kind]
}

// A hand that isn't steady still clicks: a day is three cells wide.
func TestMouseClickMovesWithinDay(t *testing.T) {
	t.Parallel()

	b := newBoard(t, NewRangeCalendar().Clock(clock))
	x, y := b.at("10", 0)
	for kind := range 3 {
		b.send(left(kind, x+min(kind, 1), y))
	}
	if from, ok := b.m.Pending(); !ok || from != nov(10) {
		t.Errorf("pending: %v, from %v", ok, from)
	}
	// Leaving the days before the release is no click.
	b.m.Clear()
	b.send(left(0, x, y))
	b.send(left(1, 0, 0))
	b.send(left(2, 0, 0))
	if from, ok := b.m.Pending(); ok {
		t.Errorf("released outside: pending from %v", from)
	}
}

// Whatever ends the pick during a drag also ends the drag.
func TestMouseDragCanceled(t *testing.T) {
	t.Parallel()

	was := NewRange(nov(2), nov(3))
	for name, cancel := range map[string]func(b *board){
		"esc":      func(b *board) { keys(b.m, "esc") },
		"set":      func(b *board) { b.m.SetRange(was) },
		"disabled": func(b *board) { b.m.Disabled(true) },
	} {
		b := newBoard(t, NewRangeCalendar().Clock(clock).SetRange(was))
		x, y := b.at("10", 0)
		b.send(left(0, x, y))
		b.send(left(1, x+6, y))
		if _, ok := b.m.Pending(); !ok {
			t.Fatalf("%s: the drag didn't start", name)
		}
		cancel(b)
		b.draw()
		sent := append(b.send(left(1, x+9, y)), b.send(left(2, x+9, y))...)
		if _, ok := b.m.Pending(); ok || len(sent) > 0 || b.m.Range() != was {
			t.Errorf("%s: sent %v, pending: %v, picked %v", name, sent, ok, b.m.Range())
		}
	}
}

// Esc and the like take back what the drag did, whichever end of the range it moved.
func TestMouseDragUndone(t *testing.T) {
	t.Parallel()

	for name, cancel := range map[string]tea.Msg{"esc": tea.KeyPressMsg{Code: tea.KeyEscape}, "blur": tea.BlurMsg{}} {
		for _, half := range []bool{false, true} {
			b := newBoard(t, NewRangeCalendar().Clock(clock).SetRange(NewRange(nov(2), nov(3))))
			if half {
				x, y := b.at("17", 0)
				b.click(x, y, 0)
			}
			anchor, cursor := b.m.anchor, b.m.Cursor()
			x, y := b.at("10", 0)
			b.send(left(0, x, y))
			b.send(left(1, x+6, y))
			if b.m.Cursor() == cursor {
				t.Fatalf("%s: the drag didn't start", name)
			}
			sent := append(b.send(cancel), b.send(left(2, x+6, y))...)
			if len(sent) > 0 || b.m.anchor != anchor || b.m.Cursor() != cursor || b.m.Range() != NewRange(nov(2), nov(3)) {
				t.Errorf("%s, half picked: %v: sent %v, from %v to %v, picked %v", name, half, sent, b.m.anchor, b.m.Cursor(), b.m.Range())
			}
		}
	}
}

// A drag that's going on while the popover closes picks nothing.
func TestMouseDragPickerCloses(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(p *Picker){
		"close":    func(p *Picker) { p.Close() },
		"disabled": func(p *Picker) { p.Disabled(true) },
	} {
		p := NewPicker(NewRangeCalendar().Clock(clock))
		r := newRig(p)
		r.keys("enter")
		for y, l := range strings.Split(screen(r.draw()), "\n") {
			if before, _, ok := strings.Cut(l, "16 17 18"); ok {
				x := ansi.StringWidth(before)
				r.do(r.ui.Update(left(0, x, y)))
				r.do(r.ui.Update(left(1, x+6, y)))
			}
		}
		if _, ok := p.Calendar().Pending(); !ok {
			t.Fatalf("%s: the drag didn't start", name)
		}
		end(p)
		r.draw()
		r.do(r.ui.Update(left(2, 0, 0)))
		if len(r.sent) > 0 || !p.Range().IsZero() {
			t.Errorf("%s: sent %v, picked %v", name, r.sent, p.Range())
		}
	}
}

// In a calendar with too few rows for all weeks, the weeks don't move from under
// the pointer during a drag.
func TestMouseDragShort(t *testing.T) {
	t.Parallel()

	m := NewRangeCalendar().Clock(clock)
	b := &board{t: t, ui: bloom.New(), m: m}
	b.draw = func() string { return b.ui.Render(25, 5, m) }
	x, y := b.at("25", 0)
	b.send(left(0, x, y))
	b.send(left(1, x, y-1))
	sent := b.send(left(2, x, y-1))
	if len(sent) != 1 || sent[0].Range != NewRange(nov(18), nov(25)) {
		t.Errorf("sent %v", sent)
	}
}

// The days that a range can't go to say why, without a walk from the first end to
// each of them in every frame.
func TestMouseHoverBlocked(t *testing.T) {
	t.Parallel()

	calls := 0
	b := newBoard(t, NewRangeCalendar().Clock(clock).Months(2).Disable(func(d Date) (string, bool) {
		calls++
		return holidays(d)
	}))
	b.ui.SetTooltips(bloom.Tooltips{Delay: -1})
	b.ui.EnableTooltips(true)
	b.m.MoveTo(nov(24))
	keys(b.m, "enter")
	b.draw()
	calls = 0
	b.draw()
	if days := 61; calls > 3*days {
		t.Errorf("%d calls for %d days", calls, days)
	}
	why := func(day string) int {
		x, y := b.at(day, 0)
		b.send(tea.MouseMotionMsg{X: x, Y: y})
		n := strings.Count(b.draw(), "Thanksgiving")
		b.send(tea.MouseMotionMsg{X: 0, Y: 11}) // closes the tooltip
		return n
	}
	if n := why("30"); n != 2 {
		t.Errorf("past the holidays: said %d times, want in the tooltip and the note", n)
	}
	if n := why("25") + why("23"); n != 0 {
		t.Errorf("before the holidays: said %d times", n)
	}
	b.m.Clear().MoveTo(nov(28))
	keys(b.m, "enter")
	if n := why("25"); n != 2 {
		t.Errorf("backward past the holidays: said %d times", n)
	}
	if n := why("29"); n != 0 {
		t.Errorf("away from the holidays: said %d times", n)
	}
}

func TestMouseTurnsMonth(t *testing.T) {
	t.Parallel()

	b := newBoard(t, NewCalendar().Clock(clock).Min(nov(1)))
	x, y := b.at("›", 0)
	b.click(x, y, 0)
	if b.m.Cursor() != dec(28) {
		t.Errorf("the next month: cursor on %v", b.m.Cursor())
	}
	b.click(x, y, tea.ModCtrl)
	if b.m.Cursor() != NewDate(2027, time.December, 28) {
		t.Errorf("the next year: cursor on %v", b.m.Cursor())
	}
	wheel := func(btn tea.MouseButton) { b.send(tea.MouseWheelMsg{X: 8, Y: 5, Button: btn}) }
	wheel(tea.MouseWheelUp)
	if b.m.Cursor() != NewDate(2027, time.November, 28) {
		t.Errorf("the wheel: cursor on %v", b.m.Cursor())
	}
	// Without focus, the wheel is left to what's around the calendar.
	b.m.Blur()
	wheel(tea.MouseWheelDown)
	if b.m.Cursor() != NewDate(2027, time.November, 28) {
		t.Errorf("the wheel without focus: cursor on %v", b.m.Cursor())
	}
	b.m.MoveTo(nov(3))
	x, y = b.at("‹", 0)
	b.click(x, y, 0)
	if b.m.Cursor() != nov(3) {
		t.Errorf("before the first month: cursor on %v", b.m.Cursor())
	}
}

func TestMouseOpensPicker(t *testing.T) {
	t.Parallel()

	p := NewPicker(NewCalendar().Clock(clock)).Clearable(true).SetDate(nov(10))
	r := newRig(p)
	r.do(r.ui.ClickAt(4, 1))
	if !p.IsOpen() {
		t.Fatal("a click didn't open it")
	}
	// Week 47 is the fourth of November, under the popover's border and its two
	// rows of names.
	y := 0
	for i, l := range strings.Split(screen(r.draw()), "\n") {
		if strings.Contains(l, "16 17 18") {
			y = i
			r.do(r.ui.ClickAt(strings.Index(l, "17"), y))
		}
	}
	if y == 0 || p.IsOpen() || p.Date() != nov(17) || !p.Focused() {
		t.Errorf("open: %v, picked %v, focused: %v", p.IsOpen(), p.Date(), p.Focused())
	}
	for i, l := range strings.Split(screen(r.draw()), "\n") {
		if before, _, ok := strings.Cut(l, "×"); ok {
			r.do(r.ui.ClickAt(ansi.StringWidth(before), i))
		}
	}
	if p.IsOpen() || !p.Date().IsZero() {
		t.Errorf("the button to clear: open: %v, picked %v", p.IsOpen(), p.Date())
	}
}
