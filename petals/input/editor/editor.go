// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/plural"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// Editor edits code. Make one with [New].
type Editor struct {
	view   *code.View
	buf    *bloom.Buffer
	sel    bloom.Range // the caret is its Head
	goal   int         // the column that up and down keep to, or -1 for the caret's
	keys   Keys
	lookup key.Lookup
	frame  func() *bloom.Frame // returns the frame on screen
	styles styled.Styles[Styles]
	menu   key.Keys[MenuKeyMap]

	history history

	lang       *lang.Language
	indent     string // what a level is in the text
	readOnly   bool
	autoIndent bool
	autoPairs  bool
	status     bool
	margin     int
	noMouse    bool // see [Editor.MouseHover]
	follows    bool

	clip     string // what was copied or cut last
	clipLine bool   // and whether it was a whole line
	onPaste  func() tea.Cmd
	pasting  int // counts the pastes asked for, and is negative once it's answered
	pastes   int

	ask  ask
	note note

	assist   Assist
	complete completion
	hover    hover
	call     call
	pointer  pointer
	asking   question // for the menu, and what the keys ask for
	told     uint64   // the revision that it was told of
	telling  bool
	checking context.CancelFunc

	onChange func() tea.Cmd
	rev      uint64 // the revision that the program was told of
}

// ChangeMsg says that the user changed the text. The editor sends it unless
// [Editor.OnChange] is set.
type ChangeMsg struct {
	// ID is the editor's ID.
	ID bloom.ID
}

// ask is a question under the text, such as which line to go to.
type ask struct {
	in    *input.Text
	open  bool
	label string
	done  func(string) tea.Cmd
}

// note is a message under the text, until the next key.
type note struct {
	text string
	tone style.Tone
}

// New returns an editor of text, with the default styles and the keys of
// [DefaultKeyMap]. It starts focused, with the caret at the start.
func New(text string) *Editor {
	e := &Editor{
		view: code.New(text), goal: -1, autoIndent: true, status: true, follows: true, menu: key.NewKeys(DefaultMenuKeyMap()),
		lang: lang.Text, onPaste: readClipboard, frame: func() *bloom.Frame { return nil },
	}
	e.buf = e.view.Buffer()
	e.styles = styled.New(DefaultStyles)
	km := input.DefaultTextKeyMap()
	for _, b := range []*key.Binding{&km.Accept, &km.Submit, &km.Clear, &km.Older, &km.Newer} {
		*b = b.WithDisabled(true)
	}
	e.ask.in = input.NewText().KeyMap(km).Look(input.Inline).OnChange(func(input.ChangeMsg) tea.Cmd { return nil })
	e.ask.in.Blur()
	e.view.Caret(&e.sel, e.moved).Driver(e.handlers).OnFind(e.found).OnReplace(e.replace)
	e.view.OnScroll(e.scrolled)
	e.view.OnLines(func(code.LinesMsg) tea.Cmd { return nil })
	return e.SetID(bloom.NewID("editor")).Keys(Modeless()).opened()
}

func readClipboard() tea.Cmd { return tea.ReadClipboard }

// opened starts over for a text that was set.
func (e *Editor) opened() *Editor {
	e.indent, _ = code.Indent(e.buf)
	e.history = history{}
	e.sel, e.goal, e.rev = bloom.Range{}, -1, e.buf.Rev()
	e.told = 0
	e.dismiss()
	e.keys.Moved(e, ByProgram)
	return e
}

// ID returns the editor's ID, which is the ID of its node in the frame.
func (e *Editor) ID() bloom.ID { return e.view.ID() }

// SetID sets the editor's ID, in place of the one [New] made.
func (e *Editor) SetID(id bloom.ID) *Editor {
	e.view.SetID(id)
	e.ask.in.SetID(id.Sub("ask"))
	return e
}

// View returns the view that the text is shown in, to set what else it shows, such as
// its title, the line numbers, blame, diagnostics and the minimap (see
// [bloomfx.dev/petals/content/code]). The editor sets its caret, keys and foot.
func (e *Editor) View() *code.View { return e.view }

