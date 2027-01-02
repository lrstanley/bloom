// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"strconv"
	"strings"

	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/oneline"
	"bloomfx.dev/petals/internal/recall"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// ErrRequired is the error of a required input whose value is blank.
var ErrRequired = errors.New("required")

// ErrIncomplete is the error of a [PIN] or a [Masked] that's filled in only
// in part.
var ErrIncomplete = errors.New("incomplete")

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

// field is what [Text], [Area], [PIN], [Secret], [Number], [Masked] and
// [Editable] share: the text being edited, its look, label, placeholder and
// counter, its validation, and its focus. Each embeds it, and wraps it in
// methods of its own that return its own type for chaining.
type field struct {
	id   bloom.ID
	ed   *textedit.Model
	look Look

	label, placeholder string
	counter            bool
	disabled, required bool

	value    func() string // returns the value, which is the edited text unless the petal sets another
	flaw     func() error  // finds what's wrong with a value before the program's own checks, or nil
	validate func(value string) error
	err      error
	errFor   *string       // the value that SetErr's error is for, kept until the value changes
	errKey   func() string // returns the value for errFor, or nil if it's Value

	// shown is set once the value was submitted or checked, and the error then
	// shows whether or not the input has focus. Before that, the error shows
	// only once the focus has left since the last edit. edited is set after the
	// first edit, and editing is the focus session of the last edit.
	//
	// urgent, if it's set, reports whether the error shows even during an edit.
	urgent  func() bool
	shown   bool
	edited  bool
	editing bloom.FocusSession

	focus   *bloom.Focus
	focused bool

	past recall.Walk // the values submitted before; only a Text and an Area can have any

	marks func(sc style.Scope) func(line int, text string) []bloom.Mark // the program's; only a Text and an Area can have any

	pos   bloom.ViewportPos // where the text is scrolled to
	wheel int               // rows, or columns in a Text, for each step of the wheel; 0 for the Root's

	onChange func(ChangeMsg) tea.Cmd
	onSubmit func(SubmitMsg) tea.Cmd
	extra    []key.Handler
	first    []key.Handler // run before the input's own; see Intercept
}

func newField(prefix string, ed *textedit.Model) field {
	return field{id: bloom.NewID(prefix), ed: ed, value: ed.Value, focused: true}
}

// ID returns the input's ID, which is also the ID of its field's node in the
// frame. The node takes the focus. Anchor floats to it, for example a list
// of completions.
func (m *field) ID() bloom.ID { return m.id }

// Value returns the text in the input.
func (m *field) Value() string { return m.value() }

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
		v := m.errValue()
		m.errFor = &v
	}
}

func (m *field) errValue() string {
	if m.errKey != nil {
		return m.errKey()
	}
	return m.Value()
}

// ShowsErr reports whether the input shows its error now.
func (m *field) ShowsErr() bool {
	if m.err == nil {
		return false
	}
	return m.shown || m.edited && (!m.editingHolds() || m.urgent != nil && m.urgent())
}

// HideErr hides the value's error, as before the first edit. Use it to start
// over, for example when a form is reset. Err still returns the error, which shows
// again once the next edit ends, or with Check. An error that the program set is
// dropped.
func (m *field) HideErr() {
	m.shown, m.edited, m.errFor = false, false, nil
	m.check()
}

// editingHolds reports whether the input has kept the focus since the value
// was last edited.
func (m *field) editingHolds() bool { return m.heldSince(m.editing) }

// heldSince reports whether the input has kept the focus since session s.
func (m *field) heldSince(s bloom.FocusSession) bool {
	if m.focus != nil {
		return m.focus.Holds(s)
	}
	return m.focused
}

