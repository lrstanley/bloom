// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	dayWidth   = 3                // two digits, and the cell after them
	gridWidth  = 1 + 7*dayWidth   // one cell more, for the cursor's mark before the first day
	numWidth   = 3                // a week's number, and the space before the grid
	maxWeeks   = 6                // the most weeks a month is part of
	headRows   = 2                // the month's name, and the names of the days
	arrowWidth = 1 + dayWidth - 1 // a button that turns the month, with the space around it
)

// dims is how much of the calendar fits.
type dims struct {
	months, weeks int
	numbers, note bool
	month         int // how wide a month is
	w, h          int
}

// fits returns how much of the calendar fits in avail, with gap cells between
// months. In less width, the week
// numbers go first, and then months. In less height, the line under the months
// goes first, and then weeks.
func (m *Calendar) fits(gap int, avail bloom.Size) dims {
	d := dims{months: m.months, numbers: m.weekNumbers, weeks: maxWeeks, note: m.hasNote()}
	for {
		d.month = gridWidth
		if d.numbers {
			d.month += numWidth
		}
		d.w = d.months*d.month + (d.months-1)*gap
		if d.w <= avail.W {
			break
		}
		if d.numbers {
			d.numbers = false
			continue
		}
		if d.months == 1 {
			break
		}
		d.months, d.numbers = d.months-1, m.weekNumbers
	}
	if d.note && avail.H <= headRows+d.weeks {
		d.note = false
	}
	d.weeks = max(min(d.weeks, avail.H-headRows), 1)
	d.h = headRows + d.weeks
	if d.note {
		d.h++
	}
	return d
}

// hasNote reports whether the calendar has a line under the months. It's there
// if there can be something to say on it, so that nothing moves when there is.
func (m *Calendar) hasNote() bool {
	return m.ranges || m.off != nil || m.events != nil || !m.min.IsZero() || !m.max.IsZero()
}

// Measure implements [bloom.Measurer]. The size fits the months, each with six
// weeks, so that it stays the same as the months are turned.
func (m *Calendar) Measure(avail bloom.Size) bloom.Size {
	d := m.fits(m.styles.Get().MonthGap, avail)
	return bloom.Size{W: min(d.w, avail.W), H: min(d.h, avail.H)}
}

// Layout implements [bloom.Child]. It lays out the months side by side, with
// what there is to say about the cursor's date under them.
//
// Layout doesn't change the calendar's value or its cursor. The handlers it
// makes do, when they run.
func (m *Calendar) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	d := m.fits(st.MonthGap, ctx.Size())
	m.drawn = d.months
	g := grid{
		m: m, st: st, dims: d,
		first: m.first(d.months), cursor: m.Cursor(), today: m.today(), shown: m.shown(),
		// While the calendar of a Picker is open, it has the picker's focus.
		focused: !m.disabled && (m.onPick != nil || drawfocus.Shown(ctx, m.Focused(), m.focus)),
	}
	if !m.dragging { // the weeks don't move from under a drag
		m.top = g.topWeek()
	}
	g.top = m.top
	g.before, g.after = m.wallTo(g.first), m.wallTo(g.first.AddMonths(d.months-1).last())

	heads, names, weeks := make([]bloom.Child, d.months), make([]bloom.Child, d.months), make([]bloom.Child, d.months)
	for i := range d.months {
		month := g.first.AddMonths(i)
		heads[i] = bloom.Fixed(d.month, g.head(i, month))
		names[i] = bloom.Fixed(d.month, g.weekdays())
		weeks[i] = bloom.Fixed(d.month, g.weeks(month))
	}
	days := bloom.Row(weeks...).Gap(st.MonthGap)
	if !m.disabled {
		if m.ranges {
			days = days.On(
				on.Drag(func(e on.Event) tea.Cmd { return m.drag(e, g.at(e.X, e.Y)) }),
				// The drag picks. This keeps the click from the nodes around.
				on.Click(func() tea.Cmd { return nil }),
				// The range that's being picked follows the pointer.
				on.Mouse(func(e on.Event) tea.Cmd { m.hover = g.at(e.X, e.Y); return on.Pass }),
				on.Hover(func(over bool) tea.Cmd {
					if !over {
						m.hover = Date{}
					}
					return nil
				}),
			)
		} else {
			days = days.On(on.ClickAt(func(e on.Event) tea.Cmd {
				at := g.at(e.X, e.Y)
				if at.IsZero() {
					return nil
				}
				m.clicked()
				return m.pick(at)
			}))
		}
	}
	rows := []bloom.Child{
		bloom.Fixed(1, bloom.Row(heads...).Gap(st.MonthGap)),
		bloom.Fixed(1, bloom.Row(names...).Gap(st.MonthGap)),
		bloom.Fixed(d.weeks, days),
	}
	if d.note {
		rows = append(rows, bloom.Fixed(1, g.note()))
	}

	node := bloom.Box(lipgloss.NewStyle(), bloom.Column(rows...)).ID(m.id)
	if !m.disabled {
		node = node.On(on.Scroll(m.onWheel))
		if m.focus != nil {
			node = node.Keys(m.handlers()...).Focusable()
		} else if m.focused {
			node = node.Keys(m.handlers()...)
		}
	}
	return bloom.Column(bloom.Fixed(d.h, bloom.Row(bloom.Fixed(d.w, node))))
}

