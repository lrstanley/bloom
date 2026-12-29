// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

func TestCalendarMoves(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		from Date
		keys []string
		want Date
	}{
		{"today", Date{}, nil, nov(28)},
		{"days", nov(10), []string{"left", "h", "right", "l", "l"}, nov(11)},
		{"into the next month", nov(30), []string{"right"}, dec(1)},
		{"weeks", nov(10), []string{"down", "j", "up", "k", "k"}, nov(3)},
		{"start of the week", nov(12), []string{"home"}, nov(9)},
		{"end of the week", nov(12), []string{"end"}, nov(15)},
		{"month", nov(12), []string{"pgdown"}, dec(12)},
		{"year", nov(12), []string{">", ">", "<"}, NewDate(2027, time.November, 12)},
		{"back to today", nov(12), []string{"pgdown", "t"}, nov(28)},
		// The day is kept through a month that's too short for it, until the
		// cursor moves by itself.
		{"short month", NewDate(2026, time.January, 31), []string{"pgdown"}, NewDate(2026, time.February, 28)},
		{"past a short month", NewDate(2026, time.January, 31), []string{"pgdown", "pgdown"}, NewDate(2026, time.March, 31)},
		{"moved in a short month", NewDate(2026, time.January, 31), []string{"pgdown", "left", "pgdown"}, NewDate(2026, time.March, 27)},
	} {
		m := NewCalendar().Clock(clock)
		if !tt.from.IsZero() {
			m.MoveTo(tt.from)
		}
		if sent := keys(m, tt.keys...); len(sent) > 0 {
			t.Errorf("%s: sent %v", tt.name, sent)
		}
		if got := m.Cursor(); got != tt.want {
			t.Errorf("%s: cursor on %v, want %v", tt.name, got, tt.want)
		}
	}

	// In a week that starts on Sunday, home goes there.
	m := NewCalendar().WeekStart(time.Sunday).MoveTo(nov(12))
	keys(m, "home")
	if got := m.Cursor(); got != nov(8) {
		t.Errorf("start of a week from Sunday = %v", got)
	}
}

func TestCalendarBounds(t *testing.T) {
	t.Parallel()

	m := NewCalendar().Clock(clock).Min(dec(5)).Max(NewDate(2027, time.January, 20))
	// Today is out of bounds, so the cursor starts at the nearest date in them.
	if got := m.Cursor(); got != dec(5) {
		t.Fatalf("cursor starts on %v", got)
	}
	// It can go to the rest of the month, where nothing can be picked, but not
	// to another month.
	if sent := keys(m, "up", "enter"); len(sent) > 0 || !m.Date().IsZero() || m.Cursor() != dec(1) {
		t.Errorf("before the first date: sent %v, picked %v, cursor on %v", sent, m.Date(), m.Cursor())
	}
	if _, used := m.HandleKey(press("pgup"), nil); used {
		t.Error("turned to a month before the first date")
	}
	keys(m, ">")
	if got := m.Cursor(); got != NewDate(2027, time.January, 1) {
		t.Errorf("a year on, the cursor is on %v", got)
	}
	if why, off := m.blocked(dec(4)); !off || why != "before 5 Dec 2026" {
		t.Errorf("December 4: %q, %v", why, off)
	}
	if why, off := m.blocked(NewDate(2027, time.January, 21)); !off || why != "after 20 Jan 2027" {
		t.Errorf("January 21: %q, %v", why, off)
	}
}

