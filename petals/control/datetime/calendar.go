// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"strconv"
	"time"

	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// dayLayout is how a date is written in a note, which is always in sight of
// the calendar.
const dayLayout = "2 Jan 2006"

// ChangeMsg reports that the user picked another date or range, or cleared it.
// A [Calendar] or a [Picker] sends it when its OnChange isn't set.
type ChangeMsg struct {
	// Range is the days picked. For a single date, From and To are both that
	// date. For a cleared value, it's zero.
	Range

	// ID is the ID of the calendar or the picker.
	ID bloom.ID
}

// Calendar is a grid of the days in a month, to pick a date or a range of
// dates from. Make one with [NewCalendar] or [NewRangeCalendar].
type Calendar struct {
	id     bloom.ID
	ranges bool // it picks ranges

	months      int
	weekNumbers bool
	weekStart   time.Weekday
	min, max    Date
	off         func(Date) (why string, off bool)
	gaps        bool
	events      func(Date) string
	summary     func(Range) string
	disabled    bool

	val    Range
	anchor Date // the end of a new range that's picked while the other isn't, or zero

	cursor Date // zero until it's moved or a value is set, for today
	goal   int  // the day of the month that turning months keeps to; 0 for the cursor's
	view   Date // the first month shown, unless the cursor or the bounds move it
	drawn  int  // how many months the last layout showed
	top    int  // how many weeks of each month it had out of sight above

	hover    Date     // the day under the pointer, in a calendar of ranges
	pressed  Date     // the day that the mouse button went down on
	dragging bool     // the pointer has moved to another day since
	undo     struct { // what was so as it went down, for a drag that's canceled
		anchor, cursor, view Date
		goal                 int
	}

	styles styled.Styles[CalendarStyles]
	keys   key.Keys[CalendarKeyMap]

	focus   *bloom.Focus
	focused bool

	now      func() time.Time
	onChange func(ChangeMsg) tea.Cmd
	onPick   func(changed bool) tea.Cmd // for a Picker, runs after each pick in place of onChange
}

// NewCalendar returns a calendar that picks a single date, with the default
// styles and keys. Nothing is picked, and the cursor is on today. It starts
// focused.
func NewCalendar() *Calendar {
	return &Calendar{
		id:        bloom.NewID("calendar"),
		months:    1,
		drawn:     1,
		weekStart: time.Monday,
		summary: func(r Range) string {
			if n := r.Days(); n != 1 {
				return strconv.Itoa(n) + " days"
			}
			return "1 day"
		},
		styles:  styled.New(DefaultCalendarStyles),
		keys:    key.NewKeys(DefaultCalendarKeyMap()),
		focused: true,
		now:     time.Now,
	}
}

// NewRangeCalendar returns a calendar that picks a range of dates, by its two
// ends. It's otherwise as [NewCalendar] makes it.
func NewRangeCalendar() *Calendar {
	m := NewCalendar()
	m.ranges = true
	return m
}

// ID returns the calendar's ID, which is also the ID of its node in the frame.
// The node takes the focus.
func (m *Calendar) ID() bloom.ID { return m.id }

// SetID sets the calendar's ID, replacing the one [NewCalendar] made. Use it
// to give the calendar an ID that the program can focus with [bloom.Focus].
func (m *Calendar) SetID(id bloom.ID) *Calendar { m.id = id; return m }

// Months sets how many months show side by side, for example two for ranges
// that cross into the next month. The default is one. Where they don't all
// fit, fewer show.
func (m *Calendar) Months(n int) *Calendar { m.months = max(n, 1); m.drawn = m.months; return m }

// WeekNumbers sets whether each week has its number before it, as ISO 8601
// counts them. A week that doesn't start on Monday has the number of the ISO
// week that its Thursday is in. The numbers are left out where they don't fit.
func (m *Calendar) WeekNumbers(show bool) *Calendar { m.weekNumbers = show; return m }

// WeekStart sets the first day of the week. The default is Monday.
func (m *Calendar) WeekStart(d time.Weekday) *Calendar { m.weekStart = d; return m }

// Min sets the first date that can be picked. No month before it is shown. The
// zero Date, the default, sets no limit.
func (m *Calendar) Min(d Date) *Calendar { m.min = d; return m }

