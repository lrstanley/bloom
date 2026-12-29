// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"errors"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// sent runs cmd and those in the batches it returns, and returns the messages
// that come from a petal of this package.
func sent(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, sent(c)...)
		}
		return out
	case TimeChangeMsg, TimeSubmitMsg, DurationChangeMsg, DurationSubmitMsg, PresetMsg:
		return []tea.Msg{msg}
	}
	return nil
}

// handler is a petal that takes keys without a Root.
type handler interface {
	HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool)
}

// typed gives m the keys ks, and returns the messages it sent.
func typed(m handler, ks ...string) []tea.Msg {
	var out []tea.Msg
	for _, k := range ks {
		cmd, _ := m.HandleKey(press(k), nil)
		out = append(out, sent(cmd)...)
	}
	return out
}

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skip(err)
	}
	return loc
}

func TestTimeFieldTyping(t *testing.T) {
	t.Parallel()

	m := NewTimeField()
	if _, ok := m.Value(); ok {
		t.Error("an empty field has a time")
	}
	msgs := typed(m, "1", "4", "3", "5")
	if len(msgs) != 2 {
		t.Fatalf("typing sent %v, want one message for each change of a whole time", msgs)
	}
	want := TimeChangeMsg{ID: m.ID(), Time: NewTime(14, 35, 0), OK: true, Zone: time.Local}
	if msgs[1] != want {
		t.Errorf("sent %v, want %v", msgs[1], want)
	}
	if got, ok := m.Value(); !ok || got != NewTime(14, 35, 0) {
		t.Errorf("Value = %v, %v", got, ok)
	}

	typed(m, "up", "left", "down")
	if got, _ := m.Value(); got != NewTime(13, 36, 0) {
		t.Errorf("after stepping, it's %v", got)
	}

	msgs = typed(m, "enter")
	if len(msgs) != 1 || msgs[0] != (TimeSubmitMsg{ID: m.ID(), Time: NewTime(13, 36, 0), OK: true, Zone: time.Local}) {
		t.Errorf("enter sent %v", msgs)
	}

	msgs = typed(m, "backspace")
	if len(msgs) != 1 || msgs[0].(TimeChangeMsg).OK {
		t.Errorf("deleting a digit sent %v, want a message without a time", msgs)
	}
}

func TestTimeFieldFormat(t *testing.T) {
	t.Parallel()

	m := NewTimeField().SetTime(NewTime(14, 30, 5))
	for _, tt := range []struct {
		hours12, seconds bool
		want             string
	}{
		{true, false, "02:30 PM"},
		{true, true, "02:30:00 PM"}, // the seconds were dropped
		{false, true, "14:30:00"},
		{false, false, "14:30"},
	} {
		m.Hours12(tt.hours12).Seconds(tt.seconds)
		if got := m.Input().Value(); got != tt.want {
			t.Errorf("Hours12(%v), Seconds(%v) shows %q, want %q", tt.hours12, tt.seconds, got, tt.want)
		}
		if got, _ := m.Value(); got != NewTime(14, 30, 0) {
			t.Errorf("Hours12(%v), Seconds(%v) changed the time to %v", tt.hours12, tt.seconds, got)
		}
	}

	m.Hours12(true)
	typed(m, "end", "a")
	if got, _ := m.Value(); got != NewTime(2, 30, 0) {
		t.Errorf("after typing a in the last segment, it's %v", got)
	}
	typed(m, "home", "0", "0")
	if got, ok := m.Value(); ok || m.Err() == nil {
		t.Errorf("%q is the time %v, but a 12-hour clock has no 00", m.Input().Value(), got)
	}
	m.SetTime(NewTime(0, 5, 0))
	if got := m.Input().Value(); got != "12:05 AM" {
		t.Errorf("just after midnight shows %q", got)
	}
	m.Clear().Seconds(true)
	if m.Input().Value() != "" {
		t.Errorf("a cleared field shows %q in another format", m.Input().Value())
	}
}

