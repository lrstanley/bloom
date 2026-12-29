// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"strconv"
	"strings"

	"bloomfx.dev/petals/input/textedit"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ErrRequired is the error of a required input whose value is blank.
var ErrRequired = errors.New("required")

// ChangeMsg reports that the user changed an input's value. The input sends
// it when OnChange isn't set.
type ChangeMsg struct {
	// ID is the input's ID.
	ID    bloom.ID
	Value string
}

// SubmitMsg reports that a valid value was submitted. The input sends it
// when OnSubmit isn't set.
type SubmitMsg struct {
	// ID is the input's ID.
	ID    bloom.ID
	Value string
}

// field is what [Text], [Area], [PIN] and [Secret] share: the text being
// edited, its look, label, placeholder and counter, its validation, and its
// focus. Each embeds it, and wraps it in methods of its own that return its
// own type for chaining.
type field struct {
	id   bloom.ID
	ed   *textedit.Model
	look Look

	label, placeholder string
	counter            bool
	disabled, required bool

	validate func(value string) error
	err      error
	errFor   *string // the value that SetErr's error is for, kept until the value changes

	// shown is set once the value was submitted or checked, and the error then
	// shows whether or not the input has focus. Before that, the error shows
	// only once the focus has left since the last edit. edited is set after the
	// first edit, and editing is the focus session of the last edit.
	shown   bool
	edited  bool
	editing bloom.FocusSession

	focus   *bloom.Focus
	focused bool

	pos   bloom.ViewportPos // where the text is scrolled to
	wheel int               // rows, or columns in a Text, for each step of the wheel; 0 for the Root's

	onChange func(ChangeMsg) tea.Cmd
	onSubmit func(SubmitMsg) tea.Cmd
	extra    []key.Handler
	first    []key.Handler // run before the input's own; see Intercept
}

func newField(prefix string, ed *textedit.Model) field {
	return field{id: bloom.NewID(prefix), ed: ed, focused: true}
}

// ID returns the input's ID, which is also the ID of its field's node in the
// frame. The node takes the focus. Anchor floats to it, for example a list
// of completions.
func (m *field) ID() bloom.ID { return m.id }

// Value returns the text in the input.
func (m *field) Value() string { return m.ed.Value() }

// Editor returns the model of the text being edited. Use it to move the
// caret, to select, and to set how cutting and pasting reach the clipboard.
func (m *field) Editor() *textedit.Model { return m.ed }

// IsDisabled reports whether the input is disabled.
func (m *field) IsDisabled() bool { return m.disabled }

// IsRequired reports whether the input needs a value.
func (m *field) IsRequired() bool { return m.required }

// disable sets whether the input is disabled. Disabling it takes its focus
// away.
func (m *field) disable(on bool) {
	m.disabled = on
	if on {
		m.Blur()
	}
}

// Check validates the value and returns its error, if any. The error shows
// from now on. Call it, for example, when a form is submitted.
func (m *field) Check() error {
	m.check()
	m.shown = true
	return m.err
}

// Err returns the value's error, whether or not it shows yet.
func (m *field) Err() error { return m.err }

// setErr sets the value's error and shows it. The error lasts until the
// value changes.
func (m *field) setErr(err error) {
	m.err, m.errFor, m.shown = err, nil, err != nil || m.shown
	if err != nil {
		v := m.Value()
		m.errFor = &v
	}
}

// ShowsErr reports whether the input shows its error now.
func (m *field) ShowsErr() bool {
	if m.err == nil {
		return false
	}
	return m.shown || m.edited && !m.editingHolds()
}

// editingHolds reports whether the input has kept the focus since the value
// was last edited.
func (m *field) editingHolds() bool {
	if m.focus != nil {
		return m.focus.Holds(m.editing)
	}
	return m.focused
}

// check validates the value and keeps the error for Err. It keeps an error
// from SetErr as it is until the value changes.
func (m *field) check() {
	if m.errFor != nil && *m.errFor == m.Value() {
		return
	}
	m.errFor = nil
	m.err = nil
	switch {
	case m.required && strings.TrimSpace(m.Value()) == "":
		m.err = ErrRequired
	case m.validate != nil:
		m.err = m.validate(m.Value())
	}
}

// Focus focuses the input, unless it's disabled.
func (m *field) Focus() tea.Cmd {
	if m.disabled {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the input.
func (m *field) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
	m.ed.ClearSelection()
	// Show the error after an edit, as when the model's focus moves away.
	m.shown = m.shown || m.edited
}

// Focused reports whether the input has focus.
func (m *field) Focused() bool {
	if m.disabled {
		return false
	}
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// textID returns the ID of the viewport that a [Text] or an [Area] draws its
// text in.
func (m *field) textID() bloom.ID { return m.id.Sub("text") }

// scroll scrolls the text to keep the caret in sight. f is the frame the
// input was last drawn in.
func (m *field) scroll(f *bloom.Frame) {
	if f == nil {
		return
	}
	if v, ok := f.Viewport(m.textID()); ok {
		m.pos = v.Show(m.ed.Range())
	}
}

// submit checks the value, and sends it if it's valid.
func (m *field) submit() tea.Cmd {
	if m.Check() != nil {
		return nil
	}
	msg := SubmitMsg{ID: m.id, Value: m.Value()}
	if m.onSubmit != nil {
		return m.onSubmit(msg)
	}
	return func() tea.Msg { return msg }
}

// changed runs after the user changes the value.
func (m *field) changed() tea.Cmd {
	// If the focus left and came back since the last edit, the error has
	// already shown. Keep showing it during this edit.
	if m.edited && !m.editingHolds() {
		m.shown = true
	}
	m.edited = true
	if m.focus != nil {
		m.editing = m.focus.Session()
	}
	m.check()
	msg := ChangeMsg{ID: m.id, Value: m.Value()}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// count returns the counter's text and style. The text is how many
// characters the value has, and the limit if there is one.
func (m *field) count(st *Styles) (string, lipgloss.Style) {
	n, limit := m.ed.Count(), m.ed.MaxLen()
	s, cs := strconv.Itoa(n), st.Counter
	if limit > 0 {
		s += "/" + strconv.Itoa(limit)
		if n >= limit {
			cs = st.CounterFull
		}
	}
	return s, cs
}

// keyed puts the handlers hs on node, and with the model's focus, lets node
// be focused. A disabled input gets neither.
func (m *field) keyed(node bloom.BoxNode, hs func() []key.Handler) bloom.BoxNode {
	switch {
	case m.disabled:
	case m.focus != nil:
		// With the model's focus, a click focuses the node. The Root moves the
		// focus when the button goes down, and gives the node keys while it has
		// the focus.
		return node.Keys(hs()...).Focusable()
	case m.focused:
		// Without the model's focus, the node can't be focused, so it would get
		// keys wherever the focus is. Give it keys only while the input is
		// focused.
		return node.Keys(hs()...)
	}
	return node
}
