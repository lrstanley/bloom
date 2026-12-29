// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"regexp"
	"time"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// editWidth is how many cells the text of an [Editable] gets while it's edited,
// by default.
const editWidth = 20

// savingAfter is how long a save takes before an [Editable] says that it's
// saving, so that a quick one doesn't flash.
const savingAfter = 150 * time.Millisecond

// saveMsg is how the save that [Editable.SaveWith] started went. seq is the
// save it belongs to.
type saveMsg struct {
	m   *Editable
	seq int
	err error
}

// Editable is text that turns into an input in place to be edited, and then
// back. Make one with [NewEditable].
type Editable struct {
	line

	keys   key.Keys[EditableKeyMap]
	styles styled.Styles[EditableStyles]
	cue    Cue
	width  int

	// text is the value, which shows at rest. The editor holds the same text
	// then, and what's typed during an edit, which is what the field checks.
	// before is the value from before the last submit, for a save that fails.
	// start is what the editor held when the edit started, which is shorter than
	// text if that's over the limit.
	text, before, start string

	// While open is set, the text is being edited. The edit belongs to the
	// session of the focus it's in. If the focus leaves what can't be saved, the
	// edit is parked until the focus is back.
	open, parked  bool
	session       bloom.FocusSession
	back          bloom.ID // what Edit took the focus from
	cancelOnLeave bool

	save       func(value string) error
	saving     bool
	saveSeq    int
	savedUntil time.Time
	spinner    *feedback.Spinner

	hovered bool
	now     func() time.Time
}

// NewEditable returns an empty editable with the default styles and keys. It
// starts focused, and isn't being edited.
func NewEditable() *Editable {
	m := &Editable{
		field: newField("editable", textedit.New()),
		keys:  key.NewKeys(DefaultEditableKeyMap()),
		width: editWidth,
		now:   time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) EditableStyles { return EditableStylesFor(sc, m.look, m.cue) })
	m.spinner = feedback.NewSpinner("").Delay(savingAfter).
		StylesFunc(func(style.Scope) feedback.SpinnerStyles { return m.styles.Get().Spinner })
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// SetID sets the editable's ID, replacing the one [NewEditable] made. Use it to
// give the editable an ID that the program can focus with [bloom.Focus].
func (m *Editable) SetID(id bloom.ID) *Editable { m.id = id; return m }

// Editor returns the model of the text being edited. Use it to move the
// caret, to select, and to set how cutting and pasting reach the clipboard. To
// set the value, use [Editable.SetValue].
func (m *Editable) Editor() *textedit.Model { return m.ed }

// Look sets how the field is framed while the text is edited. The default is
// [Inset]. At rest there's blank space where the frame goes, so the text stays
// where it is when an edit starts. In the [Inline] look there's no frame.
func (m *Editable) Look(l Look) *Editable { m.look = l; m.styles.Reset(); return m }

// Cue sets how the text shows that it can be edited, while it isn't being
// edited. The default is [PencilOnHover].
func (m *Editable) Cue(c Cue) *Editable { m.cue = c; m.styles.Reset(); return m }

// Styles sets how the editable looks, whatever the theme. It replaces the
// styles made from [Editable.Look] and [Editable.Cue].
func (m *Editable) Styles(s EditableStyles) *Editable { m.styles.Set(s); return m }

