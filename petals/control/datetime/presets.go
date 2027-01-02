// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/petals/collection/list"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Preset is a time that's named by how it relates to now, such as "in 15m" or
// "tomorrow 09:00". Make one with [In], [Today], [Tomorrow] or [Next], or fill in
// the struct.
type Preset struct {
	// Label names the preset. If it's empty, the presets that this package makes
	// name themselves.
	Label string
	// At returns the time that the preset is, given the time now. It's asked again
	// each time the preset is drawn, and when it's picked. now is in the zone of
	// the list it's in.
	At func(now time.Time) time.Time

	// name returns the label of a preset without one, for a layout of the time of
	// day.
	name func(layout string) string
}

// In returns the preset for d from now, such as "in 15m".
func In(d time.Duration) Preset {
	return Preset{
		At:   func(now time.Time) time.Time { return now.Add(d) },
		name: func(string) string { return "in " + FormatDuration(d) },
	}
}

// Today returns the preset for t today, such as "today 18:00". It can't be picked
// once that has passed.
func Today(t Time) Preset { return daily("today", 0, t) }

// Tomorrow returns the preset for t tomorrow, such as "tomorrow 09:00".
func Tomorrow(t Time) Preset { return daily("tomorrow", 1, t) }

func daily(name string, days int, t Time) Preset {
	return Preset{
		At:   func(now time.Time) time.Time { return t.On(DateOf(now).AddDays(days), now.Location()) },
		name: func(layout string) string { return name + " " + t.Format(layout) },
	}
}

// Next returns the preset for the first t on a day of the week that's still to
// come, such as "Monday 09:00". That can be today.
func Next(d time.Weekday, t Time) Preset {
	return Preset{
		At: func(now time.Time) time.Time {
			on := DateOf(now)
			on = on.AddDays(int(d-on.Weekday()+7) % 7)
			if at := t.On(on, now.Location()); at.After(now) {
				return at
			}
			return t.On(on.AddDays(7), now.Location())
		},
		name: func(layout string) string { return d.String() + " " + t.Format(layout) },
	}
}

// Named returns the preset with another label, for example "tonight" for
// Today(NewTime(20, 0, 0)).
func (p Preset) Named(label string) Preset { p.Label = label; return p }

// text returns the preset's label.
func (p Preset) text(layout string) string {
	if p.Label == "" && p.name != nil {
		return p.name(layout)
	}
	return p.Label
}

// PresetMsg reports that the user picked one of the [Presets]. The list sends it
// when [Presets.OnPick] isn't set.
type PresetMsg struct {
	// ID is the list's ID.
	ID bloom.ID
	// Time is the time that the preset is, as of when it was picked. It's in the
	// list's zone.
	Time time.Time
	// Label is the preset's label, and Index is its position in the list.
	Label string
	Index int
}

// Presets is a list of times to pick from, each beside the time and the day that
// it works out to now. A time that has passed can't be picked, and the cursor
// steps over it. Make one with [NewPresets].
type Presets struct {
	list    *list.Model
	presets []Preset
	widest  int         // the width of the longest label
	method  ansi.Method // how the terminal measures text, as of the last layout

	hours12 bool
	zone    *time.Location
	now     func() time.Time
	ticks   int // how often the list was started, so that an old tick stops

	onPick func(PresetMsg) tea.Cmd
}

// NewPresets returns a list of presets, with the default styles and keys. It
// starts focused, with the cursor on the first.
func NewPresets(presets ...Preset) *Presets {
	m := &Presets{zone: time.Local, now: time.Now}
	m.list = list.New(nil).Filterable(false).SkipDisabled(true).Render(m.row).
		OnMove(func(list.Event) tea.Cmd { return nil }).
		OnActivate(m.picked)
	return m.SetPresets(presets...).SetID(bloom.NewID("presets"))
}

// ID returns the list's ID, which is the ID of its node in the frame.
func (m *Presets) ID() bloom.ID { return m.list.ID() }

// SetID sets the list's ID, replacing the one [NewPresets] made. Use it to give
// the list an ID that the program can focus with [bloom.Focus].
func (m *Presets) SetID(id bloom.ID) *Presets { m.list.SetID(id); return m }

// SetPresets replaces the presets. The cursor stays at the same row.
func (m *Presets) SetPresets(presets ...Preset) *Presets {
	m.presets = slices.Clone(presets)
	m.list.SetSource(presetSource{m})
	return m.measure()
}

// List returns the list that the presets are in, for its title, its look, its
// styles and its keys. Its source, Render, OnMove and OnActivate are the presets'
// own.
func (m *Presets) List() *list.Model { return m.list }

// Hours12 sets whether times are written on a 12-hour clock, with AM or PM.
func (m *Presets) Hours12(on bool) *Presets { m.hours12 = on; return m.measure() }

// measure finds the width of the longest label.
func (m *Presets) measure() *Presets {
	m.widest = 0
	for _, p := range m.presets {
		m.widest = max(m.widest, m.method.StringWidth(p.text(m.layout())))
	}
	return m
}

// Zone sets the time zone that the presets are in. It says when a day starts, and
// what 09:00 is. The default is [time.Local].
func (m *Presets) Zone(loc *time.Location) *Presets {
	return m.retime(func() { m.zone = loc })
}

// Clock sets the function that tells the time now. The default is [time.Now].
func (m *Presets) Clock(now func() time.Time) *Presets {
	return m.retime(func() { m.now = now })
}

