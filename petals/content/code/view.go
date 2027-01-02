// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"image/color"
	"regexp"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/lexed"
	"bloomfx.dev/petals/internal/seek"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/media/minimap"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// View shows code. Make one with [New].
type View struct {
	id     bloom.ID
	buf    *bloom.Buffer
	pos    bloom.ViewportPos
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	extra  []key.Handler

	crlf    bool // whether every line ended in "\r\n"
	newline bool // whether the last line was ended

	// What's shown.
	title, info string
	boxed       bool
	numbers     Numbers
	first       int
	wrap        bool
	space       Whitespace
	guides      Guides
	sticky      int
	same        bool
	swatches    bool
	indent      int // how wide a level is
	messages    Messages
	under       bool // the messages are below the lines
	made        int  // how often the diagnostics were set
	minimap     Minimap
	noScrollbar bool
	lines       []Lines
	problems    []Diagnostic
	blame       func(line int) string
	blameAt     Blame
	bars        []func(line int) Bar
	folding     bool
	foldBy      func(line int) (to int, ok bool)
	// folds are those that are closed, by where they start. closed are the same without
	// those inside others.
	folds, closed []bloom.Fold

	colors  lexed.Text
	rev     uint64 // the revision of the buffer that the rest is for
	search  search
	overlay *minimap.Map

	// sel is what's selected. An editor has it point to its own caret.
	sel     *bloom.Range
	own     bloom.Range
	caret   bool
	onCaret func(bloom.Range) tea.Cmd
	from    int // the line whose number was clicked last, that shift extends from
	to      int // the last one since, while the pointer is held down
	pulling bool

	onLines func(LinesMsg) tea.Cmd
	onCopy  func(string) tea.Cmd

	onScroll func() tea.Cmd
	onPoint  func(at bloom.Pos, over bool) tea.Cmd

	focus   *bloom.Focus
	focused bool

	find     finder
	selected func(line int) []bloom.Range // nil for none
	flash    []bloom.Range
	flashes  int
	driver   func(frame func() *bloom.Frame) []key.Handler
	shape    tea.CursorShape
	shaped   bool
	foot     [2]bloom.Child

	drawn drawn
}

// Lines is a range of lines that's highlighted, such as the lines that a link
// points to. The lines are counted from 0, and To is the last one.
type Lines struct {
	From, To int
	Tone     style.Tone
}

// LinesMsg is sent when the user selects lines by their numbers, unless
// [View.OnLines] is set. Use it to make a link to them, for example.
type LinesMsg struct {
	// ID is the view's ID.
	ID bloom.ID
	// From and To are the first line and the last, counted from 0.
	From, To int
}

// drawn is what's kept to draw the next frame faster.
type drawn struct {
	marks    marker
	brackets [2]bloom.Pos // those that belong together, or both the same
	pair     pairOf
	scopes   scopes
	block    block
	same     same
	below    below
	covered  int                 // how many columns of the text's end the minimap is over
	view     func() *bloom.Frame // returns the frame on screen
	// code are the styles of the code, made to be read on the background bg.
	code   syntax.Styles
	st     *Styles
	sc     style.Scope
	bg     color.Color
	method ansi.Method // how the terminal measures text
}

// New returns a view of text, with line numbers and the default styles and keys.
// It starts focused, but shows no caret.
func New(text string) *View {
	v := &View{
		buf: &bloom.Buffer{}, keys: key.NewKeys(DefaultKeyMap()), first: 1, numbers: Absolute,
		messages: AllMessages, onCopy: tea.SetClipboard, focused: true,
	}
	v.buf.SetLiteral(true)
	v.buf.SetWordChars("_")
	v.sel = &v.own
	v.colors.Buf = v.buf
	v.search.at = -1
	v.find = newFinder(v)
	v.styles = styled.New(DefaultStyles).Finish(func(s Styles, sc style.Scope) Styles {
		v.drawn.sc = style.Scope{} // the styles were made again
		if v.boxed {
			s.Frame, s.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
			s.Scrollbar.ThumbStyle = s.Scrollbar.ThumbStyle.UnsetForeground()
		}
		return s
	})
	return v.SetID(bloom.NewID("code")).SetText(text)
}

// ID returns the view's ID, which is the ID of its node in the frame.
func (v *View) ID() bloom.ID { return v.id }