// StylesFunc sets fn to return the editable's styles for the theme and the
// layer it's drawn on (see [bloom.Context.Theme]). They replace the styles made
// from [Editable.Look] and [Editable.Cue].
//
// fn runs each time the editable is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Editable) StylesFunc(fn func(sc style.Scope) EditableStyles) *Editable {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the editable handles.
func (m *Editable) KeyMap(km EditableKeyMap) *Editable {
	m.keys.Set(km)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// Rebind has the editable look up its keys in lk by their IDs, for example in
// the user's keymap.
func (m *Editable) Rebind(lk key.Lookup) *Editable {
	m.keys.Use(lk)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// km returns the keys in effect. If the key lookup changed them, it first
// passes the editing keys on to the editor.
func (m *Editable) km() *EditableKeyMap {
	if m.keys.Sync() {
		m.ed.KeyMap(m.keys.Get().Edit)
	}
	return m.keys.Get()
}

// Label sets the label, which goes before the text in every look.
func (m *Editable) Label(s string) *Editable { m.label = s; return m }

// Placeholder sets the text shown while the value is empty, whether or not it's
// being edited.
func (m *Editable) Placeholder(s string) *Editable { m.placeholder = s; return m }

// Prefix sets the text before the value, for example an icon or a currency
// sign.
func (m *Editable) Prefix(s string) *Editable { m.prefix = s; return m }

// Suffix sets the text after the value, for example a unit.
func (m *Editable) Suffix(s string) *Editable { m.suffix = s; return m }

// Width sets how many cells the text gets while it's edited, without the frame,
// the prefix and the suffix around it. The field grows with longer text, up to
// the room there is. The default is 20.
func (m *Editable) Width(cells int) *Editable { m.width = max(cells, 1); return m }

// Limit caps the value at n characters, counted as graphemes. What's typed or
// pasted is cut to fit. Zero, the default, means no limit.
func (m *Editable) Limit(n int) *Editable { m.ed.Limit(n); return m }

// Restrict lets in only the characters that fn allows, for example
// [unicode.IsDigit]. Other characters are dropped from what's typed or pasted.
// See [textedit.Model.Restrict].
func (m *Editable) Restrict(fn func(r rune) bool) *Editable { m.ed.Restrict(fn); return m }

// Pattern rejects any change that would leave a value re doesn't match, as
// [Text.Pattern] does. Nil allows every change.
func (m *Editable) Pattern(re *regexp.Regexp) *Editable {
	if re == nil {
		m.ed.Accept(nil)
	} else {
		m.ed.Accept(re.MatchString)
	}
	return m
}

// Validate sets fn to check a new value before it's taken. If it returns an
// error, the edit goes on and the error shows. The error is then kept up to
// date as the value changes.
//
// With [Editable.Required], a blank value fails before fn runs. fn runs with
// each change, so it should be quick. A check that takes time can be a part of
// [Editable.SaveWith].
func (m *Editable) Validate(fn func(value string) error) *Editable {
	m.validate = fn
	m.check()
	return m
}

// Required sets whether the value can't be blank. The error of a blank one is
// [ErrRequired].
func (m *Editable) Required(on bool) *Editable {
	m.required = on
	m.check()
	return m
}

// Disabled sets whether the editable is disabled. A disabled one can't be
// focused or edited. Disabling it cancels an edit.
func (m *Editable) Disabled(on bool) *Editable {
	if on {
		m.Cancel()
		m.hovered = false
	}
	m.disable(on)
	return m
}

// CancelOnLeave sets whether an edit is canceled when the focus leaves it. By
// default, the new value is taken then, as [Editable.Submit] does. If it isn't
// valid, the field stays open with the error.
func (m *Editable) CancelOnLeave(on bool) *Editable { m.cancelOnLeave = on; return m }

// SaveWith sets fn to save each new value, for example to a file or a server.
// fn runs in a command, so it can take its time, and mustn't touch the model.
//
// While it runs, a spinner shows after the value, and the value can't be
// edited. If fn returns nil, "saved" shows for a moment, and only then does
// [Editable.OnSubmit] run. If it returns an error, the old value is back, and
// the field opens again with what was typed and the error. Enter then tries
// again.
//
// A program that saves with its own messages can use [Editable.Saving] and
// [Editable.SaveDone] instead.
func (m *Editable) SaveWith(fn func(value string) error) *Editable { m.save = fn; return m }

// OnSubmit sets fn to run when the user has changed the value and it's valid,
// and saved if [Editable.SaveWith] is set. Without it, the editable sends a
// [SubmitMsg]. An edit that leaves the value as it was sends nothing.
func (m *Editable) OnSubmit(fn func(SubmitMsg) tea.Cmd) *Editable { m.onSubmit = fn; return m }

// Keys sets the program's own handlers on the editable's node, after its own.
// They get only keys that the editable doesn't use, and only while it has
// focus. Calling Keys again replaces them.
func (m *Editable) Keys(hs ...key.Handler) *Editable { m.extra = hs; return m }

// FocusFrom has the editable take its focus from f, the model's focus, as
// [Text.FocusFrom] does.
func (m *Editable) FocusFrom(f *bloom.Focus) *Editable { m.focus = f; return m }

// Value returns the value. During an edit, that's the one from before the edit.
// While a new value is being saved, that's the new one.
func (m *Editable) Value() string { return m.text }

// SetValue sets the value, and ends any edit or save of it. It doesn't send a
// [SubmitMsg]. Setting the value that it already has leaves an edit alone, so
// a program can set it from its own state at any time.
func (m *Editable) SetValue(s string) *Editable {
	if s != m.text {
		s = textedit.New().Reset(s).Value() // the editor would drop line breaks, for example
	}
	// While a new value is being saved, the program's own state may not have it
	// yet.
	if s == m.text || m.saving && s == m.before {
		return m
	}
	m.stopSaving()
	m.savedUntil = time.Time{}
	m.finish()
	m.text, m.before = s, s
	m.rest()
	return m
}

// Editing reports whether the value is being edited.
func (m *Editable) Editing() bool { return m.open }

// IsSaving reports whether a new value is being saved.
func (m *Editable) IsSaving() bool { return m.saving }

// Edit starts an edit as the user does, and focuses the editable. Use it, for
// example, for a key of a list that renames the row under its cursor. When the
// edit is submitted or canceled, the focus goes back to the node that had it, if
// one did.
//
// Edit does nothing while the editable is disabled or saving.
func (m *Editable) Edit() tea.Cmd {
	if m.disabled || m.saving {
		return nil
	}
	m.back = ""
	if m.focus != nil && !m.Focused() {
		m.back = m.focus.Current()
	}
	cmd := m.Focus()
	if !m.open {
		m.open, m.savedUntil = true, time.Time{}
		m.rest()
	}
	m.enter()
	return cmd
}

// enter ties an edit to the focus as it is now. If that's elsewhere, the edit
// is parked.
func (m *Editable) enter() {
	m.parked = !m.Focused()
	if m.focus != nil {
		m.session = m.focus.Session()
	}
}

// rest puts the value in the editor, and hides its error.
func (m *Editable) rest() {
	m.start = m.ed.Reset(m.text).Value()
	m.pos = bloom.ViewportPos{}
	m.shown, m.edited, m.errFor = false, false, nil
	m.check()
}

// finish ends an edit. If the focus is still on it, it goes back to where
// [Editable.Edit] took it from.
func (m *Editable) finish() {
	if m.open && m.back != "" && m.heldSince(m.session) {
		m.focus.Set(m.back)
	}
	m.open, m.parked, m.back = false, false, ""
	m.shown, m.edited, m.errFor = false, false, nil
}

// Submit ends an edit and takes the new value, as the [EditableKeyMap] Submit
// key does. If the value isn't valid, the edit goes on and the error shows.
func (m *Editable) Submit() tea.Cmd {
	if !m.open {
		return nil
	}
	m.errFor = nil // try to save again what couldn't be saved
	return m.submit()
}

// submit takes the new value, unless it has an error.
func (m *Editable) submit() tea.Cmd {
	v := m.ed.Value()
	if v == m.text || v == m.start {
		return m.Cancel()
	}
	if m.Check() != nil {
		return nil
	}
	m.finish()
	m.before, m.text = m.text, v
	if m.save == nil {
		return m.report()
	}
	cmd := m.Saving()
	save, msg := m.save, saveMsg{m: m, seq: m.saveSeq}
	return tea.Batch(cmd, func() tea.Msg {
		msg.err = save(v)
		return msg
	})
}

// report tells the program about a new value.
func (m *Editable) report() tea.Cmd {
	msg := SubmitMsg{ID: m.id, Value: m.text}
	if m.onSubmit != nil {
		return m.onSubmit(msg)
	}
	return func() tea.Msg { return msg }
}

// Cancel ends an edit and leaves the value as it was, as the [EditableKeyMap]
// Cancel key does.
func (m *Editable) Cancel() tea.Cmd {
	if m.open {
		m.finish()
		m.rest()
	}
	return nil
}

// Saving shows that the program is saving the value it was given with
// [Editable.OnSubmit] or a [SubmitMsg]. Follow it with [Editable.SaveDone].
// Return the command, which moves the spinner. With [Editable.SaveWith],
// neither is needed.
func (m *Editable) Saving() tea.Cmd {
	if m.open || m.disabled {
		return nil
	}
	m.saving, m.savedUntil = true, time.Time{}
	m.saveSeq++
	return m.spinner.Start()
}

// stopSaving ends a save. How it went no longer matters.
func (m *Editable) stopSaving() {
	m.saving = false
	m.saveSeq++
	m.spinner.Finish(feedback.Running)
}

// SaveDone ends what [Editable.Saving] began. If err is nil, "saved" shows for
// a moment. Otherwise the value from before the edit is back, and the field
// opens again with what was typed and the error.
func (m *Editable) SaveDone(err error) tea.Cmd {
	if !m.saving {
		return nil
	}
	m.stopSaving()
	if err == nil {
		m.before, m.savedUntil = m.text, m.now().Add(redraw.TipFor)
		return redraw.After(redraw.TipFor)
	}
	m.text = m.before
	if m.disabled {
		m.rest()
		m.setErr(err)
		return nil
	}
	m.open = true // the editor still holds what was typed
	m.enter()
	m.setErr(err)
	return nil
}

// leave handles an edit that the focus has left, or come back to.
func (m *Editable) leave() tea.Cmd {
	switch {
	case !m.open:
		return nil
	case m.parked:
		if m.Focused() {
			m.enter()
		}
		return nil
	case m.heldSince(m.session):
		return nil
	}
	m.back = "" // the focus has gone where the user wants it
	if m.cancelOnLeave {
		return m.Cancel()
	}
	cmd := m.submit()
	if m.open {
		m.enter()
	}
	return cmd
}

// Update handles a message, and reports whether it used msg. f is the frame on
// screen, which tells how the editable was drawn. Pass it every message, after
// [bloom.Root.Update] has handled it, so that it sees the focus move.
//
// It ends an edit that the focus has left, and handles the spinner and the end
// of a save. During an edit, it also handles text pasted by the terminal, and
// the clipboard's text that the paste key asked for. It ignores key presses,
// which reach the editable's node through [bloom.Root.Update] or
// [Editable.HandleKey].
func (m *Editable) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	left := m.leave()
	if msg, ok := msg.(saveMsg); ok && msg.m == m {
		if !m.saving || msg.seq != m.saveSeq {
			return left, true
		}
		cmd := m.SaveDone(msg.err)
		if msg.err == nil {
			cmd = tea.Batch(cmd, m.report())
		}
		return tea.Batch(left, cmd), true
	}
	if cmd, used := m.spinner.Update(msg); used {
		return tea.Batch(left, cmd), true
	}
	if !m.open || !m.Focused() {
		return left, false
	}
	before := m.ed.Version()
	cmd, used := m.ed.Update(msg)
	if used {
		cmd = tea.Batch(cmd, m.after(func() *bloom.Frame { return f })(m.ed.Version() != before))
	}
	return tea.Batch(left, cmd), used
}

// HandleKey handles key press k while the editable has focus, and reports
// whether it used the key. f is the frame on screen. Use it only in a program
// that routes keys itself instead of with [bloom.Root.Update]. It leaves keys
// it doesn't use to the caller.
func (m *Editable) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers(func() *bloom.Frame { return f })...)
}

// handlers returns the editable's bindings, for its node. frame returns the
// frame on screen, which is used to keep the caret in sight.
func (m *Editable) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.km()
	if !m.open {
		return append([]key.Handler{key.Do(km.Start, m.Edit)}, m.extra...)
	}
	hs := []key.Handler{
		key.Captures(key.CaptureText),
		key.Do(km.Submit, m.Submit),
		key.Do(km.Cancel, m.Cancel),
	}
	hs = append(hs, m.ed.Handlers(m.after(frame))...)
	return append(hs, m.extra...)
}

// after returns the function to run after a key or a paste does something in
// the editor. It keeps the caret in sight, and checks a new value.
func (m *Editable) after(frame func() *bloom.Frame) func(changed bool) tea.Cmd {
	return func(changed bool) tea.Cmd {
		m.scroll(frame())
		if changed {
			m.touched()
		}
		return nil
	}
}