func TestCalendarPicks(t *testing.T) {
	t.Parallel()

	m := NewCalendar().Clock(clock).Disable(holidays).SetID("cal").MoveTo(nov(25))
	want := []ChangeMsg{{ID: "cal", Range: NewRange(nov(25), nov(25))}}
	if got := keys(m, "enter"); !slices.Equal(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	// Picking it again changes nothing, and a holiday can't be picked.
	if got := keys(m, "enter", "right", "enter"); len(got) > 0 || m.Date() != nov(25) || m.Cursor() != nov(26) {
		t.Errorf("sent %v, picked %v, cursor on %v", got, m.Date(), m.Cursor())
	}
	// The keys for ranges aren't for this calendar.
	for _, k := range []string{"[", "]", "esc"} {
		if _, used := m.HandleKey(press(k), nil); used {
			t.Errorf("used %q", k)
		}
	}
	m.OnChange(func(msg ChangeMsg) tea.Cmd { want = []ChangeMsg{msg}; return nil })
	if got := keys(m, "end", "enter"); len(got) > 0 || want[0].From != nov(29) {
		t.Errorf("with OnChange, sent %v and ran with %v", got, want)
	}
	m.Disabled(true)
	if _, used := m.HandleKey(press("enter"), nil); used || m.Focused() {
		t.Error("a disabled calendar takes keys")
	}
}

func TestCalendarPicksRange(t *testing.T) {
	t.Parallel()

	m := NewRangeCalendar().Clock(clock).MoveTo(nov(24))
	if sent := keys(m, "enter"); len(sent) > 0 {
		t.Fatalf("the first end sent %v", sent)
	}
	if d, ok := m.Pending(); !ok || d != nov(24) {
		t.Fatalf("Pending = %v, %v", d, ok)
	}
	// The range follows the cursor, and its ends can be picked in either order.
	keys(m, "up", "up")
	if got := m.shown(); got != NewRange(nov(10), nov(24)) {
		t.Errorf("shows %v", got)
	}
	if !m.Range().IsZero() {
		t.Errorf("picked %v too soon", m.Range())
	}
	sent := keys(m, "enter")
	if len(sent) != 1 || sent[0].Range != NewRange(nov(10), nov(24)) || m.Range() != sent[0].Range {
		t.Fatalf("sent %v, picked %v", sent, m.Range())
	}
	keys(m, "]")
	if m.Cursor() != nov(24) {
		t.Errorf("end of the range = %v", m.Cursor())
	}
	keys(m, "[")
	if m.Cursor() != nov(10) {
		t.Errorf("start of the range = %v", m.Cursor())
	}
	// Esc keeps the range from before.
	keys(m, "enter", "down", "esc")
	if _, ok := m.Pending(); ok || m.shown() != NewRange(nov(10), nov(24)) {
		t.Errorf("after esc, shows %v", m.shown())
	}
}

func TestCalendarRangeGaps(t *testing.T) {
	t.Parallel()

	m := NewRangeCalendar().Clock(clock).Disable(holidays).MoveTo(nov(25))
	keys(m, "enter", "down", "enter")
	if _, ok := m.Pending(); !ok || !m.Range().IsZero() {
		t.Fatalf("picked %v across a holiday", m.Range())
	}
	if why, _ := m.blockedTo(m.Cursor()); why != "26 Nov: Thanksgiving" {
		t.Errorf("why = %q", why)
	}
	// Only the end that was picked shows, not a range that can't be.
	if got := m.shown(); got != NewRange(nov(25), nov(25)) {
		t.Errorf("shows %v", got)
	}
	m.Gaps(true)
	if sent := keys(m, "enter"); len(sent) != 1 || sent[0].Range != NewRange(nov(25), dec(2)) {
		t.Errorf("with gaps, sent %v", sent)
	}
	// Even then, a holiday can't be an end.
	keys(m, "enter")
	m.MoveTo(dec(24))
	if sent := keys(m, "enter"); len(sent) > 0 {
		t.Errorf("sent %v", sent)
	}
	if why, _ := m.blocked(dec(24)); why != "not available" {
		t.Errorf("without a reason: %q", why)
	}
}

func TestCalendarView(t *testing.T) {
	t.Parallel()

	m := NewCalendar().Clock(clock).Months(2)
	view := func(want string) {
		t.Helper()
		head, _, _ := strings.Cut(screen(bloom.Render(60, 9, m)), "\n")
		if got := strings.Join(strings.Fields(strings.Trim(head, " ‹›")), " "); got != want {
			t.Errorf("shows %q, want %q", got, want)
		}
	}
	view("November 2026 December 2026")
	// The months move only once the cursor leaves them, and no more than it
	// takes.
	keys(m, "down")
	view("November 2026 December 2026")
	m.MoveTo(NewDate(2027, time.January, 1))
	view("December 2026 January 2027")
	keys(m, "left")
	view("December 2026 January 2027")
	keys(m, "pgdown")
	view("January 2027 February 2027")
	// With a last date, no month after it shows.
	m.Max(NewDate(2027, time.January, 9))
	view("December 2026 January 2027")
	// Setting a value shows the month that it starts in.
	m.Max(Date{}).SetDate(nov(3))
	view("November 2026 December 2026")
}

func TestCalendarFits(t *testing.T) {
	t.Parallel()

	m := NewRangeCalendar().Clock(clock).Months(2).WeekNumbers(true)
	for _, tt := range []struct {
		w, h          int
		months, weeks int
		numbers, note bool
	}{
		{80, 20, 2, 6, true, true},
		{52, 9, 2, 6, true, true},
		{51, 9, 2, 6, false, true},
		{45, 9, 1, 6, true, true},
		{24, 8, 1, 6, false, false},
		{10, 5, 1, 3, false, false},
		{10, 0, 1, 1, false, false},
	} {
		d := m.fits(2, bloom.Size{W: tt.w, H: tt.h})
		if d.months != tt.months || d.weeks != tt.weeks || d.numbers != tt.numbers || d.note != tt.note {
			t.Errorf("%d×%d: %+v", tt.w, tt.h, d)
		}
	}
	// In too little height, the cursor's week stays in sight.
	if s := screen(bloom.Render(25, 4, m)); !strings.Contains(s, "[28]") {
		t.Errorf("the cursor is out of sight:\n%s", s)
	}
}

func TestKeyConflicts(t *testing.T) {
	t.Parallel()

	if cs := key.HandlerConflicts(NewRangeCalendar().handlers()...); len(cs) > 0 {
		t.Errorf("calendar: %v", cs)
	}
	if cs := key.HandlerConflicts(NewPicker(nil).handlers()...); len(cs) > 0 {
		t.Errorf("picker: %v", cs)
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"calendar.today": {"."}, "datepicker.open": {"o"}})
	if err != nil {
		t.Fatal(err)
	}
	p := NewPicker(NewCalendar().Clock(clock)).SetDate(nov(3)).Rebind(km)
	r := newRig(p)
	r.keys("enter")
	if p.IsOpen() {
		t.Error("opened with its old key")
	}
	r.keys("o", ".")
	if !p.IsOpen() || p.Calendar().Cursor() != nov(28) {
		t.Errorf("open: %v, cursor on %v", p.IsOpen(), p.Calendar().Cursor())
	}
}

// BenchmarkCalendar measures drawing two months, with week numbers and a range.
func BenchmarkCalendar(b *testing.B) {
	m := NewRangeCalendar().Clock(clock).Months(2).WeekNumbers(true).Disable(holidays).Events(events).
		SetRange(NewRange(nov(10), nov(24)))
	r := bloom.New()
	b.ReportAllocs()
	for b.Loop() {
		r.Render(60, 10, m)
	}
}

// A program can move the cursor to a day that its month doesn't have, while a
// range is being picked.
func TestCalendarNoSuchDay(t *testing.T) {
	t.Parallel()

	m := NewRangeCalendar().Clock(clock)
	keys(m, "enter")
	m.MoveTo(Date{Year: 2026, Month: time.November, Day: 31})
	if _, off := m.blockedTo(m.Cursor()); off {
		t.Error("blocked")
	}
}
