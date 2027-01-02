// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package textedit is the text editing that every text-entry petal shares.
// It handles the keys that move a caret and change a [bloom.Buffer], along
// with typing, undo and redo, and cutting and pasting. It also controls what
// text can be entered.
//
// The package draws nothing. The petal draws the buffer with a
// [bloom.Viewport], and gives the viewport the model's [Model.Caret]. Bloom
// then handles the mouse: it places the caret, selects text, and copies it.
//
//	ed := textedit.New().Limit(40).Restrict(unicode.IsDigit)
//	vp := bloom.Viewport(ed.Buffer()).Caret(ed.Caret())
//
// A position is a line and a byte offset into that line. It's always on a
// grapheme boundary, so a caret never lands inside an emoji or before a
// combining mark.
//
// # Text let in
//
// All text put in is cleaned first, whether it's typed, pasted or set by the
// program. Escape sequences and control characters are dropped. A
// single-line model also turns each tab into a space, and each run of line
// breaks into one space. It drops line breaks at either end, so pasting a
// line that ends in a newline puts in only the line.
//
// Characters that can't be seen stay, such as zero-width spaces and those that
// change the direction of the text, since a file can have them on purpose.
// [Model.DropHidden] drops them too.
//
// [Model.Restrict] then drops the characters it doesn't allow, and
// [Model.Limit] cuts what doesn't fit. [Model.Accept] rejects an edit that
// would leave a value it doesn't accept.
//
// # Chips
//
// A [Chip] is a span of the text that's drawn as one label, such as
// "Pasted text · 48 lines", and stands for something else. The caret steps over
// it as if it were one character, and it's selected, deleted and undone whole.
// [Model.Value] has the text that each chip stands for, and [Model.Shown] has
// the labels.
//
// [Model.FoldPastes] turns long pastes into chips, and the open key turns one
// back into text. A program puts in chips of its own with [Model.InsertChip],
// for example for a mention or an attached file, and finds them again with
// [Model.Chips]:
//
//	ed.InsertChip(textedit.Chip{Label: "report.pdf", Data: file})
//
// The petal draws the chips by giving [Model.ChipMarks] to its viewport.
// [Model.CopyText] has bloom copy the text that a chip stands for, as cutting
// does, and [Model.SetRange] keeps a click from leaving the caret inside one:
//
//	vp = vp.Marks(ed.ChipMarks(st)).SelectionText(ed.CopyText).
//		OnCaret(func(r bloom.Range) tea.Cmd { ed.SetRange(r); return nil })
//
// # Keys
//
// The keys are bound by ID, so that a [key.Map] can rebind them:
//
//	textedit.left                  left, ctrl+b
//	textedit.right                 right, ctrl+f
//	textedit.word-left             alt+left, ctrl+left, alt+b
//	textedit.word-right            alt+right, ctrl+right, alt+f
//	textedit.line-start            home, ctrl+a
//	textedit.line-end              end, ctrl+e
//	textedit.doc-start             ctrl+home
//	textedit.doc-end               ctrl+end
//	textedit.up                    up (multiline)
//	textedit.down                  down (multiline)
//	textedit.page-up               pgup (multiline)
//	textedit.page-down             pgdown (multiline)
//	textedit.select-left           shift+left
//	textedit.select-right          shift+right
//	textedit.select-word-left      ctrl+shift+left, alt+shift+left
//	textedit.select-word-right     ctrl+shift+right, alt+shift+right
//	textedit.select-line-start     shift+home
//	textedit.select-line-end       shift+end
//	textedit.select-up             shift+up (multiline)
//	textedit.select-down           shift+down (multiline)
//	textedit.select-all            alt+a
//	textedit.backspace             backspace, ctrl+h, shift+backspace
//	textedit.delete                delete, ctrl+d
//	textedit.delete-word-back      ctrl+w, alt+backspace, ctrl+backspace
//	textedit.delete-word-forward   alt+delete, alt+d, ctrl+delete
//	textedit.delete-to-line-start  ctrl+u
//	textedit.delete-to-line-end    ctrl+k
//	textedit.newline               enter, shift+enter (multiline)
//	textedit.undo                  ctrl+z
//	textedit.redo                  ctrl+y, ctrl+shift+z
//	textedit.cut                   ctrl+x (with a selection)
//	textedit.paste                 ctrl+v
//	textedit.open-chip             ctrl+o (beside a chip that opens)
//
// [Model.Handlers] returns the bindings for a petal's node, which bloom's
// Root.Update routes keys to. A program that routes keys itself calls
// [Model.HandleKey] instead.
//
// [key.Map]: https://pkg.go.dev/bloomfx.dev/bloom/key#Map
package textedit

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/internal/safe"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Pos is a position in the text: a line, and a byte offset into that line.
type Pos = bloom.Pos

