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
)

// These are masks for [Secret.Mask]. Any other text works too.
const (
	SecretDots    = "●●●●●●●●●●●●" //nolint:gosec // It's a mask, not a credential.
	SecretBullets = "••••••••••••" //nolint:gosec // It's a mask, not a credential.
	SecretLabel   = "(hidden)"
)

// secretDot stands for a typed character while the mask is a text.
const secretDot = "●"

// SecretChangeMsg reports that the user changed a [Secret]'s value. The input
// sends it when OnChange isn't set. It doesn't hold the value, so that a
// program that logs its messages doesn't log a secret. Read it with the
// input's Value method.
type SecretChangeMsg struct {
	// ID is the input's ID.
	ID bloom.ID
}

// SecretSubmitMsg reports that a [Secret]'s value was submitted and is valid.
// The input sends it when OnSubmit isn't set. Like [SecretChangeMsg], it
// doesn't hold the value.
type SecretSubmitMsg struct {
	// ID is the input's ID.
	ID bloom.ID
}

// revealFor is how long a value stays revealed by default.
const revealFor = 5 * time.Second

// countdownFrom is how long before a revealed value hides again that the
// field starts to count down to it.
const countdownFrom = 10 * time.Second

// secretNote is what a [Secret] says for a moment after something happened.
type secretNote uint8

const (
	noteNone secretNote = iota
	noteCopied
	notePasted
	noteRefused // typing in a paste-only input
)

// secretEdit is how far the user is with editing a [Secret], from the first
// key, paste or reveal after it gets the focus until the focus leaves.
type secretEdit uint8

const (
	editNone secretEdit = iota // not begun, or submitted or set since
	editOld                    // the value is still the one from before
	editSeen                   // as editOld, but the user revealed it
	editNew                    // the user changed the value
)

// Secret is a one-line input for a password, a token, or anything else that
// shouldn't be seen. Make one with [NewSecret].
type Secret struct {
	line

	keys   key.Keys[SecretKeyMap]
	styles styled.Styles[SecretStyles]

	mask                 string
	fixedMask            bool
	revealable, copyable bool
	pasteOnly            bool
	onCopy               func(value string) tea.Cmd

	rate     func(value string) Strength
	strength Strength

	// The value is revealed from openedAt to until, while the focus stays put.
	// drawn is the last time that a frame was asked for, to count down with.
	open      bool
	opening   bloom.FocusSession
	revealFor time.Duration
	openedAt  time.Time
	until     time.Time
	drawn     time.Time

	// edit holds only while the focus stays put (see [Secret.editState]).
	edit   secretEdit
	editIn bloom.FocusSession

	note        secretNote
	noteUntil   time.Time
	editedUntil time.Time // the mask shows that the value was edited until then
	now         func() time.Time
}

// NewSecret returns an empty input with the default styles and keys. It
// starts focused.
func NewSecret() *Secret {
	m := &Secret{
		field:      newField("secret", textedit.New()),
		keys:       key.NewKeys(DefaultSecretKeyMap()),
		mask:       SecretDots,
		revealable: true,
		revealFor:  revealFor,
		onCopy:     tea.SetClipboard,
		now:        time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) SecretStyles { return SecretStylesFor(sc, m.look) })
	m.ed.KeyMap(m.keys.Get().Edit)
	return m.OnChange(nil).OnSubmit(nil)
}

// TextID returns the ID of the viewport that the value is drawn in while it's
// revealed. The [bloom.CopyMsg] and [bloom.SelectionMsg] of text selected in
// it have this ID, and hold the secret.
func (m *Secret) TextID() bloom.ID { return m.textID() }

// SetID sets the input's ID, replacing the one [NewSecret] made. Use it to
// give the input an ID that the program can focus with [bloom.Focus].
func (m *Secret) SetID(id bloom.ID) *Secret { m.id = id; return m }

// Editor returns the model of the text being edited. Use it to move the
// caret, to select, and to set how cutting and pasting reach the clipboard.
func (m *Secret) Editor() *textedit.Model { return m.ed }

// Look sets how the input's field is framed. The default is [Inset].
func (m *Secret) Look(l Look) *Secret { m.look = l; m.styles.Reset(); return m }

// Styles sets how the input looks, whatever the theme. It replaces the
// styles made from [Secret.Look].
func (m *Secret) Styles(s SecretStyles) *Secret { m.styles.Set(s); return m }