func TestTimeFieldErrors(t *testing.T) {
	t.Parallel()

	odd := errors.New("must be even")
	even := func(t Time) error {
		if t.Minute%2 != 0 {
			return odd
		}
		return nil
	}
	day := func() *TimeField { return NewTimeField().Between(NewTime(9, 0, 0), NewTime(17, 0, 0)) }
	night := func() *TimeField { return NewTimeField().Between(NewTime(22, 0, 0), NewTime(6, 0, 0)) }
	for name, tt := range map[string]struct {
		m    *TimeField
		want string
	}{
		"empty":                {NewTimeField(), ""},
		"required":             {NewTimeField().Required(true), ErrRequired.Error()},
		"in bounds":            {day().SetTime(NewTime(17, 0, 0)), ""},
		"out of bounds":        {day().SetTime(NewTime(17, 1, 0)), "must be 09:00 to 17:00"},
		"12 hours":             {day().Hours12(true).SetTime(NewTime(8, 0, 0)), "must be 09:00 AM to 05:00 PM"},
		"past midnight":        {night().SetTime(NewTime(1, 0, 0)), ""},
		"before midnight":      {night().SetTime(NewTime(23, 0, 0)), ""},
		"outside of the night": {night().SetTime(NewTime(12, 0, 0)), "must be 22:00 to 06:00"},
		"validate":             {NewTimeField().Validate(even).SetTime(NewTime(9, 1, 0)), odd.Error()},
		"bounds come first":    {day().Validate(even).SetTime(NewTime(8, 1, 0)), "must be 09:00 to 17:00"},
		"set afterwards":       {NewTimeField().SetTime(NewTime(9, 1, 0)).Validate(even), odd.Error()},
	} {
		got := ""
		if err := tt.m.Err(); err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%s: Err = %q, want %q", name, got, tt.want)
		}
		if tt.m.ShowsErr() {
			t.Errorf("%s: the error shows before it's checked", name)
		}
	}

	m := day().SetTime(NewTime(8, 0, 0))
	if msgs := typed(m, "enter"); len(msgs) != 0 || !m.ShowsErr() {
		t.Errorf("enter sent %v, and ShowsErr = %v", msgs, m.ShowsErr())
	}
	if got := screen(bloom.Render(30, 2, m)); !strings.Contains(got, "must be 09:00 to 17:00") {
		t.Errorf("the error isn't on screen:\n%s", got)
	}
}

func TestTimeFieldZones(t *testing.T) {
	t.Parallel()

	berlin, york := zone(t, "Europe/Berlin"), zone(t, "America/New_York")
	m := NewTimeField().Clock(clock).SetTime(NewTime(9, 0, 0)).Zones(berlin, york, time.UTC)
	draw := func() string { return screen(bloom.Render(40, 2, m)) }
	if got := draw(); !strings.Contains(got, "Europe/Berlin UTC+1 [z]") {
		t.Errorf("drew\n%s", got)
	}

	msgs := typed(m, "z")
	if want := (TimeChangeMsg{ID: m.ID(), Time: NewTime(9, 0, 0), OK: true, Zone: york}); len(msgs) != 1 || msgs[0] != want {
		t.Errorf("z sent %v, want %v", msgs, want)
	}
	// It's still 09:00, but another moment.
	if got, want := m.When(), time.Date(2026, time.November, 28, 9, 0, 0, 0, york); !got.Equal(want) {
		t.Errorf("When = %v, want %v", got, want)
	}
	typed(m, "Z", "Z")
	if m.Zone() != time.UTC {
		t.Errorf("Z twice went to %v, want UTC, around the end", m.Zone())
	}
	if got := draw(); !strings.Contains(got, "UTC [z]") || strings.Contains(got, "UTC UTC") {
		t.Errorf("drew\n%s", got)
	}

	// The offset is the one on the day that's set.
	m.SetZone(berlin).Day(NewDate(2026, time.July, 1))
	if got := draw(); !strings.Contains(got, "UTC+2") {
		t.Errorf("in July, drew\n%s", got)
	}
	if got, want := m.When(), time.Date(2026, time.July, 1, 9, 0, 0, 0, berlin); !got.Equal(want) {
		t.Errorf("When = %v, want %v", got, want)
	}

	// Today is a day of the zone's own.
	tokyo := zone(t, "Asia/Tokyo")
	m.Day(Date{}).SetZone(tokyo)
	if got := m.When(); got.Day() != 29 {
		t.Errorf("When in Tokyo = %v, want it on the 29th, which it's there already", got)
	}

	// What's checked can depend on the zone.
	past := errors.New("already past")
	m = NewTimeField().Clock(clock).Zones(berlin, york).SetTime(NewTime(15, 30, 0))
	m.Validate(func(Time) error {
		if m.When().Before(clock()) {
			return past
		}
		return nil
	})
	if !errors.Is(m.Err(), past) {
		t.Errorf("in Berlin, Err = %v", m.Err())
	}
	typed(m, "z")
	if m.Err() != nil {
		t.Errorf("in New York, Err = %v", m.Err())
	}
	if !errors.Is(m.Zones(berlin).Err(), past) {
		t.Errorf("back in Berlin, Err = %v", m.Err())
	}

	one := NewTimeField().Zones(berlin)
	typed(one, "z")
	if one.Zone() != berlin || strings.Contains(screen(bloom.Render(40, 2, one)), "[z]") {
		t.Error("a single zone can be switched")
	}
}