// Range is a stretch of text from its Anchor to its Head. The caret is at
// the Head.
type Range = bloom.Range

// undoLimit is how many edits can be undone.
const undoLimit = 200

// edit is a kind of change. Changes of the same kind can be grouped into one
// undo step.
type edit uint8

const (
	editNone edit = iota
	editType
	editDelete
)

// Rows moves a caret by the rows the text is drawn in. A line that wraps
// takes several rows. A text area can use the [bloom.ViewportView] of the
// viewport it draws its text in. Without a Rows, each line counts as one
// row.
type Rows interface {
	// MoveRows returns sel with its Head moved n rows down, or up if n is
	// negative, to the given column of that row.
	MoveRows(sel Range, n, column int) Range
	// Column returns the column that sel's Head is drawn at in its row.
	Column(sel Range) int
}

// Model is text being edited. Make one with [New]. The zero value isn't
// ready to use.
type Model struct {
	buf       *bloom.Buffer
	chips     []PlacedChip // in order; never changed in place, because snapshots share it
	foldLines int          // a paste of more lines than this becomes a chip, or 0 for none
	foldChars int          // and so does one of more characters than this
	sel       Range        // the caret is its Head
	multiline bool
	visible   bool // characters that can't be seen are dropped
	hidden    int  // how many were
	limit     int  // the most graphemes the text can hold, or 0 for no limit
	allow     func(r rune) bool
	accept    func(value string) bool
	keys      KeyMap
	goal      int  // the column that up and down keep to, or -1 to use the caret's
	rows      Rows // moves the caret by rows, or nil if each line is a row
	page      int  // how many rows a page moves, or 0 for the default

	undo, redo []Snapshot
	last       edit // the kind of the last change, or editNone once it can't be grouped with
	version    uint64

	onCut   func(text string) tea.Cmd
	onPaste func() tea.Cmd
	pasting bool // the paste key asked for the clipboard, which hasn't arrived yet

	// count caches the result of Count for the version countVer. A counter drawn
	// every frame then doesn't walk the text each time.
	count    int
	countVer uint64
	counted  bool
}

// New returns an empty, single-line model with the default keys.
func New() *Model {
	m := &Model{
		buf: &bloom.Buffer{}, keys: DefaultKeyMap(), goal: -1,
		onCut: tea.SetClipboard, onPaste: readClipboard,
	}
	// Start with one empty line rather than no lines, as when the text is
	// edited to be empty. A viewport then draws a gutter beside the line, for
	// example with its number.
	m.buf.SetLines("")
	return m
}

// Multiline sets whether the text can hold more than one line, and whether
// the keys that move between lines work. Turning it off joins the lines with
// spaces, and replaces each chip with its text.
func (m *Model) Multiline(on bool) *Model {
	m.multiline = on
	if !on && (m.buf.Len() > 1 || len(m.chips) > 0) {
		m.buf.SetLines(clean(m.Value(), m.multiline))
		m.chips = nil
		m.sel = m.clampRange(m.sel)
		m.changed()
	}
	return m
}

