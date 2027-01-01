// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"cmp"
	"image"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/bloom/internal/linebuf"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// DefaultWheelStep is how many rows, or columns, a step of the mouse wheel
// scrolls by default. It applies to a viewport given
// [ViewportNode.OnScroll], and to a component that scrolls by
// [Context.WheelStep]. [WithWheelStep] changes it for a Root.
const DefaultWheelStep = 3

// ViewportNode shows as many lines of a [Buffer] as fit, from a position
// kept in the model. Build one with [Viewport].
type ViewportNode struct {
	meta

	buf       *Buffer
	pos       ViewportPos
	wrap      WrapMode
	follow    bool
	gutters   []gutter
	folds     []Fold
	insets    []Inset
	inset     func(i int) Child // what inset i shows
	marks     func(line int, text string) []Mark
	lineStyle func(line int) lipgloss.Style
	lineEnd   func(line, width int) string
	special   string // the style of the codes for characters that can't be shown
	style     string // the escape sequence of Style's colors and attributes
	onScroll  func(pos ViewportPos) tea.Cmd
	trusted   bool
	caret     *Range
	onCaret   func(sel Range) tea.Cmd
	selText   func(from, to Pos) string
	cursor    *tea.Cursor
	wheel     int // rows, or columns, per step of the wheel; 0 uses the Root's step
}

// Viewport returns a viewport showing the lines of buf. It starts at the
// first line until it is given a position with [ViewportNode.At].
//
// It lays out and draws only the lines in sight, however many the buffer
// holds. A log of a million lines costs no more to draw than one that fills
// the screen, and little more to append to.
//
// Its natural size is as wide as its widest line and as tall as its lines,
// wrapped. It is usually placed where it fills the space it is given, for
// example in a [Fill] slot or a [Box].
//
// [Frame.Viewport] reports where a frame showed it scrolled to, and gives
// the positions to move it to from there. [ScrollbarOf] its ID makes a
// scrollbar for it, and [ViewportNode.OnScroll] scrolls it with the mouse.
func Viewport(buf *Buffer) ViewportNode {
	return ViewportNode{buf: buf, special: faintSGR}
}

// ViewportPos is where a [Viewport] is scrolled to. It holds the line at the
// top and, when lines wrap, how many of that line's rows are above the top.
// The same text therefore stays at the top when the width changes.
//
// Keep it in the model, and set it from what [Frame.Viewport] and
// [ViewportNode.OnScroll] give. Those positions are already clamped to the
// lines there are.
type ViewportPos struct {
	// Line is the line at the top. A line past the last one, as in
	// [ViewportEnd], shows the last lines.
	Line int
	// Row is how many rows of Line are above the top, when it wraps. The rows
	// of [ViewportNode.Insets] after a line are counted as its own, after
	// those of its text. Those above the first line are its first rows.
	Row int
	// X is how many columns the lines are scrolled sideways, when they do
	// not wrap.
	X int
}

// ViewportEnd is the position of a [Viewport] scrolled to its end, with its
// last line at the bottom. A viewport at this position stays at the end as
// lines are appended. See [ViewportNode.Follow].
var ViewportEnd = ViewportPos{Line: math.MaxInt}

// String returns "end" for [ViewportEnd]. Otherwise it returns the
// position's Line, Row and X, all counted from 0, for example "120:0:0".
func (p ViewportPos) String() string {
	if p.AtEnd() {
		return "end"
	}
	return strconv.Itoa(p.Line) + ":" + strconv.Itoa(p.Row) + ":" + strconv.Itoa(p.X)
}

// AtEnd reports whether p is the end of a viewport, like [ViewportEnd],
// rather than one of its lines.
func (p ViewportPos) AtEnd() bool { return p.Line == math.MaxInt }

// At sets where the viewport is scrolled to. A position past the end shows
// the last lines. The viewport never leaves space below its last line while
// there are lines above its top to fill it.
func (n ViewportNode) At(pos ViewportPos) ViewportNode { n.pos = pos; return n }

// WrapMode is how a [Viewport] fits lines wider than it is.
type WrapMode uint8

const (
	// WrapNone does not wrap lines. They are cut off at the viewport's right
	// edge, and scrolled sideways with [ViewportPos.X]. It is the default.
	WrapNone = WrapMode(linebuf.None)
	// WrapWords wraps lines at the spaces between words, and after hyphens,
	// like a [Text]. It breaks a word only when the word is wider than the
	// viewport.
	WrapWords = WrapMode(linebuf.Words)
	// WrapChars wraps lines at the viewport's width, even inside a word.
	WrapChars = WrapMode(linebuf.Chars)
)

var wrapModeNames = [...]string{"none", "words", "chars"}

// String returns the mode's name, such as "words".
func (m WrapMode) String() string {
	if int(m) < len(wrapModeNames) {
		return wrapModeNames[m]
	}
	return "wrap(" + strconv.Itoa(int(m)) + ")"
}

// styleSGR returns the escape sequence that sets the colors and attributes
// of style, or "" for a style that sets none. The sequence is cached in c
// when c is not nil.
func styleSGR(c *linebuf.SGRs, style lipgloss.Style) string {
	s := cellStyle(style)
	if linebuf.ZeroStyle(&s) {
		return ""
	}
	return c.Of(&s)
}

// Wrap sets how lines wider than the viewport are fitted to it. The default
// is [WrapNone].
func (n ViewportNode) Wrap(mode WrapMode) ViewportNode { n.wrap = mode; return n }

// Follow keeps the viewport at its end as lines are appended, for as long as
// it is at its end, as a terminal or tail -f does.
//
// When the wheel or a method of [ViewportView] scrolls to the end, the
// position given is [ViewportEnd], which stays at the end as lines are
// appended. Once scrolled away from the end, the viewport stays where it is.
// Start it at ViewportEnd to follow from the start.
func (n ViewportNode) Follow() ViewportNode { n.follow = true; return n }

// GutterRow is a row of a [Viewport] that a gutter is drawn beside.
type GutterRow struct {
	// Line is the line the row shows. It is -1 for a row below the last
	// line, which shows no line.
	Line int
	// Continued is set for a row after the first of a line that wraps.
	Continued bool
	// Lines is how many lines the buffer has, for example to size line
	// numbers.
	Lines int
}

// gutter is a column drawn beside a viewport's lines.
type gutter struct {
	width   int
	fn      func(GutterRow) string
	numbers string // the style of the line numbers, as an escape sequence; used when lines is set
	lines   bool
}

// Gutter draws a column width cells wide on the left of the lines. fn
// returns what to show in it beside each row in sight, for example a marker
// for a changed line or a breakpoint. Text wider than the gutter is cut off.
//
// The column runs the viewport's full height. fn is also called for the rows
// below the last line, with a Line of -1, so that it can continue the
// gutter's background or draw a "~".
//
// Gutters are drawn left to right in the order given, and take their space
// from the lines.
func (n ViewportNode) Gutter(width int, fn func(row GutterRow) string) ViewportNode {
	if width <= 0 || fn == nil {
		return n
	}
	n.gutters = append(slices.Clip(n.gutters), gutter{width: width, fn: fn})
	return n
}

