// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// bigStep is how far the BigUp and BigDown keys step a segment.
const bigStep = 10

// Masked is an input that's typed through a template, such as a date or an
// IP address. Make one with [NewMasked].
type Masked struct {
	line

	keys   key.Keys[MaskedKeyMap]
	styles styled.Styles[Styles]
	mask   Mask

	values []string // the text typed in each segment
	spans  []span   // where each segment is in the editor's text
	at     int      // the segment that keys go to
	bad    int      // the segment that the error is about, or -1

	// typing is set while the segment is being typed in, so that a character
	// goes after those before it. Otherwise, it replaces the segment's text.
	typing bool
	// swallow is how many separators to ignore. After a segment fills up and
	// the caret moves on by itself, the separator may still be typed.
	swallow int
	// tail is the rest of a choice that was picked from its start, which may
	// still be typed. It's ignored too.
	tail string
	// moved is set after the caret moves on by itself, until the literal text
	// it skipped is typed. Backspace then goes back.
	moved bool
	// stepping is set while the segment is being stepped, so that the steps
	// are undone together.
	stepping bool

	stepper    bool // the field has buttons that step the segment
	undo, redo []maskStep
	onPaste    func() tea.Cmd
	pasting    bool // the paste key asked for the clipboard, which hasn't arrived yet
}

// span is where a segment is in the text drawn, in bytes: what's typed in it
// from start to typed, and then empty slots to end.
type span struct{ start, typed, end int }

// maskStep is what undo and redo restore.
type maskStep struct {
	values []string
	at     int
}

// maskUndoLimit is how many edits can be undone.
const maskUndoLimit = 200

// NewMasked returns an empty input for values with the shape of mask, with
// the default styles and keys. It starts focused. It panics if mask has no
// segments.
func NewMasked(mask Mask) *Masked {
	m := &Masked{
		field:   newField("masked", textedit.New()),
		keys:    key.NewKeys(DefaultMaskedKeyMap()),
		bad:     -1,
		onPaste: func() tea.Cmd { return tea.ReadClipboard },
	}
	m.value, m.flaw, m.field.urgent = m.whole, m.findFlaw, m.urgent
	m.errKey = func() string { return strings.Join(m.Segments(), "\n") } // the value is "" for every incomplete one
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	m.ed.Buffer().SetWordChars("") // a double click selects part of a date, not all of it
	return m.SetMask(mask)
}

// SetMask changes the template that the input is typed through, for example
// to add the seconds of a time. The input is emptied, so set its value again
// after it. It panics if mask has no segments.
func (m *Masked) SetMask(mask Mask) *Masked {
	m.mask = mask.ready()
	m.values = make([]string, len(m.mask.Segments))
	m.spans = make([]span, len(m.mask.Segments))
	return m.SetValue("")
}

// SetID sets the input's ID, replacing the one [NewMasked] made. Use it to
// give the input an ID that the program can focus with [bloom.Focus].
func (m *Masked) SetID(id bloom.ID) *Masked { m.id = id; return m }

// TextID returns the ID of the viewport inside the field that the value is
// drawn in.
func (m *Masked) TextID() bloom.ID { return m.textID() }

// Look sets how the input's field is framed. The default is [Inset].
func (m *Masked) Look(l Look) *Masked { m.look = l; m.styles.Reset(); return m }

// Styles sets how the input looks, whatever the theme. It replaces the
// styles made from [Masked.Look].
func (m *Masked) Styles(s Styles) *Masked { m.styles.Set(s); return m }

// StylesFunc sets fn to return the input's styles for the theme and the
// layer it's drawn on. See [Text.StylesFunc].
func (m *Masked) StylesFunc(fn func(sc style.Scope) Styles) *Masked { m.styles.Func(fn); return m }

// KeyMap sets the keys the input handles.
func (m *Masked) KeyMap(km MaskedKeyMap) *Masked { m.keys.Set(km); return m }

// Rebind has the input look up its keys in lk by their IDs, for example in
// the user's keymap.
func (m *Masked) Rebind(lk key.Lookup) *Masked { m.keys.Use(lk); return m }

func (m *Masked) km() *MaskedKeyMap {
	m.keys.Sync()
	return m.keys.Get()
}

// Label sets the input's label. It goes on the top edge of a field with a
// top border, as in the [Boxed] look, and otherwise before the field.
func (m *Masked) Label(s string) *Masked { m.label = s; return m }

