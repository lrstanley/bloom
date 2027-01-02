// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"slices"
	"time"

	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// TimeChangeMsg reports that the user changed the time in a [TimeField], or its
// zone. The field sends it when [TimeField.OnChange] isn't set.
type TimeChangeMsg struct {
	// ID is the field's ID.
	ID bloom.ID
	// Time is the time, and OK is whether there is one. There's none while the
	// field is empty or filled in only in part.
	Time Time
	OK   bool
	// Zone is the zone picked with [TimeField.Zones], or [time.Local].
	Zone *time.Location
}

// TimeSubmitMsg reports that enter was pressed in a [TimeField] with a valid
// value. The field sends it when [TimeField.OnSubmit] isn't set.
type TimeSubmitMsg struct {
	// ID is the field's ID.
	ID bloom.ID
	// Time is the time. OK is false if the field was left empty.
	Time Time
	OK   bool
	// Zone is the zone picked with [TimeField.Zones], or [time.Local].
	Zone *time.Location
}

// TimeField is a field for a time of day, which is typed or stepped one segment
// at a time: the hour, the minute, the second, and AM or PM. A line under it can
// say which time zone the time is in, and switch between several. Make one with
// [NewTimeField].
type TimeField struct {
	in    *input.Masked
	focus *bloom.Focus
	label string

	seconds, hours12 bool
	from, to         Time
	bounded          bool
	validate         func(t Time) error

	zones []*time.Location
	at    int  // the zone picked
	day   Date // the date the time is on, or zero for today
	now   func() time.Time

	was   Time // the time last set or sent, and whether there was one
	wasOK bool

	styles styled.Styles[TimeFieldStyles]
	look   Look
	drawn  TimeFieldStyles // the styles of the layout drawn last
	keys   key.Keys[TimeFieldKeyMap]

	onChange func(TimeChangeMsg) tea.Cmd
	onSubmit func(TimeSubmitMsg) tea.Cmd
}