// LineNumbers draws the number of each line, counted from 1, in a gutter on
// the left. The gutter is as wide as the largest number plus a space, and is
// drawn in style's colors and attributes. Rows that continue a wrapped line,
// and rows below the last line, show no number but are still drawn in style.
func (n ViewportNode) LineNumbers(style lipgloss.Style) ViewportNode {
	n.gutters = append(slices.Clip(n.gutters), gutter{numbers: styleSGR(nil, style), lines: true})
	return n
}

// Fold hides lines of a [Viewport]: those after From, up to and with To. From is still
// shown, and stands for them. See [ViewportNode.Folds].
type Fold struct{ From, To int }

// Folds hides the lines of folds. They can be in any order, and inside each other. The
// viewport then scrolls, and moves the caret, as if those lines weren't there. They are
// still in the buffer, so they're searched, and copied with what's around them.
//
// To show that there's more, draw a sign beside the lines with [ViewportNode.Gutter], or
// say how many there are after From with [ViewportNode.LineEnd].
//
// A position in a fold is shown at the end of its From, and so is a caret there. A program
// usually opens the fold if it moves the caret into one, for example to a match of a
// search. The buffer's changes don't move folds. Use [Change.Map] for that.
func (n ViewportNode) Folds(folds []Fold) ViewportNode { n.folds = folds; return n }

// Inset is rows of a [Viewport] that show something other than the buffer's lines, between
// two of them. See [ViewportNode.Insets].
type Inset struct {
	// After is the line that the inset is below. One with -1 is above the first line.
	After int
	// Rows is how tall it is. One without any isn't shown.
	Rows int
}

// Insets puts rows between the lines that aren't in the buffer, for example a message below
// the line it's about. show returns what inset i of insets shows. Insets after the same line
// go in the order given.
//
// What's shown is a node like any other, as wide as the viewport with its gutters, so it can
// take the mouse and the focus, and be animated. It stays where it is when the lines are
// scrolled sideways. show runs only for the insets in sight.
//
// The viewport scrolls through insets row by row, but a caret steps over them, and they
// aren't searched, selected, or copied. A press on one doesn't move the caret. An inset
// after a line that a fold hides isn't shown, and neither is one in a viewport of an empty
// buffer. The buffer's changes don't move insets. Use [Change.Map] for that.
//
// Rows has to be known before the inset is laid out, since the scrollbar counts those out of
// sight too. To wrap a text in one, work out its height for the width it gets. What's taller
// is cut off.
func (n ViewportNode) Insets(insets []Inset, show func(i int) Child) ViewportNode {
	n.insets, n.inset = insets, show
	return n
}

// Mark is part of a line drawn in a style of its own, for example a match of
// a search. The function given to [ViewportNode.Marks] returns the marks of
// a line.
type Mark struct {
	// Start and End are the bytes of the line's text to mark, with End
	// exclusive. [regexp.Regexp.FindAllStringIndex] gives them in this form
	// for the text the function is given.
	Start, End int
	// Style holds the colors and attributes drawn over the marked text.
	Style lipgloss.Style
	// Text, if it isn't "", is drawn in place of the marked text, for example
	// an arrow for a tab or dots for spaces. It is cut, or padded with spaces,
	// to the cells of the text it is drawn over, so nothing else moves. Only
	// what is drawn changes: a caret, a search, and a copy still see the
	// buffer's text. Escape sequences in it are not kept.
	Text string
}

// Marks draws parts of lines in styles of their own, for example the matches
// of a search. fn returns the marks of a line. A mark that overlaps one
// before it is not drawn.
//
// fn is called for each line in sight as it is drawn, so lines out of sight
// cost nothing. It is given the line's text without styles, as [Buffer.Text]
// returns it.
func (n ViewportNode) Marks(fn func(line int, text string) []Mark) ViewportNode {
	n.marks = fn
	return n
}

// LineEnd draws text after the end of lines, for example a message about the
// line, or a sign for the line break. The text is not part of the buffer: a
// caret can't enter it, and it is not selected or copied.
//
// fn returns the text for a line, which may hold styles, or "" for none. It is
// given how many cells are left for it, up to the viewport's right edge, and
// text wider than that is cut off. fn is called only for lines whose end is in
// sight and that leave a cell or more.
func (n ViewportNode) LineEnd(fn func(line, width int) string) ViewportNode {
	n.lineEnd = fn
	return n
}

// Unprintable sets the style of the codes that a literal buffer draws for
// characters that can't be shown, such as "^[". It is drawn over the styles of
// the text around them. By default they are faint. See [Buffer.SetLiteral].
func (n ViewportNode) Unprintable(style lipgloss.Style) ViewportNode {
	n.special = styleSGR(nil, style)
	return n
}

// MarkMatches returns a function for [ViewportNode.Marks] that marks every
// match of re in style. A nil re marks nothing.
func MarkMatches(re *regexp.Regexp, style lipgloss.Style) func(line int, text string) []Mark {
	if re == nil {
		return nil
	}
	return func(_ int, text string) []Mark {
		locs := re.FindAllStringIndex(text, -1)
		if len(locs) == 0 {
			return nil
		}
		marks := make([]Mark, len(locs))
		for i, l := range locs {
			marks[i] = Mark{Start: l[0], End: l[1], Style: style}
		}
		return marks
	}
}

// Style draws the viewport's lines, and the rows below them, in the colors
// and attributes of style. The lines' own styles, those of
// [ViewportNode.LineStyle], and marks are drawn over it. Its padding,
// borders, and margins are not drawn. Put the viewport in a [Box] for those.
func (n ViewportNode) Style(style lipgloss.Style) ViewportNode {
	n.style = styleSGR(nil, style)
	return n
}

// LineStyle draws each line in sight in the colors and attributes of the
// style fn returns for it, for example to show the line under a cursor. The
// style covers the whole width of the viewport, and the line's own styles
// and marks are drawn over it. fn is called only for lines in sight.
func (n ViewportNode) LineStyle(fn func(line int) lipgloss.Style) ViewportNode {
	n.lineStyle = fn
	return n
}

// Trusted keeps the escape sequences in the buffer's lines, and in the text
// of its gutters, that are written to the terminal as they are rather than
// drawn. These are APC, DCS, SOS and PM commands, for example images.
// [TextNode.Trusted] does the same for a [Text]. Each sequence is drawn with
// the row that holds the glyph after it, or the last glyph of its line.
//
// Mark the viewport trusted only when the program made all of what it shows.
func (n ViewportNode) Trusted() ViewportNode { n.trusted = true; return n }

// OnScroll scrolls the viewport with the mouse wheel. It runs fn with the
// position to scroll to, for the model to keep and give to
// [ViewportNode.At].
//
// A step of the wheel scrolls by the Root's [WithWheelStep], which is three
// rows by default, or as many columns sideways. [ViewportNode.WheelStep]
// replaces that for this viewport.
//
// A step that doesn't move the viewport, because it is at its edge or all of
// its text is in sight, doesn't run fn. The step goes to the [on.Scroll]
// handler of the node around the viewport instead, for example the form that
// a one-line input is in.
//
// A [ScrollbarOf] the viewport also runs fn when it is dragged, unless it
// has an OnScroll of its own. Selecting text runs fn too, to scroll the
// viewport while the pointer is held past its edge.
func (n ViewportNode) OnScroll(fn func(pos ViewportPos) tea.Cmd) ViewportNode {
	n.onScroll = fn
	return n
}