// Max sets the last date that can be picked. No month after it is shown, unless
// there's room for more months than there are. The zero Date, the default, sets
// no limit.
func (m *Calendar) Max(d Date) *Calendar { m.max = d; return m }

// Disable sets fn to report which dates can't be picked, and why, for example
// "public holiday". The cursor can still rest on such a date, and the reason
// then shows under the months. It's also in the date's tooltip. For a map of
// reasons, fn is only a lookup:
//
//	cal.Disable(func(d datetime.Date) (string, bool) { why, ok := holidays[d]; return why, ok })
//
// fn runs for every date shown, each time the calendar is drawn, so it should
// be quick. Its reason comes before that of [Calendar.Min] and [Calendar.Max].
func (m *Calendar) Disable(fn func(d Date) (why string, off bool)) *Calendar { m.off = fn; return m }

// Gaps sets whether a range can have dates in it that can't be picked, for
// example a vacation with a public holiday in it. By default it can't, as for
// a room that has to be free every night. The ends always have to be dates that
// can be picked.
func (m *Calendar) Gaps(allow bool) *Calendar { m.gaps = allow; return m }

// Events sets fn to return what's on a date, for example "2 meetings", or ""
// if nothing is. Such a date has a dot after it. What's on it shows under the
// months while the cursor is on the date, and in the date's tooltip.
//
// fn runs for every date shown, each time the calendar is drawn, so it should
// be quick.
func (m *Calendar) Events(fn func(d Date) string) *Calendar { m.events = fn; return m }

// Summary sets fn to describe the range, at the end of the line under the
// months. The default is its number of days. For a stay in a hotel, it could be
// the number of nights:
//
//	cal.Summary(func(r datetime.Range) string { return fmt.Sprintf("%d nights", r.Nights()) })
func (m *Calendar) Summary(fn func(r Range) string) *Calendar { m.summary = fn; return m }

// Clock sets the function that tells the time, which today comes from. The
// default is [time.Now]. Use it for the today of another time zone.
func (m *Calendar) Clock(now func() time.Time) *Calendar { m.now = now; return m }

// Disabled sets whether the calendar is disabled. A disabled calendar can't be
// focused, and nothing in it can be picked.
func (m *Calendar) Disabled(disabled bool) *Calendar {
	m.disabled = disabled
	if disabled {
		m.anchor, m.pressed, m.dragging = Date{}, Date{}, false
		m.Blur()
	}
	return m
}

// IsDisabled reports whether the calendar is disabled.
func (m *Calendar) IsDisabled() bool { return m.disabled }

// Styles sets how the calendar looks, whatever the theme. It replaces
// [DefaultCalendarStyles].
func (m *Calendar) Styles(s CalendarStyles) *Calendar { m.styles.Set(s); return m }

// StylesFunc sets fn to return the calendar's styles for the theme and the
// layer it's drawn on (see [bloom.Context.Theme]), in place of
// [DefaultCalendarStyles].
//
// fn runs each time the calendar is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Calendar) StylesFunc(fn func(sc style.Scope) CalendarStyles) *Calendar {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the calendar handles.
func (m *Calendar) KeyMap(km CalendarKeyMap) *Calendar { m.keys.Set(km); return m }

// Rebind has the calendar look up its keys in lk by their IDs, for example in
// the user's keymap.
func (m *Calendar) Rebind(lk key.Lookup) *Calendar { m.keys.Use(lk); return m }

// OnChange sets fn to run when the user picks another date or range. Without
// it, the calendar sends a [ChangeMsg].
func (m *Calendar) OnChange(fn func(ChangeMsg) tea.Cmd) *Calendar { m.onChange = fn; return m }

// FocusFrom has the calendar take its focus from f, the model's focus. It's
// then focused while f has its ID, and with [bloom.WithFocus], tab and a click
// can focus it.
//
// Without FocusFrom, the calendar keeps its own focus, which only
// [Calendar.Focus], [Calendar.Blur] and a click on a date change.
func (m *Calendar) FocusFrom(f *bloom.Focus) *Calendar { m.focus = f; return m }