// SetText replaces the text, puts the caret at its start, and forgets what could be
// undone, as for a file that was opened. The text can hold anything (see
// [code.View.SetText]).
func (e *Editor) SetText(text string) *Editor {
	e.view.SetText(text)
	return e.opened()
}

// Text returns the text, with the line endings it had.
func (e *Editor) Text() string { return e.view.Text() }

// Buffer returns the buffer that holds the text. To change it, use [Editor.Edit], so
// that it can be undone.
func (e *Editor) Buffer() *bloom.Buffer { return e.buf }

// Highlighter sets what finds the keywords, strings and so on (see
// [code.View.Highlighter]).
func (e *Editor) Highlighter(h syntax.Highlighter) *Editor { e.view.Highlighter(h); return e }

// Language sets the language of the text, for example with [lang.For]. It highlights the
// text, and says how the keys comment and indent it. For another highlighter, call
// [Editor.Highlighter] after it.
func (e *Editor) Language(l *lang.Language) *Editor {
	if l == nil {
		l = lang.Text
	}
	e.lang = l
	return e.Highlighter(l)
}

// TabWidth sets how many columns wide a tab is, from 1 to 16 (see [code.View.TabWidth]).
func (e *Editor) TabWidth(columns int) *Editor {
	e.view.TabWidth(columns)
	return e
}

// ReadOnly sets whether the text can't be changed. The caret still moves through it.
func (e *Editor) ReadOnly(enabled bool) *Editor { e.readOnly = enabled; return e }

// IsReadOnly reports whether the text can't be changed.
func (e *Editor) IsReadOnly() bool { return e.readOnly }

// AutoIndent sets whether a new line is indented as the one before, and more after a
// bracket that opens a block. It's on by default.
func (e *Editor) AutoIndent(enabled bool) *Editor { e.autoIndent = enabled; return e }

// AutoPairs sets whether a bracket or a quote that's typed is also closed. If text is
// selected, they go around it.
func (e *Editor) AutoPairs(enabled bool) *Editor { e.autoPairs = enabled; return e }

// Status sets whether the line under the text has where the caret is, how many problems
// there are, and the mode of the keys. It's on by default. Without it, the line is only
// there while it asks for something.
func (e *Editor) Status(enabled bool) *Editor { e.status = enabled; return e }

// ScrollMargin sets how many rows stay in sight above and below the caret. The default
// is 0.
func (e *Editor) ScrollMargin(rows int) *Editor { e.margin = max(rows, 0); return e }

// ScrollMoves sets whether the caret moves along when the text is scrolled with the wheel,
// the scrollbar or the minimap, so that it stays in sight, as in vim. It's on by default.
// Otherwise it stays where it is, and the next key scrolls back to it. While something is
// selected, it always does.
func (e *Editor) ScrollMoves(enabled bool) *Editor { e.follows = enabled; return e }

// Keys sets what the keys do. The default is [Modeless].
func (e *Editor) Keys(k Keys) *Editor {
	e.keys = k
	if e.lookup != nil {
		k.Rebind(e.lookup)
	}
	k.Moved(e, ByProgram)
	return e
}

// Rebind has the editor look its keys up in lk by their IDs, for example in the user's
// keymap.
func (e *Editor) Rebind(lk key.Lookup) *Editor {
	e.lookup = lk
	e.keys.Rebind(lk)
	e.menu.Use(lk)
	e.ask.in.Rebind(lk)
	e.view.Rebind(lk)
	return e
}

// Styles sets how what the editor adds to its view looks, whatever the theme. For the
// rest, see [code.View.Styles].
func (e *Editor) Styles(s Styles) *Editor { e.styles.Set(s); return e }

// StylesFunc sets fn to return the styles for the theme and the layer that the editor
// is drawn on (see [bloom.Context.Theme]).
func (e *Editor) StylesFunc(fn func(sc style.Scope) Styles) *Editor { e.styles.Func(fn); return e }

// OnChange sets fn to run after the user changed the text. Without it, the editor sends
// a [ChangeMsg].
func (e *Editor) OnChange(fn func() tea.Cmd) *Editor { e.onChange = fn; return e }