// WheelStep sets how many rows, or columns sideways, a step of the mouse
// wheel scrolls the viewport. It replaces the Root's [WithWheelStep], and
// applies only with [ViewportNode.OnScroll]. Zero or less uses the Root's.
func (n ViewportNode) WheelStep(rows int) ViewportNode { n.wheel = max(rows, 0); return n }

// Caret makes the viewport an editing surface. sel is the range selected in
// its buffer, with the caret at its Head, and is kept in the model.
//
// The mouse writes sel, as it does the range of an [Editable]:
//
//   - A press puts the caret before the character under the pointer. With
//     shift held, it moves the Head there and keeps the Anchor.
//   - A drag moves the Head.
//   - A double click selects the word, found in the buffer's text as
//     [WithWordChars] describes.
//   - A triple click selects the line.
//
// The viewport reads sel whenever it is drawn, and [Root.Selection] reads it
// whenever it is called. A range that the program changes with the keyboard
// is therefore seen in the same Update.
//
// A press past the end of a row that its line wraps after leaves the caret
// at the end of that row, with [Range.EndOfRow] set, rather than at the
// start of the next row.
//
// A range that holds text is drawn as the selection, and is the only
// selection on the screen. [Root.CopySelection] copies it and leaves it,
// [Root.ClearSelection] collapses it to its Head, and [Root.SelectAll],
// given the viewport's ID, selects all of the buffer. The viewport is
// selectable without [ViewportNode.Selectable], and dragging past its edge
// scrolls it through [ViewportNode.OnScroll].
//
// The lines are laid out one column narrower than the viewport, whether they
// wrap or scroll sideways. The last column is kept for the caret, so that
// the caret has a cell at the end of a full line. An empty buffer has the
// caret at its top-left, and takes edits as one empty line.
//
// The program must keep the range up to date as it edits the buffer, with
// the [Change] each edit returns. For example, it can put the caret at
// [Change.End] after typing. A range out of the buffer's bounds is clamped
// where it is drawn and read. The methods of [ViewportView] move the caret
// by the rows the lines wrap to, to the ends of rows, and by pages, and keep
// it in sight.
//
// When the viewport changes size, for example with the terminal, a caret
// that was in sight is kept in sight, by scrolling as little as possible.
// The viewport then stays there while the model asks for the same position
// as before. [ViewportView.Pos] in [Frame.Viewport] holds where it went, to
// scroll from.
func (n ViewportNode) Caret(sel *Range) ViewportNode { n.caret = sel; return n }

// OnCaret runs fn when the mouse moves the caret or changes what is
// selected, after the range given to [ViewportNode.Caret] is written. Use
// it, for example, to forget the column kept while moving up and down. fn's
// command is run as the mouse event's.
func (n ViewportNode) OnCaret(fn func(sel Range) tea.Cmd) ViewportNode {
	n.onCaret = fn
	return n
}

// SelectionText sets a function that returns the text of a selection in the
// viewport, in place of the buffer's own text. Use it where the buffer shows
// something short for a longer text, for example a label for a file. Without
// it, the text is that of [Buffer.TextIn].
//
// fn is given the start and the end of what is selected in the viewport,
// clamped to the buffer. [Root.Selection], [Root.CopySelection], and
// [SelectionMsg] all give the text it returns, for a selection made with the
// mouse and for the range of a [ViewportNode.Caret]. A block selected with alt
// held is read from the cells on the screen, without fn.
//
// The text is cached until the selection changes or the buffer is edited, so
// fn must return the same text for the same range until then.
func (n ViewportNode) SelectionText(fn func(from, to Pos) string) ViewportNode {
	n.selText = fn
	return n
}

// Cursor shows the terminal cursor at the caret while the caret is in sight,
// in c's shape and color. The caret is the Head of the range given to
// [ViewportNode.Caret]. The position of c is not used. Cursor does nothing
// without a caret.
//
// Where a line wraps, the range's EndOfRow decides which side of the wrap
// the cursor is drawn on, as in [ViewportView.CaretCell]. Which cursor is
// shown when there are several follows the rules of [TextNode.Cursor].
func (n ViewportNode) Cursor(c *tea.Cursor) ViewportNode { n.cursor = c; return n }

// gutterWidth returns how many cells gutters take in total, beside a buffer
// with the given number of lines.
func gutterWidth(gutters []gutter, lines int) int {
	w := 0
	for i := range gutters {
		w += gutters[i].size(lines)
	}
	return w
}

func (g *gutter) size(lines int) int {
	if g.lines {
		return len(strconv.Itoa(max(lines, 1))) + 1
	}
	return g.width
}

// text returns what gutter g, which is w cells wide, shows beside row.
func (g *gutter) text(row GutterRow, w int) string {
	if !g.lines {
		return g.fn(row)
	}
	var b strings.Builder
	b.Grow(w + len(g.numbers) + len(ansi.ResetStyle))
	b.WriteString(g.numbers)
	if row.Continued || row.Line < 0 {
		b.WriteString(strings.Repeat(" ", w))
	} else {
		num := strconv.Itoa(row.Line + 1)
		b.WriteString(strings.Repeat(" ", max(w-1-len(num), 0)))
		b.WriteString(num)
		b.WriteByte(' ')
	}
	if g.numbers != "" {
		b.WriteString(ansi.ResetStyle)
	}
	return b.String()
}

// ViewportView is where a [Viewport] was scrolled to in a frame, and how big
// it was. [Frame.Viewport] returns it. Its methods return the positions to
// scroll to from there, to give to [ViewportNode.At]:
//
//	case "pgdown":
//		v, _ := m.ui.Frame().Viewport(paneLog)
//		m.pos = v.PageDown()
//
// The methods use the rows of the buffer as it is when they are called. A
// view kept from before lines were appended still scrolls through the new
// lines.
type ViewportView struct {
	// Pos is where the viewport was scrolled to, clamped to its lines, or
	// [ViewportEnd] while it followed its end. Keep it as the position to
	// scroll from.
	Pos ViewportPos
	// First is the line at the top. It is set even when Pos is ViewportEnd,
	// which does not say which line that is.
	First int
	// Row is how many rows were above the top, which is the viewport's
	// scroll offset in rows.
	Row int
	// Rows is how many rows tall the viewport was.
	Rows int
	// TotalRows is how many rows all of the lines took, wrapped.
	TotalRows int
	// Lines is how many lines the buffer had.
	Lines int
	// Width is how many columns wide the lines were shown in. It leaves out
	// the gutters, and the column kept for the caret of a viewport given
	// [ViewportNode.Caret].
	Width int
	// Widest is how many columns the widest line took.
	Widest int

	buf    *Buffer
	method ansi.Method
	wrap   WrapMode
	folds  *linebuf.Folds
	insets *linebuf.Insets
	follow bool
	gutter int  // how many columns the gutters took
	caret  bool // a column past Width is kept for the caret

	// These keep a caret in sight as the viewport changes size. asked is the
	// position the model asked for, and rev is the buffer's revision. kept
	// is set when Pos was moved from asked to keep the caret in sight.
	asked ViewportPos
	rev   uint64
	kept  bool
}

// index returns the index of the rows that the buffer's lines take at the
// view's width.
func (v ViewportView) index() linebuf.Index {
	return v.buf.s.Index(v.method, linebuf.Mode(v.wrap), v.Width).FoldAs(v.folds).InsetAs(v.insets)
}

