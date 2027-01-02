// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"strings"
	"time"

	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// PIN is an input for a code of a known length, such as a PIN or a one-time
// passcode, with a cell for each character. Make one with [NewPIN].
type PIN struct {
	field

	keys   key.Keys[PINKeyMap]
	styles styled.Styles[PINStyles]

	cells, group int
	mask         bool
	allow        func(r rune) bool
	valid        func(code string) error

	// A shake lasts for shakeFor and ends at until, when its last frame is
	// drawn. An edit ends it early by clearing shakeFor. If it's for a code that
	// was turned away, the cells show that code, in rejected, until it ends. The
	// value itself is already empty by then.
	shakeFor time.Duration
	until    time.Time
	rejected string
	now      func() time.Time
}

// NewPIN returns an empty input for a code of the given number of
// characters, at least one. It takes digits, and has the default styles and
// keys. It starts focused.
func NewPIN(cells int) *PIN {
	m := &PIN{
		field: newField("pin", textedit.New()),
		keys:  key.NewKeys(DefaultPINKeyMap()),
		cells: max(cells, 1),
		allow: IsDigit,
		now:   time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) PINStyles { return PINStylesFor(sc, m.look) })
	m.ed.Limit(m.cells).Restrict(m.lets).KeyMap(m.keys.Get().Edit)
	m.validate = func(code string) error {
		switch {
		case code == "":
			return nil // for [PIN.Required] to turn away
		case !m.Complete():
			return ErrIncomplete
		case m.valid != nil:
			return m.valid(code)
		}
		return nil
	}
	return m
}

// SetID sets the input's ID, replacing the one [NewPIN] made. Use it to give
// the input an ID that the program can focus with [bloom.Focus].
func (m *PIN) SetID(id bloom.ID) *PIN { m.id = id; return m }

// Editor returns the model of the code being edited.
func (m *PIN) Editor() *textedit.Model { return m.ed }

// Look sets how each cell is framed. The default is [Inset].
func (m *PIN) Look(l Look) *PIN { m.look = l; m.styles.Reset(); return m }

// Styles sets how the input looks, whatever the theme. It replaces the
// styles made from [PIN.Look].
func (m *PIN) Styles(s PINStyles) *PIN { m.styles.Set(s); return m }

// StylesFunc sets fn to return the input's styles for the theme and the
// layer it's drawn on (see [bloom.Context.Theme]). They replace the styles
// made from [PIN.Look].
//
// fn runs each time the input is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *PIN) StylesFunc(fn func(sc style.Scope) PINStyles) *PIN { m.styles.Func(fn); return m }