// OnPaste sets how the paste key gets what's on the clipboard. fn returns a command
// whose message is a [tea.ClipboardMsg] or a [tea.PasteMsg]. The default asks the
// terminal. Many don't answer, and then the editor pastes what was last copied in it.
func (e *Editor) OnPaste(fn func() tea.Cmd) *Editor { e.onPaste = fn; return e }

// FocusFrom has the editor take its focus from f (see [code.View.FocusFrom]).
func (e *Editor) FocusFrom(f *bloom.Focus) *Editor { e.view.FocusFrom(f); return e }

// Focus focuses the editor.
func (e *Editor) Focus() tea.Cmd { return e.view.Focus() }

// Blur takes the focus from the editor.
func (e *Editor) Blur() { e.view.Blur(); e.dismiss() }

// Focused reports whether the editor has focus.
func (e *Editor) Focused() bool { return e.view.Focused() }

// Selection returns the range that's selected, with the caret at its Head.
func (e *Editor) Selection() bloom.Range { return e.sel }

// Caret returns where the caret is.
func (e *Editor) Caret() bloom.Pos { return e.sel.Head }

// Selected returns the text that's selected.
func (e *Editor) Selected() string { return e.buf.TextIn(e.sel.From(), e.sel.To()) }

func caretAt(p bloom.Pos) bloom.Range { return bloom.Range{Anchor: p, Head: p} }

// Select selects r, and puts the caret at its Head. An empty range only moves the caret.
func (e *Editor) Select(r bloom.Range) *Editor {
	r.Anchor, r.Head = e.buf.Clamp(r.Anchor), e.buf.Clamp(r.Head)
	e.sel, e.goal, e.history.last = r, -1, alone
	return e
}

// MoveTo puts the caret at p. With extend, what's between it and the selection's Anchor
// is selected.
func (e *Editor) MoveTo(p bloom.Pos, extend bool) *Editor {
	if extend {
		return e.Select(e.sel.WithHead(p))
	}
	return e.Select(caretAt(p))
}

// Go puts the caret at p, and scrolls so that it's in sight. Use it for a program that
// goes to a place in the text, such as a result of a search.
func (e *Editor) Go(p bloom.Pos) *Editor {
	e.MoveTo(p, false)
	e.show(true)
	e.keys.Moved(e, ByProgram)
	return e
}

// Frame returns the frame on screen, or nil before the first one. [Keys] use it.
func (e *Editor) Frame() *bloom.Frame { return e.frame() }

func (e *Editor) viewport() (bloom.ViewportView, bool) { return e.view.Viewport(e.frame()) }

// Folding shows a sign beside each block that folds it away (see [code.View.Folding]).
// What works on whole lines takes a closed fold as one.
func (e *Editor) Folding(enabled bool) *Editor { e.view.Folding(enabled); return e }

// Fold folds the block that the caret is in, or opens it. The caret goes to the line that's
// left of it.
func (e *Editor) Fold(closed bool) bool {
	line := e.sel.Head.Line
	if !closed {
		return e.view.Unfold(line)
	}
	ok := e.view.Fold(line)
	e.outside()
	return ok
}

// FoldAll folds all blocks, or opens them.
func (e *Editor) FoldAll(closed bool) {
	if !closed {
		e.view.UnfoldAll()
		return
	}
	e.view.FoldAll()
	e.outside()
}

// outside moves the caret out of a fold that was closed around it.
func (e *Editor) outside() {
	if f, ok := e.view.FoldedAt(e.sel.Head.Line); ok && e.sel.Empty() && e.sel.Head.Line > f.From {
		e.Select(caretAt(bloom.Pos{Line: f.From, Col: len(e.buf.Text(f.From))}))
	}
}

// MoveRows moves the caret n rows down, or up if n is negative. Lines that wrap have
// several rows. It keeps to the column that the caret had before the first of such
// moves.
func (e *Editor) MoveRows(n int, extend bool) *Editor {
	vp, ok := e.viewport()
	if !ok {
		p := e.sel.Head
		return e.MoveTo(bloom.Pos{Line: p.Line + n, Col: p.Col}, extend)
	}
	goal := e.goal
	if goal < 0 {
		goal = vp.Column(e.sel)
	}
	sel := vp.MoveRows(e.sel, n, goal)
	if !extend {
		sel = sel.Collapse()
	}
	e.Select(sel)
	e.sel.EndOfRow, e.goal = sel.EndOfRow, goal
	return e
}

