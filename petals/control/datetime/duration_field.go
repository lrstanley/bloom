// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package datetime

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"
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

// bigStep is how far the BigUp and BigDown keys step a number.
const bigStep = 10

// Readout is where a [DurationField] says what the text in it means.
type Readout uint8

const (
	// ReadoutBelow puts it on a line under the field. The line is always there,
	// so nothing moves when the text becomes a duration, or stops being one.
	ReadoutBelow Readout = iota
	// ReadoutInside puts it at the end of the field, if there's room.
	ReadoutInside
	// ReadoutHidden leaves it out. The text in the field is written out in full
	// instead, once the focus leaves or enter is pressed: "90m" becomes
	// "1h 30m".
	ReadoutHidden
)

var readoutNames = [...]string{"below", "inside", "hidden"}

// String returns the readout's name, such as "below".
func (r Readout) String() string {
	if int(r) < len(readoutNames) {
		return readoutNames[r]
	}
	return "readout(" + strconv.Itoa(int(r)) + ")"
}

// DurationChangeMsg reports that the user changed the duration in
// a [DurationField]. The field sends it when [DurationField.OnChange] isn't set.
type DurationChangeMsg struct {
	// ID is the field's ID.
	ID bloom.ID
	// Duration is the duration, and OK is whether there is one. There's none
	// while the field is empty, or what's in it isn't a duration.
	Duration time.Duration
	OK       bool
}

// DurationSubmitMsg reports that enter was pressed in a [DurationField] with
// a valid value. The field sends it when [DurationField.OnSubmit] isn't set.
type DurationSubmitMsg struct {
	// ID is the field's ID.
	ID bloom.ID
	// Duration is the duration. OK is false if the field was left empty.
	Duration time.Duration
	OK       bool
}

// DurationField is a field for how long something takes or lasts, such as
// a timeout. It's typed as text, in any of the forms that [ParseDuration] reads,
// and the field says what it amounts to. Make one with [NewDurationField].
type DurationField struct {
	in    *input.Text
	focus *bloom.Focus
	label string
	help  string

	readout  Readout
	describe func(d time.Duration) string
	bare     time.Duration // what a number on its own counts
	min, max time.Duration // max is 0 for none
	validate func(d time.Duration) error

	was   time.Duration // the duration last set or sent, and whether there was one
	wasOK bool

	styles styled.Styles[DurationFieldStyles]
	look   Look
	drawn  DurationFieldStyles // the styles of the layout drawn last
	keys   key.Keys[DurationFieldKeyMap]

	onChange func(DurationChangeMsg) tea.Cmd
	onSubmit func(DurationSubmitMsg) tea.Cmd
}

