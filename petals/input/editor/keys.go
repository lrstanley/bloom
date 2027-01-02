// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/input/editor/internal/columns"
	tea "charm.land/bubbletea/v2"
)

// Keys decides what the keys of an [Editor] do. There are [Modeless] keys, as in most
// editors, and those of vim in [bloomfx.dev/petals/input/editor/vim]. A program can
// also make its own out of the editor's methods.
type Keys interface {
	// Handlers returns the bindings of the editor's node. Text that's typed also
	// reaches them, as a [key.Func]. The editor keeps the caret in sight after each,
	// and tells the program if the text changed.
	Handlers(e *Editor) []key.Handler
	// Moved is run after something else than the keys moved the caret or selected text,
	// and when the editor starts to use these keys.
	Moved(e *Editor, by Mover)
	// State returns what to show of the keys' state.
	State() State
	// Rebind looks up the keys in lk by their IDs.
	Rebind(lk key.Lookup)
}

// Mover is what moved the caret, for [Keys.Moved].
type Mover uint8

const (
	// ByProgram is for a call of the editor's methods, or a new text.
	ByProgram Mover = iota
	ByMouse
	// ByFind is for a match of the find bar, which is selected then.
	ByFind
	// ByPaste is for text that was pasted before the caret.
	ByPaste
	// ByScroll is for the text being scrolled, which the caret stays in sight of.
	ByScroll
)

// State is what an editor shows of the state of its [Keys].
type State struct {
	// Mode is the name of the mode, or empty without modes.
	Mode string
	// Pending are the keys pressed so far, of a command that needs more.
	Pending string
	// Cursor is the caret's shape.
	Cursor tea.CursorShape
}

// KeyMap holds the [Modeless] keys.
type KeyMap struct {
	// These move the caret. Home goes to the first text of the line, and from there to
	// its start. Bracket goes to the bracket that matches the one beside the caret.
	Left, Right, Up, Down, WordLeft, WordRight, Home, End key.Binding
	PageUp, PageDown, Top, Bottom, Bracket, GoToLine      key.Binding
	// The Select keys do the same, and select what's between.
	SelectLeft, SelectRight, SelectUp, SelectDown, SelectWordLeft, SelectWordRight key.Binding
	SelectHome, SelectEnd, SelectPageUp, SelectPageDown, SelectTop, SelectBottom   key.Binding
	// SelectLine selects the caret's line, and then the ones after. Clear ends the
	// selection and the search.
	SelectAll, SelectLine, SelectWord, Clear key.Binding

	Newline, LineBelow, LineAbove, Backspace, Delete, DeleteWordLeft, DeleteWordRight key.Binding
	DeleteLine, DeleteToLineEnd, Join                                                 key.Binding
	// These are for all of the lines that are selected.
	Indent, Dedent, Comment, MoveUp, MoveDown, CopyUp, CopyDown key.Binding

	Undo, Redo key.Binding
	// Copy and Cut take the caret's line if nothing is selected. Copy only has its keys
	// while something is, so that ctrl+c can quit otherwise.
	Copy, Cut, Paste key.Binding

	Find, Replace, NextMatch, PrevMatch, NextProblem, PrevProblem key.Binding
	// These ask the [Assist].
	Complete, Hover, Signatures, Definition, Format key.Binding
	Wrap, Whitespace                                key.Binding
	// Fold folds the block at the caret, or opens it. These need [Editor.Folding].
	Fold, FoldAll, UnfoldAll key.Binding
}