// Prefix sets the text before the value in the field, for example an icon.
// It isn't part of the value, unlike the Prefix of a [Mask].
func (m *Masked) Prefix(s string) *Masked { m.prefix = s; return m }

// Suffix sets the text after the value in the field, for example what the
// value amounts to.
func (m *Masked) Suffix(s string) *Masked { m.suffix = s; return m }

// OnSuffix sets fn to run when [Masked.Suffix] is clicked, for example to open
// a calendar or a color picker. Without it, or with nil, a click there does
// nothing but focus the input.
func (m *Masked) OnSuffix(fn func() tea.Cmd) *Masked { m.onSuffix = fn; return m }

// Stepper sets whether buttons at the end of the field step the segment that
// keys go to, as the Up and Down keys do.
func (m *Masked) Stepper(show bool) *Masked { m.stepper = show; return m }

// Clearable sets whether a button at the end of the field empties it. The
// button shows only while a segment is filled in. Clearable also turns on
// the [MaskedKeyMap] Clear key.
func (m *Masked) Clearable(on bool) *Masked { m.clearable = on; return m }

// Disabled sets whether the input is disabled. A disabled input can't be
// focused or edited.
func (m *Masked) Disabled(on bool) *Masked { m.disable(on); return m }

// Validate sets fn to check the value as it changes, after the ranges of the
// segments. fn sees only whole values, never an empty or incomplete one. Its
// error shows when that of a [Text] does (see [Text.Validate]). The error of
// a segment out of its range shows earlier, once the segment is typed in full.
func (m *Masked) Validate(fn func(value string) error) *Masked {
	m.validate = nil
	if fn != nil {
		m.validate = func(v string) error {
			if v == "" {
				return nil
			}
			return fn(v)
		}
	}
	m.check()
	return m
}

// Required sets whether the input needs a value. While a required input is
// empty, its error is [ErrRequired].
func (m *Masked) Required(on bool) *Masked {
	m.required = on
	m.check()
	return m
}

// SetErr sets the value's error and shows it. See [Text.SetErr].
func (m *Masked) SetErr(err error) *Masked { m.setErr(err); return m }

// OnChange sets fn to run each time the user changes a segment. The message
// has the whole value, or "" until there is one. Without OnChange, the input
// sends a [ChangeMsg].
func (m *Masked) OnChange(fn func(ChangeMsg) tea.Cmd) *Masked { m.onChange = fn; return m }

// OnSubmit sets fn to run when the [MaskedKeyMap] Submit key is pressed and
// the value is valid. Without it, the input sends a [SubmitMsg].
func (m *Masked) OnSubmit(fn func(SubmitMsg) tea.Cmd) *Masked { m.onSubmit = fn; return m }

// OnPaste sets how the paste key fetches the clipboard, as
// [textedit.Model.OnPaste] does. Nil turns the paste key off.
func (m *Masked) OnPaste(fn func() tea.Cmd) *Masked { m.onPaste = fn; return m }

// Keys sets the program's own handlers on the field's node, after the
// input's own. See [Text.Keys].
func (m *Masked) Keys(hs ...key.Handler) *Masked { m.extra = hs; return m }

// Intercept sets handlers on the field's node before the input's own. See
// [Text.Intercept].
func (m *Masked) Intercept(hs ...key.Handler) *Masked { m.first = hs; return m }

// FocusFrom has the input take its focus from f, the model's focus. See
// [Text.FocusFrom].
func (m *Masked) FocusFrom(f *bloom.Focus) *Masked { m.focus = f; return m }

// Value returns the whole value, with its literal text. It's "" until every
// segment without a Default is filled in, so a value always has the shape of
// the mask. Its numbers may still be out of range (see [Masked.Err]).
func (m *Masked) Value() string { return m.whole() }

// Segments returns the text of each segment, without the literal text. The
// text of an empty segment is "", even if it has a Default.
func (m *Masked) Segments() []string { return m.mask.tidied(m.values) }

// Active returns the index of the segment that keys go to.
func (m *Masked) Active() int { return m.at }

// SetActive moves to segment i. The next character typed replaces its text.
// Call it once the input has focus, as an input without it goes back to the
// first segment.
func (m *Masked) SetActive(i int) *Masked { m.move(i); return m }