// IsMultiline reports whether the text can hold more than one line.
func (m *Model) IsMultiline() bool { return m.multiline }

// Limit caps the text at n graphemes. Text put in is cut to fit. Zero, the
// default, means no limit.
func (m *Model) Limit(n int) *Model { m.limit = max(n, 0); return m }

// MaxLen returns the limit set with [Model.Limit], or 0 for none.
func (m *Model) MaxLen() int { return m.limit }

// Restrict lets in only the characters that fn allows, for example
// [unicode.IsDigit] for a number. Other characters are dropped from what's
// typed or pasted, so pasting "1-800" puts in "1800". Nil, the default,
// allows every character.
func (m *Model) Restrict(fn func(r rune) bool) *Model { m.allow = fn; return m }

// DropHidden sets whether text put in loses the characters that can't be seen, for
// text that's sent to someone or something that reads them, such as a language model.
// Pasted text can hide instructions in them from the person who pastes it. Those
// that change the direction of the text are dropped too, since they can show it in
// another order than it's in. The joiners that emoji need stay, as do those of scripts
// such as Persian and Hindi. It's off by default.
//
// It doesn't change the text that's already in the model.
func (m *Model) DropHidden(on bool) *Model { m.visible = on; return m }

// Hidden returns how many characters [Model.DropHidden] has dropped so far. Compare it
// before and after a paste, for example to tell the user.
func (m *Model) Hidden() int { return m.hidden }

// Accept rejects any edit that would leave a value fn doesn't accept, as
// though the key hadn't been pressed. Values set by the program aren't
// checked. Nil, the default, accepts every value.
//
// fn sees every value along the way, so it must also accept the beginnings
// of the values it's meant for. With regular expressions, use one such as
// `^\d{0,3}(\.\d{0,2})?$`, not `^\d{1,3}\.\d{2}$`.
func (m *Model) Accept(fn func(value string) bool) *Model { m.accept = fn; return m }

// KeyMap replaces the keys the model handles.
func (m *Model) KeyMap(k KeyMap) *Model { m.keys = k; return m }

// Keys returns the keys the model handles.
func (m *Model) Keys() KeyMap { return m.keys }

// OnCut sets what cutting does with the text it takes out. The default puts
// it on the terminal's clipboard with OSC 52. Bloom handles copying:
// Root.CopySelection copies the model's selection like any other.
func (m *Model) OnCut(fn func(text string) tea.Cmd) *Model { m.onCut = fn; return m }

// OnPaste sets how the paste key fetches the clipboard. fn returns a command
// whose message is a [tea.ClipboardMsg] or a [tea.PasteMsg], and
// [Model.Update] handles that message. Nil turns the paste key off.
//
// The default reads the terminal's clipboard with OSC 52, which some
// terminals don't answer. A program that can read the clipboard another way
// can do so here. Text that the terminal pastes itself, for example with
// ctrl+shift+v, arrives as a [tea.PasteMsg] and doesn't depend on the paste
// key.
func (m *Model) OnPaste(fn func() tea.Cmd) *Model { m.onPaste = fn; return m }

// SetRows sets what moves the caret up and down by rows. Usually that's the
// view of the viewport that the text was last drawn in. With nil, the caret
// moves a line at a time.
func (m *Model) SetRows(r Rows) *Model { m.rows = r; return m }

// Buffer returns the text, for a viewport to show. Change the text only
// through the model, so that the caret and the undo history stay in step
// with it.
func (m *Model) Buffer() *bloom.Buffer { return m.buf }

// Caret returns a pointer to the model's own selection, to pass to
// [bloom.ViewportNode.Caret]. Bloom draws the caret from it, and the mouse
// changes it.
func (m *Model) Caret() *Range { return &m.sel }

// Version returns a number that changes each time the text does. Compare it
// before and after a message to tell whether the message changed the text.
func (m *Model) Version() uint64 { return m.version }