// Page scrolls and moves the caret by n screens, which can be a part of one, such as
// -0.5 for half a screen up.
func (e *Editor) Page(n float64, extend bool) *Editor {
	vp, ok := e.viewport()
	if !ok {
		return e
	}
	goal := e.goal
	if goal < 0 {
		goal = vp.Column(e.sel)
	}
	rows := int(n * float64(max(vp.Rows-1, 1)))
	sel, pos := vp.ScrollRows(e.sel, rows, goal)
	if !extend {
		sel = sel.Collapse()
	}
	e.Select(sel)
	e.goal = goal
	e.view.ScrollTo(pos)
	return e
}

// show scrolls so that the caret is in sight. With middle, it goes to the middle if it
// wasn't.
func (e *Editor) show(middle bool) {
	if f, ok := e.view.FoldedAt(e.sel.Head.Line); ok && e.sel.Empty() && e.sel.Head.Line > f.From {
		e.view.Unfold(e.sel.Head.Line)
	}
	vp, ok := e.viewport()
	if !ok {
		const lead = 4 // it isn't known yet how many rows there are
		e.view.Reveal(max(e.sel.Head.Line-lead, 0), nil)
		return
	}
	at := vp.Show(e.sel)
	if middle && at != vp.Pos {
		at = vp.Reveal(e.sel.Head.Line)
		vp.Pos = at
		at = vp.Show(e.sel)
	}
	if above, below := e.margins(&vp); above+below > 0 {
		vp.Pos = at
		vp.Pos = vp.Show(vp.MoveRows(e.sel, below, 0))
		vp.Pos = vp.Show(vp.MoveRows(e.sel, -above, 0))
		at = vp.Show(e.sel)
	}
	e.view.ScrollTo(at)
}

// margins returns how many rows stay in sight above and below the caret. The lines that
// stick to the top would hide it.
func (e *Editor) margins(vp *bloom.ViewportView) (above, below int) {
	most := max(vp.Rows-1, 0) / 2
	return min(max(e.margin, e.view.StickyAt(e.sel.Head.Line)), most), min(e.margin, most)
}

// scrolled moves the caret into sight after the mouse scrolled the text.
func (e *Editor) scrolled() tea.Cmd {
	if e.hover.mouse || !e.hover.open {
		e.closeHover() // something else is under the pointer
	}
	vp, ok := e.viewport()
	if !e.follows || !ok || !e.sel.Empty() {
		return nil
	}
	at, _ := vp.CellOf(e.sel.Head)
	above, below := e.margins(&vp)
	if vp.AtTop() {
		above = 0
	}
	if vp.AtBottom() {
		below = 0
	}
	n := 0
	if at.Y < above {
		n = above - at.Y
	} else if last := vp.Rows - 1 - below; at.Y > last {
		n = last - at.Y
	}
	if n == 0 {
		return nil
	}
	goal := e.goal
	if goal < 0 {
		goal = vp.Column(e.sel)
	}
	e.Select(vp.MoveRows(e.sel, n, goal).Collapse())
	e.dismiss()
	e.keys.Moved(e, ByScroll)
	e.goal = goal
	return nil
}

// moved is run after the mouse moved the caret.
func (e *Editor) moved(bloom.Range) tea.Cmd {
	e.goal, e.history.last = -1, alone
	e.dismiss()
	e.keys.Moved(e, ByMouse)
	return nil
}

// found puts the caret at a match of the find bar.
func (e *Editor) found(m bloom.Match) tea.Cmd {
	e.Select(bloom.Range{Anchor: bloom.Pos{Line: m.Line, Col: m.Start}, Head: bloom.Pos{Line: m.Line, Col: m.End}})
	e.view.Reveal(m.Line, e.frame())
	e.show(true)
	e.keys.Moved(e, ByFind)
	return nil
}