// SetID sets the view's ID, in place of the one [New] made. Use it to give the view
// an ID the program knows, for example to focus it with [bloom.Focus].
func (v *View) SetID(id bloom.ID) *View {
	v.id = id
	v.overlay = minimap.New(v.buf, v.TextID(), &v.pos).SetID(id + "/map").OnScroll(v.scrolled)
	v.find.text.SetID(id + "/find")
	v.find.with.SetID(id + "/replace")
	return v
}

// TextID returns the ID of the viewport that the text is drawn in. Use it, for
// example, for a [bloom.ScrollbarOf] drawn outside the view, or to find where the
// text is with [bloom.Frame.Viewport].
func (v *View) TextID() bloom.ID { return v.id + "/text" }

// SetText replaces the text, and scrolls to its top. It clears what's selected, the
// diagnostics, the highlighted lines and the search.
//
// The text can hold anything, since nothing in it is sent to the terminal as it is
// (see [bloom.Buffer.SetLiteral]). If every line ends in "\r\n", the carriage
// returns aren't shown. If only some do, they are, as "^M". [View.Text] has them
// either way.
func (v *View) SetText(text string) *View {
	v.newline = strings.HasSuffix(text, "\n")
	n := strings.Count(text, "\n")
	v.crlf = n > 0 && strings.Count(text, "\r\n") == n
	if v.crlf {
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	v.buf.SetContent(text)
	_, v.indent = Indent(v.buf)
	v.rev = v.buf.Rev()
	v.colors.Reset()
	v.colors.Names = nil
	v.pos, *v.sel, v.from = bloom.ViewportPos{}, bloom.Range{}, 0
	v.lines, v.problems, v.search = nil, nil, search{at: -1}
	v.setFolds(nil)
	v.mapMarks()
	return v
}

// Text returns the text, with the line endings that [View.SetText] was given.
func (v *View) Text() string {
	s := v.buf.String()
	if v.newline {
		s += "\n"
	}
	if v.crlf {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s
}

// Buffer returns the buffer that holds the text. If the program changes it, the
// colors, the diagnostics and the search keep up. Its lines have no "\r" where
// [View.CRLF] is true.
func (v *View) Buffer() *bloom.Buffer { return v.buf }

// CRLF reports whether the lines end in "\r\n". See [View.SetCRLF].
func (v *View) CRLF() bool { return v.crlf }

// SetCRLF sets whether [View.Text] ends the lines in "\r\n".
func (v *View) SetCRLF(on bool) *View { v.crlf = on; return v }

// FinalNewline reports whether the text ends in a newline.
func (v *View) FinalNewline() bool { return v.newline }

// SetFinalNewline sets whether [View.Text] ends in a newline.
func (v *View) SetFinalNewline(on bool) *View { v.newline = on; return v }

// Highlighter sets what finds the keywords, strings and so on in the text. nil, the
// default, leaves the text in one color.
//
// A [syntax.Whole] runs in the background, so return [View.Init] from the model's
// Init, and give [View.Update] every message.
func (v *View) Highlighter(h syntax.Highlighter) *View { v.colors.Use(h); return v }

// Names draws parts of the text as what they are, on top of what the highlighter found.
// It's for what a highlighter can't know, such as which names are types, that a compiler or
// a language server says. lines has the tokens of each line of the text as it was at
// revision rev (see [bloom.Buffer.Rev]), and the view keeps it. The tokens move with the
// text if it's edited. If it's too long ago to tell where they are now, Names does
// nothing. nil removes them.
func (v *View) Names(rev uint64, lines [][]syntax.Token) *View {
	v.sync()
	cs, ok := v.buf.Changes(rev)
	if !ok && rev != v.buf.Rev() {
		return v
	}
	v.colors.Names = lines
	for _, c := range cs {
		v.colors.Move(c)
	}
	return v
}

// Title sets the view's title, such as the name of the file. It goes on the top
// border of a view in a box, and otherwise on a line above the text.
func (v *View) Title(s string) *View { v.title = s; return v }

// Info sets the text at the other end of the title's line, such as the language.
func (v *View) Info(s string) *View { v.info = s; return v }

// Boxed sets whether the view is in a box, with its title and scrollbar on the
// border.
func (v *View) Boxed(on bool) *View { v.boxed = on; v.styles.Refresh(); return v }

// Numbers sets how the lines are numbered. The default is [Absolute].
func (v *View) Numbers(n Numbers) *View { v.numbers = n; return v }

// FirstLine sets the number of the first line, for a text that is a part of a file.
// The default is 1. It only changes what's shown: the lines are counted from 0
// everywhere else.
func (v *View) FirstLine(n int) *View { v.first = n; return v }

// Wrap sets whether lines wider than the view wrap. Otherwise, they scroll sideways.
// The w key switches it.
func (v *View) Wrap(on bool) *View {
	v.wrap = on
	v.pos.X = 0
	return v
}

// Wraps reports whether the lines wrap.
func (v *View) Wraps() bool { return v.wrap }

// Whitespace sets which spaces, tabs and line ends are shown. The default is
// [HideWhitespace]. The s key switches between it and [AllWhitespace].
//
// Characters that can hide something are always shown, whatever this is set to. A
// space without a width is drawn as "<200b>", for example.
func (v *View) Whitespace(w Whitespace) *View { v.space = w; return v }

// ToggleWhitespace switches between [AllWhitespace] and [HideWhitespace], as the s key
// does.
func (v *View) ToggleWhitespace() *View {
	if v.space == AllWhitespace {
		return v.Whitespace(HideWhitespace)
	}
	return v.Whitespace(AllWhitespace)
}

// CodeStyle returns the style of code of kind k as it was last drawn, to draw something
// else like it, such as a list of functions.
func (v *View) CodeStyle(k syntax.Kind) lipgloss.Style { return v.drawn.code.Of(k) }

// Guides sets which lines are drawn down from where blocks are indented. The default is
// [NoGuides].
func (v *View) Guides(g Guides) *View { v.guides = g; return v }

// TabWidth sets how many columns wide a tab is, from 1 to 16. The default is 4.
func (v *View) TabWidth(columns int) *View {
	v.buf.SetTabWidth(columns)
	_, v.indent = Indent(v.buf)
	v.drawn.block, v.drawn.scopes = block{}, scopes{}
	return v
}

// Sticky keeps the first lines of the blocks that the top of the text is in, such as those
// of the function and the loop around it, in sight above it, up to lines of them. A click
// on one goes there. The default is 0, for none.
func (v *View) Sticky(lines int) *View { v.sticky = max(lines, 0); return v }

// StickyAt returns how many lines [View.Sticky] can keep above line when it's in sight. An
// editor scrolls so that they don't hide the caret.
func (v *View) StickyAt(line int) int {
	if v.sticky == 0 {
		return 0
	}
	return min(len(v.Scopes(line)), v.sticky)
}

// HighlightWord sets whether the other uses of the word at the caret are highlighted. It
// needs a caret (see [View.Caret]).
func (v *View) HighlightWord(on bool) *View { v.same = on; return v }

// Swatches sets whether colors that are written in the text, such as #ff8800, are drawn on
// themselves.
func (v *View) Swatches(on bool) *View { v.swatches = on; return v }

// HighlightLines highlights ranges of lines, in place of those before. They move
// with the text if it's edited. Where they overlap, the last one is on top.
func (v *View) HighlightLines(ranges ...Lines) *View { v.lines = slices.Clone(ranges); return v }

// Blame shows what fn returns for a line at the right of it, in a soft color, for example
// who last changed it and when. It gives way to the text, and to the message of a problem.
// By default, that's only for the caret's line (see [View.BlameAt]). It can be empty. A
// nil fn removes it.
func (v *View) Blame(fn func(line int) string) *View { v.blame = fn; return v }

// BlameAt sets which lines have what [View.Blame] says about them. The default is
// [CaretBlame].
func (v *View) BlameAt(b Blame) *View { v.blameAt = b; return v }

// Bars shows a bar beside each line for what fn returns for it, such as whether the
// tests run it, or whether it was changed since the last commit. Each fn has a column
// of its own. Without any, there are no bars.
func (v *View) Bars(fns ...func(line int) Bar) *View { v.bars = slices.Clone(fns); return v }

// Diagnostics shows what's wrong with the code, in place of what was shown before.
// They move with the text if it's edited.
func (v *View) Diagnostics(ds ...Diagnostic) *View {
	v.problems = nil
	return v.DiagnosticsOf("", ds...)
}

// DiagnosticsOf is [View.Diagnostics] for when several have something to say, such as a
// compiler and a spell checker. It only replaces what owner said before, which is any name.
func (v *View) DiagnosticsOf(owner string, ds ...Diagnostic) *View {
	v.sync()
	v.made++
	v.problems = slices.DeleteFunc(v.problems, func(d Diagnostic) bool { return d.owner == owner })
	for _, d := range ds {
		d.owner = owner
		v.problems = append(v.problems, d)
	}
	slices.SortStableFunc(v.problems, func(a, b Diagnostic) int { return a.From.Compare(b.From) })
	v.mapMarks()
	return v
}

// Problems returns the diagnostics, in the order they are in the text, at the
// positions they've moved to. The result must not be changed, and is valid until the text
// or the diagnostics change.
func (v *View) Problems() []Diagnostic { v.sync(); return v.problems }

// Messages sets which of the diagnostics have their message after the end of their
// line, or below it (see [View.MessagesBelow]). The default is [AllMessages].
func (v *View) Messages(m Messages) *View { v.messages = m; return v }

// Minimap sets whether an overview of the text is shown, and where. It leaves when
// the view is too narrow for it. The default is [NoMinimap].
func (v *View) Minimap(m Minimap) *View { v.minimap = m; return v }

// Map returns the minimap, to set how it looks. The view gives it the marks of the
// search and the diagnostics.
func (v *View) Map() *minimap.Map { return v.overlay }

// HideScrollbar sets whether the scrollbar is left out, for example to place a
// [bloom.ScrollbarOf] [View.TextID] somewhere else.
func (v *View) HideScrollbar(hide bool) *View { v.noScrollbar = hide; return v }

// Styles sets how the view looks, whatever the theme.
func (v *View) Styles(s Styles) *View { v.styles.Set(s); return v }

// StylesFunc sets fn to return the view's styles for the theme and the layer it's
// drawn on (see [bloom.Context.Theme]). fn runs each time the view is drawn. If the
// styles are slow to make, keep them until what they're made from changes.
func (v *View) StylesFunc(fn func(sc style.Scope) Styles) *View { v.styles.Func(fn); return v }

// KeyMap sets the keys the view handles while it has focus.
func (v *View) KeyMap(km KeyMap) *View { v.keys.Set(km); return v }

// Rebind has the view look its keys up in lk by their IDs, for example in the
// user's keymap.
func (v *View) Rebind(lk key.Lookup) *View {
	v.keys.Use(lk)
	v.find.keys.Use(lk)
	v.find.text.Rebind(lk)
	v.find.with.Rebind(lk)
	return v
}

// Keys sets the program's own handlers on the view's node, after the view's own.
// They get keys only while the view has focus.
func (v *View) Keys(hs ...key.Handler) *View { v.extra = hs; return v }

// OnLines sets fn to run when the user selects lines by their numbers. Without it,
// the view sends a [LinesMsg].
func (v *View) OnLines(fn func(LinesMsg) tea.Cmd) *View { v.onLines = fn; return v }

// OnScroll sets fn to run after the user scrolled the text with the wheel, the scrollbar
// or the minimap. An editor uses it to keep the caret in sight.
func (v *View) OnScroll(fn func() tea.Cmd) *View { v.onScroll = fn; return v }

// OnPoint sets fn to run as the mouse moves over the text, with the position of the
// character that's under the pointer. over is false where there's none, such as past the
// end of a line, and once the pointer leaves the text. A nil fn turns it off, and then the
// terminal isn't asked to report the mouse while no button is down.
func (v *View) OnPoint(fn func(at bloom.Pos, over bool) tea.Cmd) *View { v.onPoint = fn; return v }

func (v *View) scrolled(bloom.ViewportPos) tea.Cmd {
	if v.onScroll == nil {
		return nil
	}
	return v.onScroll()
}

// OnCopy sets fn to run with the text to copy, in place of [tea.SetClipboard], which
// asks the terminal to copy it. A nil fn restores the default.
func (v *View) OnCopy(fn func(text string) tea.Cmd) *View {
	if fn == nil {
		fn = tea.SetClipboard
	}
	v.onCopy = fn
	return v
}

// Caret makes the view show a caret at the Head of sel, for editing the text of
// [View.Buffer]. The line it's on is highlighted, and so is the bracket that matches
// the one beside it. The mouse changes sel, and then runs fn. An editor uses this,
// such as [bloomfx.dev/petals/input/editor]. A nil sel removes the caret.
func (v *View) Caret(sel *bloom.Range, fn func(sel bloom.Range) tea.Cmd) *View {
	v.sel, v.caret, v.onCaret = sel, sel != nil, fn
	if sel == nil {
		v.sel = &v.own
	}
	return v
}

// Driver sets fn to return the view's key bindings, in place of those of its
// [KeyMap], for an editor. frame returns the frame on screen. While the find bar is
// typed in, the keys go there first.
func (v *View) Driver(fn func(frame func() *bloom.Frame) []key.Handler) *View {
	v.driver = fn
	return v
}

// CursorShape sets the shape of the caret, in place of that of [Styles.Cursor]. For
// example, it tells the modes of an editor apart.
func (v *View) CursorShape(shape tea.CursorShape) *View {
	v.shape, v.shaped = shape, true
	return v
}

// Selected draws ranges of the text as selected, besides the [View.Selection]. Use it
// for an editor that can select more than one, or for a moment, to show what was
// copied. It replaces what [View.SelectedOn] set.
func (v *View) Selected(rs ...bloom.Range) *View {
	rs = slices.Clone(rs)
	return v.SelectedOn(func(int) []bloom.Range { return rs })
}

// SelectedOn is [View.Selected] for when there can be a great many ranges, such as one
// for each line of a long text. fn returns those on a line, counted from 0, and only
// runs for the lines that are drawn. What's outside of the line isn't drawn, and the
// view doesn't change the slice. A nil fn removes them.
func (v *View) SelectedOn(fn func(line int) []bloom.Range) *View { v.selected = fn; return v }

// selectedOn returns the ranges that can be on a line.
func (v *View) selectedOn(line int) []bloom.Range {
	if v.selected == nil {
		return nil
	}
	return v.selected(line)
}

// flashFor is how long [View.Flash] shows something.
const flashFor = 180 * time.Millisecond

// flashMsg ends a flash.
type flashMsg struct {
	id bloom.ID
	n  int
}

// Flash draws ranges of the text in [Styles.Flash] for a moment, such as what was copied.
// It returns the command that ends that.
func (v *View) Flash(rs ...bloom.Range) tea.Cmd {
	v.flashes++
	v.flash = slices.Clone(rs)
	msg := flashMsg{id: v.id, n: v.flashes}
	return tea.Tick(flashFor, func(time.Time) tea.Msg { return msg })
}

// Foot sets what goes on the bottom border of a view in a box, at its start and its
// end, and otherwise on a line under the text. Each can be nil. Use it, for example,
// for a status or a prompt.
func (v *View) Foot(start, end bloom.Child) *View { v.foot = [2]bloom.Child{start, end}; return v }

// FocusFrom has the view take its focus from f, the model's focus. The view is
// focused while f has its ID. This also makes its node focusable, so [bloom.Root]
// routes keys to it only while it's focused, and a click focuses it if the Root has
// [bloom.WithFocus].
//
// Without it, the view keeps its own focus, which only [View.Focus] and [View.Blur]
// change.
func (v *View) FocusFrom(f *bloom.Focus) *View {
	v.focus = f
	v.focusFind()
	return v
}

// Focus focuses the view.
func (v *View) Focus() tea.Cmd {
	if v.focus != nil {
		v.focus.Set(v.id)
	}
	v.focused = true
	v.focusFind()
	return nil
}

// Blur takes the focus from the view.
func (v *View) Blur() {
	if v.focus != nil && v.focus.Is(v.id) {
		v.focus.Clear()
	}
	v.focused = false
	v.focusFind()
}

// Focused reports whether the view has focus.
func (v *View) Focused() bool {
	if v.focus != nil {
		return v.focus.Is(v.id)
	}
	return v.focused
}

// Pos returns where the view is scrolled to.
func (v *View) Pos() bloom.ViewportPos { return v.pos }

// ScrollTo scrolls to pos.
func (v *View) ScrollTo(pos bloom.ViewportPos) *View { v.pos = pos; return v }

// Reveal scrolls to line, unless it's in sight in f, the frame on screen. Lines are
// counted from 0. Without a frame, line goes to the top. A fold that it's in opens.
func (v *View) Reveal(line int, f *bloom.Frame) *View {
	if v.hidden(line) {
		v.Unfold(line)
	}
	if vp, ok := v.Viewport(f); ok {
		v.pos = vp.Reveal(line)
		return v
	}
	v.pos = bloom.ViewportPos{Line: max(line, 0)}
	return v
}

// Viewport returns the viewport that the text is in, as it is in f, the frame on screen,
// to find where something is drawn, or where to scroll to. It has what was folded and
// where it was scrolled to since. There's none before the first frame.
func (v *View) Viewport(f *bloom.Frame) (vp bloom.ViewportView, ok bool) {
	if f == nil {
		return vp, false
	}
	if vp, ok = f.Viewport(v.TextID()); !ok {
		return vp, false
	}
	v.sync()
	vp.Pos = v.pos
	vp = vp.WithInsets(v.messagesBelow(v.drawn.below.of.width).insets)
	return vp.WithFolds(v.closed), true
}

// Selection returns the range that's selected.
func (v *View) Selection() bloom.Range { return *v.sel }

// Select selects r.
func (v *View) Select(r bloom.Range) *View {
	r.Anchor, r.Head = v.buf.Clamp(r.Anchor), v.buf.Clamp(r.Head)
	*v.sel = r
	return v
}

// Search marks the matches of re, and finds how many there are. nil ends the search.
// [View.Next] goes to a match.
func (v *View) Search(re *regexp.Regexp) *View { return v.searchFor(re, seek.Needle{}) }

func (v *View) searchFor(re *regexp.Regexp, n seek.Needle) *View {
	v.search = search{re: re, needle: n, at: -1}
	v.sync()
	v.search.find(v.buf)
	v.mapMarks()
	return v
}

// Matches returns which match the last [View.Next] or [View.Prev] went to, counted
// from 1, and how many there are. at is 0 before that, or if the match was edited.
// The search stops at 10,000 matches.
func (v *View) Matches() (at, n int) {
	v.sync()
	return v.search.at + 1, len(v.search.found)
}

// Match returns the match that the last [View.Next] or [View.Prev] went to, and
// whether there is one.
func (v *View) Match() (bloom.Match, bool) {
	v.sync()
	if v.search.at < 0 {
		return bloom.Match{}, false
	}
	return v.search.found[v.search.at], true
}

// Next goes to the first match of the search after p, or the first of all after the
// last one, and reports whether there's a match. f is the frame on screen, to scroll
// to the match if it's not in sight.
func (v *View) Next(p bloom.Pos, f *bloom.Frame) bool { return v.goTo(p, true, f) }

// Prev goes to the last match before p, or the last of all before the first one.
func (v *View) Prev(p bloom.Pos, f *bloom.Frame) bool { return v.goTo(p, false, f) }

func (v *View) goTo(p bloom.Pos, next bool, f *bloom.Frame) bool {
	v.sync()
	if !v.search.step(p, next) {
		return false
	}
	v.Reveal(v.search.found[v.search.at].Line, f)
	return true
}

// sync brings what goes with the text up to the buffer's current revision.
func (v *View) sync() {
	rev := v.buf.Rev()
	if rev == v.rev {
		return
	}
	cs, ok := v.buf.Changes(v.rev)
	v.rev = rev
	if !ok {
		v.colors.Reset()
		v.colors.Names = nil
		v.setFolds(nil)
		v.search.find(v.buf)
		for i := range v.problems {
			d := &v.problems[i]
			d.From, d.To = v.buf.Clamp(d.From), v.buf.Clamp(d.To)
		}
		v.mapMarks()
		return
	}
	for _, c := range cs {
		from, to, end := c.Span()
		v.colors.Changed(from.Line, to.Line, end.Line)
		v.colors.Move(c)
		v.search.changed(from.Line, to.Line, end.Line)
		v.moveFolds(c)
		for i := range v.problems {
			d := &v.problems[i]
			r := c.MapRange(bloom.Range{Anchor: d.From, Head: d.To})
			d.From, d.To = r.Anchor, r.Head
		}
		for i := range v.lines {
			l := &v.lines[i]
			l.From, l.To = c.MapAfter(bloom.Pos{Line: l.From}).Line, c.Map(bloom.Pos{Line: l.To}).Line
		}
	}
	v.colors.Dirty()
	v.search.update(v.buf)
	v.mapMarks()
}