// SetValue replaces the value, moves to the first segment, and clears the
// undo history. It doesn't send a [ChangeMsg].
//
// s doesn't need the literal text of the mask. Any space or punctuation can
// separate the segments, or nothing if each is full. "2026/11/28" and
// "20261128" are both read as 2026-11-28. If s ends early, the rest stays
// empty. If s doesn't fit the mask, the input is emptied.
func (m *Masked) SetValue(s string) *Masked {
	s = plainLine(s)
	values, ok := m.mask.parse(s)
	if !ok {
		values = make([]string, len(m.values))
		if _, ok = m.mask.fill(values, 0, s); ok {
			values = m.mask.tidied(values)
		} else {
			clear(values)
		}
	}
	m.values, m.at = values, 0
	m.rest()
	m.undo, m.redo = nil, nil
	m.pos = bloom.ViewportPos{}
	m.sync()
	m.errFor = nil // setting a value drops SetErr's error, even if the value is the same
	m.check()
	return m
}

// whole returns the value, or "" if it's empty or incomplete.
func (m *Masked) whole() string {
	values := m.mask.tidied(m.values)
	if blank(values) || !m.mask.complete(values) {
		return ""
	}
	return m.mask.format(values)
}

// blank reports whether no segment is filled in.
func blank(values []string) bool {
	return !slices.ContainsFunc(values, func(v string) bool { return v != "" })
}

// findFlaw returns the error of the first segment out of its range, or
// [ErrIncomplete].
func (m *Masked) findFlaw() error {
	m.bad = -1
	values := m.mask.tidied(m.values)
	for i := range values {
		if err := m.rangeErr(i, values); err != nil {
			m.bad = i
			return err
		}
	}
	if !blank(values) && !m.mask.complete(values) {
		return ErrIncomplete
	}
	return nil
}

// rangeErr returns the error of segment i if it's filled in with a number out
// of its range.
func (m *Masked) rangeErr(i int, values []string) error {
	s := &m.mask.Segments[i]
	if !s.ranged() || len(s.Choices) > 0 || len(values[i]) < s.MinWidth {
		return nil
	}
	low, high := s.bounds(values)
	if n := s.number(values[i]); n >= low && n <= high {
		return nil
	}
	msg := "must be " + s.format(low) + "–" + s.format(high)
	if s.Name != "" {
		msg = s.Name + " " + msg
	}
	return errors.New(msg)
}

// urgent reports whether the error is that of a segment out of range that's
// been typed in full. It shows during the edit.
func (m *Masked) urgent() bool { return m.errFor == nil && m.bad >= 0 && !m.partial(m.bad) }

// partial reports whether segment i is still being typed.
func (m *Masked) partial(i int) bool {
	return i == m.at && m.typing && !m.mask.Segments[i].full(m.values[i], m.values)
}

// Blur takes the focus from the input.
func (m *Masked) Blur() {
	m.move(0)
	m.field.Blur()
}

// Update handles a message, and reports whether it used msg. f is the frame
// on screen, which tells how the input was drawn. Pass it every message.
//
// It handles text pasted by the terminal, and the clipboard's text that the
// paste key asked for, while the input has focus. It also notices when the
// focus has left. It ignores key presses, which reach the input's node
// through [bloom.Root.Update] or [Masked.HandleKey].
func (m *Masked) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		if m.typing || m.stepping || m.at != 0 {
			m.move(0) // where the next focus starts
		}
		return nil, false
	}
	var text string
	switch msg := msg.(type) {
	case tea.PasteMsg:
		text = msg.Content
	case tea.ClipboardMsg:
		if !m.pasting {
			return nil, false
		}
		text = msg.Content
	default:
		return nil, false
	}
	m.pasting = false
	return m.after(func() *bloom.Frame { return f }, m.paste(text)), true
}

// HandleKey handles key press k while the input has focus, and reports
// whether it used the key. f is the frame on screen. Use it only in a
// program that routes keys itself. See [Text.HandleKey].
func (m *Masked) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers(func() *bloom.Frame { return f })...)
}