// Value returns the text, its lines joined with "\n". Each [Chip] is replaced
// by the text it stands for.
func (m *Model) Value() string {
	if len(m.chips) == 0 {
		return m.buf.String()
	}
	return m.textIn(Pos{}, m.buf.End(), chipText)
}

// Shown returns the text as the user sees it: like [Model.Value], but with the
// label of each [Chip].
func (m *Model) Shown() string {
	if len(m.chips) == 0 {
		return m.buf.String()
	}
	return m.textIn(Pos{}, m.buf.End(), chipLabel)
}

// Empty reports whether there is no text, and no chip.
func (m *Model) Empty() bool { return m.buf.Len() <= 1 && m.buf.Text(0) == "" }

// SetValue replaces the text and puts the caret at its end, as an edit that
// can be undone. The new text is cleaned and cut to the limit, but isn't
// checked by [Model.Restrict] or [Model.Accept].
func (m *Model) SetValue(s string) *Model {
	if s == m.Value() {
		return m
	}
	m.save(editNone)
	m.set(s)
	return m
}

// Reset replaces the text, puts the caret at its end, and clears the undo
// history.
func (m *Model) Reset(s string) *Model {
	m.set(s)
	m.undo, m.redo, m.last = nil, nil, editNone
	return m
}

func (m *Model) set(s string) {
	// Set each line separately. SetContent treats a newline at the end as the
	// end of the last line, as in a log, and wouldn't start another line.
	m.buf.SetLines(strings.Split(m.capped(m.clean(s, 0), 0), "\n")...)
	m.chips = nil
	end := m.buf.End()
	m.sel = Range{Anchor: end, Head: end}
	m.goal = -1
	m.changed()
}

// Len returns how many lines there are. It's always at least one.
func (m *Model) Len() int { return max(m.buf.Len(), 1) }

// Line returns line i as it's drawn, which is what a [Pos] counts in. A chip in
// it is its label, with a no-break space on either side and in place of its
// spaces.
func (m *Model) Line(i int) string { return m.buf.Text(i) }

// Count returns how many graphemes the value holds, which is what
// [Model.Limit] limits. That counts the text of a chip, not its label.
func (m *Model) Count() int {
	if !m.counted || m.countVer != m.version {
		m.count, m.countVer, m.counted = graphemes(m.Value()), m.version, true
	}
	return m.count
}

// Cursor returns the caret's position.
func (m *Model) Cursor() Pos { return m.sel.Head }

// AtEnd reports whether the caret is at the end of the text, with nothing
// selected.
func (m *Model) AtEnd() bool { return m.sel.Empty() && m.sel.Head == m.buf.End() }

// Range returns the selection, with the caret at its Head.
func (m *Model) Range() Range { return m.sel }

// Selection returns the start and the end of the selection, with the start
// first in the text. ok reports whether anything is selected.
func (m *Model) Selection() (start, end Pos, ok bool) {
	return m.sel.From(), m.sel.To(), !m.sel.Empty()
}

// SelectedText returns the selected text, or "" if nothing is selected. As in
// [Model.Value], each [Chip] is replaced by the text it stands for.
func (m *Model) SelectedText() string {
	if m.sel.Empty() {
		return ""
	}
	from, to := m.whole(m.sel.From(), m.sel.To())
	return m.textIn(from, to, chipText)
}

// CopyText returns the text between from and to to put on the clipboard. Give it
// to [bloom.ViewportNode.SelectionText] for a model that has chips, so that
// copying one copies the text it stands for. If the chips stand for no text and
// nothing else is selected, CopyText returns their labels. A chip that's partly
// between from and to is taken whole.
func (m *Model) CopyText(from, to Pos) string {
	from, to = m.clamp(from), m.clamp(to)
	if !from.Before(to) {
		return ""
	}
	from, to = m.whole(from, to)
	if s := m.textIn(from, to, chipText); s != "" {
		return s
	}
	return m.textIn(from, to, chipLabel)
}