// DefaultKeyMap returns the keys that most editors share.
func DefaultKeyMap() KeyMap {
	hidden := func(id, label string, keys ...string) key.Binding {
		return key.New("editor."+id, label, keys...).WithHidden()
	}
	more := func(id, label, group string, keys ...string) key.Binding {
		return key.New("editor."+id, label, keys...).WithSecondary().WithGroup(group)
	}
	return KeyMap{
		Left: hidden("left", "left", "left"), Right: hidden("right", "right", "right"),
		Up: hidden("up", "up", "up"), Down: hidden("down", "down", "down"),
		WordLeft:  hidden("word-left", "word left", "ctrl+left", "alt+left", "alt+b"),
		WordRight: hidden("word-right", "word right", "ctrl+right", "alt+right", "alt+f"),
		Home:      hidden("home", "line start", "home"), End: hidden("end", "line end", "end", "ctrl+e"),
		PageUp: hidden("page-up", "page up", "pgup"), PageDown: hidden("page-down", "page down", "pgdown"),
		Top: hidden("top", "start", "ctrl+home"), Bottom: hidden("bottom", "end", "ctrl+end"),
		Bracket:  more("bracket", "matching bracket", "go to", "alt+m", "ctrl+shift+\\").WithHelp("alt+m"),
		GoToLine: more("go-to-line", "go to line", "go to", "ctrl+g"),

		SelectLeft: hidden("select-left", "select left", "shift+left"), SelectRight: hidden("select-right", "select right", "shift+right"),
		SelectUp: hidden("select-up", "select up", "shift+up"), SelectDown: hidden("select-down", "select down", "shift+down"),
		SelectWordLeft:  hidden("select-word-left", "select word left", "ctrl+shift+left", "alt+shift+left"),
		SelectWordRight: hidden("select-word-right", "select word right", "ctrl+shift+right", "alt+shift+right"),
		SelectHome:      hidden("select-home", "select to line start", "shift+home"),
		SelectEnd:       hidden("select-end", "select to line end", "shift+end"),
		SelectPageUp:    hidden("select-page-up", "select page up", "shift+pgup"),
		SelectPageDown:  hidden("select-page-down", "select page down", "shift+pgdown"),
		SelectTop:       hidden("select-top", "select to start", "ctrl+shift+home"),
		SelectBottom:    hidden("select-bottom", "select to end", "ctrl+shift+end"),
		SelectAll:       more("select-all", "select all", "select", "ctrl+a"),
		SelectLine:      more("select-line", "select line", "select", "ctrl+l"),
		SelectWord:      more("select-word", "select word", "select", "ctrl+d"),
		Clear:           hidden("clear", "clear", "esc"),

		Newline:   hidden("newline", "new line", "enter", "shift+enter"),
		LineBelow: more("line-below", "new line below", "lines", "ctrl+enter", "alt+enter"),
		LineAbove: more("line-above", "new line above", "lines", "ctrl+shift+enter", "alt+shift+enter"),
		Backspace: hidden("backspace", "delete back", "backspace", "shift+backspace", "ctrl+h"),
		Delete:    hidden("delete", "delete", "delete"),
		DeleteWordLeft: hidden(
			"delete-word-left", "delete word left", "ctrl+backspace", "alt+backspace", "ctrl+w"),
		DeleteWordRight: hidden("delete-word-right", "delete word right", "ctrl+delete", "alt+delete", "alt+d"),
		DeleteLine:      more("delete-line", "delete line", "lines", "ctrl+shift+k", "alt+x"),
		DeleteToLineEnd: more("delete-to-line-end", "delete to line end", "lines", "ctrl+k"),
		Join:            more("join", "join lines", "lines", "ctrl+j", "alt+j"),
		Indent:          more("indent", "indent", "lines", "tab"),
		Dedent:          more("dedent", "dedent", "lines", "shift+tab"),
		Comment:         more("comment", "comment", "lines", "ctrl+/", "ctrl+_"),
		MoveUp:          more("move-up", "move lines up", "lines", "alt+up"),
		MoveDown:        more("move-down", "move lines down", "lines", "alt+down"),
		CopyUp:          more("copy-up", "copy lines up", "lines", "alt+shift+up"),
		CopyDown:        more("copy-down", "copy lines down", "lines", "alt+shift+down"),

		Undo:  key.New("editor.undo", "undo", "ctrl+z").WithGroup("undo"),
		Redo:  more("redo", "redo", "undo", "ctrl+y", "ctrl+shift+z"),
		Copy:  more("copy", "copy", "clipboard", "ctrl+c", "ctrl+insert"),
		Cut:   more("cut", "cut", "clipboard", "ctrl+x"),
		Paste: more("paste", "paste", "clipboard", "ctrl+v", "shift+insert"),

		Find:        key.New("editor.find", "find", "ctrl+f"),
		Replace:     key.New("editor.replace", "replace", "ctrl+r"),
		NextMatch:   more("next-match", "next match", "matches", "f3", "alt+n"),
		PrevMatch:   more("prev-match", "previous match", "matches", "shift+f3", "alt+p"),
		NextProblem: more("next-problem", "next problem", "problems", "f8"),
		PrevProblem: more("prev-problem", "previous problem", "problems", "shift+f8"),
		Complete:    more("complete", "complete", "code", "ctrl+space", "ctrl+@").WithHelp("ctrl+space"),
		Hover:       more("hover", "about this", "code", "f1", "alt+k"),
		Signatures:  more("signatures", "arguments", "code", "alt+shift+k", "ctrl+shift+space").WithHelp("alt+shift+k"),
		Definition:  more("definition", "definition", "code", "f12", "alt+."),
		Format:      more("format", "format", "code", "alt+shift+f"),
		Wrap:        more("wrap", "wrap", "view", "alt+z"),
		Whitespace:  more("whitespace", "whitespace", "view", "alt+s"),
		Fold:        more("fold", "fold", "folds", "alt+-", "ctrl+shift+[").WithHelp("alt+-"),
		FoldAll:     more("fold-all", "fold all", "folds", "alt+0"),
		UnfoldAll:   more("unfold-all", "unfold all", "folds", "alt+=", "alt++"),
	}
}

