// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"time"

	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/overlay"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ErrRequired is the error of a required picker while nothing is picked, and of
// a required [TimeField] or [DurationField] while it's empty. It's that of the
// inputs too.
var ErrRequired = input.ErrRequired

// Picker is a field that shows a date or a range of dates, and opens a
// [Calendar] to pick another from. The calendar is in a popover that floats in
// a layer of the picker's own, so it can extend past the edges of a dialog the
// picker is in. It opens above the field where there's no room below. Make one
// with [NewPicker].
type Picker struct {
	id  bloom.ID
	cal *Calendar
	pop *overlay.Float

	label, placeholder string
	layout             string // how a date is written
	wide               [2]int // the width of the widest date in that layout, by [ansi.Method]
	clearable          bool
	required, shown    bool // shown: the error shows, because Check was called
	disabled           bool

	styles styled.Styles[PickerStyles]
	look   Look
	drawn  PickerStyles // the styles of the layout drawn last
	method ansi.Method  // how the terminal measures text, as of the last layout
	keys   key.Keys[PickerKeyMap]

	focus   *bloom.Focus
	focused bool

	onChange func(ChangeMsg) tea.Cmd
}

// NewPicker returns a picker with the default styles and keys, which picks from
// cal. Whether it picks a date or a range, which dates it can pick, and what
// cal has picked already, are all cal's:
//
//	stay := datetime.NewPicker(datetime.NewRangeCalendar().Months(2).Min(today))
//
// The picker takes cal over: its styles, its focus, and what runs when it
// changes. If cal is nil, the picker makes a [NewCalendar] of its own. It starts
// focused.
func NewPicker(cal *Calendar) *Picker {
	if cal == nil {
		cal = NewCalendar()
	}
	m := &Picker{
		cal:     cal,
		focused: true,
		keys:    key.NewKeys(DefaultPickerKeyMap()),
	}
	m.placeholder = "Pick a date…"
	if cal.ranges {
		m.placeholder = "Pick dates…"
	}
	m.styles = styled.New(func(sc style.Scope) PickerStyles { return PickerStylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	cal.FocusFrom(nil).Disabled(false).
		StylesFunc(func(style.Scope) CalendarStyles { return m.drawn.Calendar })
	cal.Focus()
	cal.onPick = func(changed bool) tea.Cmd {
		cmd := m.pop.Close()
		if !changed {
			return cmd
		}
		return tea.Batch(cmd, m.changed(cal.val))
	}
	m.pop = overlay.New(nil, "").
		StylesFunc(func(style.Scope) overlay.Styles { return m.drawn.Float })
	m.syncKeys()
	m.SetID(bloom.NewID("datepicker"))
	return m.Format(dayLayout)
}

// ID returns the picker's ID. It's the ID of the field's node in the frame,
// which takes the focus and which the popover is anchored to.
func (m *Picker) ID() bloom.ID { return m.id }

// SetID sets the picker's ID, replacing the one [NewPicker] made. Use it to give
// the picker an ID that the program can focus with [bloom.Focus].
func (m *Picker) SetID(id bloom.ID) *Picker {
	m.id = id
	m.cal.SetID(id.Sub("calendar"))
	m.pop.SetID(id.Sub("popover")).Anchor(id)
	return m
}

// Calendar returns the calendar in the popover, for example to change which
// dates can be picked.
func (m *Picker) Calendar() *Calendar { return m.cal }

// Label sets the picker's label. It goes on the top edge of a field with a top
// border, as in the [Boxed] look, and otherwise before the field.
func (m *Picker) Label(s string) *Picker { m.label = s; return m }

// Placeholder sets the text shown while nothing is picked.
func (m *Picker) Placeholder(s string) *Picker { m.placeholder = s; return m }

// Format sets how the field writes a date, as a layout of [time.Time.Format].
// The default is "2 Jan 2006".
func (m *Picker) Format(layout string) *Picker {
	m.layout, m.wide = layout, [2]int{}
	// The names of the months and the days all have their own width. The last
	// week of each month has every weekday, and days of two digits.
	for i := range 12 {
		for d := range 7 {
			s := NewDate(2000, time.January+time.Month(i), 22+d).Format(layout)
			for _, method := range [...]ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
				m.wide[method] = max(m.wide[method], method.StringWidth(s))
			}
		}
	}
	return m
}

// Clearable sets whether the user can clear the value, for a date that's
// optional. While there is one, the field shows a button that clears it, and
// the Clear key clears it too.
func (m *Picker) Clearable(clearable bool) *Picker { m.clearable = clearable; return m }

// Required makes the picker invalid while nothing is picked, with the error
// [ErrRequired].
func (m *Picker) Required(required bool) *Picker { m.required = required; return m }

// IsRequired reports whether the user has to pick a date.
func (m *Picker) IsRequired() bool { return m.required }

// Err returns [ErrRequired] while the picker is required and nothing is picked,
// whether or not the error shows yet. Otherwise it returns nil.
func (m *Picker) Err() error {
	if m.required && m.cal.val.IsZero() {
		return ErrRequired
	}
	return nil
}

// Check returns the picker's error, if it has one. From then on, the error
// shows under the field whenever there is one. Call it, for example, when
// a form is submitted.
func (m *Picker) Check() error {
	m.shown = true
	return m.Err()
}

// ShowsErr reports whether the picker shows its error now.
func (m *Picker) ShowsErr() bool { return m.shown && m.Err() != nil }

// HideErr hides the picker's error until the next Check. Use it to start over, for
// example when a form is reset. Err still returns the error.
func (m *Picker) HideErr() { m.shown = false }

// Disabled sets whether the picker is disabled. A disabled picker can't be
// focused or opened.
func (m *Picker) Disabled(disabled bool) *Picker {
	m.disabled = disabled
	if disabled {
		m.Blur()
	}
	return m
}

// IsDisabled reports whether the picker is disabled.
func (m *Picker) IsDisabled() bool { return m.disabled }

// Look sets how the picker's field is framed. The default is [Inset].
func (m *Picker) Look(l Look) *Picker { m.look = l; m.styles.Reset(); return m }

// Styles sets how the picker looks, whatever the theme. It replaces the styles
// made from [Picker.Look].
func (m *Picker) Styles(s PickerStyles) *Picker { m.styles.Set(s); return m }

// StylesFunc sets fn to return the picker's styles for the theme and the layer
// it's drawn on (see [bloom.Context.Theme]). They replace the styles made from
// [Picker.Look].
//
// fn runs each time the picker is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Picker) StylesFunc(fn func(sc style.Scope) PickerStyles) *Picker {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the picker's own keys. Set those of its calendar with
// [Calendar.KeyMap].
func (m *Picker) KeyMap(km PickerKeyMap) *Picker {
	m.keys.Set(km)
	m.syncKeys()
	return m
}

// Rebind has the picker and its calendar look up their keys in lk by their IDs,
// for example in the user's keymap.
func (m *Picker) Rebind(lk key.Lookup) *Picker {
	m.keys.Use(lk)
	m.cal.Rebind(lk)
	m.syncKeys()
	return m
}

// syncKeys gives the popover its keys.
func (m *Picker) syncKeys() { m.pop.KeyMap(overlay.KeyMap{Close: m.keys.Get().Close}) }

// km returns the picker's keys, as the user's keymap has them now.
func (m *Picker) km() *PickerKeyMap {
	if m.keys.Sync() {
		m.syncKeys()
	}
	return m.keys.Get()
}

// OnChange sets fn to run when the user picks another date or range, or clears
// the value. Without it, the picker sends a [ChangeMsg].
func (m *Picker) OnChange(fn func(ChangeMsg) tea.Cmd) *Picker { m.onChange = fn; return m }

// FocusFrom has the picker take its focus from f, the model's focus. It's then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can
// focus it. When the focus leaves the picker, its popover closes.
//
// Without FocusFrom, the picker keeps its own focus, which only [Picker.Focus],
// [Picker.Blur] and a click on the field change.
func (m *Picker) FocusFrom(f *bloom.Focus) *Picker {
	m.focus = f
	m.pop.Focus(f)
	return m
}

// Focus focuses the picker, unless it's disabled.
func (m *Picker) Focus() tea.Cmd {
	if m.disabled {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the picker and closes its popover.
func (m *Picker) Blur() {
	m.pop.Close() // first, because it gives the focus back to the picker
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the picker has focus.
func (m *Picker) Focused() bool {
	if m.disabled {
		return false
	}
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// Date returns the date picked, as [Calendar.Date] does.
func (m *Picker) Date() Date { return m.cal.Date() }

// Range returns the days picked, as [Calendar.Range] does.
func (m *Picker) Range() Range { return m.cal.Range() }

// SetDate picks d as [Calendar.SetDate] does.
func (m *Picker) SetDate(d Date) *Picker { m.cal.SetDate(d); return m }

// SetRange picks the days of r as [Calendar.SetRange] does.
func (m *Picker) SetRange(r Range) *Picker { m.cal.SetRange(r); return m }

// Clear leaves nothing picked. It doesn't send a [ChangeMsg].
func (m *Picker) Clear() *Picker { m.cal.Clear(); return m }

// IsOpen reports whether the popover is open.
func (m *Picker) IsOpen() bool { return m.pop.IsOpen() }

// Open opens the popover, with the cursor on the date picked, or on today if
// nothing is picked. It does nothing if the picker is disabled.
func (m *Picker) Open() tea.Cmd {
	if m.disabled || m.pop.IsOpen() {
		return nil
	}
	m.cal.reset()
	return m.pop.Open()
}

// Close closes the popover without picking.
func (m *Picker) Close() tea.Cmd { return m.pop.Close() }

func (m *Picker) toggle() tea.Cmd {
	if m.pop.IsOpen() {
		return m.Close()
	}
	return m.Open()
}

// clear clears the value for the user, and sends the change.
func (m *Picker) clear() tea.Cmd {
	if m.cal.val.IsZero() {
		return nil
	}
	m.cal.Clear()
	return m.changed(Range{})
}

// changed sends the value, after the user changed it.
func (m *Picker) changed(r Range) tea.Cmd {
	msg := ChangeMsg{ID: m.id, Range: r}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// clears reports whether the user can clear the value now.
func (m *Picker) clears() bool {
	return m.clearable && !m.disabled && !m.pop.IsOpen() && !m.cal.val.IsZero()
}

// handlers returns the field's key handlers. While the popover is open, the
// field captures every key, so that the calendar's keys come before those of the
// nodes around the picker.
func (m *Picker) handlers() []key.Handler {
	km := m.km()
	return []key.Handler{
		key.Captures(key.CaptureAll).When(m.pop.IsOpen),
		key.Do(km.Open, m.Open).When(func() bool { return !m.pop.IsOpen() }),
		key.Do(km.Clear, m.clear).When(m.clears),
	}
}

// HandleKey handles the keys of the field while the picker has focus, and those
// of the calendar while it's open, as [key.Run] does. f is the frame on screen.
// It reports whether it used k. It's for a program that routes keys itself
// instead of with [bloom.Root.Update].
func (m *Picker) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() && !m.pop.IsOpen() {
		return nil, false
	}
	if cmd, used := key.Run(k, m.handlers()...); used {
		return cmd, true
	}
	if !m.pop.IsOpen() {
		return nil, false
	}
	if cmd, used := m.cal.HandleKey(k, f); used {
		return cmd, true
	}
	return m.pop.HandleKey(k, f)
}

// Update closes the popover once the focus has moved out of the picker, if the
// picker has the model's focus (see [Picker.FocusFrom]), or once the field has
// left the screen. f is the frame on screen. Update reports whether it used
// msg.
//
// Pass it every message after [bloom.Root.Update] has handled it. Update ignores
// key presses. They reach the picker's nodes with Root.Update, or through
// [Picker.HandleKey].
func (m *Picker) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if msg, ok := msg.(overlay.ClosedMsg); ok && msg.ID == m.pop.ID() {
		return nil, true
	}
	cmd, _ := m.pop.Update(msg, f)
	return cmd, false
}

// Measure implements [bloom.Measurer]. The width fits the widest value or the
// placeholder, what sits beside it in the field, and a label before the field.
// The height fits the field, and the error under it if that shows. In a slot
// sized to its content, the field therefore keeps its width as the value
// changes.
func (m *Picker) Measure(avail bloom.Size) bloom.Size {
	st := m.styles.Get()
	box, _, _ := st.State(false, m.ShowsErr(), m.disabled)
	w := m.wide[m.method]
	if m.cal.ranges {
		w = 2*w + m.method.StringWidth(st.Arrow)
	}
	w = max(w, m.method.StringWidth(m.placeholder)) + box.GetHorizontalFrameSize()
	beside := func(show bool, s string) {
		if n := m.method.StringWidth(s); show && n > 0 {
			w += 1 + n
		}
	}
	beside(m.clearable, st.Clear)
	beside(m.ShowsErr(), st.Mark)
	beside(true, st.Icon)
	if m.label != "" && box.GetBorderTopSize() == 0 {
		w += m.method.StringWidth(m.label) + 1
	}
	h := 1 + box.GetVerticalFrameSize()
	if m.ShowsErr() {
		h++
	}
	return bloom.Size{W: min(w, avail.W), H: min(h, avail.H)}
}

// Layout implements [bloom.Child]. It draws the field, with its label on the top
// border or before the field, and the error under the field once it shows. The
// popover floats from the field while it's open.
//
// Layout doesn't change the picker. The handlers it makes do, when they run.
func (m *Picker) Layout(ctx bloom.Context) bloom.Child {
	// The popover draws with the styles of this layout, so that they are built
	// only once.
	m.drawn, m.method = m.styles.In(ctx), ctx.WidthMethod()
	st := &m.drawn
	open := m.pop.IsOpen()
	focused := open || drawfocus.Visible(ctx, m.Focused(), m.focus)
	box, ink, labelStyle := st.State(focused, m.ShowsErr(), m.disabled)
	edged := box.GetBorderTopSize() > 0

	// What sits beside the value starts with a space, drawn in the field's ink.
	// A field whose well is shown by an underline is then underlined all the
	// way across.
	parts := append(make([]bloom.Child, 0, 4), bloom.Fill(m.value(st, ink)))
	side := func(t bloom.TextNode, s string, sty lipgloss.Style) {
		if s != "" {
			t = t.Style(style.Onto(sty, ink)).NoWrap()
			parts = append(parts, bloom.Auto(t).Min(1+m.method.StringWidth(s)))
		}
	}
	if m.clears() {
		side(bloom.Text(" "+st.Clear).HoverStyle(style.Onto(st.ClearHover, ink)).On(on.Click(m.clear)), st.Clear, st.ClearStyle)
	}
	if m.ShowsErr() {
		side(bloom.Text(" "+st.Mark), st.Mark, st.MarkStyle)
	}
	side(bloom.Text(" "+st.Icon), st.Icon, st.IconStyle)

	field := bloom.Box(box, bloom.Row(parts...)).ID(m.id)
	switch {
	case m.disabled:
	case m.focus != nil:
		// With the model's focus, the Root moves the focus to this node when the
		// mouse button goes down on it, and gives it keys while it has the focus.
		field = field.On(on.Click(m.toggle)).Keys(m.handlers()...).Focusable()
	case m.focused:
		// Without the model's focus, the node can't take the focus, so it would
		// get keys wherever the focus is. It's given keys only while the picker
		// is focused.
		field = field.On(on.Click(m.toggle)).Keys(m.handlers()...)
	default:
		field = field.On(on.Click(func() tea.Cmd { m.focused = true; return m.toggle() }))
	}
	if edged && m.label != "" {
		edge := lipgloss.NewStyle().Background(box.GetBorderTopBackground())
		field = field.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.label+" ").Style(style.Onto(labelStyle, edge)).Truncate())
	}

	rows := []bloom.Child{bloom.Auto(m.pop.Attach(field, m.cal))}
	if m.ShowsErr() {
		rows = append(rows, bloom.Auto(bloom.Text(m.Err().Error()).Style(st.Error)))
	}
	out := bloom.Column(rows...)
	if m.label == "" || edged {
		return out
	}
	return bloom.Row(bloom.Auto(bloom.Text(m.label).Style(labelStyle).NoWrap()), bloom.Fill(out)).Gap(1)
}

// value returns the date or the range the field shows, or the placeholder. While
// the user is picking a range, it's the end picked so far.
func (m *Picker) value(st *PickerStyles, ink lipgloss.Style) bloom.Child {
	r := m.cal.val
	var s string
	switch from, pending := m.cal.Pending(); {
	case pending && m.pop.IsOpen():
		s = from.Format(m.layout) + st.Arrow + "…"
	case r.IsZero():
		return bloom.Text(m.placeholder).Style(style.Onto(st.Placeholder, ink)).Truncate()
	case m.cal.ranges:
		s = r.From.Format(m.layout) + st.Arrow + r.To.Format(m.layout)
	default:
		s = r.From.Format(m.layout)
	}
	return bloom.Text(s).Style(style.Onto(st.Value, ink)).Truncate()
}