// indexOf returns the index of the rows that the lines of buf take, without those that are
// folded, and with insets.
func indexOf(buf *Buffer, method ansi.Method, wrap WrapMode, width int, folds []Fold, insets []Inset) linebuf.Index {
	x := buf.s.Index(method, linebuf.Mode(wrap), width)
	if len(folds) > 0 {
		x = x.Fold(len(folds), func(i int) linebuf.Fold { return linebuf.Fold(folds[i]) })
	}
	if len(insets) > 0 {
		x = x.Inset(insets)
	}
	return x
}

// WithFolds returns the view as it would be with other folds (see [ViewportNode.Folds]).
// Use it to scroll right after opening or closing one, before the next frame.
func (v ViewportView) WithFolds(folds []Fold) ViewportView {
	if v.buf == nil || v.buf.Len() == 0 {
		return v
	}
	return v.with(indexOf(v.buf, v.method, v.wrap, v.Width, folds, nil).InsetAs(v.insets))
}

// WithInsets returns the view as it would be with other insets (see
// [ViewportNode.Insets]), as [ViewportView.WithFolds] does with folds.
func (v ViewportView) WithInsets(insets []Inset) ViewportView {
	if v.buf == nil || v.buf.Len() == 0 {
		return v
	}
	x := v.buf.s.Index(v.method, linebuf.Mode(v.wrap), v.Width).FoldAs(v.folds)
	return v.with(x.Inset(insets))
}

// onInset reports whether row y in sight is one of an inset.
func (v ViewportView) onInset(y int) bool {
	return v.insets != nil && v.buf != nil && v.index().OnInset(v.Row+y)
}

// with returns the view as it would be with the rows of x.
func (v ViewportView) with(x linebuf.Index) ViewportView {
	v.folds, v.insets, v.TotalRows = x.Folds(), x.Insets(), x.Total()
	v.Row = v.top(x)
	v.First, _ = x.LineAt(v.Row)
	return v
}

// AtRow returns the position with row at the top. Rows are counted from 0
// over all of the lines, wrapped, like the offset a [Scrollbar] gives.
func (v ViewportView) AtRow(row int) ViewportPos {
	if v.buf == nil || v.buf.Len() == 0 {
		return ViewportPos{}
	}
	x := v.index()
	bottom := max(x.Total()-v.Rows, 0)
	row = min(max(row, 0), bottom)
	if v.follow && row == bottom {
		return ViewportPos{Line: ViewportEnd.Line, X: v.Pos.X}
	}
	line, sub := x.LineAt(row)
	return ViewportPos{Line: line, Row: sub, X: v.Pos.X}
}

// Down returns the position n rows further down, or up for a negative n.
func (v ViewportView) Down(n int) ViewportPos { return v.AtRow(v.Row + n) }

// Up returns the position n rows further up.
func (v ViewportView) Up(n int) ViewportPos { return v.AtRow(v.Row - n) }

// PageDown returns the position a viewport's height further down.
func (v ViewportView) PageDown() ViewportPos { return v.Down(max(v.Rows, 1)) }

// PageUp returns the position a viewport's height further up.
func (v ViewportView) PageUp() ViewportPos { return v.Up(max(v.Rows, 1)) }

// HalfPageDown returns the position half a viewport's height further down.
func (v ViewportView) HalfPageDown() ViewportPos { return v.Down(max(v.Rows/2, 1)) }

// HalfPageUp returns the position half a viewport's height further up.
func (v ViewportView) HalfPageUp() ViewportPos { return v.Up(max(v.Rows/2, 1)) }

// Top returns the position at the first line.
func (v ViewportView) Top() ViewportPos { return v.AtRow(0) }

// Bottom returns the position showing the last line at the bottom.
func (v ViewportView) Bottom() ViewportPos { return v.AtRow(math.MaxInt) }

// Right returns the position scrolled n columns further right, or left for
// a negative n, while the lines do not wrap.
func (v ViewportView) Right(n int) ViewportPos {
	p := v.Pos
	if v.wrap != WrapNone && v.Widest > v.Width {
		return p
	}
	p.X = min(max(p.X+n, 0), max(v.Widest-v.Width, 0))
	return p
}

// Left returns the position scrolled n columns further left.
func (v ViewportView) Left(n int) ViewportPos { return v.Right(-n) }

// Reveal returns the position that brings line into sight with as little
// scrolling as possible. The whole line is in sight if it fits, or its start
// if it does not.
func (v ViewportView) Reveal(line int) ViewportPos {
	if v.buf == nil || v.buf.Len() == 0 {
		return v.Pos
	}
	x := v.index()
	line = min(max(line, 0), v.buf.Len()-1)
	start, rows := x.RowsBefore(line), x.RowsOf(line)
	switch {
	case start < v.Row:
		return v.AtRow(start)
	case start+rows > v.Row+v.Rows:
		return v.AtRow(min(start+rows-v.Rows, start))
	}
	return v.Pos
}

// AtTop reports whether the first line was at the top.
func (v ViewportView) AtTop() bool { return v.Row <= 0 }

// AtBottom reports whether the last line was in sight at the bottom.
func (v ViewportView) AtBottom() bool { return v.Row >= v.TotalRows-v.Rows }

// Percent returns how far down the viewport was scrolled, from 0 at the top
// to 1 at the bottom, or 1 when all of it was in sight.
func (v ViewportView) Percent() float64 {
	if scrollable := v.TotalRows - v.Rows; scrollable > 0 {
		return min(max(float64(v.Row)/float64(scrollable), 0), 1)
	}
	return 1
}

// The methods below find positions in the buffer, and move the caret of a
// range as the keys of an editor do. They work by the rows the lines are
// laid out in. The cells they take and return are relative to the viewport's
// top-left, with its gutters included, as they are for the mouse.
//
// The methods that move a caret use [Range.EndOfRow] to find the row it is
// on, and set it as needed for the row they move it to. They leave the
// Anchor as it is. The program collapses the range to the caret unless shift
// is held.

// top returns the row that would be at the top of the viewport if a frame
// laid it out from Pos now. x is the index of the rows of its buffer as it
// is now.
func (v ViewportView) top(x linebuf.Index) int {
	bottom := max(x.Total()-v.Rows, 0)
	switch p := v.Pos; {
	case p.Line >= v.buf.Len():
		return bottom
	case p.Line >= 0:
		return min(x.RowFor(p.Line, p.Row), bottom)
	}
	return 0
}

// cols returns how many columns of text the viewport shows: its width, plus
// the column kept for the caret, if any.
func (v ViewportView) cols() int {
	if v.caret {
		return v.Width + 1
	}
	return v.Width
}

// PosAt returns the position in the buffer of the character drawn at cell,
// relative to the viewport's top-left. This is where a mouse press at cell
// puts the caret, before the character.
//
// A cell past a row's text gives the end of the row. A cell above the first
// row gives the start of the buffer, and one below the last row gives its
// end. A cell of a gutter counts as a column before the first one in sight.
//
// The end of a row that its line wraps after is where the next row starts.
// That is past any spaces that don't fit at the end of a row wrapped at
// words.
func (v ViewportView) PosAt(cell image.Point) Pos {
	return v.CaretAt(cell).Head
}