// fieldRig draws petals in a Root, one under the other.
type fieldRig struct {
	ui    *bloom.Root
	focus *bloom.Focus
	page  func() bloom.Child
	msgs  []tea.Msg
}

func newFieldRig(page func(f *bloom.Focus) bloom.Child) *fieldRig {
	r := &fieldRig{focus: &bloom.Focus{}}
	r.ui = bloom.New(bloom.WithFocus(r.focus))
	child := page(r.focus)
	r.page = func() bloom.Child { return child }
	r.draw()
	return r
}

func (r *fieldRig) draw() string { return screen(r.ui.Render(40, 6, r.page())) }

// send gives the Root msg, and draws the screen.
func (r *fieldRig) send(msg tea.Msg) {
	r.msgs = append(r.msgs, sent(r.ui.Update(msg))...)
	r.draw()
}

func (r *fieldRig) click(x, y int) {
	r.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	r.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func TestTimeFieldMouse(t *testing.T) {
	t.Parallel()

	m := NewTimeField().Look(Inline).Clock(clock).SetTime(NewTime(9, 0, 0)).Zones(time.UTC, time.FixedZone("", 3600))
	r := newFieldRig(func(f *bloom.Focus) bloom.Child { return bloom.Column(bloom.Auto(m.FocusFrom(f))) })
	r.click(1, 1)
	if m.Zone() == time.UTC || len(r.msgs) != 1 {
		t.Errorf("a click on the zone left it at %v, and sent %v", m.Zone(), r.msgs)
	}
	if got := r.draw(); !strings.Contains(got, "\nUTC+1") {
		t.Errorf("a zone without a name draws\n%s", got)
	}
	m.Disabled(true)
	r.draw()
	r.click(1, 1)
	if m.Zone() == time.UTC {
		t.Error("a click switched the zone of a disabled field")
	}
}

func TestDurationFieldTyping(t *testing.T) {
	t.Parallel()

	m := NewDurationField()
	msgs := typed(m, "9", "0", "m")
	if len(msgs) != 3 {
		t.Fatalf("typing sent %v", msgs)
	}
	want := DurationChangeMsg{ID: m.ID(), Duration: 90 * time.Minute, OK: true}
	if msgs[2] != want {
		t.Errorf("sent %v, want %v", msgs[2], want)
	}
	if got := screen(bloom.Render(40, 2, m)); !strings.Contains(got, "✓ 1h 30m = 5,400 s") {
		t.Errorf("drew\n%s", got)
	}

	msgs = typed(m, "x")
	if len(msgs) != 1 || msgs[0].(DurationChangeMsg).OK || !errors.Is(m.Err(), ErrDuration) {
		t.Errorf("after an x, it sent %v, and Err = %v", msgs, m.Err())
	}
	if msgs = typed(m, "enter"); len(msgs) != 0 || !m.ShowsErr() {
		t.Errorf("enter sent %v, and ShowsErr = %v", msgs, m.ShowsErr())
	}
	msgs = typed(m, "backspace", "enter")
	if len(msgs) != 2 || msgs[1] != (DurationSubmitMsg{ID: m.ID(), Duration: 90 * time.Minute, OK: true}) {
		t.Errorf("enter sent %v", msgs)
	}

	// The same duration in other words isn't a change.
	m.SetDuration(time.Hour)
	if msgs = sent(m.put(" 0s", nil)); len(msgs) != 0 || m.Input().Value() != "1h 0s" {
		t.Errorf("with %q, it sent %v, but it's still an hour", m.Input().Value(), msgs)
	}
}

func TestDurationFieldUnit(t *testing.T) {
	t.Parallel()

	m := NewDurationField().Unit(time.Minute)
	typed(m, "9", "0")
	if d, ok := m.Value(); !ok || d != 90*time.Minute {
		t.Errorf("90 is %v, %v", d, ok)
	}
	m.Describe(func(d time.Duration) string { return "until " + clock().Add(d).Format("15:04") })
	if got := screen(bloom.Render(40, 2, m)); !strings.Contains(got, "✓ 1h 30m until 16:30") {
		t.Errorf("drew\n%s", got)
	}
}

func TestDurationFieldBounds(t *testing.T) {
	t.Parallel()

	odd := errors.New("must be whole minutes")
	whole := func(d time.Duration) error {
		if d%time.Minute != 0 {
			return odd
		}
		return nil
	}
	for name, tt := range map[string]struct {
		m    *DurationField
		want string
	}{
		"empty":    {NewDurationField().Min(time.Minute), ""},
		"required": {NewDurationField().Required(true), ErrRequired.Error()},
		"short":    {NewDurationField().Min(time.Minute).SetDuration(time.Second), "must be 1m or more"},
		"long":     {NewDurationField().Max(time.Hour).SetDuration(2 * time.Hour), "must be 1h or less"},
		"range":    {NewDurationField().Min(time.Minute).Max(time.Hour).SetDuration(2 * time.Hour), "must be 1m to 1h"},
		"in range": {NewDurationField().Min(time.Minute).Max(time.Hour).SetDuration(time.Hour), ""},
		"validate": {NewDurationField().Validate(whole).SetDuration(90 * time.Second), odd.Error()},
	} {
		got := ""
		if err := tt.m.Err(); err != nil {
			got = err.Error()
		}
		if got != tt.want {
			t.Errorf("%s: Err = %q, want %q", name, got, tt.want)
		}
	}

	m := NewDurationField().Min(time.Minute).SetDuration(time.Second)
	if got := screen(bloom.Render(40, 2, m)); strings.Contains(got, "✓") {
		t.Errorf("a duration that's too short has a check mark:\n%s", got)
	}
}

func TestDurationFieldStep(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		text string
		keys []string
		want string
	}{
		"the last number":        {"1h 30m", []string{"up"}, "1h 31m"},
		"the first number":       {"1h 30m", []string{"home", "up", "up"}, "3h 30m"},
		"by ten":                 {"1h 30m", []string{"pgup"}, "1h 40m"},
		"down to nothing":        {"1h 5m", []string{"pgdown"}, "1h 0m"},
		"not below the shortest": {"1m 30s", []string{"pgdown", "pgdown", "pgdown", "pgdown"}, "1m 0s"},
		"not above the longest":  {"23h", []string{"up", "up", "up"}, "24h"},
		"a fraction":             {"1.5h", []string{"up"}, "2.5h"},
		"a number on its own":    {"90", []string{"down"}, "89"},
		"an empty field":         {"", []string{"up"}, "1m"},
		"down in an empty field": {"", []string{"down"}, ""},
		"not a duration":         {"5x", []string{"up"}, "5x"},
	} {
		m := NewDurationField().Min(time.Minute).Max(24 * time.Hour)
		m.Input().SetValue(tt.text)
		if tt.text != "" {
			typed(m, "end")
		}
		typed(m, tt.keys...)
		if got := m.Input().Value(); got != tt.want {
			t.Errorf("%s: %q became %q, want %q", name, tt.text, got, tt.want)
		}
	}

	m := NewDurationField().SetDuration(time.Hour)
	if msgs := typed(m, "up"); len(msgs) != 1 || msgs[0].(DurationChangeMsg).Duration != 2*time.Hour {
		t.Errorf("a step sent %v", msgs)
	}
	m.HandleKey(tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl}, nil)
	if d, _ := m.Value(); d != time.Hour {
		t.Errorf("after undoing a step, it's %v", d)
	}
}

