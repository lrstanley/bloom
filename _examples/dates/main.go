// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command dates is a tour of the datetime petals, which pick dates from
// a calendar:
//
//   - a stay, as a field that opens two months with week numbers. It's a range
//     of nights, which can't cross a day that the hotel is closed.
//   - a reminder, as a field for a single date that isn't in the past, and that
//     can be cleared
//   - a calendar that's always shown, with a dot at each day that has something
//     on it
//
// The line under them shows the last change. Under that is the help petal's bar
// of the keys that work now. "?" opens a list of every key.
//
// Keys: tab and shift+tab move the focus, and enter opens a field's calendar. In
// a calendar, the arrows or h, j, k and l move by day and week, pgup and pgdown
// turn the month, t goes to today, and enter or space picks. A range is picked by
// its two ends, and esc drops the first one, then closes the calendar. "?" lists
// every key, and q quits. With the mouse, click a day, or drag across the days of
// a range. The arrows beside a month turn it, as does the wheel.
package main

import (
	"fmt"
	"os"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// quit is the app's own key, on the outermost node. The help bar lists it last,
// and leaves it out last when there is little room.
var quit = key.Register(key.New("app.quit", "quit", "q", "ctrl+c").WithOrder(1).WithWeight(1))

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme

	stay, remind *datetime.Picker
	agenda       *datetime.Calendar
	last         string

	bar  *help.Bar     // lists the keys that work now, on the last line
	help *help.Overlay // lists every key, on "?"
}

// nights says how long a stay is.
func nights(r datetime.Range) string {
	if r.Nights() == 1 {
		return "1 night"
	}
	return fmt.Sprintf("%d nights", r.Nights())
}

// newModel returns the program's model. now tells the time, so that a test can
// have a today of its own.
func newModel(now func() time.Time) *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, last: "nothing picked yet"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	today := datetime.DateOf(now())

	// The days are relative to today, so that there's something to see whenever
	// the example runs.
	closed := map[datetime.Date]string{
		today.AddDays(12): "closed for a wedding",
		today.AddDays(13): "closed for a wedding",
		today.AddDays(26): "closed for the holidays",
	}
	events := map[datetime.Date]string{
		today.AddDays(-3): "retro",
		today.AddDays(2):  "standup, 1:1 with Jo",
		today.AddDays(9):  "release",
	}

	m.stay = datetime.NewPicker(datetime.NewRangeCalendar().Clock(now).Months(2).WeekNumbers(true).Min(today).
		Disable(func(d datetime.Date) (string, bool) { why, ok := closed[d]; return why, ok }).
		Summary(nights)).
		SetID("stay").FocusFrom(&m.focus).Look(datetime.Boxed).Label("Stay").
		OnChange(m.changed)
	m.remind = datetime.NewPicker(datetime.NewCalendar().Clock(now).Min(today)).
		SetID("reminder").FocusFrom(&m.focus).Look(datetime.Boxed).Label("Remind me").Format("Mon 2 Jan 2006").
		Clearable(true).OnChange(m.changed)
	m.agenda = datetime.NewCalendar().Clock(now).
		Events(func(d datetime.Date) string { return events[d] }).
		SetID("agenda").FocusFrom(&m.focus).OnChange(m.changed)

	m.focus.Set(m.stay.ID())
	m.bar = help.NewBar(m.ui)
	m.help = help.NewOverlay(m.ui)
	return m
}

func (m *model) changed(msg datetime.ChangeMsg) tea.Cmd {
	switch {
	case msg.IsZero():
		m.last = fmt.Sprintf("%s: none", msg.ID)
	case msg.From == msg.To:
		m.last = fmt.Sprintf("%s: %s", msg.ID, msg.From)
	default:
		m.last = fmt.Sprintf("%s: %s to %s", msg.ID, msg.From, msg.To)
	}
	return nil
}

func (m *model) Init() tea.Cmd { return m.ui.Init() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	// The pickers close their calendars once the focus leaves them.
	for _, p := range []*datetime.Picker{m.stay, m.remind} {
		cmd, _ := p.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	cmd, _ := m.help.Update(msg, m.ui.Frame())
	return m, tea.Batch(append(cmds, cmd)...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	caption := func(s string) bloom.Child {
		return bloom.Text(s).Style(m.theme.Subtle().Italic(true))
	}
	fields := bloom.Column(
		caption("a range, in two months"),
		m.stay,
		bloom.Fixed(1, nil),
		caption("a single date, not in the past"),
		m.remind,
	)
	agenda := bloom.Column(caption("always shown, with events"), bloom.Fixed(1, nil), m.agenda)
	return m.help.Attach(bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2),
			bloom.Row(bloom.Fixed(34, fields), bloom.Fill(agenda)).Gap(6))),
		bloom.Fixed(1, bloom.Text(" "+m.last).Style(m.theme.Muted()).Truncate()),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(key.Do(quit, func() tea.Cmd { return tea.Quit })))
}

func main() {
	if _, err := tea.NewProgram(newModel(time.Now)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