// handlers returns the input's bindings, for its field's node. frame returns
// the frame on screen, which is used to keep the caret in sight.
func (m *Masked) handlers(frame func() *bloom.Frame) []key.Handler {
	km := m.km()
	do := func(b key.Binding, fn func() (changed bool)) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.after(frame, fn()) })
	}
	move := func(b key.Binding, to func() int) key.Handler {
		return do(b, func() bool { m.move(to()); return false })
	}
	step := func(b key.Binding, by int) key.Handler {
		return do(b, func() bool { return m.step(by) }).When(m.steps)
	}
	prev := func() int { return m.at - 1 }
	first := func() int { return 0 }
	end := func() int { return len(m.values) - 1 }
	next := func() bool {
		if m.at < len(m.values)-1 {
			m.move(m.at + 1)
		}
		return false
	}

	hs := []key.Handler{key.Captures(key.CaptureText)}
	hs = append(hs, m.first...)
	hs = append(hs,
		step(km.Up, 1), step(km.Down, -1),
		step(km.BigUp, bigStep), step(km.BigDown, -bigStep),
		key.Do(km.Submit, func() tea.Cmd { m.move(m.at); return m.submit() }),
		do(km.Clear, func() bool { return m.erase(0, len(m.values)) }).When(func() bool {
			return m.clearable && !blank(m.values)
		}),
		move(km.Edit.Left, prev), move(km.Edit.WordLeft, prev),
		do(km.Edit.Right, next), do(km.Edit.WordRight, next),
		move(km.Edit.LineStart, first), move(km.Edit.DocStart, first),
		move(km.Edit.LineEnd, end), move(km.Edit.DocEnd, end),
		do(km.Edit.SelectAll, func() bool { m.move(m.at); m.ed.SelectAll(); return false }),
		do(km.Edit.Backspace, m.backspace),
		do(km.Edit.Delete, m.deleteSegment),
		do(km.Edit.DeleteWordForward, m.deleteSegment),
		do(km.Edit.DeleteWordBack, func() bool {
			if m.values[m.at] == "" && m.at > 0 {
				return m.remove(m.at-1, m.at)
			}
			return m.deleteSegment()
		}),
		do(km.Edit.DeleteToLineStart, func() bool { return m.remove(0, m.at+1) }),
		do(km.Edit.DeleteToLineEnd, func() bool { return m.remove(m.at, len(m.values)) }),
		do(km.Edit.Undo, func() bool { return m.restore(&m.undo, &m.redo) }).When(func() bool { return len(m.undo) > 0 }),
		do(km.Edit.Redo, func() bool { return m.restore(&m.redo, &m.undo) }).When(func() bool { return len(m.redo) > 0 }),
		key.Do(km.Edit.Paste, func() tea.Cmd {
			m.pasting = true
			return m.onPaste()
		}).When(func() bool { return m.onPaste != nil }),
		key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) {
			if !key.IsText(msg) {
				return nil, false
			}
			changed := false
			for _, r := range msg.Text {
				changed = m.put(r) || changed
			}
			return m.after(frame, changed), true
		}),
	)
	return append(hs, m.extra...)
}

// after runs once a key, a paste or the wheel does something. It keeps the
// caret in sight, and tells the program about a change.
func (m *Masked) after(frame func() *bloom.Frame, changed bool) tea.Cmd {
	m.scroll(frame())
	if !changed {
		return nil
	}
	return m.changed()
}

// put types r, and reports whether that changed a segment. A character that
// the segment holds goes in it. The caret moves on once the segment is full,
// or when a separator is typed after it.
func (m *Masked) put(r rune) (changed bool) {
	if m.tail != "" {
		t, size := utf8.DecodeRuneInString(m.tail)
		m.tail = m.tail[size:]
		if unicode.ToLower(t) == unicode.ToLower(r) {
			return false
		}
		m.tail = ""
	}
	if from, to, sel := m.selected(); sel {
		// It replaces the segments selected, if it goes in the first of them.
		if _, ok := m.mask.Segments[from].take("", r); !ok {
			return false
		}
		m.erase(from, to)
	}
	s := &m.mask.Segments[m.at]
	typing, text := m.typing, ""
	if typing {
		text = m.values[m.at]
	}
	next, ok := s.take(text, r)
	if !ok && len(s.Choices) > 0 && s.whole(text) {
		// Nothing goes after a choice, so start another.
		typing = false
		next, ok = s.take("", r)
	}
	if !ok {
		return m.separate(r)
	}
	if text != "" && len(s.Choices) == 0 && s.full(text, m.values) {
		return false
	}
	if !typing {
		m.save()
	}
	m.rest()
	m.typing = true
	m.values[m.at] = next
	m.settle()
	return true
}

