// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textedit

import (
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the keys that a [Model] handles. To turn a key off, disable
// its binding or leave it empty. Up, Down, PageUp, PageDown, SelectUp,
// SelectDown and Newline work only in multiline models.
type KeyMap struct {
	Left, Right, WordLeft, WordRight     key.Binding
	LineStart, LineEnd, DocStart, DocEnd key.Binding
	Up, Down, PageUp, PageDown           key.Binding

	// The Select keys move the caret like the keys above, and extend the
	// selection as they go.
	SelectLeft, SelectRight, SelectWordLeft, SelectWordRight key.Binding
	SelectLineStart, SelectLineEnd, SelectUp, SelectDown     key.Binding
	SelectAll                                                key.Binding

	Backspace, Delete, DeleteWordBack, DeleteWordForward key.Binding
	// DeleteToLineStart and DeleteToLineEnd delete from the caret to the start
	// or the end of its line. If text is selected, they delete that instead.
	DeleteToLineStart, DeleteToLineEnd key.Binding
	Newline                            key.Binding

	// Undo and Redo go back and forward by one edit. Each uses its keys only
	// while there is an edit to undo or redo.
	//
	// Cut deletes the selected text and puts it on the clipboard (see
	// [Model.OnCut]). It uses its keys only while something is selected. There
	// is no key for copying here, because bloom copies any selection.
	Undo, Redo, Cut key.Binding
	// Paste asks for the clipboard and inserts its text when it arrives (see
	// [Model.OnPaste]). Text that the terminal pastes itself is inserted
	// without this key.
	Paste key.Binding
	// OpenChip turns the chip beside the caret, or the one selected, back into
	// the text it stands for (see [Model.OpenChip]). It uses its keys only while
	// there is such a chip that opens.
	OpenChip key.Binding
}

// DefaultKeyMap returns the keys that most terminal programs share: the
// arrows, readline's ctrl and alt keys, shift to select, and ctrl+z to undo.
//
// Help lists only the editing keys that people may need reminding of, for
// example undo and ctrl+w. They are secondary bindings (see
// [key.Binding.Secondary]), so short help leaves them out.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Left:      key.New("textedit.left", "left", "left", "ctrl+b").WithHidden(),
		Right:     key.New("textedit.right", "right", "right", "ctrl+f").WithHidden(),
		WordLeft:  key.New("textedit.word-left", "word left", "alt+left", "ctrl+left", "alt+b").WithHidden(),
		WordRight: key.New("textedit.word-right", "word right", "alt+right", "ctrl+right", "alt+f").WithHidden(),
		LineStart: key.New("textedit.line-start", "line start", "home", "ctrl+a").WithHidden(),
		LineEnd:   key.New("textedit.line-end", "line end", "end", "ctrl+e").WithHidden(),
		DocStart:  key.New("textedit.doc-start", "start", "ctrl+home").WithHidden(),
		DocEnd:    key.New("textedit.doc-end", "end", "ctrl+end").WithHidden(),
		Up:        key.New("textedit.up", "up", "up").WithHidden(),
		Down:      key.New("textedit.down", "down", "down").WithHidden(),
		PageUp:    key.New("textedit.page-up", "page up", "pgup").WithHidden(),
		PageDown:  key.New("textedit.page-down", "page down", "pgdown").WithHidden(),

		SelectLeft:      key.New("textedit.select-left", "select left", "shift+left").WithHidden(),
		SelectRight:     key.New("textedit.select-right", "select right", "shift+right").WithHidden(),
		SelectWordLeft:  key.New("textedit.select-word-left", "select word left", "ctrl+shift+left", "alt+shift+left").WithHidden(),
		SelectWordRight: key.New("textedit.select-word-right", "select word right", "ctrl+shift+right", "alt+shift+right").WithHidden(),
		SelectLineStart: key.New("textedit.select-line-start", "select to line start", "shift+home").WithHidden(),
		SelectLineEnd:   key.New("textedit.select-line-end", "select to line end", "shift+end").WithHidden(),
		SelectUp:        key.New("textedit.select-up", "select up", "shift+up").WithHidden(),
		SelectDown:      key.New("textedit.select-down", "select down", "shift+down").WithHidden(),
		SelectAll:       key.New("textedit.select-all", "select all", "alt+a").WithSecondary(),

		Backspace:         key.New("textedit.backspace", "delete back", "backspace", "ctrl+h", "shift+backspace").WithHidden(),
		Delete:            key.New("textedit.delete", "delete", "delete", "ctrl+d").WithHidden(),
		DeleteWordBack:    key.New("textedit.delete-word-back", "delete word back", "ctrl+w", "alt+backspace", "ctrl+backspace").WithSecondary(),
		DeleteWordForward: key.New("textedit.delete-word-forward", "delete word", "alt+delete", "alt+d", "ctrl+delete").WithHidden(),
		DeleteToLineStart: key.New("textedit.delete-to-line-start", "delete to line start", "ctrl+u").WithSecondary(),
		DeleteToLineEnd:   key.New("textedit.delete-to-line-end", "delete to line end", "ctrl+k").WithHidden(),
		Newline:           key.New("textedit.newline", "new line", "enter", "shift+enter").WithHidden(),

		Undo:  key.New("textedit.undo", "undo", "ctrl+z").WithSecondary(),
		Redo:  key.New("textedit.redo", "redo", "ctrl+y", "ctrl+shift+z").WithSecondary(),
		Cut:   key.New("textedit.cut", "cut", "ctrl+x").WithSecondary(),
		Paste: key.New("textedit.paste", "paste", "ctrl+v").WithSecondary(),

		OpenChip: key.New("textedit.open-chip", "open chip", "ctrl+o").WithSecondary(),
	}
}