// replace replaces the match of the find bar, or all of them.
func (e *Editor) replace(all bool, with string) tea.Cmd {
	q := e.view.Query()
	re, err := q.Compile()
	if err != nil || re == nil {
		return nil
	}
	if !all {
		m, ok := e.view.Match()
		if !ok {
			return nil
		}
		edits := e.replacements(re, m.Line, m.Line, with, q.Regexp, func(at []int) bool { return at[0] == m.Start })
		if e.Edit(edits...) {
			end := after(edits[0].From, edits[0].Text)
			e.settle(end)
			e.view.Next(end, e.frame())
			if m, ok = e.view.Match(); ok {
				e.found(m)
			}
		}
		return e.changed()
	}
	n := len(e.replaceAll(re, 0, e.buf.Len()-1, with, q.Regexp))
	e.Note(plural.Of(n, "replacement"), style.Info)
	return e.changed()
}

func (e *Editor) replaceAll(re *regexp.Regexp, from, to int, with string, expand bool) []bloom.Edit {
	edits := e.replacements(re, from, to, with, expand, nil)
	if !e.Edit(edits...) {
		return nil
	}
	return edits
}

// replacements returns the edits that replace the matches of re on the lines from from
// to to that only accepts.
func (e *Editor) replacements(re *regexp.Regexp, from, to int, with string, expand bool, only func(at []int) bool) []bloom.Edit {
	var edits []bloom.Edit
	for i := from; i <= to; i++ {
		text := e.buf.Text(i)
		for _, at := range re.FindAllStringSubmatchIndex(text, -1) {
			if only != nil && !only(at) {
				continue
			}
			s := with
			if expand {
				s = string(re.ExpandString(nil, with, text, at))
			}
			edits = append(edits, bloom.Edit{From: bloom.Pos{Line: i, Col: at[0]}, To: bloom.Pos{Line: i, Col: at[1]}, Text: s})
		}
	}
	return edits
}

// ReplaceAll replaces the matches of re on the lines from from to to with with.
// In with, $1 is the first group of the match (see [regexp.Regexp.Expand]). It returns
// how many there were.
func (e *Editor) ReplaceAll(re *regexp.Regexp, from, to int, with string) int {
	from, to = max(from, 0), min(to, e.buf.Len()-1)
	return len(e.replaceAll(re, from, to, with, true))
}

// ReplaceFirst is [Editor.ReplaceAll] for only the first match on each line.
func (e *Editor) ReplaceFirst(re *regexp.Regexp, from, to int, with string) int {
	from, to = max(from, 0), min(to, e.buf.Len()-1)
	line := -1
	edits := e.replacements(re, from, to, with, true, nil)
	edits = slices.DeleteFunc(edits, func(d bloom.Edit) bool {
		again := d.From.Line == line
		line = d.From.Line
		return again
	})
	if !e.Edit(edits...) {
		return 0
	}
	return len(edits)
}

// Ask asks for something on the line under the text, such as which line to go to, and
// runs done with the answer. Esc closes it without one.
func (e *Editor) Ask(label, answer string, done func(answer string) tea.Cmd) *Editor {
	e.dismiss()
	e.ask.open, e.ask.label, e.ask.done = true, label, done
	e.ask.in.SetValue(answer)
	e.ask.in.Focus()
	return e
}

// Asking reports whether the line under the text asks for something.
func (e *Editor) Asking() bool { return e.ask.open }

func (e *Editor) answer(ok bool) tea.Cmd {
	e.ask.open = false
	e.ask.in.Blur()
	if !ok {
		return nil
	}
	return e.ask.done(e.ask.in.Value())
}

// Note says something on the line under the text, until the next key. An empty text
// takes it away.
func (e *Editor) Note(text string, tone style.Tone) *Editor {
	e.note = note{text: text, tone: tone}
	return e
}

// AskLine asks for a line and goes to it.
func (e *Editor) AskLine() *Editor {
	return e.Ask("line", "", func(s string) tea.Cmd {
		if n, ok := number(s); ok {
			e.Go(bloom.Pos{Line: n - 1})
			e.Select(caretAt(e.firstText(n - 1)))
		} else if s != "" {
			e.Note("not a line: "+s, style.Danger)
		}
		return nil
	})
}

func number(s string) (n int, ok bool) {
	const most = 1 << 30
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' || n > most {
			return 0, false
		}
		n, ok = n*10+int(r-'0'), true
	}
	return n, ok
}