// SetRange sets the selection, for example from the mouse. It's clamped to
// the text, and grown to take in the whole of a chip that it has a part of.
func (m *Model) SetRange(r Range) {
	m.goal, m.last = -1, editNone
	m.sel = m.clampRange(r)
}

// SetCursor moves the caret to p, or to the grapheme boundary before p if p
// is inside a grapheme, or to the nearer end of the chip that p is inside.
// With extend, the selection runs from where it started to p. Otherwise
// nothing is selected.
func (m *Model) SetCursor(p Pos, extend bool) {
	m.moveTo(Range{Anchor: m.sel.Anchor, Head: m.clamp(p)}, extend)
	m.sel = m.wholeRange(m.sel)
	m.goal = -1
}

// Select selects the text from a to b, and leaves the caret at b.
func (m *Model) Select(a, b Pos) {
	m.SetRange(Range{Anchor: a, Head: b})
}

// SelectAll selects all the text.
func (m *Model) SelectAll() { m.Select(Pos{}, m.buf.End()) }

// ClearSelection clears the selection and keeps the caret where it is.
func (m *Model) ClearSelection() { m.sel = m.sel.Collapse() }

// Insert puts s at the caret, as typing does, and replaces the selection. s
// is cleaned, restricted, and cut to the limit. The edit is rejected if
// [Model.Accept] doesn't accept the result. Insert reports whether the text
// changed.
func (m *Model) Insert(s string) bool {
	// If nothing is left to insert, change nothing. A rejected letter typed
	// over a selection then keeps the selected text. Only the delete keys
	// delete it.
	s = m.fitting(s)
	if s == "" {
		return false
	}
	// Characters typed one at a time form one undo step, up to a space. A
	// space, a paste, or a replaced selection is a step of its own.
	kind := editType
	if strings.ContainsAny(s, " \n") || !m.sel.Empty() || nextBoundary(s, 0) < len(s) {
		kind = editNone
	}
	return m.edit(m.sel.From(), m.sel.To(), s, nil, kind)
}

// fitting returns what of s can go in place of the selection: s cleaned,
// restricted, and cut to the limit.
func (m *Model) fitting(s string) string {
	s = m.restrict(m.clean(s, m.before(m.sel.From())))
	if s == "" || m.limit == 0 { // counting walks the whole text, so do it only with a limit
		return s
	}
	return m.capped(s, m.Count()-graphemes(m.SelectedText()))
}

// Replace puts s in place of the text between from and to, as an edit that
// can be undone. The selection stays on the text it was on. s is cleaned,
// but it isn't restricted, cut to the limit, or checked by [Model.Accept].
// A chip that's partly between from and to is replaced whole.
func (m *Model) Replace(from, to Pos, s string) {
	m.save(editNone)
	from, to = m.clamp(from), m.clamp(to)
	if to.Before(from) {
		from, to = to, from
	}
	from, to = m.whole(from, to)
	sel := m.wholeRange(m.sel)
	c := m.swap(from, to, m.clean(s, m.before(from)), nil)
	m.sel = c.MapRange(sel)
	m.goal = -1
	m.changed()
}

// Delete deletes the selected text, and reports whether the text changed.
func (m *Model) Delete() bool {
	if m.sel.Empty() {
		return false
	}
	return m.edit(m.sel.From(), m.sel.To(), "", nil, editNone)
}

// DeleteMotion deletes the selected text, or if nothing is selected, the
// text between the caret and where motion would move it. It reports whether
// the text changed.
func (m *Model) DeleteMotion(motion Motion) bool {
	if !m.sel.Empty() {
		return m.Delete()
	}
	return m.deleteTo(m.target(motion).Head)
}

// deleteTo deletes the selected text, or if nothing is selected, the text
// between the caret and p.
func (m *Model) deleteTo(p Pos) bool {
	if !m.sel.Empty() {
		return m.Delete()
	}
	if p == m.sel.Head {
		return false
	}
	from, to := m.sel.Head, p
	if to.Before(from) {
		from, to = to, from
	}
	return m.edit(from, to, "", nil, editDelete)
}