// Focus focuses the calendar, unless it's disabled.
func (m *Calendar) Focus() tea.Cmd {
	if m.disabled {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the calendar.
func (m *Calendar) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the calendar has focus.
func (m *Calendar) Focused() bool {
	if m.disabled {
		return false
	}
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Date returns the date picked, or the first one of the range. If nothing is
// picked, it returns the zero Date.
func (m *Calendar) Date() Date { return m.val.From }

// Range returns the days picked. For a single date, it's that day alone. If
// nothing is picked, it returns the zero Range.
//
// While the user has picked only one end of a new range, it's still the range
// from before.
func (m *Calendar) Range() Range { return m.val }

// SetDate picks d, even if the user couldn't, and moves the cursor to it. The
// zero Date clears the value. It doesn't send a [ChangeMsg].
func (m *Calendar) SetDate(d Date) *Calendar { return m.SetRange(Range{From: d, To: d}) }

// SetRange picks the days of r as [Calendar.SetDate] does, with its ends in
// either order. A calendar that picks a single date takes the first of them.
func (m *Calendar) SetRange(r Range) *Calendar {
	m.anchor = Date{}
	r = NewRange(r.From, r.To)
	if !m.ranges {
		r.To = r.From
	}
	m.val = r
	if !r.IsZero() {
		m.moveTo(r.From)
		m.view = r.From
	}
	return m
}

// Clear leaves nothing picked. The cursor stays where it is. It doesn't send
// a [ChangeMsg].
func (m *Calendar) Clear() *Calendar { return m.SetRange(Range{}) }

// reset puts the cursor and the months shown back to the value, or to today if
// nothing is picked, and forgets a range that's half picked.
func (m *Calendar) reset() {
	m.cursor, m.view, m.goal = Date{}, Date{}, 0
	m.SetRange(m.val)
}

// Pending returns the end of a new range that the user has picked while the
// other end isn't picked yet, and whether there is one.
func (m *Calendar) Pending() (Date, bool) { return m.anchor, !m.anchor.IsZero() }

// Cursor returns the date the cursor is on. With it, a program can tell which
// months it should have the events of.
func (m *Calendar) Cursor() Date {
	if !m.cursor.IsZero() {
		return m.within(m.cursor)
	}
	d := m.today()
	if !m.min.IsZero() && d.Before(m.min) {
		d = m.min
	}
	if !m.max.IsZero() && d.After(m.max) {
		d = m.max
	}
	return d
}

// MoveTo moves the cursor to d, and turns to its month. A cursor can't go
// to a month that's before [Calendar.Min] or after [Calendar.Max].
func (m *Calendar) MoveTo(d Date) *Calendar { m.moveTo(d); return m }

func (m *Calendar) today() Date { return DateOf(m.now()) }

// within returns d, or the nearest date to it in the months between the
// bounds. The cursor can be on the other dates of those months, so that it can
// be seen why they can't be picked.
func (m *Calendar) within(d Date) Date {
	if !m.max.IsZero() && d.After(m.max.last()) {
		d = m.max.last()
	}
	if !m.min.IsZero() && d.Before(m.min.first()) {
		d = m.min.first()
	}
	return d
}

// first returns the first of the n months shown. It's the one that was shown
// last, moved as little as possible to have the cursor in the months shown,
// and no month outside the bounds if there are enough inside.
func (m *Calendar) first(n int) Date {
	cur := m.Cursor()
	v := m.view
	if v.IsZero() {
		v = cur
	}
	v = v.first()
	if !m.max.IsZero() && v.AddMonths(n-1).monthsSince(m.max) > 0 {
		v = m.max.first().AddMonths(1 - n)
	}
	if !m.min.IsZero() && v.monthsSince(m.min) < 0 {
		v = m.min.first()
	}
	switch at := cur.monthsSince(v); {
	case at < 0:
		v = cur.first()
	case at >= n:
		v = cur.first().AddMonths(1 - n)
	}
	return v
}

// moveTo moves the cursor to d, and the months shown along with it.
func (m *Calendar) moveTo(d Date) {
	m.view = m.first(m.drawn)
	m.cursor, m.goal, m.hover = m.within(d), 0, Date{}
	m.view = m.first(m.drawn)
}

// turns returns how many months turning by n turns, within the bounds.
func (m *Calendar) turns(n int) int {
	cur := m.Cursor()
	return m.within(cur.first().AddMonths(n)).monthsSince(cur)
}

// turn turns by n months. The cursor stays on the same day of the month, or on
// the last one of a month that's too short. It's back on the day it was on once
// it's in a month that has it.
func (m *Calendar) turn(n int) tea.Cmd {
	if n = m.turns(n); n == 0 {
		return nil
	}
	cur, view, goal := m.Cursor(), m.first(m.drawn), m.goal
	if goal == 0 {
		goal = cur.Day
	}
	to := cur.first().AddMonths(n)
	to.Day = min(goal, to.monthDays())
	m.moveTo(to)
	m.goal, m.view = goal, view.AddMonths(n)
	return nil
}

// blocked reports whether d can't be picked, and why.
func (m *Calendar) blocked(d Date) (why string, off bool) {
	if m.off != nil {
		if why, off = m.off(d); off {
			if why == "" {
				why = "not available"
			}
			return why, true
		}
	}
	switch {
	case !m.min.IsZero() && d.Before(m.min):
		return "before " + m.min.Format(dayLayout), true
	case !m.max.IsZero() && d.After(m.max):
		return "after " + m.max.Format(dayLayout), true
	}
	return "", false
}

// blockedTo reports whether d can't be picked now, and why. If one end of a range
// is picked, the range also has to be able to go from there to d.
func (m *Calendar) blockedTo(d Date) (why string, off bool) {
	if why, off = m.blocked(d); off {
		return why, off
	}
	w := m.wallTo(d)
	return w.why, !w.at.IsZero()
}

// wall is the first date on the way from one end of a range that can't be
// picked, so the range can't go to it or past it. Its zero value is no wall.
type wall struct {
	at  Date
	why string
}

// wallTo returns the wall between the end of a range that's picked and d.
func (m *Calendar) wallTo(d Date) wall {
	if m.gaps || m.anchor.IsZero() {
		return wall{}
	}
	step := 1
	if d.Before(m.anchor) {
		step = -1
	}
	for at := m.anchor; at.Compare(d)*step <= 0; at = at.AddDays(step) {
		if why, off := m.blocked(at); off {
			return wall{at: at, why: at.Format("2 Jan") + ": " + why}
		}
	}
	return wall{}
}

// end returns the date that the range being picked goes to for now. That's the
// one under the pointer, or else the cursor's.
func (m *Calendar) end() Date {
	if !m.hover.IsZero() {
		return m.hover
	}
	return m.Cursor()
}

// shown returns the range to draw. While one is being picked, it's what it would
// be if it was picked now, or only its first end if it can't go that far.
func (m *Calendar) shown() Range {
	if m.anchor.IsZero() {
		return m.val
	}
	end := m.end()
	if _, off := m.blockedTo(end); off {
		end = m.anchor
	}
	return NewRange(m.anchor, end)
}

// pick moves the cursor to d and picks it, if it can be picked. In a calendar
// of ranges, that's the first or the other end of a range.
func (m *Calendar) pick(d Date) tea.Cmd {
	m.moveTo(d)
	if _, off := m.blockedTo(d); off {
		return nil
	}
	switch {
	case !m.anchor.IsZero():
		return m.picked(NewRange(m.anchor, d))
	case m.ranges:
		m.anchor = d
		return nil
	default:
		return m.picked(Range{From: d, To: d})
	}
}

// picked makes r the value for the user, and sends it if it's another one.
func (m *Calendar) picked(r Range) tea.Cmd {
	m.anchor = Date{}
	changed := r != m.val
	m.val = r
	if m.onPick != nil {
		return m.onPick(changed)
	}
	if !changed {
		return nil
	}
	msg := ChangeMsg{ID: m.id, Range: m.val}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// HandleKey handles key press k while the calendar has focus, as [key.Run]
// does, and reports whether it used the key. It's for a program that routes
// keys itself instead of with [bloom.Root.Update].
func (m *Calendar) HandleKey(k tea.KeyPressMsg, _ *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}

// handlers returns the calendar's key handlers, for its node.
func (m *Calendar) handlers() []key.Handler {
	m.keys.Sync()
	km := m.keys.Get()
	move := func(b key.Binding, to func(d Date) Date) key.Handler {
		return key.Do(b, func() tea.Cmd { m.moveTo(to(m.Cursor())); return nil })
	}
	days := func(b key.Binding, n int) key.Handler {
		return move(b, func(d Date) Date { return d.AddDays(n) })
	}
	turn := func(b key.Binding, n int) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.turn(n) }).When(func() bool { return m.turns(n) != 0 })
	}
	hs := []key.Handler{
		days(km.Left, -1), days(km.Right, 1), days(km.Up, -7), days(km.Down, 7),
		move(km.WeekStart, func(d Date) Date { return d.AddDays(-m.column(d)) }),
		move(km.WeekEnd, func(d Date) Date { return d.AddDays(6 - m.column(d)) }),
		turn(km.PrevMonth, -1), turn(km.NextMonth, 1), turn(km.PrevYear, -12), turn(km.NextYear, 12),
		move(km.Today, func(Date) Date { return m.today() }),
		key.Do(km.Pick, func() tea.Cmd { return m.pick(m.Cursor()) }),
	}
	if !m.ranges {
		return hs
	}
	picked := func() bool { return !m.val.IsZero() }
	pending := func() bool { return !m.anchor.IsZero() }
	return append(hs,
		move(km.RangeStart, func(Date) Date { return m.val.From }).When(picked),
		move(km.RangeEnd, func(Date) Date { return m.val.To }).When(picked),
		key.Do(km.Cancel, func() tea.Cmd { m.anchor = Date{}; return nil }).When(pending),
	)
}

// column returns the column that d is in, from 0 for the first day of the week.
func (m *Calendar) column(d Date) int { return int(d.Weekday()-m.weekStart+7) % 7 }

// clicked focuses a calendar that keeps its own focus. With the model's focus,
// the Root moves the focus on a click.
func (m *Calendar) clicked() {
	if m.focus == nil {
		m.focused = true
	}
}

// drag handles the left button in a calendar of ranges, with d the day under the
// pointer, if any. A press and a release on one day pick it. A move to another
// day in between picks the range that the pointer is dragged across, or moves the
// other end of a range that has one. A drag that's canceled undoes that.
func (m *Calendar) drag(e on.Event, d Date) tea.Cmd {
	u := &m.undo
	if e.Canceled {
		if m.dragging && !m.anchor.IsZero() {
			m.anchor, m.cursor, m.view, m.goal = u.anchor, u.cursor, u.view, u.goal
		}
		m.pressed, m.dragging = Date{}, false
		return nil
	}
	if _, ok := e.Msg.(tea.MouseClickMsg); ok {
		m.pressed, m.dragging = d, false
		u.anchor, u.cursor, u.view, u.goal = m.anchor, m.cursor, m.view, m.goal
		return nil
	}
	if m.dragging && m.anchor.IsZero() { // the range was replaced, or canceled with a key
		m.pressed, m.dragging = Date{}, false
	}
	if m.pressed.IsZero() {
		return nil
	}
	if !d.IsZero() && (d != m.pressed || m.dragging) {
		if m.anchor.IsZero() {
			if _, off := m.blocked(m.pressed); off {
				return nil
			}
			m.anchor = m.pressed
		}
		m.clicked()
		m.dragging = true
		m.moveTo(d)
	}
	if !e.Done {
		return nil
	}
	dragged := m.dragging
	m.pressed, m.dragging = Date{}, false
	switch {
	case dragged && m.Cursor() == m.anchor:
		return nil // back to where it started, as if that was clicked
	case dragged:
		return m.pick(m.Cursor())
	case d.IsZero():
		return nil // released outside the days
	}
	m.clicked()
	return m.pick(d)
}

// onWheel turns the month while the calendar has focus. Otherwise, scrolling
// past the calendar would change it.
func (m *Calendar) onWheel(dx, dy int) tea.Cmd {
	n := 1
	if dx+dy < 0 {
		n = -1
	}
	if !m.Focused() || m.turns(n) == 0 {
		return on.Pass
	}
	return m.turn(n)
}