// StylesFunc sets fn to return the input's styles for the theme and the
// layer it's drawn on (see [bloom.Context.Theme]). They replace the styles
// made from [Secret.Look].
//
// fn runs each time the input is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Secret) StylesFunc(fn func(sc style.Scope) SecretStyles) *Secret {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the input handles.
func (m *Secret) KeyMap(km SecretKeyMap) *Secret {
	m.keys.Set(km)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// Rebind has the input look up its keys in lk by their IDs, for example in
// the user's keymap.
func (m *Secret) Rebind(lk key.Lookup) *Secret {
	m.keys.Use(lk)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// km returns the keys in effect. If the key lookup changed them, it first
// passes the editing keys on to the editor.
func (m *Secret) km() *SecretKeyMap {
	if m.keys.Sync() {
		m.ed.KeyMap(m.keys.Get().Edit)
	}
	return m.keys.Get()
}

// Label sets the input's label. It goes on the top edge of a field with a
// top border, as in the [Boxed] look, and otherwise before the field.
func (m *Secret) Label(s string) *Secret { m.label = s; return m }

// Placeholder sets the text shown while the input is empty.
func (m *Secret) Placeholder(s string) *Secret { m.placeholder = s; return m }

// Prefix sets the text before the value in the field, for example an icon.
func (m *Secret) Prefix(s string) *Secret { m.prefix = s; return m }

// Clearable sets whether a button at the end of the field clears the value.
// The button shows only while there is a value. Clearable also turns on the
// [SecretKeyMap] Clear key.
func (m *Secret) Clearable(on bool) *Secret { m.clearable = on; return m }

// Mask sets what's shown in place of the value, for example [SecretBullets].
// It's the same for every value, so it doesn't tell how long the value is. The
// default is [SecretDots], and "" goes back to it.
//
// While the value is edited, the input shows the mask's character once for each
// one typed, or a dot if the mask is a text such as [SecretLabel]. Once the
// focus leaves, it shows the mask again. See [Secret.FixedMask].
//
// Typing or pasting replaces a value from before the input got the focus, or
// one that was submitted, unless the user reveals it first.
func (m *Secret) Mask(s string) *Secret {
	if s == "" {
		s = SecretDots
	}
	m.mask = s
	return m
}

// FixedMask sets whether the mask stays the same while the value is edited
// too, so that someone who watches the screen can't count the characters.
func (m *Secret) FixedMask(on bool) *Secret { m.fixedMask = on; return m }

// Revealable sets whether the user can reveal the value, with a button at the
// end of the field or the [SecretKeyMap] Reveal key. The default is true.
func (m *Secret) Revealable(on bool) *Secret { m.revealable = on; return m }

// RevealFor sets how long a revealed value shows before it's hidden again.
// Each edit and each move of the caret starts the time over, to within a
// second. The default is 5 seconds. With zero, the value shows until it's
// hidden, or until the focus leaves.
func (m *Secret) RevealFor(d time.Duration) *Secret { m.revealFor = max(d, 0); return m }

// Copyable sets whether the user can copy the value without revealing it,
// with a button at the end of the field or the [SecretKeyMap] Copy key.
func (m *Secret) Copyable(on bool) *Secret { m.copyable = on; return m }

// OnCopy sets what copying and cutting do with the value. The default puts it
// on the terminal's clipboard with OSC 52. A program can use its own function
// to clear the clipboard again after a while, for example.
//
// The default does its work with a message of Bubble Tea's own, which holds
// the value and passes through the program's Update.
func (m *Secret) OnCopy(fn func(value string) tea.Cmd) *Secret {
	if fn == nil {
		fn = tea.SetClipboard
	}
	m.onCopy = fn
	m.ed.OnCut(fn)
	return m
}

// PasteOnly sets whether the value can only be pasted, for a token that
// nobody should type. Typing is refused, and the field says so. A paste
// replaces the whole value, without the spaces around it, and any of the
// keys that delete clears it.
func (m *Secret) PasteOnly(on bool) *Secret { m.pasteOnly = on; return m }

// Strength shows a meter under the field with how strong fn says the value
// is. [EstimateStrength] is an fn that needs nothing else. fn runs each time
// the value changes, so it should be quick. Nil, the default, shows no meter.
//
// A meter says something about the value to anyone who sees it, so use it
// where a new password is chosen, not where one is entered.
func (m *Secret) Strength(fn func(value string) Strength) *Secret {
	m.rate = fn
	m.refreshStrength()
	return m
}

func (m *Secret) refreshStrength() {
	if m.rate != nil {
		m.strength = m.rate(m.Value())
	}
}

// Disabled sets whether the input is disabled. A disabled input can't be
// focused, edited, revealed or copied.
func (m *Secret) Disabled(on bool) *Secret {
	if on {
		m.rest()
	}
	m.disable(on)
	return m
}

// Validate sets fn to check the value as it changes, as [Text.Validate]
// does. The error shows under the field, so it shouldn't quote the value.
func (m *Secret) Validate(fn func(value string) error) *Secret {
	m.validate = fn
	m.check()
	return m
}

// Required sets whether the input needs a value. While a required input's
// value is blank, its error is [ErrRequired].
func (m *Secret) Required(on bool) *Secret {
	m.required = on
	m.check()
	return m
}

// SetErr sets the value's error and shows it, for example once a server
// turns a password away. The error lasts until the value next changes, or
// until [Secret.SetValue] sets a value. The value is then validated again.
func (m *Secret) SetErr(err error) *Secret { m.setErr(err); return m }

// OnChange sets fn to run each time the user changes the value. Without it,
// the input sends a [SecretChangeMsg]. Unlike that message, the one given to
// fn holds the value.
func (m *Secret) OnChange(fn func(ChangeMsg) tea.Cmd) *Secret {
	if fn == nil {
		fn = func(msg ChangeMsg) tea.Cmd {
			id := msg.ID
			return func() tea.Msg { return SecretChangeMsg{ID: id} }
		}
	}
	m.onChange = fn
	return m
}

// OnSubmit sets fn to run when the [SecretKeyMap] Submit key is pressed and
// the value is valid. Without it, the input sends a [SecretSubmitMsg]. Unlike
// that message, the one given to fn holds the value.
func (m *Secret) OnSubmit(fn func(SubmitMsg) tea.Cmd) *Secret {
	if fn == nil {
		fn = func(msg SubmitMsg) tea.Cmd {
			id := msg.ID
			return func() tea.Msg { return SecretSubmitMsg{ID: id} }
		}
	}
	m.onSubmit = fn
	return m
}

// Keys sets the program's own handlers on the field's node, after the
// input's own. They get only keys that the input doesn't use, and only while
// it has focus. Calling Keys again replaces them.
func (m *Secret) Keys(hs ...key.Handler) *Secret { m.extra = hs; return m }

// SetValue replaces the value and hides it. It doesn't send a
// [SecretChangeMsg]. Set it to "" once the value isn't needed any more.
func (m *Secret) SetValue(s string) *Secret {
	m.ed.Reset(s)
	m.rest()
	m.note, m.editedUntil = noteNone, time.Time{}
	m.refreshStrength()
	m.errFor = nil // setting a value drops SetErr's error, even if the value is the same
	m.check()
	return m
}

// Revealed reports whether the value is shown now.
func (m *Secret) Revealed() bool {
	return m.open && m.Focused() &&
		(m.focus == nil || m.focus.Holds(m.opening)) &&
		(m.revealFor <= 0 || m.now().Before(m.until))
}

// Reveal shows the value until the time set with [Secret.RevealFor] is up,
// the focus leaves, the value is submitted, or [Secret.Hide] is called. It
// does nothing while the input doesn't have focus. Return the command it
// gives from the program's Update, because it draws the frame that hides the
// value again.
func (m *Secret) Reveal() tea.Cmd {
	if !m.Focused() {
		return nil
	}
	m.begin()
	if m.edit == editOld {
		m.edit = editSeen
	}
	m.open, m.openedAt, m.drawn = true, m.now(), time.Time{}
	if m.focus != nil {
		m.opening = m.focus.Session()
	}
	return m.extend()
}

// editState returns how far the user is with editing the value.
func (m *Secret) editState() secretEdit {
	if !m.Focused() || m.focus != nil && !m.focus.Holds(m.editIn) {
		return editNone
	}
	return m.edit
}

// begin runs before a key, a paste or a reveal does anything. It settles a value that
// was hidden since the last one, by the time or by the focus. If this is the
// first one since the input got the focus, the value is an old one.
func (m *Secret) begin() {
	m.settle()
	if m.editState() != editNone {
		return
	}
	m.edit = editOld
	if m.focus != nil {
		m.editIn = m.focus.Session()
	}
}

// rest hides the value and ends the editing, so the mask is whole again.
func (m *Secret) rest() {
	m.Hide()
	m.edit = editNone
}

// replaces reports whether an edit replaces the whole value. Nobody can edit
// an old value that they haven't seen: a character more or less would make it
// wrong, and it would look the same.
func (m *Secret) replaces() bool {
	return !m.Revealed() && !m.ed.Empty() && m.editState() <= editOld
}

// Hide hides a revealed value.
func (m *Secret) Hide() {
	m.open = false
	m.settle()
}

// settle keeps a hidden value's caret at its end. The caret isn't drawn
// within the mask, because that would tell how long the value is, so it
// mustn't be anywhere else. settle also clears the undo history, so that
// nothing that was typed can be brought back unseen.
func (m *Secret) settle() {
	if m.Revealed() {
		return
	}
	m.open, m.pos = false, bloom.ViewportPos{}
	if !m.ed.AtEnd() || m.ed.CanUndo() || m.ed.CanRedo() {
		m.ed.Reset(m.Value())
	}
}

// extend starts the time that a value is revealed for over. It returns the
// command that draws the frames that count down to its end.
func (m *Secret) extend() tea.Cmd {
	if m.revealFor <= 0 {
		return nil
	}
	// Move the end by whole seconds. The frames asked for before then still
	// come at the right times, so ask only for those after them.
	now := m.now()
	m.until = m.openedAt.Add(now.Sub(m.openedAt).Truncate(time.Second) + m.revealFor)
	var cmds []tea.Cmd
	for at := m.until; at.After(now) && at.After(m.drawn) && m.until.Sub(at) <= countdownFrom; at = at.Add(-time.Second) {
		cmds = append(cmds, redraw.After(at.Sub(now)))
	}
	m.drawn = m.until
	return tea.Batch(cmds...)
}

// toggle reveals the value, or hides it.
func (m *Secret) toggle() tea.Cmd {
	if m.Revealed() {
		m.Hide()
		return nil
	}
	return m.Reveal()
}

// Copy copies the value without revealing it, and the field says so for a
// moment. It does nothing while the input is empty or disabled.
func (m *Secret) Copy() tea.Cmd {
	if m.disabled || m.ed.Empty() {
		return nil
	}
	return tea.Batch(m.onCopy(m.Value()), m.say(noteCopied))
}

// say shows note for a moment.
func (m *Secret) say(note secretNote) tea.Cmd {
	m.note, m.noteUntil = note, m.now().Add(redraw.TipFor)
	return redraw.After(redraw.TipFor)
}

// Blur takes the focus from the input, and hides its value.
func (m *Secret) Blur() {
	m.rest()
	m.field.Blur()
}

// FocusFrom has the input take its focus from f, the model's focus, as
// [Text.FocusFrom] does.
func (m *Secret) FocusFrom(f *bloom.Focus) *Secret { m.focus = f; return m }

// Update handles a message while the input has focus, and reports whether it
// used msg. f is the frame on screen, which tells how the input was drawn.
// Pass it every message.
//
// It handles text pasted by the terminal, and the clipboard's text that the
// paste key asked for. It ignores key presses, which reach the input's node
// through [bloom.Root.Update] or [Secret.HandleKey].
func (m *Secret) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	switch p := msg.(type) {
	case tea.PasteMsg:
		if m.pasteOnly {
			p.Content = strings.TrimSpace(p.Content)
			msg = p
		}
	case tea.ClipboardMsg:
		if m.pasteOnly {
			p.Content = strings.TrimSpace(p.Content)
			msg = p
		}
	default:
		return nil, false
	}
	m.begin()
	at := m.ed.Range()
	if m.pasteOnly || m.replaces() {
		m.ed.SelectAll()
	}
	before := m.ed.Version()
	cmd, used := m.ed.Update(msg)
	changed := m.ed.Version() != before
	if !changed {
		m.ed.SetRange(at)
	}
	if !used {
		return nil, false // the clipboard was read by something else
	}
	cmd = tea.Batch(cmd, m.after(func() *bloom.Frame { return f })(changed))
	if m.pasteOnly && changed {
		cmd = tea.Batch(cmd, m.say(notePasted))
	}
	return cmd, true
}

// HandleKey handles key press k while the input has focus, and reports
// whether it used the key. f is the frame on screen. Use it only in a program
// that routes keys itself instead of with [bloom.Root.Update]. It leaves keys
// it doesn't use to the caller.
func (m *Secret) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers(func() *bloom.Frame { return f })...)
}