// KeyMap sets the keys the input handles.
func (m *PIN) KeyMap(km PINKeyMap) *PIN {
	m.keys.Set(km)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// Rebind has the input look up its keys in lk by their IDs, for example in
// the user's keymap.
func (m *PIN) Rebind(lk key.Lookup) *PIN {
	m.keys.Use(lk)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// km returns the keys in effect. If the key lookup changed them, it first
// passes the editing keys on to the editor.
func (m *PIN) km() *PINKeyMap {
	if m.keys.Sync() {
		m.ed.KeyMap(m.keys.Get().Edit)
	}
	return m.keys.Get()
}

// Label sets the input's label, which goes above the cells.
func (m *PIN) Label(s string) *PIN { m.label = s; return m }

// Placeholder sets the character shown in each empty cell, for example "·".
func (m *PIN) Placeholder(s string) *PIN { m.placeholder = s; return m }

// Group puts a separator after every n cells, so that a long code is easier
// to read. For example, 3 splits six cells into two groups of three. Zero,
// the default, puts all the cells in one group.
func (m *PIN) Group(n int) *PIN { m.group = max(n, 0); return m }

// Mask sets whether the cells hide their characters, for a code that others
// shouldn't see. [PINStyles] sets what they show instead.
func (m *PIN) Mask(on bool) *PIN { m.mask = on; return m }

// Restrict lets in only the characters that fn allows, for example
// [IsAlphanumeric]. The default is [IsDigit]. Other characters are dropped
// from what's typed, pasted or set, so pasting "123-456" puts in "123456".
//
// With nil, any character that's one cell wide is let in. Spaces never are.
func (m *PIN) Restrict(fn func(r rune) bool) *PIN { m.allow = fn; return m }

// IsDigit reports whether r is one of the digits 0 to 9. Unlike
// [unicode.IsDigit], it leaves out the digits of other scripts, which most
// services don't take in a code.
//
// [unicode.IsDigit]: https://pkg.go.dev/unicode#IsDigit
func IsDigit(r rune) bool { return r >= '0' && r <= '9' }

// IsAlphanumeric reports whether r is one of the digits 0 to 9, or one of the
// letters a to z in either case.
func IsAlphanumeric(r rune) bool {
	return IsDigit(r) || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// lets reports whether r can go in a cell, which it has to fit in whatever the terminal.
func (m *PIN) lets(r rune) bool {
	return r != ' ' && ansi.GraphemeWidth.StringWidth(string(r)) == 1 && ansi.WcWidth.StringWidth(string(r)) == 1 &&
		(m.allow == nil || m.allow(r))
}

// Validate sets fn to check a whole code, for example against the PIN that
// was typed before it. A code that fails is turned away as [PIN.Reject] does
// once it's submitted. fn runs with each change to a whole code, so it should
// be quick. For checks that take time, use [PIN.Reject].
//
// A code with only some of its characters fails with [ErrIncomplete], and fn
// doesn't see it.
func (m *PIN) Validate(fn func(code string) error) *PIN {
	m.valid = fn
	m.check()
	return m
}

// Required sets whether the input needs a code. While a required input is
// empty, its error is [ErrRequired].
func (m *PIN) Required(on bool) *PIN {
	m.required = on
	m.check()
	return m
}

// Disabled sets whether the input is disabled, for example while a code is
// being checked. A disabled input can't be focused or edited.
func (m *PIN) Disabled(on bool) *PIN { m.disable(on); return m }

// OnChange sets fn to run each time the user changes the code. Without it,
// the input sends a [ChangeMsg].
func (m *PIN) OnChange(fn func(ChangeMsg) tea.Cmd) *PIN { m.onChange = fn; return m }

// OnSubmit sets fn to run when a whole, valid code is submitted. That happens
// by itself when the last cell is filled, and with the [PINKeyMap] Submit
// key. Without fn, the input sends a [SubmitMsg].
func (m *PIN) OnSubmit(fn func(SubmitMsg) tea.Cmd) *PIN { m.onSubmit = fn; return m }

// Keys sets the program's own handlers on the input's node, after the
// input's own. They get only keys that the input doesn't use, and only while
// it has focus. Calling Keys again replaces them.
func (m *PIN) Keys(hs ...key.Handler) *PIN { m.extra = hs; return m }

// SetValue replaces the code, puts the caret at its end, and clears the undo
// history. Characters that [PIN.Restrict] doesn't allow are dropped. It sends
// neither a [ChangeMsg] nor a [SubmitMsg].
func (m *PIN) SetValue(s string) *PIN {
	m.ed.Reset(m.filter(s))
	m.endShake()
	m.errFor = nil // setting a value drops Reject's error, even if the value is the same
	m.check()
	return m
}

// Complete reports whether every cell is filled.
func (m *PIN) Complete() bool { return m.ed.Count() >= m.cells }

// Reject turns the code away, for example once a server says it's wrong. The
// cells shake in their invalid style and then clear, and err shows under them
// until the code next changes. With a nil err, no text shows.
//
// The value is empty as soon as Reject returns, so a new code can be typed
// before the cells stop shaking. Return the command it gives from the
// program's Update, because it draws the frames.
func (m *PIN) Reject(err error) tea.Cmd {
	was := m.Value()
	m.SetValue("")
	m.edited, m.shown = false, false
	if err != nil {
		m.setErr(err)
	}
	return m.shake(was)
}

// shake shakes the cells, which show rejected until it ends if there is any.
func (m *PIN) shake(rejected string) tea.Cmd {
	m.endShake()
	d := m.styles.Get().Shake.Duration
	if d <= 0 {
		return nil
	}
	now := m.now()
	m.shakeFor, m.rejected = d, rejected
	// The frames of a shake that this one takes over from are still on their
	// way, so ask only for those after them.
	cmd := redraw.Frames(m.until.Sub(now), d)
	m.until = now.Add(d)
	return cmd
}

func (m *PIN) endShake() { m.shakeFor, m.rejected = 0, "" }

// shaken returns how far through its shake the input is, from 0 to 1. ok is
// false if it isn't shaking.
func (m *PIN) shaken() (t float64, ok bool) {
	if m.shakeFor <= 0 {
		return 0, false
	}
	t = 1 - float64(m.until.Sub(m.now()))/float64(m.shakeFor)
	return max(t, 0), t < 1
}

// FocusFrom has the input take its focus from f, the model's focus, as
// [Text.FocusFrom] does.
func (m *PIN) FocusFrom(f *bloom.Focus) *PIN { m.focus = f; return m }

// Update handles a message while the input has focus, and reports whether it
// used msg. Pass it every message.
//
// It handles text pasted by the terminal, and the clipboard's text that the
// paste key asked for. It ignores key presses, which reach the input's node
// through [bloom.Root.Update] or [PIN.HandleKey].
func (m *PIN) Update(msg tea.Msg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	at := m.ed.Range()
	switch msg := msg.(type) {
	case tea.PasteMsg:
		m.aim(msg.Content)
	case tea.ClipboardMsg:
		m.aim(msg.Content)
	default:
		return nil, false
	}
	before := m.ed.Version()
	cmd, used := m.ed.Update(msg)
	if !used {
		m.ed.SetRange(at) // the clipboard was read by something else
		return nil, false
	}
	return tea.Batch(cmd, m.filled(m.ed.Version() != before)), true
}

// HandleKey handles key press k while the input has focus, and reports
// whether it used the key. Use it only in a program that routes keys itself
// instead of with [bloom.Root.Update]. It leaves keys it doesn't use to the
// caller.
func (m *PIN) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}

// handlers returns the input's bindings, for its node.
func (m *PIN) handlers() []key.Handler {
	km := m.km()
	hs := []key.Handler{
		key.Captures(key.CaptureText),
		key.Do(km.Submit, m.submit),
		// Once the code is whole, the caret is past the last cell, but the last
		// cell is still the current one. Go straight to the cell before it, so
		// that the key is seen to do something.
		key.Do(km.Edit.Left, func() tea.Cmd {
			m.ed.Move(textedit.Left, false)
			m.ed.Move(textedit.Left, false)
			return nil
		}).When(func() bool { return m.Complete() && m.ed.AtEnd() }),
		// This comes before the editor's own typing, which inserts instead of
		// replacing what's in the cells.
		key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) {
			if !key.IsText(msg) {
				return nil, false
			}
			m.aim(msg.Text)
			return m.filled(m.ed.Insert(msg.Text)), true
		}),
	}
	hs = append(hs, m.ed.Handlers(m.after)...)
	return append(hs, m.extra...)
}

