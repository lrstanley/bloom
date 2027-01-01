// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package colors

import (
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/overlay"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// emptySwatch shows in a [Field] without a color.
const (
	emptySwatch = "░░░"
	sampleCells = 3
)

// Field is a field for a color in hexadecimal. The color can be typed, or picked
// with a [Picker], which a click on the sample at the end of the field opens in
// a popover. The popover floats in a layer of the field's own, so it can extend
// past the edges of a dialog the field is in. Make one with [NewField].
type Field struct {
	in     *input.Masked
	picker *Picker
	pop    *overlay.Float

	was      RGB // the color last set or sent, and whether there was one
	wasOK    bool
	typedWas string // what was typed before the drag in the picker
	// The picker's color when the popover opened, to go back to, and whether the
	// field had it too.
	before   RGB
	beforeOK bool

	styles styled.Styles[FieldStyles]
	look   input.Look
	drawn  FieldStyles // the styles of the layout drawn last
	keys   key.Keys[FieldKeyMap]

	onChange func(ChangeMsg) tea.Cmd
}

// NewField returns an empty field with the default styles and keys, whose popover
// has p:
//
//	accent := colors.NewField(colors.NewPicker().Look(colors.Grid)).Label("Accent")
//
// The field takes p over: its styles, its focus, and what runs when it changes or
// picks. If p is nil, the field makes a [Square] picker with [Swatches] and
// [Inputs].
func NewField(p *Picker) *Field {
	if p == nil {
		p = NewPicker().Parts(Swatches, Inputs)
	}
	m := &Field{in: input.NewMasked(input.HexColorMask()), picker: p, keys: key.NewKeys(DefaultFieldKeyMap())}
	m.styles = styled.New(func(sc style.Scope) FieldStyles { return FieldStylesFor(sc, m.look) })
	m.drawn = m.styles.Get()
	m.in.StylesFunc(func(style.Scope) input.Styles { return m.drawn.Styles }).
		OnChange(func(input.ChangeMsg) tea.Cmd { return m.typed() }).
		OnSuffix(m.toggle)
	p.Disabled(false).
		StylesFunc(func(style.Scope) PickerStyles { return m.drawn.Picker }).
		OnChange(func(msg ChangeMsg) tea.Cmd {
			if !msg.Done && !p.drag.moved { // a drag's first change
				m.typedWas = m.in.Value()
			}
			m.in.SetValue(msg.Color.String())
			return m.report(msg.Done)
		}).
		OnPick(func(msg PickMsg) tea.Cmd {
			// The color can be the one the picker opened with, in an empty field.
			if c, ok := m.Value(); !ok || c != msg.Color {
				m.in.SetValue(msg.Color.String())
			}
			return tea.Batch(m.Close(), m.changed())
		})
	// The field can have been empty, or typed in part, which no color stands for.
	p.canceled = func() tea.Cmd {
		m.in.SetValue(m.typedWas)
		return m.report(true)
	}
	// Cancel closes the popover, in place of the popover's own key.
	m.pop = overlay.New(nil, "").KeyMap(overlay.KeyMap{}).
		StylesFunc(func(style.Scope) overlay.Styles { return m.drawn.Float })
	return m.SetID(bloom.NewID("colorfield")).FocusFrom(&bloom.Focus{})
}

// ID returns the field's ID. It's the ID of the node that takes the focus, which
// the popover is anchored to.
func (m *Field) ID() bloom.ID { return m.in.ID() }

// SetID sets the field's ID, replacing the one [NewField] made. Use it to give the
// field an ID that the program can focus with [bloom.Focus].
func (m *Field) SetID(id bloom.ID) *Field {
	m.in.SetID(id)
	m.picker.SetID(id.Sub("picker"))
	m.pop.SetID(id.Sub("popover")).Anchor(id)
	return m
}

// Input returns the input that the color is typed in, for what the field has no
// method for, such as a prefix or the input's keys. Its mask, suffix, styles,
// Intercept and OnChange are the field's own.
func (m *Field) Input() *input.Masked { return m.in }

// Picker returns the picker in the popover, for example to change its palette.
func (m *Field) Picker() *Picker { return m.picker }

// Label sets the field's label. It goes on the top edge of a field with a top
// border, as in the [input.Boxed] look, and otherwise before the field.
func (m *Field) Label(s string) *Field { m.in.Label(s); return m }

// Clearable sets whether the user can empty the field with one key, or with
// a button that shows while there's something in it.
func (m *Field) Clearable(clearable bool) *Field { m.in.Clearable(clearable); return m }

// Required sets whether the field needs a color. While a required field is empty,
// its error is [input.ErrRequired].
func (m *Field) Required(required bool) *Field { m.in.Required(required); return m }

// Validate sets fn to check the color as it changes, for example with [Contrast].
// fn never sees an empty or incomplete one. Its error shows under the field once
// the focus leaves, the color is submitted, or the popover closes with it.
func (m *Field) Validate(fn func(c RGB) error) *Field {
	if fn == nil {
		m.in.Validate(nil)
		return m
	}
	m.in.Validate(func(s string) error {
		c, err := Parse(s)
		if err != nil {
			return err
		}
		return fn(c)
	})
	return m
}

// Err returns the error of the color, whether or not it shows yet.
func (m *Field) Err() error { return m.in.Err() }

// SetErr sets the color's error and shows it, until the color changes. Use it for
// what only the program can tell, such as an error from a server.
func (m *Field) SetErr(err error) *Field { m.in.SetErr(err); return m }

// Check validates the color and returns its error, which shows from now on. Call
// it, for example, when a form is submitted.
func (m *Field) Check() error { return m.in.Check() }

// ShowsErr reports whether the field shows its error now.
func (m *Field) ShowsErr() bool { return m.in.ShowsErr() }

// HideErr hides the field's error, as before the first edit. Use it to start over,
// for example when a form is reset. Err still returns the error, which shows again
// once the next edit ends, or with Check.
func (m *Field) HideErr() { m.in.HideErr() }

// Disabled sets whether the field is disabled. A disabled field can't be focused,
// changed or opened.
func (m *Field) Disabled(disabled bool) *Field {
	if disabled {
		m.Blur()
	}
	m.in.Disabled(disabled)
	return m
}

// IsDisabled reports whether the field is disabled.
func (m *Field) IsDisabled() bool { return m.in.IsDisabled() }

// Look sets how the field is framed. The default is [input.Inset].
func (m *Field) Look(l input.Look) *Field { m.look = l; m.styles.Reset(); return m }

// Styles sets how the field looks, whatever the theme. It replaces the styles made
// from [Field.Look].
func (m *Field) Styles(s FieldStyles) *Field { m.styles.Set(s); return m }

// StylesFunc sets fn to return the field's styles for the theme and the layer it's
// drawn on (see [bloom.Context.Theme]). They replace the styles made from
// [Field.Look].
//
// fn runs each time the field is drawn. If the styles are slow to make, keep them
// until what they're made from changes.
func (m *Field) StylesFunc(fn func(sc style.Scope) FieldStyles) *Field {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the field's own keys. Set those that type the color with the KeyMap
// of [Field.Input], and those of the popover with that of [Field.Picker].
func (m *Field) KeyMap(km FieldKeyMap) *Field { m.keys.Set(km); return m }

// Rebind has the field, its input and its picker look up their keys in lk by their
// IDs, for example in the user's keymap.
func (m *Field) Rebind(lk key.Lookup) *Field {
	m.keys.Use(lk)
	m.in.Rebind(lk)
	m.picker.Rebind(lk)
	return m
}

func (m *Field) km() *FieldKeyMap {
	m.keys.Sync()
	return m.keys.Get()
}

// OnChange sets fn to run when the user changes the color, by typing or in the
// picker. Without it, the field sends a [ChangeMsg].
func (m *Field) OnChange(fn func(ChangeMsg) tea.Cmd) *Field { m.onChange = fn; return m }

// OnSubmit sets fn to run when enter is pressed in the field and the color is
// valid. Without it, the field sends an [input.SubmitMsg].
func (m *Field) OnSubmit(fn func(input.SubmitMsg) tea.Cmd) *Field { m.in.OnSubmit(fn); return m }

// FocusFrom has the field and its picker take their focus from f, the model's
// focus, which the program also gives to its Root with [bloom.WithFocus]. Tab and
// a click can then focus them. When the focus leaves both, the popover closes.
// Without it, only [Field.Focus] and [Field.HandleKey] give the field keys.
func (m *Field) FocusFrom(f *bloom.Focus) *Field {
	if f == nil {
		f = &bloom.Focus{}
	}
	m.in.FocusFrom(f)
	m.picker.FocusFrom(f)
	m.pop.Focus(f)
	return m
}

// Focus focuses the field, unless it's disabled.
func (m *Field) Focus() tea.Cmd { return m.in.Focus() }

// Blur takes the focus from the field and closes its popover.
func (m *Field) Blur() {
	m.pop.Close()
	m.picker.Blur()
	m.in.Blur()
}

// Focused reports whether the field has the focus, or its picker does while the
// popover is open.
func (m *Field) Focused() bool { return m.in.Focused() || m.pop.IsOpen() && m.picker.Focused() }

// Value returns the color. ok is false while the field is empty or filled in only
// in part.
func (m *Field) Value() (c RGB, ok bool) {
	c, err := Parse(m.in.Value())
	return c, err == nil
}

// SetValue sets the color. It doesn't send a [ChangeMsg].
func (m *Field) SetValue(c RGB) *Field {
	m.in.SetValue(c.String())
	m.picker.SetValue(c)
	m.was, m.wasOK = c, true
	return m
}

// Clear empties the field. It doesn't send a [ChangeMsg].
func (m *Field) Clear() *Field {
	m.in.SetValue("")
	m.was, m.wasOK = RGB{}, false
	return m
}

// IsOpen reports whether the popover is open.
func (m *Field) IsOpen() bool { return m.pop.IsOpen() }

// Open opens the popover and focuses the picker. It does nothing if the field is
// disabled.
func (m *Field) Open() tea.Cmd {
	if m.IsDisabled() || m.pop.IsOpen() {
		return nil
	}
	c, ok := m.Value()
	if ok {
		m.picker.SetValue(c)
	}
	m.before, m.beforeOK = m.picker.Value(), ok
	m.in.Focus() // the focus comes back to it
	cmd := m.pop.Open()
	return tea.Batch(cmd, m.picker.Focus())
}

// Close closes the popover, and keeps the color.
func (m *Field) Close() tea.Cmd { return m.pop.Close() }

func (m *Field) toggle() tea.Cmd {
	if m.pop.IsOpen() {
		return m.Close()
	}
	return m.Open()
}

// cancel closes the popover, and goes back to the color from before it opened.
func (m *Field) cancel() tea.Cmd {
	cmd := m.pop.Close()
	m.picker.SetValue(m.before)
	if !m.edited() {
		return cmd // what's typed in part stays, and so does an error
	}
	text := ""
	if m.beforeOK {
		text = m.before.String()
	}
	m.in.SetValue(text)
	return tea.Batch(cmd, m.changed())
}

// edited reports whether the color isn't what it was when the popover opened.
func (m *Field) edited() bool {
	c, ok := m.Value()
	return ok != m.beforeOK || ok && c != m.before
}

// typed has the picker follow what's typed, and reports it.
func (m *Field) typed() tea.Cmd {
	if c, ok := m.Value(); ok {
		m.picker.SetValue(c)
	}
	return m.changed()
}

// changed reports the color, if it isn't the one reported last.
func (m *Field) changed() tea.Cmd {
	c, ok := m.Value()
	if c == m.was && ok == m.wasOK {
		return nil
	}
	return m.report(true)
}

func (m *Field) report(done bool) tea.Cmd {
	m.was, m.wasOK = m.Value()
	msg := ChangeMsg{ID: m.ID(), Color: m.was, OK: m.wasOK, Done: done}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// HandleKey handles the keys of the field while it has the focus, and those of the
// picker while that has it. It reports whether it used k. f is the frame on
// screen. It's for a program that routes keys itself instead of with
// [bloom.Root.Update].
func (m *Field) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if m.pop.IsOpen() {
		if cmd, used := m.picker.HandleKey(k, f); used {
			return cmd, true
		}
		if cmd, used := key.Run(k, key.Do(m.km().Cancel, m.cancel)); used {
			return cmd, true
		}
	}
	m.intercept()
	return m.in.HandleKey(k, f)
}

// intercept gives the input the keys that come before its own.
func (m *Field) intercept() {
	km := m.km()
	m.in.Intercept(
		key.Do(km.Open, m.toggle),
		// The focus can go back to the field while the popover is open.
		key.Do(km.Cancel, m.cancel).When(m.pop.IsOpen),
	)
}

// Update handles a message, and reports whether it used msg. f is the frame on
// screen. Pass it every message, after [bloom.Root.Update] has handled it. It takes
// text that's pasted, and closes the popover once the focus has moved out of it,
// or once the field has left the screen. It ignores key presses, which reach the
// field's nodes through Root.Update or [Field.HandleKey].
func (m *Field) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if msg, ok := msg.(overlay.ClosedMsg); ok && msg.ID == m.pop.ID() {
		if c, valid := m.Value(); valid && m.edited() {
			if m.in.Err() != nil {
				_ = m.in.Check() // the color was settled on, so its error shows
			}
			if m.picker.recent != nil {
				m.picker.recent.Add(c)
			}
		}
		return nil, true
	}
	icmd, iused := m.in.Update(msg, f)
	pcmd, pused := m.picker.Update(msg, f)
	fcmd, _ := m.pop.Update(msg, f)
	return tea.Batch(icmd, pcmd, fcmd), iused || pused
}

// Layout implements [bloom.Child]. It draws the field with a sample of its color,
// and its error under it once it shows. The popover floats from the field while
// it's open.
//
// Layout doesn't change the field. The handlers it makes do, when they run.
func (m *Field) Layout(ctx bloom.Context) bloom.Child {
	// The input, the picker and the popover draw with the styles of this layout,
	// so that they are built only once.
	m.drawn = m.styles.In(ctx)
	st := &m.drawn
	if m.pop.IsOpen() {
		st.Field, st.Invalid = st.Focused, st.InvalidFocused
		st.Label = st.LabelFocused
	}
	sample := emptySwatch
	if c, ok := m.Value(); ok {
		if m.IsDisabled() {
			c = c.gray()
		}
		sample = c.swatch(sampleCells, st.Picker.Shaded)
	}
	m.in.Suffix(sample)
	m.intercept()
	return m.pop.Attach(m.in, bloom.Auto(m.picker).Keys(key.Do(m.km().Cancel, m.cancel)))
}