// handlers returns the input's bindings, for its field's node. frame returns
// the frame on screen, which is used to keep the caret of a revealed value in
// sight after each runs.
func (m *Secret) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.km()
	after := m.after(frame)
	filled := func() bool { return !m.ed.Empty() }
	hs := []key.Handler{
		key.Captures(key.CaptureText),
		key.Func(func(tea.KeyPressMsg) (tea.Cmd, bool) { m.begin(); return nil, false }),
		key.Do(km.Submit, m.submit),
		key.Do(km.Clear, func() tea.Cmd { return m.clear(frame) }).When(func() bool { return m.clearable && filled() }),
	}
	if m.revealable {
		hs = append(hs, key.Do(km.Reveal, m.toggle))
	}
	if m.copyable {
		hs = append(hs, key.Do(km.Copy, m.Copy).When(filled))
	}
	hs = append(hs, key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) {
		switch {
		case !key.IsText(msg):
		case m.pasteOnly:
			return m.say(noteRefused), true
		case m.replaces():
			m.ed.SelectAll() // for the editor, which handles the key next
		}
		return nil, false
	}))
	for _, h := range m.ed.Handlers(after) {
		b, ok := h.Binding()
		if !ok { // typing
			hs = append(hs, h)
			continue
		}
		when := h.Active
		switch b.ID {
		case km.Edit.SelectAll.ID:
			// Help shows this one, so say when it works. The others that need a
			// revealed value aren't shown.
			when = m.Revealed
		case km.Edit.Cut.ID:
			if m.pasteOnly {
				continue // it would leave a part of the value
			}
		}
		// Help and other things that run a binding by its ID skip the Func
		// that calls begin, so call it here too.
		hs = append(hs, key.Do(b, func() tea.Cmd {
			m.begin()
			if m.clears(b.ID) {
				return m.clear(frame)
			}
			cmd, _ := h.Run()
			return cmd
		}).When(when))
	}
	return append(hs, m.extra...)
}