// Move moves the caret by motion. With extend, the selection grows or
// shrinks to follow the caret. Without it, the selection is cleared. Moving
// [Left] or [Right] then puts the caret at that end of the old selection, as
// most editors do.
func (m *Model) Move(motion Motion, extend bool) {
	if !motion.vertical() {
		m.goal = -1
	}
	if !extend && !m.sel.Empty() && (motion == Left || motion == Right) {
		to := m.sel.From()
		if motion == Right {
			to = m.sel.To()
		}
		m.moveTo(Range{Anchor: to, Head: to}, false)
		return
	}
	m.moveTo(m.target(motion), extend)
}

// Undo undoes the last edit, and reports whether there was one.
func (m *Model) Undo() bool {
	if len(m.undo) == 0 {
		return false
	}
	m.redo = append(m.redo, m.Snapshot())
	m.restore(m.undo[len(m.undo)-1])
	m.undo = m.undo[:len(m.undo)-1]
	return true
}

// Redo restores the last edit undone, and reports whether there was one.
func (m *Model) Redo() bool {
	if len(m.redo) == 0 {
		return false
	}
	m.undo = append(m.undo, m.Snapshot())
	m.restore(m.redo[len(m.redo)-1])
	m.redo = m.redo[:len(m.redo)-1]
	return true
}

// CanUndo reports whether there is an edit to undo.
func (m *Model) CanUndo() bool { return len(m.undo) > 0 }

// CanRedo reports whether there is an undone edit to redo.
func (m *Model) CanRedo() bool { return len(m.redo) > 0 }

// Cut deletes the selected text and returns the command that puts it on the
// clipboard, as [Model.CopyText] returns it. It returns nil if nothing is
// selected.
func (m *Model) Cut() tea.Cmd {
	text := m.CopyText(m.sel.From(), m.sel.To())
	if text == "" || m.onCut == nil || !m.Delete() {
		return nil
	}
	return m.onCut(text)
}

// Paste asks for the clipboard, as the paste key does (see
// [Model.OnPaste]). [Model.Update] inserts its text when it arrives. It
// returns nil if the paste key is turned off.
func (m *Model) Paste() tea.Cmd {
	if m.onPaste == nil {
		return nil
	}
	m.pasting = true
	return m.onPaste()
}

// moveTo sets the selection to to. Without extend, it only puts the caret at
// to's Head.
func (m *Model) moveTo(to Range, extend bool) {
	if !extend {
		to = to.Collapse()
	}
	m.sel = to
	m.last = editNone
}

func (m *Model) changed() { m.version++ }

// edit replaces the text from start to end with s, as a change of the given
// kind, and leaves the caret after it. If chip isn't nil, it goes in instead,
// and s is its Text. If the result isn't accepted, edit changes nothing and
// returns false.
func (m *Model) edit(start, end Pos, s string, chip *Chip, kind edit) bool {
	// The mouse can leave the caret inside a chip until the petal calls
	// SetRange.
	start, end = m.whole(start, end)
	if m.accept != nil {
		if !m.accept(m.textIn(Pos{}, start, chipText) + s + m.textIn(end, m.buf.End(), chipText)) {
			return false
		}
	}
	m.save(kind)
	m.put(start, end, s, chip)
	return true
}

// save adds the text to the undo history before a change of the given kind.
// It does nothing if the change continues the last change, of the same kind.
func (m *Model) save(kind edit) {
	if kind != editNone && kind == m.last {
		return
	}
	m.undo = append(m.undo, m.Snapshot())
	if len(m.undo) > undoLimit {
		m.undo = slices.Delete(m.undo, 0, len(m.undo)-undoLimit)
	}
	m.redo = m.redo[:0]
	m.last = kind
}