// settle tidies the segment being typed once it's full, and moves on to the
// next.
func (m *Masked) settle() {
	s := &m.mask.Segments[m.at]
	if typed := m.values[m.at]; s.full(typed, m.values) {
		m.values[m.at] = s.tidy(typed)
		tail := ""
		if len(s.Choices) > 0 {
			tail = string([]rune(m.values[m.at])[utf8.RuneCountInString(typed):])
		}
		if m.at < len(m.values)-1 {
			m.move(m.at + 1)
			m.swallow = utf8.RuneCountInString(s.After)
			m.moved = true
		}
		m.tail = tail
	}
	m.sync()
}

// separate moves to the next segment if r ends this one, and reports whether
// it changed that one. It does if r is also the start of one of its choices,
// as the "p" of "9:30p" is.
func (m *Masked) separate(r rune) (changed bool) {
	s := &m.mask.Segments[m.at]
	if m.swallow > 0 && m.mask.Segments[m.at-1].follows(r) {
		m.swallow--
		m.moved = m.swallow > 0
		return false
	}
	if m.at == len(m.values)-1 {
		return false
	}
	begins := m.values[m.at] != "" && m.mask.begins(m.at+1, r)
	if !begins && !s.follows(r) {
		return false
	}
	if m.values[m.at] != "" || s.Default != "" {
		m.move(m.at + 1)
	}
	return begins && m.put(r)
}

// backspace deletes the character before the caret, skipping literal text.
// Right after moving to a segment that's filled in, it empties the segment,
// as typing would replace it. A choice is deleted whole.
func (m *Masked) backspace() bool {
	if from, to, ok := m.selected(); ok {
		return m.erase(from, to)
	}
	moved := m.moved
	if !moved && !m.typing && m.values[m.at] != "" {
		return m.deleteSegment()
	}
	if moved || m.values[m.at] == "" {
		if m.at == 0 {
			return false
		}
		m.move(m.at - 1)
		if m.values[m.at] == "" {
			return false
		}
		m.save()
	}
	m.rest()
	m.typing = true
	v := m.values[m.at]
	if s := &m.mask.Segments[m.at]; len(s.Choices) > 0 && s.whole(v) {
		v = "" // without its last character, it would only be completed again
	}
	_, size := utf8.DecodeLastRuneInString(v)
	m.values[m.at] = v[:len(v)-size]
	m.sync()
	return true
}

// deleteSegment empties the segment, or those selected.
func (m *Masked) deleteSegment() bool { return m.remove(m.at, m.at+1) }

// remove empties the segments selected, or else those in [from, to).
func (m *Masked) remove(from, to int) bool {
	if a, b, ok := m.selected(); ok {
		from, to = a, b
	}
	return m.erase(from, to)
}

// erase empties the segments in [from, to), and moves to the first of them.
func (m *Masked) erase(from, to int) bool {
	filled := !blank(m.values[from:to])
	if filled {
		m.save()
		clear(m.values[from:to])
	}
	m.at = from
	m.rest()
	m.typing = filled
	m.sync()
	return filled
}

// selected returns the segments that the mouse, or the key that selects
// everything, has selected any of. ok is false if there are none.
func (m *Masked) selected() (from, to int, ok bool) {
	a, b, ok := m.ed.Selection()
	if !ok {
		return 0, 0, false
	}
	from = -1
	for i, s := range m.spans {
		if s.start < b.Col && s.end > a.Col {
			if from < 0 {
				from = i
			}
			to = i + 1
		}
	}
	return from, to, from >= 0
}

// steps reports whether the segment can be stepped.
func (m *Masked) steps() bool { return m.mask.Segments[m.at].ranged() }

// step adds by to the segment's number, or to the index of its choice, and
// reports whether that changed it. A step past the end of the range goes to
// the end. From there, it goes on from the other end if the segment wraps.
func (m *Masked) step(by int) bool {
	s := &m.mask.Segments[m.at]
	values := m.mask.tidied(m.values)
	low, high := s.bounds(values)
	n := min(max(s.Start, low), high)
	if text := values[m.at]; text != "" {
		was := s.number(text)
		n = min(max(was+by, low), high)
		if s.Wrap && n == was {
			n = low
			if by < 0 {
				n = high
			}
		}
	}
	text := s.format(n)
	if text == values[m.at] {
		return false
	}
	if !m.stepping {
		m.save()
	}
	m.rest()
	m.stepping = true
	m.values[m.at] = text
	m.sync()
	return true
}

