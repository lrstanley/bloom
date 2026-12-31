// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"regexp"
	"strings"

	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/recall"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// Text is a one-line text input. Make one with [NewText].
type Text struct {
	line

	keys   key.Keys[TextKeyMap]
	styles styled.Styles[Styles]

	suggest    func(value string) string
	suggestion string
}

// NewText returns an empty input with the default styles and keys. It starts
// focused.
func NewText() *Text {
	m := &Text{
		field: newField("input", textedit.New()),
		keys:  key.NewKeys(DefaultTextKeyMap()),
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// TextID returns the ID of the viewport inside the field that the text is
// drawn in. Use it, for example, for a [bloom.ScrollbarOf] drawn outside the
// input.
func (m *Text) TextID() bloom.ID { return m.textID() }

// SetID sets the input's ID, replacing the one [NewText] made. Use it to
// give the input an ID that the program can focus with [bloom.Focus].
func (m *Text) SetID(id bloom.ID) *Text { m.id = id; return m }

// Editor returns the model of the text being edited. Use it to move the
// caret, to select, and to set how cutting and pasting reach the clipboard.
func (m *Text) Editor() *textedit.Model { return m.ed }

// Look sets how the input's field is framed. The default is [Inset].
func (m *Text) Look(l Look) *Text { m.look = l; m.styles.Reset(); return m }

// Styles sets how the input looks, whatever the theme. It replaces the
// styles made from [Text.Look].
func (m *Text) Styles(s Styles) *Text { m.styles.Set(s); return m }

// StylesFunc sets fn to return the input's styles for the theme and the
// layer it's drawn on (see [bloom.Context.Theme]). They replace the styles
// made from [Text.Look].
//
// fn runs each time the input is drawn. If the styles are slow to make, keep
// them until what they're made from changes.
func (m *Text) StylesFunc(fn func(sc style.Scope) Styles) *Text { m.styles.Func(fn); return m }

// KeyMap sets the keys the input handles.
func (m *Text) KeyMap(km TextKeyMap) *Text {
	m.keys.Set(km)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// Rebind has the input look up its keys in lk by their IDs, for example in
// the user's keymap.
func (m *Text) Rebind(lk key.Lookup) *Text {
	m.keys.Use(lk)
	m.ed.KeyMap(m.keys.Get().Edit)
	return m
}

// km returns the keys in effect. If the key lookup changed them, it first
// passes the editing keys on to the editor.
func (m *Text) km() *TextKeyMap {
	if m.keys.Sync() {
		m.ed.KeyMap(m.keys.Get().Edit)
	}
	return m.keys.Get()
}

// Label sets the input's label. It goes on the top edge of a field with a
// top border, as in the [Boxed] look, and otherwise before the field.
func (m *Text) Label(s string) *Text { m.label = s; return m }

// Placeholder sets the text shown while the input is empty.
func (m *Text) Placeholder(s string) *Text { m.placeholder = s; return m }

// Prefix sets the text before the value in the field, for example an icon or
// a currency sign.
func (m *Text) Prefix(s string) *Text { m.prefix = s; return m }

// Suffix sets the text after the value in the field, for example a unit.
func (m *Text) Suffix(s string) *Text { m.suffix = s; return m }

// Clearable sets whether a button at the end of the field clears the value.
// The button shows only while there is a value. Clearable also turns on the
// [TextKeyMap] Clear key.
func (m *Text) Clearable(on bool) *Text { m.clearable = on; return m }

// Counter sets whether the input shows how many characters the value has,
// and the limit if [Text.Limit] sets one. It goes on the top edge of a field
// with a top border, and otherwise at the end of the field.
func (m *Text) Counter(on bool) *Text { m.counter = on; return m }

// Marks sets fn to draw parts of the text in styles of their own, for example the
// mentions in a message or what's wrong in an expression. fn returns the function
// that gives the marks of a line, as for [bloom.ViewportNode.Marks]. It makes their
// styles from sc, the theme and the layer the input is drawn on:
//
//	m.msg.Marks(func(sc style.Scope) func(int, string) []bloom.Mark {
//		return bloom.MarkMatches(mention, sc.ToneText(style.Primary))
//	})
//
// The marks are drawn on the field's fill, unless their styles have a fill of their
// own. They only change how the text looks, and not its value. A chip covers the
// marks in it, and a disabled input has none.
//
// Both functions run each time the input is drawn, so they should be quick.
func (m *Text) Marks(fn func(sc style.Scope) func(line int, text string) []bloom.Mark) *Text {
	m.marks = fn
	return m
}

// InsertChip puts c at the caret and replaces the selection, as [Area.InsertChip]
// does, for example for a mention picked from a menu.
func (m *Text) InsertChip(c textedit.Chip, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.ed.InsertChip(c) {
		return nil, false
	}
	return m.after(func() *bloom.Frame { return f })(true), true
}

// Limit caps the value at n characters, counted as graphemes. What's typed
// or pasted is cut to fit. Zero, the default, means no limit.
func (m *Text) Limit(n int) *Text { m.ed.Limit(n); return m }

// Restrict lets in only the characters that fn allows, for example
// [unicode.IsDigit]. Other characters are dropped from what's typed or
// pasted. See [textedit.Model.Restrict].
func (m *Text) Restrict(fn func(r rune) bool) *Text { m.ed.Restrict(fn); return m }

// Pattern rejects any edit that would leave a value re doesn't match. For
// example, `^\d{0,3}(\.\d{0,2})?$` is a pattern for an amount. re must also
// match every partial value on the way to a whole one. Nil allows every
// edit. See [textedit.Model.Accept].
func (m *Text) Pattern(re *regexp.Regexp) *Text {
	if re == nil {
		m.ed.Accept(nil)
	} else {
		m.ed.Accept(re.MatchString)
	}
	return m
}

// WheelStep sets how many columns one step of the mouse wheel scrolls a
// value that's wider than the field. Zero or less, the default, uses the
// Root's [bloom.WithWheelStep], which is 3 unless set.
func (m *Text) WheelStep(cols int) *Text { m.wheel = max(cols, 0); return m }

// Disabled sets whether the input is disabled. A disabled input can't be
// focused or edited.
func (m *Text) Disabled(on bool) *Text { m.disable(on); return m }

// Suggest sets fn to suggest a whole value for what's been typed. While the
// caret is at the end, the part of the suggestion past the value shows as
// ghost text. The [TextKeyMap] Accept key, or a click on the ghost text,
// accepts it. [Complete] makes an fn that suggests from a list.
//
// fn runs each time the value changes, so it should be quick. For
// suggestions that take time, for example from a server, use
// [Text.SetSuggestion].
func (m *Text) Suggest(fn func(value string) string) *Text {
	m.suggest = fn
	m.refreshSuggestion()
	return m
}

// SetSuggestion sets the suggested value. It shows as ghost text while it
// starts with the value typed so far.
func (m *Text) SetSuggestion(s string) *Text { m.suggestion = s; return m }

// Complete returns a function for [Text.Suggest]. The function suggests the
// first of options that starts with what's typed. It suggests nothing while
// the value is empty.
func Complete(options ...string) func(value string) string {
	return func(value string) string {
		if value == "" {
			return ""
		}
		for _, o := range options {
			if len(o) > len(value) && strings.HasPrefix(o, value) {
				return o
			}
		}
		return ""
	}
}

// Ghost returns the ghost text shown after the value, or "" if there is
// none.
func (m *Text) Ghost() string { return m.ghost(m.Focused()) }

// ghost returns the ghost text to show after the value, for an input that is
// or isn't focused.
func (m *Text) ghost(focused bool) string {
	if m.suggestion == "" || m.disabled || !focused || !m.ed.AtEnd() {
		return ""
	}
	v := m.Value()
	if len(m.suggestion) <= len(v) || !strings.HasPrefix(m.suggestion, v) {
		return ""
	}
	return m.suggestion[len(v):]
}

// History sets the values that the [TextKeyMap] Older and Newer keys, up and
// down, bring back. The input adds each value it submits to h. Nil, the
// default, turns the keys off.
//
// Down past the newest value brings back the text from before the first up.
// Until the value is submitted or [Text.SetValue] sets another, edits to an
// older value are kept too, for when the user comes back to it. They don't
// change h.
//
// A value brought back sends a [ChangeMsg], and can't be undone. It's cut to
// [Text.Limit], but [Text.Restrict] and [Text.Pattern] don't check it.
func (m *Text) History(h *History) *Text { m.past = recall.Of(h); return m }

// Validate sets fn to check the value as it changes. Its error first shows
// under the field when the focus leaves after an edit, or when the value is
// submitted. From then on it's kept up to date as the value changes, until
// the value is valid.
//
// With [Text.Required], a blank value fails before fn runs, so fn sees only
// values that aren't blank. fn runs with each change, so it should be quick.
// For checks that take time, use [Text.SetErr].
func (m *Text) Validate(fn func(value string) error) *Text {
	m.validate = fn
	m.check()
	return m
}

// Required sets whether the input needs a value. While a required input's
// value is blank, its error is [ErrRequired].
func (m *Text) Required(on bool) *Text {
	m.required = on
	m.check()
	return m
}

// SetErr sets the value's error and shows it. Use it for the result of a
// check that takes time. The error lasts until the value next changes, or
// until [Text.SetValue] sets a value. The value is then validated again.
func (m *Text) SetErr(err error) *Text { m.setErr(err); return m }

// OnChange sets fn to run each time the user changes the value. Without it,
// the input sends a [ChangeMsg].
func (m *Text) OnChange(fn func(ChangeMsg) tea.Cmd) *Text { m.onChange = fn; return m }

// OnSubmit sets fn to run when the [TextKeyMap] Submit key is pressed and
// the value is valid. Without it, the input sends a [SubmitMsg].
func (m *Text) OnSubmit(fn func(SubmitMsg) tea.Cmd) *Text { m.onSubmit = fn; return m }

// Keys sets the program's own handlers on the field's node, after the
// input's own. For example, a key can end the editing and move the focus on.
// Calling Keys again replaces them.
//
// The handlers get keys only while the input has focus, and only keys that
// the input doesn't use. A letter it types doesn't reach them. To bind enter
// here, disable Submit in the [TextKeyMap]. Esc reaches them except while a
// [Text.Clearable] input has a value, when the Clear key uses it.
func (m *Text) Keys(hs ...key.Handler) *Text { m.extra = hs; return m }

// Intercept sets handlers on the field's node before the input's own. They
// can take keys that the input would otherwise use, for example a letter it
// would type. Calling Intercept again replaces them.
//
// The handlers get keys only while the input has focus. Give each a
// [key.Handler.When], so the input still types the key at other times. For
// example, "?" could close a filter only while the filter is empty.
func (m *Text) Intercept(hs ...key.Handler) *Text { m.first = hs; return m }

// SetValue replaces the value, puts the caret at its end, and clears the
// undo history. It doesn't send a [ChangeMsg].
func (m *Text) SetValue(s string) *Text {
	m.ed.Reset(s)
	m.past.Reset()
	m.pos = bloom.ViewportPos{}
	m.refreshSuggestion()
	m.errFor = nil // setting a value drops SetErr's error, even if the value is the same
	m.check()
	return m
}

// FocusFrom has the input take its focus from f, the model's focus. The
// input is focused while f holds its ID. FocusFrom also makes the field's
// node focusable, so [bloom.Root] routes keys to it only while it has focus.
// With [bloom.WithFocus], a click focuses it.
//
// Without FocusFrom, the input keeps its own focus, which only [Text.Focus]
// and [Text.Blur] change. Share the model's focus as soon as anything else
// on screen can be focused.
//
// An input that keeps its own focus may be inside a node that can be
// focused. It's then drawn as focused only while that node, the nearest one
// around it, also has the focus (see [bloom.Context.Focus]).
func (m *Text) FocusFrom(f *bloom.Focus) *Text { m.focus = f; return m }

// Update handles a message while the input has focus, and reports whether it
// used msg. f is the frame on screen, which tells how the input was drawn.
// Pass it every message.
//
// It handles text pasted by the terminal, and the clipboard's text that the
// paste key asked for. It ignores key presses, which reach the input's node
// through [bloom.Root.Update] or [Text.HandleKey].
func (m *Text) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	before := m.ed.Version()
	cmd, used := m.ed.Update(msg)
	if !used {
		return nil, false
	}
	return tea.Batch(cmd, m.after(func() *bloom.Frame { return f })(m.ed.Version() != before)), true
}

// HandleKey handles key press k while the input has focus, and reports
// whether it used the key. f is the frame on screen. Use it only in a
// program that routes keys itself instead of with [bloom.Root.Update].
//
// It handles typing and the keys of the [TextKeyMap], the way [key.Run]
// does. It leaves keys it doesn't use to the caller, for example tab without
// ghost text. A binding rebound to a key sequence works only through the
// Root.
func (m *Text) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers(func() *bloom.Frame { return f })...)
}