// NewTimeField returns an empty field for an hour and a minute on a 24-hour
// clock, with the default styles and keys. It starts focused.
func NewTimeField() *TimeField {
	m := &TimeField{keys: key.NewKeys(DefaultTimeFieldKeyMap()), now: time.Now}
	m.styles = styled.New(func(sc style.Scope) TimeFieldStyles { return TimeFieldStylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	m.in = input.NewMasked(input.TimeMask(m.layout())).Stepper(true)
	m.in.StylesFunc(func(style.Scope) input.Styles { return m.drawn.Styles }).
		Validate(func(string) error { return m.check() }).
		OnChange(func(input.ChangeMsg) tea.Cmd { return m.changed() }).
		OnSubmit(func(input.SubmitMsg) tea.Cmd { return m.submitted() })
	return m.SetID(bloom.NewID("timefield"))
}

// ID returns the field's ID. It's the ID of the node that takes the focus.
func (m *TimeField) ID() bloom.ID { return m.in.ID() }

// SetID sets the field's ID, replacing the one [NewTimeField] made. Use it to
// give the field an ID that the program can focus with [bloom.Focus].
func (m *TimeField) SetID(id bloom.ID) *TimeField { m.in.SetID(id); return m }

// Input returns the input that the time is typed in, for what the field has no
// method for, such as a prefix or the input's keys. Its label, mask, styles,
// validation, Intercept, OnChange and OnSubmit are the field's own.
func (m *TimeField) Input() *input.Masked { return m.in }

// Label sets the field's label. It goes on the top edge of a field with a top
// border, as in the [Boxed] look, and otherwise before the field.
func (m *TimeField) Label(s string) *TimeField { m.label = s; return m }

// Seconds sets whether the time has seconds.
func (m *TimeField) Seconds(show bool) *TimeField { return m.format(m.hours12, show) }

// Hours12 sets whether the time is on a 12-hour clock, with AM or PM after it.
// It can be changed at any time. The time stays the same.
func (m *TimeField) Hours12(hours12 bool) *TimeField { return m.format(hours12, m.seconds) }

func (m *TimeField) layout() string { return clockLayout(m.hours12, m.seconds) }

// format has the time typed as the clock is set now.
func (m *TimeField) format(hours12, seconds bool) *TimeField {
	if hours12 == m.hours12 && seconds == m.seconds {
		return m // what's typed so far stays
	}
	t, ok := m.Value()
	m.hours12, m.seconds = hours12, seconds
	m.in.SetMask(input.TimeMask(m.layout()))
	if ok {
		m.SetTime(t)
	}
	return m
}

// Stepper sets whether the field has buttons that step the segment, as up and
// down do. It has them by default.
func (m *TimeField) Stepper(show bool) *TimeField { m.in.Stepper(show); return m }

// Clearable sets whether the user can empty the field with one key, or with
// a button that shows while a segment is filled in.
func (m *TimeField) Clearable(clearable bool) *TimeField { m.in.Clearable(clearable); return m }

// Required sets whether the field needs a time. While a required field is empty,
// its error is [ErrRequired].
func (m *TimeField) Required(required bool) *TimeField { m.in.Required(required); return m }

// Between has the field take only times from from to to, both included. If to is
// before from, that goes past midnight, for example from 22:00 to 06:00.
func (m *TimeField) Between(from, to Time) *TimeField {
	m.from, m.to, m.bounded = from, to, true
	return m.recheck()
}

// Validate sets fn to check the time as it changes, or its zone or day does. fn
// never sees an empty or incomplete time, or one that [TimeField.Between] rules
// out. Its error shows under the field once the focus leaves or the time is
// submitted.
func (m *TimeField) Validate(fn func(t Time) error) *TimeField {
	m.validate = fn
	return m.recheck()
}

// recheck finds the error of the time again, after what it's checked for changes.
func (m *TimeField) recheck() *TimeField {
	m.in.Validate(func(string) error { return m.check() })
	return m
}

// check returns what's wrong with a time that's filled in.
func (m *TimeField) check() error {
	t, ok := m.Value()
	switch {
	case !ok:
		return nil // the input says what's wrong with it
	case m.bounded && !t.within(m.from, m.to):
		return rangeError(m.from.Format(m.layout()), m.to.Format(m.layout()))
	case m.validate != nil:
		return m.validate(t)
	}
	return nil
}

// Err returns the error of the time, whether or not it shows yet.
func (m *TimeField) Err() error { return m.in.Err() }

// Check validates the time and returns its error, which shows from now on. Call
// it, for example, when a form is submitted.
func (m *TimeField) Check() error { return m.in.Check() }

// ShowsErr reports whether the field shows its error now.
func (m *TimeField) ShowsErr() bool { return m.in.ShowsErr() }

// HideErr hides the field's error, as before the first edit. Use it to start over,
// for example when a form is reset. Err still returns the error, which shows again
// once the next edit ends, or with Check.
func (m *TimeField) HideErr() { m.in.HideErr() }

// Disabled sets whether the field is disabled. A disabled field can't be focused
// or changed.
func (m *TimeField) Disabled(disabled bool) *TimeField { m.in.Disabled(disabled); return m }

// IsDisabled reports whether the field is disabled.
func (m *TimeField) IsDisabled() bool { return m.in.IsDisabled() }

// Value returns the time. ok is false while the field is empty, filled in only
// in part, or has a number out of its range. A time that [TimeField.Between] or
// [TimeField.Validate] turns away is still returned (see [TimeField.Err]).
func (m *TimeField) Value() (t Time, ok bool) {
	parsed, err := time.Parse(m.layout(), m.in.Value())
	// Parse takes 00 as the hour on a 12-hour clock, which has none.
	if err != nil || parsed.Format(m.layout()) != m.in.Value() {
		return Time{}, false
	}
	return TimeOf(parsed), true
}

// SetTime sets the time. It doesn't send a [TimeChangeMsg]. A field without
// [TimeField.Seconds] drops those of t.
func (m *TimeField) SetTime(t Time) *TimeField {
	m.in.SetValue(t.Format(m.layout()))
	m.was, m.wasOK = m.Value()
	return m
}

// Clear empties the field. It doesn't send a [TimeChangeMsg].
func (m *TimeField) Clear() *TimeField {
	m.in.SetValue("")
	m.was, m.wasOK = Time{}, false
	return m
}

// Zones sets the time zones that the time can be in, and picks the first. The
// zone picked shows under the field, with its offset from UTC. If there's more
// than one, the user can switch between them.
//
// Switching changes only the zone, and not the time that's typed: 09:00 in
// Berlin becomes 09:00 in New York. With no zones, which is the default, nothing
// shows, and the time is in [time.Local].
func (m *TimeField) Zones(locs ...*time.Location) *TimeField {
	m.zones, m.at = slices.Clone(locs), 0
	return m.recheck()
}

// Zone returns the zone picked, or [time.Local] without [TimeField.Zones].
func (m *TimeField) Zone() *time.Location {
	if len(m.zones) == 0 {
		return time.Local
	}
	return m.zones[m.at]
}

// SetZone picks loc, and adds it to the zones if it isn't one of them. It doesn't
// send a [TimeChangeMsg].
func (m *TimeField) SetZone(loc *time.Location) *TimeField {
	m.at = slices.IndexFunc(m.zones, func(z *time.Location) bool {
		return z == loc || z.String() == loc.String() && loc.String() != ""
	})
	if m.at < 0 {
		m.zones = append(m.zones, loc)
		m.at = len(m.zones) - 1
	}
	return m.recheck()
}

// Day sets the date that the time is on, for example the one picked in a
// [Picker]. [TimeField.When] uses it, and so does the zone's offset, which can
// change through the year. A zero Date, the default, is today.
func (m *TimeField) Day(d Date) *TimeField { m.day = d; return m.recheck() }

// Clock sets the function that tells the time now, which says what today is. The
// default is [time.Now].
func (m *TimeField) Clock(now func() time.Time) *TimeField { m.now = now; return m.recheck() }

// When returns the time in its zone, on the date set with [TimeField.Day]. It's
// the zero [time.Time] while there's no time. If the zone's clocks skip that time
// on that date, it's moved as [time.Date] does.
func (m *TimeField) When() time.Time {
	t, ok := m.Value()
	if !ok {
		return time.Time{}
	}
	return m.on(t)
}

func (m *TimeField) on(t Time) time.Time {
	d := m.day
	if d.IsZero() {
		d = DateOf(m.now().In(m.Zone()))
	}
	return t.On(d, m.Zone())
}

// offset returns the zone's offset from UTC, at the time in the field if it has
// one. Without one, it's the offset now, or at noon on the day that's set.
func (m *TimeField) offset() string {
	t, ok := m.Value()
	switch {
	case ok:
		return offsetOf(m.on(t))
	case m.day.IsZero():
		return offsetOf(m.now().In(m.Zone()))
	}
	return offsetOf(m.on(Time{Hour: 12}))
}

// Look sets how the field is framed. The default is [Inset].
func (m *TimeField) Look(l Look) *TimeField { m.look = l; m.styles.Reset(); return m }

// Styles sets how the field looks, whatever the theme. It replaces the styles
// made from [TimeField.Look].
func (m *TimeField) Styles(s TimeFieldStyles) *TimeField { m.styles.Set(s); return m }

// StylesFunc sets fn to return the field's styles for the theme and the layer
// it's drawn on (see [bloom.Context.Theme]). They replace the styles made from
// [TimeField.Look].
//
// fn runs each time the field is drawn. If the styles are slow to make, keep them
// until what they're made from changes.
func (m *TimeField) StylesFunc(fn func(sc style.Scope) TimeFieldStyles) *TimeField {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the field's own keys, which switch the zone. Set those that type
// and step with the KeyMap of [TimeField.Input].
func (m *TimeField) KeyMap(km TimeFieldKeyMap) *TimeField { m.keys.Set(km); return m }

// Rebind has the field and its input look up their keys in lk by their IDs, for
// example in the user's keymap.
func (m *TimeField) Rebind(lk key.Lookup) *TimeField {
	m.keys.Use(lk)
	m.in.Rebind(lk)
	return m
}

func (m *TimeField) km() *TimeFieldKeyMap {
	m.keys.Sync()
	return m.keys.Get()
}

// OnChange sets fn to run when the user changes the time or its zone. Without it,
// the field sends a [TimeChangeMsg].
func (m *TimeField) OnChange(fn func(TimeChangeMsg) tea.Cmd) *TimeField { m.onChange = fn; return m }

// OnSubmit sets fn to run when enter is pressed and the time is valid. Without
// it, the field sends a [TimeSubmitMsg].
func (m *TimeField) OnSubmit(fn func(TimeSubmitMsg) tea.Cmd) *TimeField { m.onSubmit = fn; return m }

// FocusFrom has the field take its focus from f, the model's focus. It's then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can
// focus it. Without FocusFrom, the field keeps its own focus.
func (m *TimeField) FocusFrom(f *bloom.Focus) *TimeField {
	m.focus = f
	m.in.FocusFrom(f)
	return m
}

// Focus focuses the field, unless it's disabled.
func (m *TimeField) Focus() tea.Cmd { return m.in.Focus() }

// Blur takes the focus from the field.
func (m *TimeField) Blur() { m.in.Blur() }

// Focused reports whether the field has focus.
func (m *TimeField) Focused() bool { return m.in.Focused() }

// changed reports the time, if it isn't the one reported last.
func (m *TimeField) changed() tea.Cmd {
	t, ok := m.Value()
	if t == m.was && ok == m.wasOK {
		return nil
	}
	return m.report()
}

func (m *TimeField) report() tea.Cmd {
	m.was, m.wasOK = m.Value()
	msg := TimeChangeMsg{ID: m.ID(), Time: m.was, OK: m.wasOK, Zone: m.Zone()}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

func (m *TimeField) submitted() tea.Cmd {
	t, ok := m.Value()
	msg := TimeSubmitMsg{ID: m.ID(), Time: t, OK: ok, Zone: m.Zone()}
	if m.onSubmit != nil {
		return m.onSubmit(msg)
	}
	return func() tea.Msg { return msg }
}

// switches reports whether the user can switch between zones.
func (m *TimeField) switches() bool { return len(m.zones) > 1 && !m.IsDisabled() }

// switchZone goes on by by zones, around the end, and reports the change.
func (m *TimeField) switchZone(by int) tea.Cmd {
	n := len(m.zones)
	m.at = (m.at + by + n) % n
	m.recheck()
	return m.report()
}

func (m *TimeField) handlers() []key.Handler {
	km := m.km()
	return []key.Handler{
		key.Do(km.NextZone, func() tea.Cmd { return m.switchZone(1) }).When(m.switches),
		key.Do(km.PrevZone, func() tea.Cmd { return m.switchZone(-1) }).When(m.switches),
	}
}

// HandleKey handles key press k while the field has focus, as [key.Run] does, and
// reports whether it used it. f is the frame on screen. It's for a program that
// routes keys itself instead of with [bloom.Root.Update].
func (m *TimeField) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.in.Intercept(m.handlers()...).HandleKey(k, f)
}

// Update handles a message, and reports whether it used msg. f is the frame on
// screen. Pass it every message, after [bloom.Root.Update] has handled it: it
// takes text that's pasted, and notices when the focus has left. It ignores key
// presses, which reach the field's node through Root.Update or
// [TimeField.HandleKey].
func (m *TimeField) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) { return m.in.Update(msg, f) }

// Layout implements [bloom.Child]. It draws the field, its error under it once
// that shows, and then the zone. The label is on the field's top border, or
// before the field.
//
// Layout doesn't change the time. The handlers it makes do, when they run.
func (m *TimeField) Layout(ctx bloom.Context) bloom.Child {
	// The input draws with the styles of this layout, so that they are built only
	// once.
	m.drawn = m.styles.In(ctx)
	st := &m.drawn
	m.in.Intercept(m.handlers()...)
	var zone bloom.Child
	if len(m.zones) > 0 {
		zone = m.zone(st, ctx.WidthMethod())
	}
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	return labeled(m.in, m.label, &st.FieldStyles, focused, func(label string) bloom.Child {
		m.in.Label(label)
		return m.in
	}, zone)
}

// zone returns the line with the zone, its offset, and the key that switches it.
func (m *TimeField) zone(st *TimeFieldStyles, method ansi.Method) bloom.Child {
	name, offset := m.Zone().String(), m.offset()
	if name == offset || name == "" {
		name, offset = offset, "" // as for UTC
	}
	text := bloom.Text(name).Style(st.Zone).Truncate()
	if m.switches() {
		text = text.HoverStyle(style.Onto(st.ZoneHover, st.Zone))
	}
	// With little room, the key goes first, and then the offset.
	parts := []bloom.Child{bloom.Auto(text).Min(min(method.StringWidth(name), 6))}
	add := func(s string, sty lipgloss.Style, priority int) {
		s = " " + s
		parts = append(parts, bloom.Auto(bloom.Text(s).Style(sty).NoWrap()).
			Min(method.StringWidth(s)).Collapsible(priority))
	}
	if offset != "" {
		add(offset, st.Offset, 2)
	}
	if !m.switches() {
		return bloom.Row(parts...)
	}
	if km := m.km(); km.NextZone.Enabled() {
		add(st.ZoneKey.Binding(km.NextZone), lipgloss.NewStyle(), 1)
	}
	return bloom.Row(parts...).ID(m.ID().Sub("zone")).On(on.Click(func() tea.Cmd { return m.switchZone(1) }))
}