// check validates the value and keeps the error for Err. It keeps an error
// from SetErr as it is until the value changes.
func (m *field) check() {
	if m.errFor != nil && *m.errFor == m.errValue() {
		return
	}
	m.errFor = nil
	m.err = nil
	if m.flaw != nil {
		if m.err = m.flaw(); m.err != nil {
			return
		}
	}
	switch {
	case m.required && strings.TrimSpace(m.Value()) == "" && len(m.ed.Chips()) == 0:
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

// textID returns the ID of the viewport that an input other than a [PIN]
// draws its text in.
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

// scrolled returns where a text of one line is scrolled to in w cells.
func (m *field) scrolled(w int, method ansi.Method) bloom.ViewportPos {
	return bloom.ViewportPos{X: oneline.Scroll(m.ed, m.pos.X, w, method)}
}

// submit checks the value, and sends it if it's valid. It's added to the
// history first, so the program can save the history when it gets the value.
func (m *field) submit() tea.Cmd {
	if m.Check() != nil {
		return nil
	}
	m.past.Submitted(m.Value())
	msg := SubmitMsg{ID: m.id, Value: m.Value()}
	if m.onSubmit != nil {
		return m.onSubmit(msg)
	}
	return func() tea.Msg { return msg }
}

// touched records that the user changed the value, and checks it.
func (m *field) touched() {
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
}

// changed runs after the user changes the value.
func (m *field) changed() tea.Cmd {
	m.touched()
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

// edgeLabel puts the label on the top edge of node, which has the frame box,
// if it has one.
func (m *field) edgeLabel(node bloom.BoxNode, box, label lipgloss.Style) bloom.BoxNode {
	if m.label == "" || box.GetBorderTopSize() == 0 {
		return node
	}
	edge := lipgloss.NewStyle().Background(box.GetBorderTopBackground())
	return node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+m.label+" ").Style(style.Onto(label, edge)).Truncate())
}

// around returns rows, the first of which has the frame box, with the error
// under them once it shows. The label goes before them, unless it's on the
// frame's top edge.
func (m *field) around(rows []bloom.Child, box, label, errStyle lipgloss.Style) bloom.Child {
	if m.ShowsErr() {
		rows = append(rows, bloom.Auto(bloom.Text(m.err.Error()).Style(errStyle)))
	}
	out := bloom.Column(rows...)
	if m.label == "" || box.GetBorderTopSize() > 0 {
		return out
	}
	return bloom.Row(bloom.Auto(bloom.Text(m.label).Style(label).NoWrap()), bloom.Fill(out)).Gap(1)
}

// clicked focuses an input that keeps its own focus. With the model's focus,
// the Root moves the focus on a click.
func (m *field) clicked() {
	if m.focus == nil {
		m.focused = true
	}
}

// marked returns vp with the chips and the program's marks drawn on ink. sc is the
// theme and the layer the input is drawn on.
func (m *field) marked(vp bloom.ViewportNode, st *Styles, sc style.Scope, ink lipgloss.Style) bloom.ViewportNode {
	sty := st.Chip
	var marks func(line int, text string) []bloom.Mark
	switch {
	case m.disabled:
		sty = st.ChipDisabled
	case m.marks != nil:
		marks = m.marks(sc)
	}
	chips := m.ed.ChipMarks(sty)
	if chips != nil {
		vp = vp.SelectionText(m.ed.CopyText)
	}
	if marks == nil {
		return vp.Marks(chips)
	}
	return vp.Marks(func(line int, text string) []bloom.Mark {
		var out []bloom.Mark
		if chips != nil {
			out = chips(line, text)
		}
		covers := out
		own := marks(line, text)
		for i := range own {
			mark := own[i] // a copy, since the program may keep them
			mark.Style = style.Onto(mark.Style, ink)
			for k := range covers { // in order, so what's left of the mark is after the chip
				if chip := &covers[k]; chip.Start < mark.End && chip.End > mark.Start {
					out = append(out, bloom.Mark{Start: mark.Start, End: chip.Start, Style: mark.Style})
					mark.Start = chip.End
				}
			}
			out = append(out, mark)
		}
		return out
	})
}

// viewport returns the value in a viewport, scrolled to pos. It has the caret,
// and with focused, cur as the terminal's cursor. onCaret runs after the mouse moves
// the caret, and can be nil.
func (m *field) viewport(cur tea.Cursor, ink lipgloss.Style, pos bloom.ViewportPos, focused bool, onCaret func() tea.Cmd) bloom.ViewportNode {
	vp := bloom.Viewport(m.ed.Buffer()).ID(m.textID()).At(pos).Style(ink).
		WheelStep(m.wheel).OnScroll(func(p bloom.ViewportPos) tea.Cmd { m.pos = p; return nil })
	if m.disabled {
		return vp
	}
	vp = vp.Caret(m.ed.Caret()).OnCaret(func(sel bloom.Range) tea.Cmd {
		m.ed.SetRange(sel) // moves the caret out of a chip
		m.clicked()
		if onCaret == nil {
			return nil
		}
		return onCaret()
	})
	if focused {
		vp = vp.Cursor(&cur)
	}
	return vp
}