// aim selects what s replaces when it's put in. That's one cell for each of
// its characters, starting from the caret. If s is a whole code by itself, it
// replaces the whole value, wherever the caret is.
func (m *PIN) aim(s string) {
	n := ansi.StringWidth(m.filter(s)) // counts them, since each grapheme is one cell wide
	switch {
	case n >= m.cells:
		m.ed.SelectAll()
	case !m.ed.AtEnd(): // there, moving would only split what undo takes back at once
		for range n {
			m.ed.Move(textedit.Right, true)
		}
	}
}

// filter drops the characters of s that can't go in a cell.
func (m *PIN) filter(s string) string {
	return strings.Map(func(r rune) rune {
		if m.lets(r) {
			return r
		}
		return -1
	}, ansi.Strip(s))
}

// after runs after a key or a paste does something.
func (m *PIN) after(changed bool) tea.Cmd {
	m.ed.ClearSelection() // the cells don't show one
	if !changed {
		return nil
	}
	m.endShake()
	if !m.Complete() {
		// A code being typed is always incomplete, so an error that showed for
		// the last one doesn't carry over to it.
		m.edited, m.shown = false, false
	}
	return m.changed()
}

// filled runs after typing or a paste. If that filled the last cell, it
// submits the code. After a cell in the middle is replaced, it doesn't,
// because others may follow.
func (m *PIN) filled(changed bool) tea.Cmd {
	cmd := m.after(changed)
	if !changed || !m.Complete() || !m.ed.AtEnd() {
		return cmd
	}
	return tea.Batch(cmd, m.submit())
}

// submit checks the code, and sends it if it's whole and valid. If it isn't
// valid, it's turned away. If it isn't whole, it stays, so that the rest can
// be typed.
func (m *PIN) submit() tea.Cmd {
	switch err := m.Check(); {
	case err == nil && m.Complete():
		return m.field.submit()
	case err == nil: // empty, and not required
		return nil
	case m.Complete():
		return m.Reject(err)
	}
	return m.shake("")
}