// NextProblem goes to the next diagnostic, or the one before, and reports whether there
// is one.
func (e *Editor) NextProblem(next bool) bool {
	d, ok := e.view.NextProblem(e.sel.Head, next)
	if ok {
		e.Go(d.From)
		e.Note(d.Message, d.Tone)
	}
	return ok
}

// Put is what was copied or cut last, and whether it was whole lines.
func (e *Editor) Put() (text string, lines bool) { return e.clip, e.clipLine }

// Flash shows ranges of the text in another color for a moment, such as what was copied.
func (e *Editor) Flash(rs ...bloom.Range) tea.Cmd { return e.view.Flash(rs...) }

// Keep keeps text as what was copied last, and returns the command that puts it on the
// clipboard. With lines, it's whole lines, and ends in a newline.
func (e *Editor) Keep(text string, lines bool) tea.Cmd {
	e.clip, e.clipLine = text, lines
	return tea.SetClipboard(text)
}

// Copy copies the selection, or without one, the caret's line. With cut, it also
// deletes that.
func (e *Editor) Copy(cut bool) tea.Cmd {
	if !e.sel.Empty() {
		cmd := e.Keep(e.Selected(), false)
		if cut {
			e.Delete(e.sel.From(), e.sel.To())
			return cmd
		}
		return tea.Batch(cmd, e.Flash(e.sel))
	}
	line := e.sel.Head.Line
	cmd := e.Keep(e.buf.Text(line)+"\n", true)
	if cut {
		e.DeleteLines(line, line)
		return cmd
	}
	return tea.Batch(cmd, e.Flash(bloom.Range{Anchor: bloom.Pos{Line: line}, Head: bloom.Pos{Line: line, Col: len(e.buf.Text(line))}}))
}

// pasteWait is how long the terminal has to say what's on the clipboard.
const pasteWait = 200 * time.Millisecond

type pasteMsg struct {
	id bloom.ID
	n  int
}

// Paste asks for the clipboard, and puts its text in place of the selection once it's
// there.
func (e *Editor) Paste() tea.Cmd {
	if e.readOnly {
		return nil
	}
	e.pastes++
	e.pasting = e.pastes
	msg := pasteMsg{id: e.ID(), n: e.pastes}
	wait := tea.Tick(pasteWait, func(time.Time) tea.Msg { return msg })
	if e.onPaste == nil {
		return func() tea.Msg { return msg }
	}
	return tea.Batch(e.onPaste(), wait)
}

// pasted puts text in as it is. Only its line endings change.
func (e *Editor) pasted(text string) tea.Cmd {
	e.pasting = 0
	if text == "" {
		return nil
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.Contains(text, "\n") {
		text = strings.ReplaceAll(text, "\r", "\n") // some terminals send line ends like that
	}
	if text == e.clip && e.clipLine && e.sel.Empty() {
		// A whole line goes above the caret's, wherever in it the caret is.
		p, at := bloom.Pos{Line: e.sel.Head.Line}, e.sel.Head
		if e.Edit(bloom.Edit{From: p, To: p, Text: text}) {
			e.settle(bloom.Pos{Line: at.Line + strings.Count(text, "\n"), Col: at.Col})
		}
	} else {
		from := e.sel.From()
		if e.Edit(bloom.Edit{From: from, To: e.sel.To(), Text: text}) {
			e.settle(after(from, text))
		}
	}
	e.show(false)
	e.keys.Moved(e, ByPaste)
	return e.changed()
}

// changed tells the program and the assistant, if the text changed since they were told.
func (e *Editor) changed() tea.Cmd {
	rev := e.buf.Rev()
	if rev == e.rev {
		return nil
	}
	e.rev = rev
	tell := e.tell()
	if e.onChange != nil {
		return tea.Batch(tell, e.onChange())
	}
	msg := ChangeMsg{ID: e.ID()}
	return tea.Batch(tell, func() tea.Msg { return msg })
}

// Init returns the command that starts the highlighter and tells the assistant about
// the text. Return it from the model's Init.
func (e *Editor) Init() tea.Cmd { return tea.Batch(e.view.Init(), e.tell()) }

// Update handles a message, and reports whether it was for the editor. Give it every
// message. It takes text that's pasted, and what the highlighter and the assistant
// found. It ignores keys, which reach the editor's node through [bloom.Root.Update].
func (e *Editor) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	e.frame = func() *bloom.Frame { return f }
	cmd, used := e.view.Update(msg, f)
	if used {
		return cmd, true
	}
	own, used := e.update(msg, f)
	return tea.Batch(cmd, own), used
}