// clears reports whether the editor's binding with ID id clears the whole
// value now, rather than a part of it.
func (m *Secret) clears(id string) bool {
	switch k := &m.keys.Get().Edit; id {
	case k.Backspace.ID:
		return m.pasteOnly || m.replaces()
	case k.DeleteWordBack.ID:
		// Nobody can see where a word of a hidden value starts.
		return m.pasteOnly || !m.Revealed()
	case k.Delete.ID, k.DeleteWordForward.ID, k.DeleteToLineStart.ID, k.DeleteToLineEnd.ID:
		return m.pasteOnly
	}
	return false
}

// after returns the function to run after a key or a paste does something. It
// keeps the caret of a revealed value in sight, and starts its time over. It
// puts the caret of a hidden one back at the end.
func (m *Secret) after(frame func() *bloom.Frame) func(changed bool) tea.Cmd {
	return func(changed bool) tea.Cmd {
		var cmd tea.Cmd
		if m.Revealed() {
			m.scroll(frame())
			cmd = m.extend()
		} else {
			m.settle()
			if d := m.styles.Get().Edited.Duration; changed && d > 0 {
				m.editedUntil = m.now().Add(d)
				cmd = redraw.After(d)
			}
		}
		if !changed {
			return cmd
		}
		m.note = noteNone
		if m.editState() != editNone {
			m.edit = editNew
		}
		m.refreshStrength()
		return tea.Batch(cmd, m.changed())
	}
}

// clear empties the value.
func (m *Secret) clear(frame func() *bloom.Frame) tea.Cmd {
	if m.ed.Empty() {
		return nil
	}
	m.ed.SetValue("")
	return m.after(frame)(true)
}

// submit checks the value. If it's valid, submit hides it and sends it.
func (m *Secret) submit() tea.Cmd {
	if m.Check() == nil {
		m.rest()
	}
	return m.field.submit()
}