var _ = key.Register(DefaultKeyMap())

// ModelessKeys are keys without modes. Get them from [Modeless].
type ModelessKeys struct{ keys key.Keys[KeyMap] }

// Modeless returns keys that work as in most editors: letters are typed, shift and a key
// that moves select, and ctrl with a letter does the rest.
func Modeless() *ModelessKeys { return &ModelessKeys{keys: key.NewKeys(DefaultKeyMap())} }

// KeyMap sets the keys.
func (m *ModelessKeys) KeyMap(km KeyMap) *ModelessKeys { m.keys.Set(km); return m }

// Rebind implements [Keys].
func (m *ModelessKeys) Rebind(lk key.Lookup) { m.keys.Use(lk) }

// Moved implements [Keys].
func (m *ModelessKeys) Moved(e *Editor, _ Mover) { e.view.KeepFind(true) }

// State implements [Keys].
func (m *ModelessKeys) State() State { return State{Cursor: tea.CursorBar} }

// Handlers implements [Keys].
func (m *ModelessKeys) Handlers(e *Editor) []key.Handler {
	km := m.keys.Get()
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd { fn(); return nil })
	}
	edit := func(b key.Binding, fn func()) key.Handler {
		return do(b, fn).When(func() bool { return !e.readOnly })
	}
	// move binds a motion, and the same with shift.
	var hs []key.Handler
	move := func(b, extend key.Binding, to func(p bloom.Pos) bloom.Pos) {
		hs = append(
			hs, do(b, func() { e.MoveTo(to(e.sel.Head), false) }),
			do(extend, func() { e.MoveTo(to(e.sel.Head), true) }),
		)
	}
	move(km.WordLeft, km.SelectWordLeft, e.buf.PrevWord)
	move(km.WordRight, km.SelectWordRight, e.buf.NextWord)
	move(km.Home, km.SelectHome, e.home)
	move(km.End, km.SelectEnd, func(p bloom.Pos) bloom.Pos { return bloom.Pos{Line: p.Line, Col: len(e.buf.Text(p.Line))} })
	move(km.Top, km.SelectTop, func(bloom.Pos) bloom.Pos { return bloom.Pos{} })
	move(km.Bottom, km.SelectBottom, func(bloom.Pos) bloom.Pos { return e.buf.End() })
	selected := func() bool { return !e.sel.Empty() }
	found := func() bool { _, n := e.view.Matches(); return n > 0 }
	problems := func() bool { return len(e.view.Problems()) > 0 }
	word := func(to func(p bloom.Pos) bloom.Pos) func() {
		return func() {
			if selected() {
				e.Backspace()
			} else {
				e.Delete(e.sel.Head, to(e.sel.Head))
			}
		}
	}
	return append(hs,
		do(km.Left, func() { e.sideways(e.buf.Prev, e.sel.From()) }),
		do(km.Right, func() { e.sideways(e.buf.Next, e.sel.To()) }),
		do(km.SelectLeft, func() { e.MoveTo(e.buf.Prev(e.sel.Head), true) }),
		do(km.SelectRight, func() { e.MoveTo(e.buf.Next(e.sel.Head), true) }),
		do(km.Up, func() { e.MoveRows(-1, false) }),
		do(km.Down, func() { e.MoveRows(1, false) }),
		do(km.SelectUp, func() { e.MoveRows(-1, true) }),
		do(km.SelectDown, func() { e.MoveRows(1, true) }),
		do(km.PageUp, func() { e.Page(-1, false) }),
		do(km.PageDown, func() { e.Page(1, false) }),
		do(km.SelectPageUp, func() { e.Page(-1, true) }),
		do(km.SelectPageDown, func() { e.Page(1, true) }),
		do(km.Bracket, func() { e.ToBracket(false) }),
		do(km.GoToLine, func() { e.AskLine() }),
		do(km.SelectAll, func() { e.Select(bloom.Range{Head: e.buf.End()}) }),
		do(km.SelectLine, func() {
			from, to := e.sel.From().Line, e.sel.To().Line
			e.Select(bloom.Range{Anchor: bloom.Pos{Line: from}, Head: bloom.Pos{Line: to + 1}})
		}),
		do(km.SelectWord, func() {
			if from, to, ok := e.buf.WordAt(e.sel.Head); ok {
				e.Select(bloom.Range{Anchor: from, Head: to})
			}
		}),
		do(km.Clear, func() {
			e.view.CloseFind()
			e.Select(e.sel.Collapse())
		}).When(func() bool { return selected() || e.view.FindOpen() }),

		edit(km.Newline, func() { e.Newline() }),
		edit(km.LineBelow, func() { e.OpenLine(false) }),
		edit(km.LineAbove, func() { e.OpenLine(true) }),
		edit(km.Backspace, func() { e.Backspace() }),
		edit(km.Delete, func() {
			if selected() {
				e.Backspace()
			} else {
				e.Delete(e.sel.Head, e.buf.Next(e.sel.Head))
			}
		}),
		edit(km.DeleteWordLeft, word(e.buf.PrevWord)),
		edit(km.DeleteWordRight, word(e.buf.NextWord)),
		edit(km.DeleteLine, func() { from, to := e.lines(); e.DeleteLines(from, to) }),
		edit(km.DeleteToLineEnd, func() {
			p := e.sel.Head
			end := bloom.Pos{Line: p.Line, Col: len(e.buf.Text(p.Line))}
			if p == end { // then it takes the end of the line itself
				end = e.buf.Next(p)
			}
			e.Delete(p, end)
		}),
		edit(km.Join, func() { from, to := e.lines(); e.JoinLines(from, to, true) }),
		edit(km.Indent, func() {
			if from, to := e.lines(); from != to || selected() && e.sel.From().Col == 0 {
				e.Indent(from, to, 1)
			} else {
				e.InsertTab()
			}
		}),
		edit(km.Dedent, func() { from, to := e.lines(); e.Indent(from, to, -1) }),
		edit(km.Comment, func() { from, to := e.lines(); e.ToggleComment(from, to) }).
			When(func() bool { return !e.readOnly && e.lang.LineComment != "" }),
		edit(km.MoveUp, func() { e.MoveLines(false) }),
		edit(km.MoveDown, func() { e.MoveLines(true) }),
		edit(km.CopyUp, func() { e.CopyLines(false) }),
		edit(km.CopyDown, func() { e.CopyLines(true) }),
		do(km.Undo, func() { e.Undo() }).When(e.CanUndo),
		do(km.Redo, func() { e.Redo() }).When(e.CanRedo),
		key.Do(km.Copy, func() tea.Cmd { return e.Copy(false) }).When(selected),
		key.Do(km.Cut, func() tea.Cmd { return e.Copy(true) }).When(func() bool { return !e.readOnly }),
		key.Do(km.Paste, e.Paste).When(func() bool { return !e.readOnly }),

		do(km.Find, func() { e.view.OpenFind() }),
		do(km.Replace, func() { e.view.OpenReplace() }).When(func() bool { return !e.readOnly }),
		key.Do(km.NextMatch, func() tea.Cmd { return e.NextMatch(true) }).When(found),
		key.Do(km.PrevMatch, func() tea.Cmd { return e.NextMatch(false) }).When(found),
		do(km.NextProblem, func() { e.NextProblem(true) }).When(problems),
		do(km.PrevProblem, func() { e.NextProblem(false) }).When(problems),
		key.Do(km.Complete, e.Complete).When(func() bool { return e.assist.Complete != nil && !e.readOnly }),
		key.Do(km.Hover, e.Hover).When(e.hovers),
		key.Do(km.Signatures, e.Signatures).When(func() bool { return e.assist.Signatures != nil }),
		key.Do(km.Definition, e.Definition).When(func() bool { return e.assist.Definition != nil }),
		key.Do(km.Format, e.Format).When(func() bool { return e.assist.Format != nil && !e.readOnly }),
		do(km.Wrap, func() { e.view.Wrap(!e.view.Wraps()) }),
		do(km.Whitespace, func() { e.view.ToggleWhitespace() }),
		do(km.Fold, func() {
			if !e.Fold(false) {
				e.Fold(true)
			}
		}).When(e.view.Folds),
		do(km.FoldAll, func() { e.FoldAll(true) }).When(e.view.Folds),
		do(km.UnfoldAll, func() { e.FoldAll(false) }).When(e.view.Folds),

		key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			if !key.IsText(k) {
				return nil, false
			}
			e.Typed(k.Text)
			return nil, true
		}),
	)
}