// grid is a calendar as it's drawn in one layout.
type grid struct {
	dims

	m       *Calendar
	st      *CalendarStyles
	first   Date // the first month shown
	top     int  // how many weeks of each month are out of sight above, for lack of room
	cursor  Date
	today   Date
	shown   Range
	focused bool

	before, after wall // what stops a range that's being picked, in the days shown
}

// start returns the first day of the week that month's first day is in.
func (g *grid) start(month Date) Date { return month.AddDays(-g.m.column(month)) }

// topWeek returns the first week to show of each month, so that the cursor's is
// in sight.
func (g *grid) topWeek() int {
	week := g.cursor.Sub(g.start(g.cursor.first())) / 7
	return max(week-g.dims.weeks+1, 0)
}

// at returns the day at column x and row y of the weeks, or the zero Date if
// there's none. The space around a day's number is a part of the day.
func (g *grid) at(x, y int) Date {
	stride := g.month + g.st.MonthGap
	if x < 0 || y < 0 || y >= g.dims.weeks || x/stride >= g.months {
		return Date{}
	}
	month := g.first.AddMonths(x / stride)
	x = x%stride - (g.month - gridWidth) - 1
	if x < 0 || x >= 7*dayWidth {
		return Date{}
	}
	d := g.start(month).AddDays((g.top+y)*7 + x/dayWidth)
	if d.first() != month {
		return Date{}
	}
	return d
}

// head returns the name of the month that's i-th from the left. The buttons
// that turn the month are at the start of the first one and at the end of the
// last.
func (g *grid) head(i int, month Date) bloom.Child {
	var prev, next bloom.Child
	if i == 0 {
		prev = g.button(g.st.Prev, "prev", -1)
	}
	if i == g.months-1 {
		next = g.button(g.st.Next, "next", 1)
	}
	name := month.Format("January 2006")
	pad := max((gridWidth-2*arrowWidth-ansi.StringWidth(name))/2, 0)
	return bloom.Row(
		bloom.Fixed(g.month-gridWidth, nil),
		bloom.Fixed(arrowWidth, prev),
		bloom.Fill(bloom.Text(strings.Repeat(" ", pad)+name).Style(g.st.Title).Truncate()),
		bloom.Fixed(arrowWidth, next),
	)
}

// button returns the button that turns the month by n. With ctrl, alt or shift
// held, it turns the year. Many terminals keep shift for selecting text.
func (g *grid) button(s, name string, n int) bloom.Child {
	m := g.m
	node := bloom.Text(" " + s + " ").NoWrap().ID(m.id.Sub(name))
	if m.disabled || m.turns(n) == 0 {
		return node.Style(g.st.ButtonDisabled)
	}
	return node.Style(g.st.Button).HoverStyle(g.st.ButtonHover).On(on.ClickAt(func(e on.Event) tea.Cmd {
		m.clicked()
		if e.Msg != nil && e.Msg.Mouse().Mod&(tea.ModShift|tea.ModCtrl|tea.ModAlt) != 0 {
			return m.turn(12 * n)
		}
		return m.turn(n)
	}))
}

// weekdays returns the names of the days, over their columns.
func (g *grid) weekdays() bloom.Child {
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", g.month-gridWidth+1))
	for i := range 7 {
		b.WriteString(((g.m.weekStart + time.Weekday(i)) % 7).String()[:2] + " ")
	}
	return bloom.Text(b.String()).Style(g.st.Weekday).NoWrap()
}

// weeks returns the weeks of month that are in sight.
func (g *grid) weeks(month Date) bloom.Child {
	rows := make([]bloom.Child, 0, g.dims.weeks)
	last := month.last()
	for i := range g.dims.weeks {
		from := g.start(month).AddDays((g.top + i) * 7)
		if from.After(last) {
			break
		}
		rows = append(rows, bloom.Fixed(1, g.week(from, month)))
	}
	return bloom.Column(rows...)
}