// CaretAt returns the empty range that a click at cell puts the caret at.
// cell is relative to the viewport's top-left, and the position is the one
// [ViewportView.PosAt] gives. EndOfRow is set when the cell is past the text
// of a row that its line wraps after, so that the caret stays on that row
// rather than going to the start of the next.
func (v ViewportView) CaretAt(cell image.Point) Range {
	if v.buf == nil || v.buf.Len() == 0 {
		return Range{}
	}
	rs := v.index()
	var scratch []int
	row := cell.Y + v.top(rs)
	p := rs.PosAt(row, cell.X-v.gutter+v.Pos.X, &scratch)
	return Range{Anchor: Pos(p), Head: Pos(p), EndOfRow: rs.EndsRow(p, row, &scratch)}
}

// CellOf returns the cell that p is drawn at, relative to the viewport's
// top-left, and whether that cell is in sight. p is clamped to the buffer.
//
// A position where a line wraps is drawn at the start of the next row. A
// position among the spaces that don't fit at the end of a row wrapped at
// words is drawn at the column past the row's text. [ViewportView.CaretCell]
// finds where a caret is drawn, which may be at the end of the row before.
func (v ViewportView) CellOf(p Pos) (image.Point, bool) { return v.cellAt(p, false) }

// CaretCell returns the cell that the caret of sel, at its Head, is drawn
// at, relative to the viewport's top-left, and whether that cell is in
// sight.
//
// It is the cell [ViewportView.CellOf] gives, except where the line wraps
// and EndOfRow is set. There, the caret is drawn past the cells of the row
// before, at the latest in the column kept for the caret.
func (v ViewportView) CaretCell(sel Range) (image.Point, bool) {
	return v.cellAt(sel.Head, sel.EndOfRow)
}

// cellAt implements CellOf and CaretCell. With end set, a position where a
// line wraps is at the end of the row before.
func (v ViewportView) cellAt(p Pos, end bool) (image.Point, bool) {
	if v.buf == nil || v.buf.Len() == 0 {
		return image.Pt(v.gutter, 0), v.Rows > 0 && v.cols() > 0
	}
	rs := v.index()
	var scratch []int
	row, cell := rs.CaretIn(linebuf.Pos(p), end, &scratch)
	at := image.Pt(v.gutter+cell-v.Pos.X, row-v.top(rs))
	in := at.Y >= 0 && at.Y < v.Rows && cell >= v.Pos.X && cell-v.Pos.X < v.cols()
	return at, in
}

// Column returns the column of its row that the caret of sel is drawn at. It
// is counted from the start of the row, not from where the viewport is
// scrolled to. Keep it while moving up and down with
// [ViewportView.MoveRows].
func (v ViewportView) Column(sel Range) int {
	if v.buf == nil || v.buf.Len() == 0 {
		return 0
	}
	var scratch []int
	_, cell := v.index().CaretIn(linebuf.Pos(sel.Head), sel.EndOfRow, &scratch)
	return cell
}

// MoveRows returns sel with its Head moved n rows down, or up for a negative
// n, to the given column, as an arrow key moves a caret. It counts the rows
// the lines wrap to, from the row the caret is drawn on. The Anchor is kept.
//
// The Head goes to the character boundary nearest the column, never inside a
// wide character or a tab. For a column at or past the row's cells, it goes
// to the end of the row, as in [ViewportView.RowEnd]. EndOfRow is set when
// that is the end of a row its line wraps after.
//
// A move above the first row goes to the start of the text, and one below
// the last row goes to its end.
func (v ViewportView) MoveRows(sel Range, n, column int) Range {
	if v.buf == nil || v.buf.Len() == 0 {
		return sel.WithHead(Pos{})
	}
	rs := v.index()
	var scratch []int
	row, _ := rs.CaretIn(linebuf.Pos(sel.Head), sel.EndOfRow, &scratch)
	return moveTo(rs, sel, rs.Move(row, n), column, &scratch)
}

// moveTo returns sel with its Head moved to column of a row, or to an end of the text for a
// row past it.
func moveTo(rs linebuf.Index, sel Range, row, column int, scratch *[]int) Range {
	switch {
	case row < 0:
		return sel.WithHead(Pos{})
	case row >= rs.Total():
		return sel.WithHead(Pos(rs.End()))
	}
	p, end := rs.AtColumn(row, column, scratch)
	sel = sel.WithHead(Pos(p))
	sel.EndOfRow = end
	return sel
}

// ScrollRows moves the Head of sel n rows and scrolls n rows the same way,
// as page up and page down do, so that the caret stays on the same row of
// the viewport. It returns the range that [ViewportView.MoveRows] gives, and
// the position to scroll to.
//
// Near the top or the bottom, the viewport scrolls as far as it can, and the
// caret still moves. The caret is always in sight at the position returned.
// If it would not be, for example because it was out of sight before, the
// position is scrolled to show it, as [ViewportView.Show] does.
func (v ViewportView) ScrollRows(sel Range, n, column int) (Range, ViewportPos) {
	if v.buf == nil || v.buf.Len() == 0 {
		return sel.WithHead(Pos{}), v.Pos
	}
	rs := v.index()
	top := min(max(v.top(rs)+n, 0), max(rs.Total()-v.Rows, 0))
	var scratch []int
	row, _ := rs.CaretIn(linebuf.Pos(sel.Head), sel.EndOfRow, &scratch)
	// A caret that would be in an inset goes past it, so that one taller than
	// the viewport doesn't stop it.
	if row += n; row >= 0 && row < rs.Total() {
		row = rs.Skip(row, n < 0)
	}
	sel = moveTo(rs, sel, row, column, &scratch)
	row, cell := rs.CaretIn(linebuf.Pos(sel.Head), sel.EndOfRow, &scratch)
	return sel, v.show(rs, v.AtRow(top), top, row, cell)
}

// RowStart returns sel with its Head moved to the start of the row its caret
// is drawn on, as the home key moves a caret. The Anchor is kept.
func (v ViewportView) RowStart(sel Range) Range {
	if v.buf == nil || v.buf.Len() == 0 {
		return sel.WithHead(Pos{})
	}
	rs := v.index()
	var scratch []int
	row, _ := rs.CaretIn(linebuf.Pos(sel.Head), sel.EndOfRow, &scratch)
	return sel.WithHead(Pos(rs.PosAt(row, 0, &scratch)))
}

// RowEnd returns sel with its Head moved to the end of the row its caret is
// drawn on, as the end key moves a caret. The Anchor is kept.
//
// On the last row of a line, that is the end of the line. On a row the line
// wraps after, it is the place where the line wraps, past any spaces that
// don't fit at the end of a row wrapped at words. The next row starts at
// that same position, so EndOfRow is set to draw the caret at the end of
// this row.
func (v ViewportView) RowEnd(sel Range) Range {
	if v.buf == nil || v.buf.Len() == 0 {
		return sel.WithHead(Pos{})
	}
	rs := v.index()
	var scratch []int
	row, _ := rs.CaretIn(linebuf.Pos(sel.Head), sel.EndOfRow, &scratch)
	p, end := rs.RowEnd(row, &scratch)
	sel = sel.WithHead(Pos(p))
	sel.EndOfRow = end
	return sel
}

// Show returns the position that brings the caret of sel into sight with as
// little scrolling as possible, for example to follow a caret as it moves.
// It scrolls up or down, and also sideways while the lines do not wrap. The
// caret is at the cell [ViewportView.CaretCell] gives. When it is already in
// sight, Show returns Pos.
func (v ViewportView) Show(sel Range) ViewportPos {
	if v.buf == nil || v.buf.Len() == 0 {
		return v.Pos
	}
	rs := v.index()
	var scratch []int
	row, cell := rs.CaretIn(linebuf.Pos(sel.Head), sel.EndOfRow, &scratch)
	return v.show(rs, v.Pos, v.top(rs), row, cell)
}