// NewDurationField returns an empty field with the default styles and keys. It
// takes any duration that isn't negative. It starts focused.
func NewDurationField() *DurationField {
	m := &DurationField{
		keys:     key.NewKeys(DefaultDurationFieldKeyMap()),
		help:     "for example 1h30m, 90m or 2d",
		describe: inSeconds,
		bare:     time.Second,
	}
	m.styles = styled.New(func(sc style.Scope) DurationFieldStyles { return DurationFieldStylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	m.in = input.NewText()
	m.in.StylesFunc(func(style.Scope) input.Styles { return m.drawn.Styles }).
		Validate(func(string) error { return m.check() }).
		OnChange(func(input.ChangeMsg) tea.Cmd { return m.changed() }).
		OnSubmit(func(input.SubmitMsg) tea.Cmd { return m.submitted() })
	return m.SetID(bloom.NewID("durationfield"))
}

// ID returns the field's ID. It's the ID of the node that takes the focus.
func (m *DurationField) ID() bloom.ID { return m.in.ID() }

// SetID sets the field's ID, replacing the one [NewDurationField] made. Use it to
// give the field an ID that the program can focus with [bloom.Focus].
func (m *DurationField) SetID(id bloom.ID) *DurationField { m.in.SetID(id); return m }

// Input returns the input that the duration is typed in, for what the field has
// no method for, such as a prefix or the input's keys. Its label, suffix, styles,
// validation, Intercept, OnChange and OnSubmit are the field's own.
func (m *DurationField) Input() *input.Text { return m.in }

// Label sets the field's label. It goes on the top edge of a field with a top
// border, as in the [Boxed] look, and otherwise before the field.
func (m *DurationField) Label(s string) *DurationField { m.label = s; return m }

// Placeholder sets the text shown in the field while it's empty.
func (m *DurationField) Placeholder(s string) *DurationField { m.in.Placeholder(s); return m }

// Help sets what the line under the field says while there's no duration to read
// out. The default gives examples of what can be typed.
func (m *DurationField) Help(s string) *DurationField { m.help = s; return m }

// Readout sets where the field says what the text in it means. The default is
// [ReadoutBelow].
func (m *DurationField) Readout(r Readout) *DurationField { m.readout = r; return m }

// Describe sets fn to return what goes after the duration in the readout, for
// example when something that lasts d ends. By default, that's how many seconds
// it is, as in "= 5,400 s". Nil leaves it out.
func (m *DurationField) Describe(fn func(d time.Duration) string) *DurationField {
	m.describe = fn
	return m
}

// Unit sets what a number typed on its own counts. The default is [time.Second],
// so 90 is a minute and a half.
func (m *DurationField) Unit(u time.Duration) *DurationField {
	if u > 0 {
		m.bare = u
	}
	return m.recheck()
}

// Min sets the shortest duration that's valid. The default is 0.
func (m *DurationField) Min(d time.Duration) *DurationField { m.min = d; return m.recheck() }

// Max sets the longest duration that's valid, or 0 for no limit.
func (m *DurationField) Max(d time.Duration) *DurationField { m.max = d; return m.recheck() }

// Validate sets fn to check the duration as it changes. fn sees only durations
// from [DurationField.Min] to [DurationField.Max]. Its error shows under the
// field once the focus leaves or the duration is submitted.
func (m *DurationField) Validate(fn func(d time.Duration) error) *DurationField {
	m.validate = fn
	return m.recheck()
}

// Clearable sets whether the user can empty the field with one key, or with
// a button that shows while there's text in it.
func (m *DurationField) Clearable(clearable bool) *DurationField { m.in.Clearable(clearable); return m }

// Required sets whether the field needs a duration. While a required field is
// empty, its error is [ErrRequired].
func (m *DurationField) Required(required bool) *DurationField { m.in.Required(required); return m }

// recheck finds the error of the duration again, after what it's checked for
// changes.
func (m *DurationField) recheck() *DurationField {
	m.in.Validate(func(string) error { return m.check() })
	return m
}

// check returns what's wrong with the text in the field.
func (m *DurationField) check() error {
	if strings.TrimSpace(m.in.Value()) == "" {
		return nil
	}
	d, _, err := readDuration(m.in.Value(), m.bare)
	switch {
	case err != nil:
		return err
	case d >= m.min && (m.max == 0 || d <= m.max):
		if m.validate != nil {
			return m.validate(d)
		}
		return nil
	case m.max == 0:
		return errors.New("must be " + FormatDuration(m.min) + " or more")
	case m.min == 0 && d > 0:
		return errors.New("must be " + FormatDuration(m.max) + " or less")
	}
	return rangeError(FormatDuration(m.min), FormatDuration(m.max))
}

// Err returns the error of the duration, whether or not it shows yet. It's
// [ErrDuration] for text that isn't one.
func (m *DurationField) Err() error { return m.in.Err() }

// Check validates the duration and returns its error, which shows from now on.
// Call it, for example, when a form is submitted.
func (m *DurationField) Check() error { return m.in.Check() }

// ShowsErr reports whether the field shows its error now.
func (m *DurationField) ShowsErr() bool { return m.in.ShowsErr() }

// HideErr hides the field's error, as before the first edit. Use it to start over,
// for example when a form is reset. Err still returns the error, which shows again
// once the next edit ends, or with Check.
func (m *DurationField) HideErr() { m.in.HideErr() }

// Disabled sets whether the field is disabled. A disabled field can't be focused
// or changed.
func (m *DurationField) Disabled(disabled bool) *DurationField { m.in.Disabled(disabled); return m }

// IsDisabled reports whether the field is disabled.
func (m *DurationField) IsDisabled() bool { return m.in.IsDisabled() }

// Value returns the duration. ok is false while the field is empty or what's in
// it isn't a duration. One that's out of bounds, or that
// [DurationField.Validate] turns away, is still returned (see
// [DurationField.Err]).
func (m *DurationField) Value() (d time.Duration, ok bool) {
	d, _, err := readDuration(m.in.Value(), m.bare)
	return d, err == nil
}

// SetDuration sets the duration, written as [FormatDuration] does. It doesn't
// send a [DurationChangeMsg].
func (m *DurationField) SetDuration(d time.Duration) *DurationField {
	m.in.SetValue(FormatDuration(d))
	m.was, m.wasOK = d, true
	return m
}

// Clear empties the field. It doesn't send a [DurationChangeMsg].
func (m *DurationField) Clear() *DurationField {
	m.in.SetValue("")
	m.was, m.wasOK = 0, false
	return m
}

// Look sets how the field is framed. The default is [Inset].
func (m *DurationField) Look(l Look) *DurationField { m.look = l; m.styles.Reset(); return m }

// Styles sets how the field looks, whatever the theme. It replaces the styles
// made from [DurationField.Look].
func (m *DurationField) Styles(s DurationFieldStyles) *DurationField { m.styles.Set(s); return m }

// StylesFunc sets fn to return the field's styles for the theme and the layer
// it's drawn on (see [bloom.Context.Theme]). They replace the styles made from
// [DurationField.Look].
//
// fn runs each time the field is drawn. If the styles are slow to make, keep them
// until what they're made from changes.
func (m *DurationField) StylesFunc(fn func(sc style.Scope) DurationFieldStyles) *DurationField {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the field's own keys, which step the numbers in it. Set those that
// edit the text with the KeyMap of [DurationField.Input].
func (m *DurationField) KeyMap(km DurationFieldKeyMap) *DurationField { m.keys.Set(km); return m }

// Rebind has the field and its input look up their keys in lk by their IDs, for
// example in the user's keymap.
func (m *DurationField) Rebind(lk key.Lookup) *DurationField {
	m.keys.Use(lk)
	m.in.Rebind(lk)
	return m
}

func (m *DurationField) km() *DurationFieldKeyMap {
	m.keys.Sync()
	return m.keys.Get()
}

// OnChange sets fn to run when the user changes the duration. An edit that leaves
// it the same, as from 90m to 1h30m, doesn't count. Without OnChange, the field
// sends a [DurationChangeMsg].
func (m *DurationField) OnChange(fn func(DurationChangeMsg) tea.Cmd) *DurationField {
	m.onChange = fn
	return m
}

// OnSubmit sets fn to run when enter is pressed and the duration is valid.
// Without it, the field sends a [DurationSubmitMsg].
func (m *DurationField) OnSubmit(fn func(DurationSubmitMsg) tea.Cmd) *DurationField {
	m.onSubmit = fn
	return m
}

// FocusFrom has the field take its focus from f, the model's focus. It's then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can
// focus it. Without FocusFrom, the field keeps its own focus.
func (m *DurationField) FocusFrom(f *bloom.Focus) *DurationField {
	m.focus = f
	m.in.FocusFrom(f)
	return m
}

// Focus focuses the field, unless it's disabled.
func (m *DurationField) Focus() tea.Cmd { return m.in.Focus() }

// Blur takes the focus from the field.
func (m *DurationField) Blur() {
	m.in.Blur()
	m.settle()
}

// Focused reports whether the field has focus.
func (m *DurationField) Focused() bool { return m.in.Focused() }

// settle writes the duration out in full, if nothing else does.
func (m *DurationField) settle() {
	if m.readout != ReadoutHidden || m.Err() != nil {
		return
	}
	if d, ok := m.Value(); ok && m.in.Value() != FormatDuration(d) {
		m.SetDuration(d)
	}
}

// changed reports the duration, if it isn't the one reported last.
func (m *DurationField) changed() tea.Cmd {
	d, ok := m.Value()
	if d == m.was && ok == m.wasOK {
		return nil
	}
	m.was, m.wasOK = d, ok
	msg := DurationChangeMsg{ID: m.ID(), Duration: d, OK: ok}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

func (m *DurationField) submitted() tea.Cmd {
	m.settle()
	d, ok := m.Value()
	msg := DurationSubmitMsg{ID: m.ID(), Duration: d, OK: ok}
	if m.onSubmit != nil {
		return m.onSubmit(msg)
	}
	return func() tea.Msg { return msg }
}

// step adds by to the number that the caret is in or after, and keeps the
// duration within its bounds. In an empty field, a step up puts in the shortest
// duration there is, or 1 of what a number on its own counts.
func (m *DurationField) step(by int64, f *bloom.Frame) tea.Cmd {
	ed := m.in.Editor()
	if strings.TrimSpace(m.in.Value()) == "" {
		if by < 0 {
			return nil
		}
		ed.SelectAll()
		d := max(m.min, m.bare)
		if m.max > 0 {
			d = min(d, m.max)
		}
		return m.put(FormatDuration(d), f)
	}
	d, amounts, err := readDuration(m.in.Value(), m.bare)
	if err != nil || d < 0 {
		return nil
	}
	a := amounts[0]
	for _, next := range amounts[1:] {
		if next.start <= ed.Cursor().Col {
			a = next
		}
	}
	whole, frac, point := strings.Cut(m.in.Value()[a.start:a.end], ".")
	n, _ := strconv.ParseInt("0"+whole, 10, 64)
	if by < 0 {
		by = max(by, -n, -max(int64((d-m.min)/a.unit), 0))
	} else if m.max > 0 {
		by = min(by, max(int64((m.max-d)/a.unit), 0))
	}
	if by == 0 {
		return nil
	}
	text := strconv.FormatInt(n+by, 10)
	if point {
		text += "." + frac
	}
	ed.Select(textedit.Pos{Col: a.start}, textedit.Pos{Col: a.end})
	return m.put(text, f)
}

// put replaces the text selected with s. It's put in as pasted text is, so that
// it can be undone, and the input tells the field about the change.
func (m *DurationField) put(s string, f *bloom.Frame) tea.Cmd {
	cmd, _ := m.in.Update(tea.PasteMsg{Content: s}, f)
	return cmd
}

func (m *DurationField) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.km()
	step := func(b key.Binding, by int64) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.step(by, frame()) })
	}
	return []key.Handler{
		step(km.Up, 1), step(km.Down, -1),
		step(km.BigUp, bigStep), step(km.BigDown, -bigStep),
	}
}

