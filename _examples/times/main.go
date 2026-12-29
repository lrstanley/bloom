// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command times is a tour of the datetime petals for times and durations. It
// plans some maintenance:
//
//   - when it starts, as a time in one of three time zones
//   - how long it takes, as text such as 90m or 1h30m. The line under it reads
//     the text back, with the time that the maintenance ends.
//   - when to be called about it, on a 12-hour clock, and only in office hours
//   - a list of starts to pick from, such as "in 1h". Each shows the time that
//     it is now. Picking one fills in the first field.
//
// The line under them shows the last change. Under that is the help petal's bar
// of the keys that work now. "?" opens a list of every key.
//
// Keys: tab and shift+tab move the focus. In a time, left and right move between
// the hour and the minute, digits type over them, up and down step them, and
// z switches the time zone. In the duration, up and down step the number at the
// caret. In the list, enter picks. "?" lists every key, and ctrl+c quits. With
// the mouse, click the arrows of a time, its time zone, or a row of the list, or
// turn the wheel over the field that has the focus.
package main

import (
	"fmt"
	"os"
	"time"
	_ "time/tzdata" // the time zones, for a computer without them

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
var quit = key.Register(key.New("app.quit", "quit", "ctrl+c").WithOrder(1).WithWeight(1))

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme

	start, call *datetime.TimeField
	length      *datetime.DurationField
	presets     *datetime.Presets
	last        string

	bar  *help.Bar     // lists the keys that work now, on the last line
	help *help.Overlay // lists every key, on "?"
}

// newModel returns the program's model. now tells the time, so that a test can
// have a now of its own.
func newModel(now func() time.Time) (*model, error) {
	var zones []*time.Location
	for _, name := range []string{"Europe/Berlin", "America/New_York", "UTC"} {
		loc, err := time.LoadLocation(name)
		if err != nil {
			return nil, err
		}
		zones = append(zones, loc)
	}

	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, last: "nothing changed yet"}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))

	m.start = datetime.NewTimeField().Zones(zones...).Clock(now).SetTime(datetime.NewTime(22, 0, 0)).
		SetID("start").FocusFrom(&m.focus).Look(datetime.Boxed).Label("Start").
		OnChange(func(msg datetime.TimeChangeMsg) tea.Cmd {
			m.presets.Zone(msg.Zone)
			if msg.OK {
				m.last = "start: " + m.start.When().Format("Mon 2 Jan 15:04 MST")
			}
			return nil
		})
	m.length = datetime.NewDurationField().Unit(time.Minute).Min(5 * time.Minute).Max(48 * time.Hour).
		SetDuration(90 * time.Minute).
		SetID("length").FocusFrom(&m.focus).Look(datetime.Boxed).Label("Takes").
		Describe(m.ends).
		OnChange(func(msg datetime.DurationChangeMsg) tea.Cmd {
			if msg.OK {
				m.last = fmt.Sprintf("takes: %v", msg.Duration)
			}
			return nil
		})
	m.call = datetime.NewTimeField().Hours12(true).SetTime(datetime.NewTime(16, 30, 0)).
		Between(datetime.NewTime(9, 0, 0), datetime.NewTime(17, 0, 0)).
		SetID("call").FocusFrom(&m.focus).Look(datetime.Boxed).Label("Call me at").
		OnChange(func(msg datetime.TimeChangeMsg) tea.Cmd {
			if msg.OK {
				m.last = "call: " + msg.Time.Format(time.Kitchen)
			}
			return nil
		})

	nine := datetime.NewTime(9, 0, 0)
	m.presets = datetime.NewPresets(
		datetime.In(15*time.Minute), datetime.In(time.Hour),
		datetime.Today(nine), datetime.Today(datetime.NewTime(20, 0, 0)).Named("tonight"),
		datetime.Tomorrow(nine), datetime.Next(time.Monday, nine),
	).Zone(zones[0]).Clock(now).SetID("presets").FocusFrom(&m.focus).
		OnPick(func(msg datetime.PresetMsg) tea.Cmd {
			m.start.Day(datetime.DateOf(msg.Time)).SetTime(datetime.TimeOf(msg.Time))
			m.last = "start: " + msg.Label + ", " + m.start.When().Format("Mon 2 Jan 15:04 MST")
			return nil
		})

	m.focus.Set(m.start.ID())
	m.bar = help.NewBar(m.ui)
	m.help = help.NewOverlay(m.ui)
	return m, nil
}

// ends says when the maintenance is over, if it takes d.
func (m *model) ends(d time.Duration) string {
	start := m.start.When()
	if start.IsZero() {
		return ""
	}
	return "until " + start.Add(d).Format("Mon 15:04")
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.ui.Init(), m.presets.Start()) }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	for _, p := range []interface {
		Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool)
	}{m.start, m.length, m.call, m.presets, m.help} {
		cmd, _ := p.Update(msg, m.ui.Frame())
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m *model) View() tea.View { return m.ui.View(m.layout()) }

func (m *model) layout() bloom.Child {
	caption := func(s string) bloom.Child {
		return bloom.Text(s).Style(m.theme.Subtle().Italic(true))
	}
	fields := bloom.Column(
		caption("a time, in a time zone"), m.start,
		bloom.Fixed(1, nil),
		caption("a duration, typed as text"), m.length,
		bloom.Fixed(1, nil),
		caption("12 hours, from 9 to 5"), m.call,
	)
	presets := bloom.Column(caption("or start"), bloom.Fixed(1, nil), bloom.Fixed(6, m.presets))
	return m.help.Attach(bloom.Column(
		bloom.Fill(bloom.Box(lipgloss.NewStyle().Padding(1, 2),
			bloom.Row(bloom.Fixed(34, fields), bloom.Fill(presets).Min(26).Collapsible(1)).Gap(5))),
		bloom.Fixed(1, bloom.Text(" "+m.last).Style(m.theme.Muted()).Truncate()),
		bloom.Fixed(1, bloom.Box(lipgloss.NewStyle().PaddingLeft(1), m.bar)),
	).Keys(key.Do(quit, func() tea.Cmd { return tea.Quit })))
}

func run() error {
	m, err := newModel(time.Now)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(m).Run()
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