// show returns pos, which has row top at its top, scrolled as little as
// possible for cell of row to be in sight.
func (v ViewportView) show(x linebuf.Index, pos ViewportPos, top, row, cell int) ViewportPos {
	switch {
	case row < top:
		pos = v.AtRow(row)
	case row >= top+max(v.Rows, 1):
		pos = v.AtRow(row - max(v.Rows, 1) + 1)
	}
	if x.Uniform() {
		switch cols := max(v.cols(), 1); {
		case cell < pos.X:
			pos.X = cell
		case cell >= pos.X+cols:
			pos.X = cell - cols + 1
		}
	}
	return pos
}

// vpLayout is a viewport as laid out in a frame. It holds where the viewport
// was scrolled to, where its lines go, and the rows in sight, as a span of
// the engine's vpRows.
type vpLayout struct {
	view    ViewportView
	content image.Rectangle
	rows    [2]int
	past    int                       // how many rows at the bottom are below the last line
	selText func(from, to Pos) string // from [ViewportNode.SelectionText], or nil
}

// measureViewport returns the natural size of viewport n within avail. It is
// as wide as its widest line plus its gutters, and as tall as its lines.
// Lines that wrap are wrapped to that width, or to avail's if that is less.
func (e *engine) measureViewport(n ViewportNode, avail Size) Size {
	// A caret has a column of its own, past the lines.
	caret := 0
	if n.caret != nil {
		caret = 1
	}
	if n.buf == nil || n.buf.Len() == 0 {
		if caret > 0 {
			return Size{W: gutterWidth(n.gutters, 0) + caret, H: 1}
		}
		return Size{}
	}
	lines := n.buf.Len()
	g := gutterWidth(n.gutters, lines) + caret
	between := len(n.folds) > 0 || len(n.insets) > 0
	if between {
		lines = indexOf(n.buf, e.method, WrapNone, 0, n.folds, n.insets).Total()
	}
	m := n.buf.s.Measure(e.method)
	w := m.Widest
	if n.wrap != WrapNone {
		w = min(w, max(avail.W-g, 0))
	}
	if w <= 0 {
		// The lines are empty, or there is no room to wrap them in. Each
		// takes one row.
		return Size{W: g, H: lines}
	}
	if n.wrap == WrapNone || m.Widest <= w {
		return Size{W: w + g, H: lines}
	}
	if avail.H >= unbounded || between {
		return Size{W: w + g, H: indexOf(n.buf, e.method, n.wrap, w, n.folds, n.insets).Total()}
	}
	// It only matters whether the lines fill avail, so rows are counted only
	// until they do.
	return Size{W: w + g, H: n.buf.s.CountRows(e.method, linebuf.Mode(n.wrap), w, avail.H)}
}

// layoutViewport works out where viewport n is scrolled to, and which rows
// are in sight. n is box i, laid out in r.
func (e *engine) layoutViewport(i int, n ViewportNode, r image.Rectangle) {
	l := vpLayout{content: r, selText: n.selText}
	l.rows[0] = len(e.vpRows)
	l.view = ViewportView{buf: n.buf, method: e.method, wrap: n.wrap, follow: n.follow, Rows: r.Dy(), caret: n.caret != nil}
	if n.buf != nil {
		lines := n.buf.Len()
		l.view.gutter = min(gutterWidth(n.gutters, lines), r.Dx())
		l.content.Min.X += l.view.gutter
		e.viewportRows(&l, n, lines, e.lastView(i, n))
	}
	l.rows[1] = len(e.vpRows)
	e.vps = append(e.vps, l)
	e.boxes[i].vp = len(e.vps)
	if l.view.insets != nil && n.inset != nil {
		e.layoutInsets(i, n, r, l.rows)
	}
}

// layoutInsets builds the insets in sight of viewport n, box i, as its children, and
// arranges them. The viewport is laid out in r, and its rows are in the span rows of vpRows.
func (e *engine) layoutInsets(i int, n ViewportNode, r image.Rectangle, rows [2]int) {
	start, at := len(e.stack), len(e.ints)
	for k := rows[0]; k < rows[1]; k++ {
		row := e.vpRows[k]
		if row.Inset == 0 || k > rows[0] && row.Sub > 0 {
			continue // a line, or a row of the inset above
		}
		c := n.inset(row.Inset - 1)
		if c == nil || absent(c) {
			continue
		}
		// Its index is its slot, so that it's the same node wherever it's
		// scrolled to.
		e.stack = append(e.stack, e.build(c, i, row.Inset-1))
		e.ints = append(e.ints, r.Min.Y+k-rows[0]-row.Sub, n.insets[row.Inset-1].Rows)
	}
	b := &e.boxes[i]
	b.kidsOff, b.kidsLen = len(e.kids), len(e.stack)-start
	e.kids = append(e.kids, e.stack[start:]...)
	e.stack = e.stack[:start]
	for j, k := range e.kidsOf(i) {
		y, h := e.ints[at+2*j], e.ints[at+2*j+1]
		e.arrange(k, image.Rect(r.Min.X, y, r.Max.X, y+h))
	}
	e.ints = e.ints[:at]
}

// lastView returns how viewport n, box i, was laid out in the last frame
// drawn. It returns nil unless the viewport has a caret to keep in sight,
// and that frame showed it with the same buffer.
func (e *engine) lastView(i int, n ViewportNode) *ViewportView {
	if n.caret == nil || e.lastFrame == nil {
		return nil
	}
	f := e.lastFrame()
	if f == nil {
		return nil
	}
	if j := f.find(e.boxes[i].key()); j >= 0 && f.entries[j].isVP && f.entries[j].vp.buf == n.buf {
		return &f.entries[j].vp
	}
	return nil
}