// HandleKey handles key press k while the field has focus, as [key.Run] does, and
// reports whether it used it. f is the frame on screen. It's for a program that
// routes keys itself instead of with [bloom.Root.Update].
func (m *DurationField) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	return m.in.Intercept(m.handlers(func() *bloom.Frame { return f })...).HandleKey(k, f)
}

// Update handles a message, and reports whether it used msg. f is the frame on
// screen. Pass it every message, after [bloom.Root.Update] has handled it: it
// takes text that's pasted, and notices when the focus has left. It ignores key
// presses, which reach the field's node through Root.Update or
// [DurationField.HandleKey].
func (m *DurationField) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		m.settle()
	}
	return m.in.Update(msg, f)
}

// Layout implements [bloom.Child]. It draws the field, and what it amounts to,
// under it or at its end. Once the error shows, it takes the place of the line
// under the field. The label is on the field's top border, or before the field.
//
// Layout doesn't change the duration. The handlers it makes do, when they run.
func (m *DurationField) Layout(ctx bloom.Context) bloom.Child {
	// The input draws with the styles of this layout, so that they are built only
	// once.
	m.drawn = m.styles.In(ctx)
	st := &m.drawn
	m.in.Intercept(m.handlers(ctx.Frame)...).Suffix("")
	var note bloom.Child
	switch {
	case m.readout == ReadoutInside:
		value, detail := m.read()
		if value == m.in.Value() {
			value = "" // it's there already
		}
		m.in.Suffix(strings.TrimSpace(value + " " + detail))
	case m.readout == ReadoutBelow && !m.ShowsErr():
		note = m.note(st, ctx.WidthMethod())
	}
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	return labeled(m.in, m.label, &st.FieldStyles, focused, func(label string) bloom.Child {
		m.in.Label(label)
		return bloom.Box(lipgloss.NewStyle(), m.in).On(on.Scroll(func(_, dy int) tea.Cmd {
			if dy == 0 || !m.Focused() {
				return on.Pass
			}
			return m.step(int64(-dy), ctx.Frame())
		}))
	}, note)
}

// read returns the duration as [FormatDuration] writes it, and what goes after
// it. Both are empty if there's none.
func (m *DurationField) read() (value, detail string) {
	d, ok := m.Value()
	if !ok {
		return "", ""
	}
	if m.describe != nil {
		detail = m.describe(d)
	}
	return FormatDuration(d), detail
}

// note returns the line under the field. It's one row tall even if it's empty.
func (m *DurationField) note(st *DurationFieldStyles, method ansi.Method) bloom.Child {
	value, detail := m.read()
	if value == "" {
		return bloom.Text(m.help + " ").Style(st.Help).Truncate()
	}
	parts := make([]bloom.Child, 0, 3)
	if m.Err() == nil && st.Valid != "" {
		parts = append(parts, bloom.Auto(bloom.Text(st.Valid+" ").Style(st.ValidStyle).NoWrap()).
			Min(method.StringWidth(st.Valid)+1))
	}
	parts = append(parts, bloom.Auto(bloom.Text(value).Style(st.Value).NoWrap()).Min(method.StringWidth(value)))
	if detail != "" {
		parts = append(parts, bloom.Auto(bloom.Text(" "+detail).Style(st.Detail).Truncate()))
	}
	return bloom.Row(parts...)
}