// clean returns s as it can be put in after the character prev, or 0 for none.
func (m *Model) clean(s string, prev rune) string {
	s = clean(s, m.multiline)
	if !m.visible {
		return s
	}
	s, n := safe.Visible(s, prev)
	m.hidden += n
	return s
}

// before returns the character before p in its line, or 0 if there's none.
func (m *Model) before(p Pos) rune {
	p = m.buf.Clamp(p)
	if p.Col == 0 {
		return 0
	}
	r, _ := utf8.DecodeLastRuneInString(m.Line(p.Line)[:p.Col])
	return r
}

// clean drops escape sequences and control characters from s. If multiline is
// set, it turns every line ending into "\n". Otherwise, it turns each tab and
// each run of line breaks into a space, and drops line breaks at either end.
func clean(s string, multiline bool) string {
	if s == "" {
		return s
	}
	if strings.ContainsRune(s, ansi.ESC) {
		s = ansi.Strip(s)
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if !multiline {
		s = strings.Trim(s, "\n")
	}
	var b strings.Builder
	b.Grow(len(s))
	breaks := false // unless multiline, a line break was read but not yet written
	for _, r := range s {
		switch {
		case r == '\n' && multiline, r == '\t' && multiline:
			b.WriteRune(r)
		case r == '\n':
			breaks = true
		case r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r), r == '\u2028', r == '\u2029': // line and paragraph separators
		default:
			if breaks {
				b.WriteByte(' ')
				breaks = false
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// restrict drops the characters of s that [Model.Restrict] doesn't allow.
// Line breaks in a multiline model are always allowed.
func (m *Model) restrict(s string) string {
	if m.allow == nil {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r == '\n' || m.allow(r) {
			return r
		}
		return -1
	}, s)
}

// capped cuts s to what the limit leaves room for. have is how many
// graphemes the rest of the text holds.
func (m *Model) capped(s string, have int) string {
	if m.limit == 0 {
		return s
	}
	room := m.limit - have
	if room <= 0 {
		return ""
	}
	i, n := 0, 0
	for i < len(s) && n < room {
		i = nextBoundary(s, i)
		n++
	}
	if i < len(s) {
		// Copy, so that a long paste cut short doesn't stay in memory whole.
		return strings.Clone(s[:i])
	}
	return s
}

// clamp moves p inside the text, onto a grapheme boundary.
func (m *Model) clamp(p Pos) Pos {
	p = m.buf.Clamp(p)
	line := m.Line(p.Line)
	i := 0
	for i < p.Col {
		next := nextBoundary(line, i)
		if next > p.Col {
			break
		}
		i = next
	}
	p.Col = i
	return p
}

// clampRange moves both ends of r as clamp does, and then out of any chip.
func (m *Model) clampRange(r Range) Range {
	r.Anchor, r.Head = m.clamp(r.Anchor), m.clamp(r.Head)
	return m.wholeRange(r)
}

// graphemes returns how many graphemes s holds.
func graphemes(s string) int {
	n := 0
	for i := 0; i < len(s); i = nextBoundary(s, i) {
		n++
	}
	return n
}

// nextBoundary returns the first grapheme boundary after byte i of s.
func nextBoundary(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}
	g, _ := ansi.FirstGraphemeCluster(s[i:], ansi.GraphemeWidth)
	return i + max(len(g), 1)
}

// readClipboard asks the terminal for its clipboard with OSC 52.
func readClipboard() tea.Cmd { return tea.ReadClipboard }

// Column returns how many cells p is from the start of its line, counting a
// tab as one cell. Up and down keep to this column when there's no
// [Model.SetRows]. The model doesn't know the terminal, so it measures with
// [ansi.GraphemeWidth].
func (m *Model) Column(p Pos) int {
	p = m.clamp(p)
	return cellWidth(m.Line(p.Line)[:p.Col])
}

// cellWidth returns how many cells s takes with [ansi.GraphemeWidth], counting a tab
// as one cell.
func cellWidth(s string) int {
	return ansi.StringWidth(s) + strings.Count(s, "\t")
}