// viewportRows clamps the position of viewport n, laid out as l, and records
// the rows in sight.
//
// prev is how the viewport was laid out in the frame before, or nil. With
// it, a caret that was in sight is kept in sight when the viewport changes
// size, and from then on until the model scrolls the viewport.
func (e *engine) viewportRows(l *vpLayout, n ViewportNode, lines int, prev *ViewportView) {
	v := &l.view
	w, h := l.content.Dx(), l.content.Dy()
	if n.caret != nil {
		// The last column is kept for the caret, which goes there at the end
		// of a line that fills the others.
		w = max(w-1, 0)
	}
	m := n.buf.s.Measure(e.method)
	x := indexOf(n.buf, e.method, n.wrap, w, n.folds, n.insets)
	v.Lines, v.Width, v.Widest, v.TotalRows = lines, w, m.Widest, x.Total()
	v.folds, v.insets = x.Folds(), x.Insets()
	switch {
	case lines == 0:
		l.past = h
		return
	case w <= 0:
		// There is no room for the lines, so the rows in sight are not
		// worked out.
		return
	}

	bottom := max(v.TotalRows-h, 0)
	var line, sub, col int
	place := func(p ViewportPos) {
		row := 0
		switch {
		case p.Line >= lines:
			row = bottom
		case p.Line >= 0:
			row = x.RowFor(p.Line, p.Row)
		}
		row = min(row, bottom)
		line, sub = x.LineAt(row)
		col = 0
		if x.Uniform() {
			col = min(max(p.X, 0), max(m.Widest-w, 0))
		}
		v.Row, v.First, v.Pos = row, line, ViewportPos{Line: line, Row: sub, X: col}
		if n.follow && row == bottom {
			v.Pos = ViewportPos{Line: ViewportEnd.Line, X: col}
		}
	}

	v.asked, v.rev = n.pos, n.buf.Rev()
	place(n.pos)
	if prev != nil {
		// The caret's cell is worked out only when one of the cases below
		// needs it.
		sel := clampRange(n.buf, *n.caret)
		crow, cell := -1, 0
		shows := func() bool {
			if crow < 0 {
				var scratch []int
				crow, cell = x.CaretIn(linebuf.Pos(sel.Head), sel.EndOfRow, &scratch)
			}
			return v.show(x, v.Pos, v.Row, crow, cell) == v.Pos
		}
		if prev.kept && n.pos == prev.asked {
			// The model hasn't asked for another position since the caret
			// was last kept in sight, so the viewport stays where that left
			// it, while that still shows the caret. If it doesn't, the model
			// is asking for the same position anew, to show the caret where
			// it moved to.
			place(prev.Pos)
			if v.kept = shows(); !v.kept {
				place(n.pos)
			}
		}
		if prev.rev == v.rev && (prev.Rows != h || prev.Width != w) {
			// The viewport changed size. If the caret was in sight before,
			// it is kept in sight, with as little scrolling as possible.
			if _, seen := prev.CaretCell(sel); seen && !shows() {
				place(v.show(x, v.Pos, v.Row, crow, cell))
				v.kept = true
			}
		}
	}

	e.vpRows = x.InSight(line, sub, h, col, e.vpRows)
	l.past = h - (len(e.vpRows) - l.rows[0])
}

// viewportOf returns how box i was laid out as a viewport, or nil if it is
// not one.
func (e *engine) viewportOf(i int) *vpLayout {
	if k := e.boxes[i].vp; k > 0 {
		return &e.vps[k-1]
	}
	return nil
}

// viewportScroll returns the wheel handler of viewport n, which is found in
// a frame by key.
//
// The handler scrolls from where the viewport was in the frame the event is
// in, or in the last frame drawn if that still shows the same buffer. A step
// that doesn't move the viewport, because it is at its edge or all of it is
// in sight, is left to the node around it.
func (e *engine) viewportScroll(n ViewportNode, key nodeKey) on.Handler {
	screen, lastFrame, fn := e.screen, e.lastFrame, n.onScroll
	step := cmp.Or(n.wheel, e.wheel, DefaultWheelStep)
	return on.Scroll(func(dx, dy int) tea.Cmd {
		if screen == nil {
			return on.Pass
		}
		f := screen()
		k := f.find(key)
		if k < 0 || !f.entries[k].isVP {
			return on.Pass
		}
		v := f.entries[k].vp
		// A step goes from the last frame drawn, which has what the model
		// made of the events before this one. A terminal can send several
		// wheel events before the screen is redrawn, and each would
		// otherwise step from the same place. The buffer must match, because
		// a node without an ID is found by its place in the tree, which
		// another viewport may have taken.
		if l := lastFrame(); l != nil && l != f {
			if j := l.find(key); j >= 0 && l.entries[j].isVP && l.entries[j].vp.buf == v.buf {
				v = l.entries[j].vp
			}
		}
		if v.Width <= 0 {
			// There is no column for text besides the caret's, so the
			// viewport can't be scrolled either way.
			return on.Pass
		}
		p := v.Pos
		switch {
		case dy != 0:
			p = v.Down(dy * step)
		case dx != 0:
			p = v.Right(dx * step)
		}
		if p == v.Pos {
			return on.Pass
		}
		return fn(p)
	})
}

// paintViewport adds the ops that draw viewport n, box i, inside entry parent,
// clipped to vis: the lines, then what's selected, and the insets.
func (r *renderer) paintViewport(i int, n ViewportNode, vis image.Rectangle, parent int) {
	r.paintLines(i, n, vis)
	if n.caret != nil {
		r.paintCaret(i, n, vis, parent)
	}
	for _, k := range r.kidsOf(i) {
		r.paint(k, vis, parent)
	}
}

// paintLines adds the ops that draw the rows in sight of viewport n, box i,
// clipped to vis.
func (r *renderer) paintLines(i int, n ViewportNode, vis image.Rectangle) {
	l := r.viewportOf(i)
	if l == nil || !r.parse {
		return
	}
	if r.rooted && n.buf != nil {
		// A buffer with no word characters of its own takes the Root's, so
		// that it finds the same words as a double click here.
		n.buf.shownWith(r.words.Chars)
	}
	// There are rows only when there is a buffer, so the loop can use buf.
	buf, rows := n.buf, r.vpRows[l.rows[0]:l.rows[1]]
	content := l.content
	lineSGR, marks, markLine := "", r.vpMarks[:0], -1
	for k, row := range rows {
		y := content.Min.Y + k
		if y < vis.Min.Y {
			continue // a scroll around a tall viewport has most of it out of sight
		}
		if y >= vis.Max.Y {
			break
		}
		if row.Inset > 0 {
			if n.style != "" {
				area := image.Rect(r.boxes[i].rect.Min.X, y, content.Max.X, y+1)
				r.blit(n.style+strings.Repeat(" ", area.Dx())+ansi.ResetStyle, area, vis)
			}
			continue
		}
		r.paintGutters(i, n, y, GutterRow{Line: row.Line, Continued: row.Sub > 0, Lines: buf.Len()}, vis)

		if row.Line != markLine {
			markLine, lineSGR, marks = row.Line, n.style, marks[:0]
			if n.lineStyle != nil {
				lineSGR += styleSGR(&r.vpPens, n.lineStyle(row.Line))
			}
			if n.marks != nil {
				s := buf.s.Line(row.Line)
				spans := r.vpSpans[:0]
				method := buf.s.Method(r.method)
				given := n.marks(row.Line, linebuf.PlainText(s, method))
				for k := range given {
					m := &given[k]
					spans = append(spans, linebuf.Overlay{Start: m.Start, End: m.End, SGR: styleSGR(&r.vpPens, m.Style), Text: m.Text})
				}
				marks, r.vpSpans = linebuf.MarkCells(s, method, spans, marks), spans[:0]
			}
		}
		st := linebuf.RowStyle{Line: lineSGR, Marks: marks, Special: n.special, Pens: &r.vpPens, Pass: n.trusted}
		if lineSGR != "" {
			st.Fill = content.Dx()
		}
		text := buf.s.CutRow(row.Line, r.method, row.A, row.B, &st)
		r.blitText(text, n.trusted, image.Rect(content.Min.X, y, content.Max.X, y+1), vis)
		if n.lineEnd != nil {
			r.paintLineEnd(n, l, k, lineSGR, image.Rect(content.Min.X, y, content.Max.X, y+1), vis)
		}
	}
	r.vpMarks = marks[:0]
	for y := content.Max.Y - l.past; y < content.Max.Y; y++ {
		r.paintGutters(i, n, y, GutterRow{Line: -1, Lines: l.view.Lines}, vis)
	}
	if n.style != "" && len(rows) < content.Dy() {
		blank := n.style + strings.Repeat(" ", content.Dx()) + ansi.ResetStyle
		for y := content.Min.Y + len(rows); y < content.Max.Y; y++ {
			r.blit(blank, image.Rect(content.Min.X, y, content.Max.X, y+1), vis)
		}
	}
}