// week returns the week that starts on from, with only the days of month.
func (g *grid) week(from, month Date) bloom.Child {
	cells := make([]bloom.Child, 0, 2+2*7)
	add := func(n int, c bloom.Child) { cells = append(cells, bloom.Fixed(n, c)) }
	if g.numbers {
		_, n := from.AddDays((int(time.Thursday-g.m.weekStart) + 7) % 7).In(time.UTC).ISOWeek()
		s := strconv.Itoa(n)
		add(numWidth, bloom.Text(strings.Repeat(" ", max(2-len(s), 0))+s).Style(g.st.WeekNumber).NoWrap())
	}
	add(1, g.between(Date{}, from, month, false))
	for i := range 7 {
		d, ev := from.AddDays(i), ""
		if d.Month != month.Month {
			add(2, nil)
		} else {
			ev = g.events(d)
			add(2, g.day(d, ev))
		}
		next := Date{}
		if i < 6 {
			next = d.AddDays(1)
		}
		add(1, g.between(d, next, month, ev != ""))
	}
	return bloom.Row(cells...)
}

// day returns the number of day d, which has the events ev.
func (g *grid) day(d Date, ev string) bloom.Child {
	m, st := g.m, g.st
	s := strconv.Itoa(d.Day)
	if len(s) < 2 {
		s = " " + s
	}
	why, off := m.blocked(d)
	end := d == g.shown.From || d == g.shown.To
	sty := st.Day
	switch {
	case end:
		sty = st.Picked
	case g.shown.Contains(d):
		sty = style.Onto(st.InRange, sty)
	}
	mark := func(over lipgloss.Style) {
		if end {
			// The day's own colors would be hard to read on the fill.
			over = lipgloss.NewStyle().Underline(over.GetUnderline()).Strikethrough(over.GetStrikethrough())
		}
		sty = style.Onto(over, sty)
	}
	if off || m.disabled {
		mark(st.Disabled)
	}
	if d == g.today {
		mark(st.Today)
	}
	// The space before a single digit gets no lines through or under it.
	sty = sty.UnderlineSpaces(false).StrikethroughSpaces(false)
	node := bloom.Text(s).Style(sty).NoWrap()
	if m.disabled {
		return node
	}
	tip := why
	if !off {
		tip, off = g.walled(d)
	}
	if ev != "" {
		tip = strings.TrimPrefix(tip+"\n"+ev, "\n")
	}
	if !off && !end {
		node = node.HoverStyle(style.Onto(sty.UnsetBackground(), st.DayHover))
	}
	return node.Tooltip(tip)
}

// walled reports what [Calendar.blockedTo] does for a day d that can be picked by
// itself. It doesn't look at every day on the way there, for each day shown.
func (g *grid) walled(d Date) (why string, off bool) {
	w := g.after
	past := !d.Before(w.at)
	if d.Before(g.m.anchor) {
		w = g.before
		past = !d.After(w.at)
	}
	if w.at.IsZero() || !past {
		return "", false
	}
	return w.why, true
}

func (g *grid) events(d Date) string {
	if g.m.events == nil {
		return ""
	}
	return g.m.events(d)
}

// between returns what goes in the cell between days a and b of a week, either
// of which can be outside month or the zero Date. That's the mark of a cursor
// beside it, the dot of a's events if it has any, or the link of a range that
// goes on past it.
func (g *grid) between(a, b, month Date, dot bool) bloom.Child {
	in := func(d Date) bool { return d.Year == month.Year && d.Month == month.Month }
	var fill lipgloss.Style
	s, sty := "", lipgloss.NewStyle()
	if in(a) && in(b) && g.shown.Contains(a) && g.shown.Contains(b) {
		s, fill = g.st.Link, g.st.InRange
	}
	switch {
	case g.focused && in(a) && a == g.cursor:
		s, sty = g.st.CursorClose, g.st.Cursor
	case g.focused && in(b) && b == g.cursor:
		s, sty = g.st.CursorOpen, g.st.Cursor
	case dot:
		s, sty = g.st.Dot, g.st.DotStyle
	}
	if s == "" {
		return nil
	}
	return bloom.Text(s).Style(style.Onto(sty, fill)).NoWrap()
}

// note returns the line under the months: what there is to say about the
// cursor's date, and how long the range is.
func (g *grid) note() bloom.Child {
	m := g.m
	_, pending := m.Pending()
	at := g.cursor
	if pending {
		at = m.end()
	}
	note, off := m.blockedTo(at)
	if note == "" {
		note = g.events(at)
	}
	if !g.focused {
		note = "" // the cursor doesn't show either
	}
	sum := ""
	if m.ranges && m.summary != nil && !g.shown.IsZero() && (!pending || !off) {
		sum = m.summary(g.shown)
	}
	return bloom.Row(
		bloom.Fixed(g.month-gridWidth+1, nil),
		bloom.Fill(bloom.Text(note).Style(g.st.Note).Truncate()),
		bloom.Auto(bloom.Text(sum).Style(g.st.Summary).NoWrap()),
		bloom.Fixed(1, nil),
	)
}

var _ interface {
	bloom.Child
	bloom.Measurer
} = (*Calendar)(nil)