// Registering the keys lets a [key.Map] recognize the model's IDs.
var _ = key.Register(DefaultKeyMap())

// motionKey is a binding that moves the caret. With extend, it also selects.
type motionKey struct {
	b      *key.Binding
	motion Motion
	extend bool
}

// motions returns the bindings that move the caret. Those that move between
// lines are included only for a multiline model.
func (m *Model) motions() []motionKey {
	k := &m.keys
	out := []motionKey{
		{&k.Left, Left, false},
		{&k.Right, Right, false},
		{&k.WordLeft, WordLeft, false},
		{&k.WordRight, WordRight, false},
		{&k.LineStart, LineStart, false},
		{&k.LineEnd, LineEnd, false},
		{&k.DocStart, DocStart, false},
		{&k.DocEnd, DocEnd, false},
		{&k.SelectLeft, Left, true},
		{&k.SelectRight, Right, true},
		{&k.SelectWordLeft, WordLeft, true},
		{&k.SelectWordRight, WordRight, true},
		{&k.SelectLineStart, LineStart, true},
		{&k.SelectLineEnd, LineEnd, true},
	}
	if m.multiline {
		out = append(out,
			motionKey{&k.Up, Up, false},
			motionKey{&k.Down, Down, false},
			motionKey{&k.PageUp, PageUp, false},
			motionKey{&k.PageDown, PageDown, false},
			motionKey{&k.SelectUp, Up, true},
			motionKey{&k.SelectDown, Down, true},
		)
	}
	return out
}

// Handlers returns the model's bindings, for the node of the petal that uses
// the model. The last handler is typing, which takes any text that no
// binding took. The petal should also put [key.Captures] with
// [key.CaptureText] on its node, so that a letter is typed instead of
// reaching a binding around it.
//
// after runs once a binding or typing has done something. changed says
// whether the text changed. A petal can use it to keep the caret in sight,
// and to tell its owner about the change. The command it returns is batched
// with the key's own. after can be nil.
func (m *Model) Handlers(after func(changed bool) tea.Cmd) []key.Handler {
	k := &m.keys
	done := func(before uint64, cmd tea.Cmd) tea.Cmd {
		if after == nil {
			return cmd
		}
		return tea.Batch(cmd, after(m.version != before))
	}
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd {
			before := m.version
			fn()
			return done(before, nil)
		})
	}
	hs := make([]key.Handler, 0, 32)
	for _, mv := range m.motions() {
		hs = append(hs, do(*mv.b, func() { m.Move(mv.motion, mv.extend) }))
	}
	hs = append(hs,
		do(k.SelectAll, m.SelectAll),
		do(k.Backspace, func() { m.DeleteMotion(Left) }),
		do(k.Delete, func() { m.DeleteMotion(Right) }),
		do(k.DeleteWordBack, func() { m.DeleteMotion(WordLeft) }),
		do(k.DeleteWordForward, func() { m.DeleteMotion(WordRight) }),
		do(k.DeleteToLineStart, func() { m.deleteTo(Pos{Line: m.sel.Head.Line}) }),
		do(k.DeleteToLineEnd, func() { m.deleteTo(Pos{Line: m.sel.Head.Line, Col: len(m.Line(m.sel.Head.Line))}) }),
		do(k.Undo, func() { m.Undo() }).When(m.CanUndo),
		do(k.Redo, func() { m.Redo() }).When(m.CanRedo),
		key.Do(k.Cut, func() tea.Cmd {
			before := m.version
			return done(before, m.Cut())
		}).When(func() bool { return !m.sel.Empty() && m.onCut != nil }),
		key.Do(k.Paste, m.Paste).When(func() bool { return m.onPaste != nil }),
	)
	if m.folds() || len(m.chips) > 0 { // otherwise, help leaves the key out
		hs = append(hs, do(k.OpenChip, func() { m.OpenChip() }).When(func() bool {
			_, ok := m.openable()
			return ok
		}))
	}
	if m.multiline {
		hs = append(hs, do(k.Newline, func() { m.Insert("\n") }))
	}
	return append(hs, key.Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) {
		if !key.IsText(msg) {
			return nil, false
		}
		before := m.version
		m.Insert(msg.Text)
		return done(before, nil), true
	}))
}

// Update handles text pasted by the terminal, and the clipboard's text that
// the paste key asked for. With [Model.FoldPastes], a long one becomes a chip.
// It reports whether it used msg. To tell whether the text changed, compare
// [Model.Version].
//
// Pass it every message. It ignores key presses, which reach the model
// through [Model.Handlers] on the petal's node, or through
// [Model.HandleKey].
func (m *Model) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		// This can also be the answer to the paste key (see [Model.OnPaste]).
		m.pasting = false
		m.paste(msg.Content)
		return nil, true
	case tea.ClipboardMsg:
		if !m.pasting {
			return nil, false
		}
		m.pasting = false
		m.paste(msg.Content)
		return nil, true
	}
	return nil, false
}

// HandleKey handles typing and the keys of the [KeyMap], the way [key.Run]
// does. It's for a program that routes keys itself.
func (m *Model) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	return key.Run(k, m.Handlers(nil)...)
}