// handlers returns the input's bindings, for its field's node. frame returns
// the frame on screen, which is used to keep the caret in sight after each
// runs.
func (m *Text) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.km()
	after := m.after(frame)
	ghost := func() bool { return m.Ghost() != "" }
	hs := []key.Handler{key.Captures(key.CaptureText)}
	hs = append(hs, m.first...)
	hs = append(hs,
		key.Do(km.Accept, func() tea.Cmd { return m.accept(frame) }).When(ghost),
		// At the end of the value, right and end also accept the ghost text, as in
		// shells. They come before the editor's bindings of the same keys, which
		// otherwise move the caret.
		key.Do(km.Edit.Right, func() tea.Cmd { return m.accept(frame) }).When(ghost),
		key.Do(km.Edit.LineEnd, func() tea.Cmd { return m.accept(frame) }).When(ghost),
		key.Do(km.Submit, m.submit),
		key.Do(km.Clear, func() tea.Cmd { return m.clear(frame) }).When(func() bool {
			return m.clearable && !m.ed.Empty()
		}),
	)
	if m.past.HasHistory() { // without one, help leaves the keys out
		hs = append(hs,
			// At the oldest value, up does nothing rather than reach the nodes
			// around the input, where it could move the focus away.
			key.Do(km.Older, func() tea.Cmd { return m.recallOlder(after) }).When(func() bool {
				return m.past.Walking() || m.past.CanGoBack(m.Value())
			}),
			key.Do(km.Newer, func() tea.Cmd { return m.recallNewer(after) }).When(m.past.Walking),
		)
	}
	hs = append(hs, m.ed.Handlers(after)...)
	return append(hs, m.extra...)
}

// after returns the function to run after a key or a paste does something.
// It keeps the caret in sight, and if the value changed, runs
// [Text.changed].
func (m *Text) after(frame func() *bloom.Frame) func(changed bool) tea.Cmd {
	return func(changed bool) tea.Cmd {
		m.scroll(frame())
		if !changed {
			return nil
		}
		return m.changed()
	}
}

// accept adds the ghost text to the value.
func (m *Text) accept(frame func() *bloom.Frame) tea.Cmd {
	ghost := m.Ghost()
	if ghost == "" || !m.ed.Insert(ghost) {
		return nil
	}
	return m.after(frame)(true)
}

// clear empties the value, as an edit that can be undone.
func (m *Text) clear(frame func() *bloom.Frame) tea.Cmd {
	if m.ed.Empty() {
		return nil
	}
	m.ed.SetValue("")
	return m.after(frame)(true)
}

// changed updates the suggestion after the user changes the value, then runs
// what follows a change of any field.
func (m *Text) changed() tea.Cmd {
	m.refreshSuggestion()
	return m.field.changed()
}

func (m *Text) refreshSuggestion() {
	if m.suggest != nil {
		m.suggestion = m.suggest(m.Value())
	}
}