// paste puts in s, and reports whether that changed anything. If s is a
// whole value, it replaces the value. Otherwise it's put in from the current
// segment on. If it doesn't fit, nothing changes.
func (m *Masked) paste(s string) bool {
	s = plainLine(s)
	values, ok := m.mask.parse(s)
	at := len(m.values) - 1
	if !ok {
		from := m.at
		values = slices.Clone(m.values)
		if a, b, sel := m.selected(); sel {
			clear(values[a:b])
			from = a
		}
		if at, ok = m.mask.fill(values, from, s); !ok {
			return false
		}
		// Tidy all but the last segment, which can still be typed in.
		text := values[at]
		values = m.mask.tidied(values)
		values[at] = text
	}
	if slices.Equal(values, m.values) {
		return false
	}
	m.save()
	m.values, m.at = values, at
	m.rest()
	m.typing = true
	m.settle()
	return true
}

// plainLine returns s as one line, without escape sequences or control
// characters.
func plainLine(s string) string { return strings.TrimSpace(textedit.New().Reset(s).Value()) }

// move tidies the segment and goes to segment i, to replace its text.
func (m *Masked) move(i int) {
	m.values[m.at] = m.mask.Segments[m.at].tidy(m.values[m.at])
	m.at = min(max(i, 0), len(m.values)-1)
	m.rest()
	m.sync()
}

// rest ends what the last key began: typing, stepping, or ignoring what
// follows a segment that filled up.
func (m *Masked) rest() {
	m.typing, m.stepping, m.moved = false, false, false
	m.swallow, m.tail = 0, ""
}

// save adds the values to the undo history, before a change.
func (m *Masked) save() {
	m.undo = append(m.undo, m.snapshot())
	if n := len(m.undo) - maskUndoLimit; n > 0 {
		m.undo = slices.Delete(m.undo, 0, n)
	}
	m.redo = nil
}

func (m *Masked) snapshot() maskStep { return maskStep{values: slices.Clone(m.values), at: m.at} }

// restore goes to the last of from, and adds the current values to to.
func (m *Masked) restore(from, to *[]maskStep) bool {
	n := len(*from)
	*to = append(*to, m.snapshot())
	s := (*from)[n-1]
	*from = (*from)[:n-1]
	m.values, m.at = s.values, s.at
	m.rest()
	m.sync()
	return true
}

// sync writes the segments, their empty slots and the literal text to the
// editor, which a viewport draws. It puts the caret after what's typed, or at
// the start of a segment that typing would replace.
func (m *Masked) sync() {
	var b strings.Builder
	b.WriteString(m.mask.Prefix)
	for i, v := range m.values {
		s, sp := &m.mask.Segments[i], &m.spans[i]
		sp.start = b.Len()
		b.WriteString(v)
		sp.typed = b.Len()
		switch {
		case v == "":
			b.WriteString(s.Placeholder)
		case len(s.Choices) > 0:
			// Show the choice that leaving the segment puts in.
			b.WriteString(string([]rune(s.tidy(v))[utf8.RuneCountInString(v):]))
		default:
			b.WriteString(slots(s.Placeholder, utf8.RuneCountInString(v), s.MinWidth))
		}
		sp.end = b.Len()
		b.WriteString(s.After)
	}
	if s := b.String(); s != m.ed.Value() {
		m.ed.Reset(s)
	}
	caret := m.spans[m.at].start
	if m.typing {
		caret = m.spans[m.at].typed
	}
	m.ed.SetCursor(textedit.Pos{Col: caret}, false)
}

// slots returns the characters of a placeholder for the slots from from up to
// to. Past the end of the placeholder, a slot is a "_".
func slots(placeholder string, from, to int) string {
	rs := []rune(placeholder)
	var b strings.Builder
	for i := from; i < to; i++ {
		if i < len(rs) {
			b.WriteRune(rs[i])
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// point moves to the segment that the mouse put the caret in.
func (m *Masked) point(sel bloom.Range) {
	at := len(m.spans) - 1
	for i, s := range m.spans {
		if sel.Head.Col <= s.end {
			at = i
			break
		}
	}
	if sel.Empty() {
		m.move(at)
		return
	}
	// While text is being selected, change nothing that would move it.
	m.at = at
	m.rest()
}