// Typed puts in text that the user typed (see [Editor.Type]), and opens the completions
// if the [Assist] has any for it.
func (e *Editor) Typed(text string) {
	if e.Type(text) {
		e.complete.fresh = text
	}
}

// NextMatch goes to the next match of the search, or the one before.
func (e *Editor) NextMatch(next bool) tea.Cmd {
	p, step := e.sel.To(), e.view.Next
	if !next {
		p, step = e.sel.From(), e.view.Prev
	}
	if step(p, e.frame()) {
		if m, ok := e.view.Match(); ok {
			return e.found(m)
		}
	}
	return nil
}

// ToBracket goes to the bracket that matches the one after the caret, or before it.
func (e *Editor) ToBracket(extend bool) bool {
	for _, p := range [2]bloom.Pos{e.sel.Head, e.buf.Prev(e.sel.Head)} {
		if q, ok := e.view.Pair(p); ok {
			e.MoveTo(q, extend)
			return true
		}
	}
	return false
}

// sideways moves the caret a character, or to an end of the selection.
func (e *Editor) sideways(to func(p bloom.Pos) bloom.Pos, end bloom.Pos) {
	if e.sel.Empty() {
		end = to(e.sel.Head)
	}
	e.MoveTo(end, false)
}

// firstText returns where the text of line i starts, after what it's indented with.
func (e *Editor) firstText(i int) bloom.Pos {
	i = e.buf.Clamp(bloom.Pos{Line: i}).Line
	return bloom.Pos{Line: i, Col: len(e.lead(i))}
}

func (e *Editor) home(p bloom.Pos) bloom.Pos {
	if at := e.firstText(p.Line); at != p {
		return at
	}
	return bloom.Pos{Line: p.Line}
}

// InsertTab puts in a tab, or spaces up to the next level of indentation.
func (e *Editor) InsertTab() bool {
	unit := e.unit()
	if unit == "\t" {
		return e.Insert(unit)
	}
	cols := columns.Of(e.view, e.frame())
	return e.Insert(strings.Repeat(" ", len(unit)-cols.Column(e.sel.From())%len(unit)))
}