func TestDurationFieldWheel(t *testing.T) {
	t.Parallel()

	m := NewDurationField().SetDuration(time.Hour)
	r := newFieldRig(func(f *bloom.Focus) bloom.Child {
		return bloom.Column(bloom.Fixed(1, bloom.Text("other").ID("other").Focusable()), bloom.Auto(m.FocusFrom(f)))
	})
	r.focus.Set("other")
	r.draw()
	r.send(tea.MouseWheelMsg{X: 3, Y: 1, Button: tea.MouseWheelUp})
	if d, _ := m.Value(); d != time.Hour {
		t.Errorf("the wheel stepped a field without focus to %v", d)
	}
	r.focus.Set(m.ID())
	r.draw()
	r.send(tea.MouseWheelMsg{X: 3, Y: 1, Button: tea.MouseWheelUp})
	if d, _ := m.Value(); d <= time.Hour {
		t.Errorf("the wheel left the field with the focus at %v", d)
	}
}

func TestDurationFieldReadout(t *testing.T) {
	t.Parallel()

	m := NewDurationField().Look(Inline).Readout(ReadoutInside)
	typed(m, "9", "0", "m")
	if got := screen(bloom.Render(30, 1, m)); !strings.HasSuffix(got, "1h 30m = 5,400 s") {
		t.Errorf("inside, drew %q", got)
	}
	m.SetDuration(90 * time.Minute)
	if got := screen(bloom.Render(30, 1, m)); strings.Count(got, "1h 30m") != 1 {
		t.Errorf("what's typed in full is read out again: %q", got)
	}

	// Without a readout, the text itself is written in full.
	m = NewDurationField().Readout(ReadoutHidden)
	typed(m, "9", "0", "m", "enter")
	if got := m.Input().Value(); got != "1h 30m" {
		t.Errorf("after enter, it's %q", got)
	}
	m = NewDurationField().Readout(ReadoutHidden)
	typed(m, "9", "0", "m")
	m.Blur()
	if m.Input().Value() != "1h 30m" {
		t.Errorf("after Blur, it's %q", m.Input().Value())
	}
	m = NewDurationField().Readout(ReadoutHidden)
	r := newFieldRig(func(f *bloom.Focus) bloom.Child { return m.FocusFrom(f) })
	r.focus.Set(m.ID())
	m.Update(nil, r.ui.Frame())
	typed(m, "9", "0", "m")
	r.focus.Set("other")
	m.Update(nil, r.ui.Frame())
	if m.Input().Value() != "1h 30m" {
		t.Errorf("after the focus left, it's %q", m.Input().Value())
	}
	if got := ReadoutInside.String() + " " + Readout(9).String(); got != "inside readout(9)" {
		t.Errorf("the names are %q", got)
	}
}

// TestFieldKeys checks that a program's keymap reaches both the keys of a field
// and those of the input in it.
func TestFieldKeys(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"durationfield.up": {"ctrl+a"}})
	if err != nil {
		t.Fatal(err)
	}
	m := NewDurationField().Rebind(km).SetDuration(time.Hour)
	typed(m, "up")
	if d, _ := m.Value(); d != time.Hour {
		t.Errorf("up still steps, to %v", d)
	}
	m.HandleKey(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}, nil)
	if d, _ := m.Value(); d != 2*time.Hour {
		t.Errorf("ctrl+a left it at %v", d)
	}
}

func TestFieldsShareErrRequired(t *testing.T) {
	t.Parallel()

	for name, err := range map[string]error{
		"time": NewTimeField().Required(true).Check(), "duration": NewDurationField().Required(true).Check(),
	} {
		if !errors.Is(err, ErrRequired) || !errors.Is(err, input.ErrRequired) {
			t.Errorf("%s: Check = %v", name, err)
		}
	}
}