// faintSGR is the style of the codes for characters that can't be shown, in a
// viewport that sets none.
const faintSGR = "\x1b[2m"

// paintLineEnd adds the ops that draw what viewport n shows after the end of the
// line of its row k in sight, if the line ends there. The row is drawn in row,
// and the line in the style line.
func (r *renderer) paintLineEnd(n ViewportNode, l *vpLayout, k int, line string, row, vis image.Rectangle) {
	at := r.vpRows[l.rows[0]+k]
	last, cell := l.view.index().CellOf(linebuf.Pos{Line: at.Line, Col: math.MaxInt}, true, &r.vpScratch)
	if last != l.view.Row+k {
		return
	}
	x := row.Min.X + cell - l.view.Pos.X
	left := row.Max.X - x
	if left <= 0 {
		return
	}
	text := n.lineEnd(at.Line, left)
	if text == "" {
		return
	}
	skip := max(row.Min.X-x, 0)
	text = linebuf.Fit(text, r.method, skip, left, line, &r.vpPens)
	row.Min.X = x + skip
	r.blitText(text, false, row, vis)
}

// paintGutters adds the ops that draw the gutters of viewport n, box i,
// beside row, which is drawn at y, clipped to vis.
func (r *renderer) paintGutters(i int, n ViewportNode, y int, row GutterRow, vis image.Rectangle) {
	end := r.viewportOf(i).content.Min.X
	gx := r.boxes[i].rect.Min.X
	for g := range n.gutters {
		gt := &n.gutters[g]
		w := gt.size(row.Lines)
		r.blitText(gt.text(row, w), n.trusted, image.Rect(gx, y, gx+w, y+1), vis.Intersect(image.Rect(gx, y, end, y+1)))
		gx += w
	}
}

// paintCaret records the range of viewport n, box i, for the mouse and the
// selection to use. n was given a caret, and is drawn at vis inside entry
// parent. paintCaret also adds the op that draws the range over the
// viewport, and shows the cursor at the range's Head.
func (r *renderer) paintCaret(i int, n ViewportNode, vis image.Rectangle, parent int) {
	l := r.viewportOf(i)
	if l == nil {
		return
	}
	b := &r.boxes[i]
	if n.cursor != nil {
		if rank := r.rankCursor(i, parent); rank != cursorUnfocused {
			if at, ok := l.view.CaretCell(*n.caret); ok {
				c := *n.cursor
				c.X, c.Y = at.X, at.Y
				r.placeCursor(&c, b.rect.Min, vis, rank)
			}
		}
	}
	if !r.parse {
		return
	}
	buf, sel, fn := n.buf, n.caret, n.onCaret
	rect, shown := viewportLeaf(l, vis)
	h := heldLeaf{
		leaf: selLeaf{key: b.key(), box: i, rect: rect, clip: shown, vp: l},
		get:  func() Range { return clampRange(buf, *sel) },
		set: func(rg Range) tea.Cmd {
			*sel = clampRange(buf, rg)
			if fn != nil {
				return fn(*sel)
			}
			return nil
		},
	}
	if buf != nil {
		h.leaf.rev = buf.Rev()
	}
	r.addHeld(h, b.rect, vis)
}

// clampRange returns rg with its ends clamped to the text of buf, and
// EndOfRow kept.
func clampRange(buf *Buffer, rg Range) Range {
	if buf == nil {
		return Range{}
	}
	return Range{Anchor: buf.Clamp(rg.Anchor), Head: buf.Clamp(rg.Head), EndOfRow: rg.EndOfRow}
}

// viewportLeaf returns the area of the text of a viewport laid out as l, for
// selecting in it. rect covers all of its lines, including those out of
// sight, placed by where it was scrolled to. vis is the part of them in
// sight inside clip.
func viewportLeaf(l *vpLayout, clip image.Rectangle) (rect, vis image.Rectangle) {
	v := &l.view
	w := v.Width
	if v.wrap == WrapNone || v.Widest <= v.Width {
		w = max(v.Widest, v.Width)
	}
	at := image.Pt(l.content.Min.X-v.Pos.X, l.content.Min.Y-v.Row)
	rect = image.Rectangle{Min: at, Max: at.Add(image.Pt(w, v.TotalRows))}
	return rect, l.content.Intersect(clip)
}

// vpRowCells returns the cells of row y of the lines of the viewport laid
// out as l, from the row's first cell. They are cached for the next call,
// because reading the cells of a selection asks for each cell of a row in
// turn.
func (r *renderer) vpRowCells(l *vpLayout, y int) (cells string) {
	v := &l.view
	if y < 0 || v.buf == nil {
		return ""
	}
	// These are the rows the lines take now. An edit since the frame may
	// have left fewer of them.
	rows := v.index()
	if y >= rows.Total() {
		return ""
	}
	return rows.RowCells(y, &r.vpCell)
}

// vpWord returns the word that the character at cell at is in, and whether
// there is one. at is relative to the lines of the viewport laid out as l. A
// cell past the text of its row has no character, and so no word.
//
// The word is found in the buffer's text, rather than in the cells of the
// row, so that a word wrapped across rows is found whole. It is found with
// the buffer's word characters, or the Root's when the buffer was given
// none.
func (r *renderer) vpWord(l *vpLayout, at image.Point) (from, to Pos, ok bool) {
	v := &l.view
	if v.buf == nil || v.buf.Len() == 0 || at.X < 0 {
		return Pos{}, Pos{}, false
	}
	p, ok := v.index().CharAt(at.Y, at.X, &r.vpScratch)
	if !ok {
		return Pos{}, Pos{}, false
	}
	return v.buf.wordAt(Pos(p), v.buf.chars(r.words.Chars), false)
}

// vpCells calls fn with each cell on screen inside clip that shows the text
// from from up to to. It looks at the rows in sight of the viewport laid out
// as l. Where the selection runs on past a row, the cells go to the
// viewport's right edge, to show the line break or the wrap after the row.
func (r *renderer) vpCells(l *vpLayout, from, to Pos, clip image.Rectangle, fn func(p image.Point)) {
	v := &l.view
	if v.buf == nil {
		return
	}
	rows := v.index()
	for k, row := range r.vpRows[l.rows[0]:l.rows[1]] {
		y := l.content.Min.Y + k
		if y < clip.Min.Y || y >= clip.Max.Y {
			continue
		}
		lo, hi, ok := rows.Covered(row, linebuf.Pos(from), linebuf.Pos(to))
		if !ok {
			continue
		}
		x0, x1 := l.content.Min.X+lo-row.A, l.content.Max.X
		if hi != math.MaxInt {
			x1 = min(x1, l.content.Min.X+hi-row.A)
		}
		for px := max(x0, clip.Min.X); px < min(x1, clip.Max.X); px++ {
			fn(image.Pt(px, y))
		}
	}
}

// vpBlockText returns the text in the rectangle of cells with corners from
// and to, inclusive. The cells are those of the lines of the viewport laid
// out as l. The text has a line for each row, as laid out.
func vpBlockText(l *vpLayout, from, to image.Point) string {
	v := &l.view
	if v.buf == nil || v.buf.Len() == 0 {
		return ""
	}
	rows := v.index()
	return rows.BlockText(from.X, from.Y, to.X, min(to.Y, rows.Total()-1))
}