func (e *Editor) update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if e.hover.mouse {
			e.closeHover() // also if the key went elsewhere
		}
		return nil, false
	case tea.PasteMsg:
		switch {
		case !e.Focused():
			return nil, false
		case e.ask.open:
			return e.ask.in.Update(msg, f)
		case e.readOnly:
			return nil, true
		}
		return e.pasted(msg.Content), true
	case tea.ClipboardMsg:
		if e.pasting == 0 || !e.Focused() {
			return nil, false
		}
		if msg.Content == "" {
			return nil, true // the wait ends with what was copied here
		}
		return e.pasted(msg.Content), true
	case pasteMsg:
		if msg.id != e.ID() {
			return nil, false
		}
		if msg.n != e.pasting {
			return nil, true
		}
		return e.pasted(e.clip), true
	}
	return e.answered(msg)
}

// HandleKey handles key press k while the editor has focus, and reports whether it used
// the key. f is the frame on screen. Use it only in a program that routes keys itself
// instead of with [bloom.Root.Update].
func (e *Editor) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	return e.view.HandleKey(k, f)
}

// handlers returns the bindings of the editor's node.
func (e *Editor) handlers(frame func() *bloom.Frame) []key.Handler {
	e.frame = frame
	if e.ask.open {
		return []key.Handler{
			key.Captures(key.CaptureAll),
			key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
				switch k.String() {
				case "enter":
					return e.done(e.answer(true)), true
				case "esc", "ctrl+c":
					return e.answer(false), true
				case "backspace":
					if e.ask.in.Value() == "" {
						return e.answer(false), true
					}
				}
				return e.ask.in.HandleKey(k, frame())
			}),
		}
	}
	hs := make([]key.Handler, 0, 64)
	if e.view.Finding() {
		hs = append(hs, key.Captures(key.CaptureNone))
	} else {
		hs = append(hs, key.Captures(e.captures()))
	}
	hs = append(hs, e.menuHandlers()...)
	for _, h := range e.keys.Handlers(e) {
		hs = append(hs, e.wrapped(h))
	}
	return hs
}

func (e *Editor) captures() key.Capture {
	if e.menuOpen() {
		return key.CaptureAll
	}
	return key.CaptureText
}

// wrapped returns h so that what follows a key does: the caret stays in sight, and the
// program is told of a change.
func (e *Editor) wrapped(h key.Handler) key.Handler {
	type was struct {
		sel  bloom.Range
		rev  uint64
		note note
	}
	before := func() was {
		w := was{sel: e.sel, rev: e.buf.Rev(), note: e.note}
		e.outside() // the mouse can have closed a fold
		e.note = note{}
		return w
	}
	after := func(w was, cmd tea.Cmd) tea.Cmd {
		if e.sel != w.sel || e.buf.Rev() != w.rev {
			e.show(false)
		}
		return e.done(cmd)
	}
	b, bound := h.Binding()
	switch {
	case bound && !h.Shows():
		return key.Do(b, func() tea.Cmd {
			w := before()
			cmd, used := h.Run()
			if !used {
				e.note = w.note
				return on.Pass
			}
			return after(w, cmd)
		}).When(h.Active)
	case h.IsFunc():
		return key.Func(func(k tea.KeyPressMsg) (tea.Cmd, bool) {
			w := before()
			cmd, used := h.Handle(k)
			if !used {
				e.note = w.note
				return cmd, false
			}
			return after(w, cmd), true
		}).When(h.Active)
	}
	return h
}

// done is run after a key did something.
func (e *Editor) done(cmd tea.Cmd) tea.Cmd {
	return tea.Batch(cmd, e.changed(), e.typed())
}