// retime runs set, which changes what now is, and moves the cursor off a time
// that has passed as of then. A cursor that's still at the top stays there, on
// what's then the first preset that can be picked.
func (m *Presets) retime(set func()) *Presets {
	_, cursor, ok := m.list.Cursor()
	top := !ok || cursor == m.first()
	set()
	if first := m.first(); top && first != cursor {
		m.list.SetCursor(first) // which scrolls to it, so not if it's there already
	}
	m.list.SkipDisabled(true)
	return m
}

// first returns the list's key of the first preset that can be picked.
func (m *Presets) first() string {
	now := m.here()
	return strconv.Itoa(slices.IndexFunc(m.presets, func(p Preset) bool { return !p.At(now).Before(now) }))
}

// OnPick sets fn to run when the user picks a preset. Without it, the list sends
// a [PresetMsg].
func (m *Presets) OnPick(fn func(PresetMsg) tea.Cmd) *Presets { m.onPick = fn; return m }

// FocusFrom has the list take its focus from f, the model's focus. See
// [list.Model.FocusFrom].
func (m *Presets) FocusFrom(f *bloom.Focus) *Presets { m.list.FocusFrom(f); return m }

// Focus focuses the list.
func (m *Presets) Focus() tea.Cmd { return m.list.Focus() }

// Blur takes the focus from the list.
func (m *Presets) Blur() { m.list.Blur() }

// Focused reports whether the list has focus.
func (m *Presets) Focused() bool { return m.list.Focused() }

// Start has the program drawn again each minute, so that the times shown stay up
// to date. Return the command, for example from Init, and pass the list every
// message.
func (m *Presets) Start() tea.Cmd {
	m.ticks++
	return m.tick()
}

// presetTick says that a minute has passed since the list was drawn.
type presetTick struct {
	m   *Presets
	run int
}

// tick returns a command that waits for the next minute.
func (m *Presets) tick() tea.Cmd {
	now, msg := m.now(), presetTick{m, m.ticks}
	return tea.Tick(now.Truncate(time.Minute).Add(time.Minute).Sub(now), func(time.Time) tea.Msg { return msg })
}

// Update handles a message, and reports whether it used msg. f is the frame on
// screen. Pass it every message, if the presets were started (see
// [Presets.Start]). It ignores key presses, which reach the list's node through
// [bloom.Root.Update] or [Presets.HandleKey].
func (m *Presets) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if t, ok := msg.(presetTick); ok && t.m == m {
		if t.run != m.ticks {
			return nil, true
		}
		m.retime(func() {}) // the time under the cursor may have passed
		return m.tick(), true
	}
	return m.list.Update(msg, f)
}

// HandleKey handles key press k with the list's keys, and reports whether it used
// it. f is the frame on screen. It's for a program that routes keys itself
// instead of with [bloom.Root.Update].
func (m *Presets) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.list.HandleKey(k, f)
}

// Layout implements [bloom.Child]. It draws the list.
func (m *Presets) Layout(ctx bloom.Context) bloom.Child {
	if method := ctx.WidthMethod(); method != m.method {
		m.method = method
		m.measure()
	}
	return m.list
}

// here returns the time now, in the list's zone.
func (m *Presets) here() time.Time { return m.now().In(m.zone) }

func (m *Presets) layout() string { return clockLayout(m.hours12, false) }

// picked reports that the preset of a row was picked.
func (m *Presets) picked(e list.Event) tea.Cmd {
	p := &m.presets[e.Index]
	msg := PresetMsg{ID: m.ID(), Time: p.At(m.here()).In(m.zone), Label: p.text(m.layout()), Index: e.Index}
	if m.onPick != nil {
		return m.onPick(msg)
	}
	return func() tea.Msg { return msg }
}

// row draws a preset, with its time in a column after the longest label. With
// little room, the gap goes first, and then the ends of the labels.
func (m *Presets) row(r list.Row) bloom.Child {
	const gap, least = 3, 7 // the space before the times, and the least a label gets with it
	detail, sty := r.Item.Detail, r.Ink.Muted
	if r.Item.Disabled {
		detail, sty = r.Item.Reason, r.Ink.Disabled
	}
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		room := ctx.Width() - len(m.layout()) - len(" today")
		return bloom.Row(
			bloom.Fixed(min(max(room, least), m.widest+gap)-1, bloom.Text(r.Item.Title).Style(r.TextStyle()).Truncate()),
			bloom.Fixed(1, nil),
			bloom.Fill(bloom.Text(detail).Style(sty).Truncate()),
		)
	})
}

// presetSource makes the list's items from its presets, as of now.
type presetSource struct{ m *Presets }

// Len implements [list.Source].
func (s presetSource) Len() int { return len(s.m.presets) }

// Item implements [list.Source].
func (s presetSource) Item(i int) list.Item {
	p, now := &s.m.presets[i], s.m.here()
	at := p.At(now).In(s.m.zone)
	it := list.Item{Key: strconv.Itoa(i), Title: p.text(s.m.layout())}
	if at.Before(now) {
		it.Disabled, it.Reason = true, "already past"
	} else {
		it.Detail = at.Format(s.m.layout()) + " " + dayFrom(DateOf(now), DateOf(at))
	}
	return it
}

// dayFrom names the day d as seen from today: "today", "Sat" within a week, and
// otherwise with its date.
func dayFrom(today, d Date) string {
	switch n := d.Sub(today); {
	case n == 0:
		return "today"
	case n > 0 && n < 7:
		return d.Format("Mon")
	case d.Year == today.Year:
		return d.Format("Mon 2 Jan")
	}
	return d.Format(dayLayout)
}
