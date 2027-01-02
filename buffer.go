// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"io"
	"iter"
	"math"
	"regexp"
	"strconv"
	"strings"

	"bloomfx.dev/bloom/internal/linebuf"
	"bloomfx.dev/bloom/internal/textsel"
	"github.com/charmbracelet/x/ansi"
)

// Pos is a position in a buffer's text: a line, and a byte offset in that
// line's text. The offset counts bytes of the text as [Buffer.Text] returns
// it, without styles and with a tab as one byte. [Mark] and [Match] count in
// the same unit.
//
// A position is between two characters, or at the start or end of a line. At
// the end of a line, Col is the length of the line's text.
type Pos struct{ Line, Col int }

// String returns the position as its Line and Col, both counted from 0, for
// example "3:14".
func (p Pos) String() string { return strconv.Itoa(p.Line) + ":" + strconv.Itoa(p.Col) }

// Before reports whether p comes before q.
func (p Pos) Before(q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col }

// Compare returns -1 when p comes before q, 1 when it comes after, and 0
// when they are the same.
func (p Pos) Compare(q Pos) int {
	switch {
	case p.Before(q):
		return -1
	case q.Before(p):
		return 1
	}
	return 0
}

// Range is a run of text between Anchor and Head. Head may come before
// Anchor. A selection is a Range: Anchor is where the selection started, and
// Head is where it was extended to, which is where the caret is.
type Range struct {
	Anchor, Head Pos
	// EndOfRow says which side of a line wrap the caret is drawn on. The
	// place where a line wraps is one position in the text, but two places
	// on screen: the end of one row and the start of the next. A caret there
	// is drawn at the start of the next row unless EndOfRow is set. The end
	// key, and a click past the end of the row, set it.
	//
	// EndOfRow is ignored where Head is not at a wrap, and in a viewport
	// whose lines do not wrap. Everything that reads the text ignores it
	// too, including drawing and copying the selection.
	EndOfRow bool
}

// String returns the range as the positions of its Anchor and Head, for
// example "3:14-5:0". An empty range is written as one position, and
// " end-of-row" is added when EndOfRow is set.
func (r Range) String() string {
	s := r.Anchor.String()
	if !r.Empty() {
		s += "-" + r.Head.String()
	}
	if r.EndOfRow {
		s += " end-of-row"
	}
	return s
}

// Empty reports whether the range holds no text. An empty range is a caret.
func (r Range) Empty() bool { return r.Anchor == r.Head }

// WithHead returns r with its Head moved to p and its Anchor kept. EndOfRow
// is cleared, because a caret moved through the text, rather than by rows,
// is drawn at the start of a row.
//
// To move a caret or extend a selection, move the Head, then collapse the
// range unless shift is held:
//
//	m.sel = m.sel.WithHead(m.buf.NextWord(m.sel.Head))
//	if !shift {
//		m.sel = m.sel.Collapse()
//	}
func (r Range) WithHead(p Pos) Range { return Range{Anchor: r.Anchor, Head: p} }

// Collapse returns the empty range at r's Head. It keeps EndOfRow, so that a
// caret at the end of a row stays there.
func (r Range) Collapse() Range { return Range{Anchor: r.Head, Head: r.Head, EndOfRow: r.EndOfRow} }

// From returns whichever of Anchor and Head comes first in the text.
func (r Range) From() Pos {
	if r.Head.Before(r.Anchor) {
		return r.Head
	}
	return r.Anchor
}

// To returns whichever of Anchor and Head comes last in the text.
func (r Range) To() Pos {
	if r.Head.Before(r.Anchor) {
		return r.Anchor
	}
	return r.Head
}

// Edit is a change to a buffer's text, made with [Buffer.Edit]. It replaces
// the text from From up to To with Text.
type Edit struct {
	From, To Pos
	Text     string
}

// Buffer holds the lines of text a [Viewport] shows, for example a log or a
// file. Keep it in the model, and change it as the text changes.
//
// A viewport lays out and draws only the lines in sight. The buffer keeps
// what it works out about its lines, such as how wide each one is. Appending
// a line to a buffer of a million lines therefore costs about as much as
// appending one to a buffer of ten.
//
// Lines may hold ANSI styles and hyperlinks. A style left open at the end of
// a line carries on into the next, as it would in a terminal. The output of
// a syntax highlighter that styles a comment over many lines is therefore
// drawn as it would be printed. Tabs are drawn as spaces to the next tab
// stop, with a stop every four columns, or as [Buffer.SetTabWidth] sets.
//
// To show or edit a file as it is, rather than output meant for a terminal,
// make the buffer literal with [Buffer.SetLiteral]. Escape sequences in it are
// then text like the rest.
//
// A Buffer is an [io.Writer]. Writing to it appends text the way a terminal
// shows a program's output. See [Buffer.Write].
//
// The zero value is an empty buffer, ready to use. A Buffer is not safe for
// use by more than one goroutine at a time. Change it in Update, like the
// rest of the model.
type Buffer struct {
	s   linebuf.Store
	log linebuf.ChangeLog

	open bool // the last Write left the last line open, so the next Write continues it
	cr   bool // the last Write ended in "\r", which may be the first half of a "\r\n"

	wordChars    string // the characters besides letters and digits that are part of words
	wordCharsSet bool   // SetWordChars was called, so wordChars is used rather than the default
	rootChars    string // the word characters of the Root that last showed the buffer
	rootCharsSet bool   // a Root has shown the buffer, so rootChars is set
}

// NewBuffer returns a buffer holding s, split into lines like
// [Buffer.SetContent] does.
func NewBuffer(s string) *Buffer {
	b := &Buffer{}
	b.SetContent(s)
	return b
}

// SetLiteral sets whether the buffer is literal, which it isn't by default. In a
// literal buffer every byte is text, as in an editor. Use it for text that is
// not output for a terminal, such as a file that is opened for viewing or
// editing, and set it before the text:
//
//   - Nothing in the text is a style or a command. An escape sequence is drawn
//     as the characters it is made of. Style the text with
//     [ViewportNode.Marks].
//   - A character that can't be shown as itself is drawn as a code, in the
//     notation of vim: "^[" for an escape character, "^M" for a carriage
//     return, "<202e>" for a character that would change the direction of the
//     text, and "<e9>" for a byte that is not UTF-8. This includes characters
//     that would not be seen, such as a space without a width, so that text
//     can't be hidden in the buffer. The code is one character to a caret, a
//     search, and a copy, which all see the text as it is. Set its style with
//     [ViewportNode.Unprintable].
//   - Carriage returns are kept, also before a newline and in [Buffer.Write].
//   - [Buffer.Text] is the same as [Buffer.Line], and [Buffer.String] returns
//     what was put in, but for a newline at the end of the text. That newline
//     ends the last line, as in any buffer, so a program that saves the text
//     keeps note of it.
//
// Lines the buffer has when this is changed are split again.
func (b *Buffer) SetLiteral(on bool) {
	if b.s.Literal() == on {
		return
	}
	b.open, b.cr = false, false
	b.s.SetLiteral(on)
	b.log.Reset(b.s.Rev())
}

// Literal reports whether the buffer is literal. See [Buffer.SetLiteral].
func (b *Buffer) Literal() bool { return b.s.Literal() }

// SetTabWidth sets how many columns apart the tab stops are, from 1 to 16. The
// default is 4. It changes how the lines are drawn, and not their text.
func (b *Buffer) SetTabWidth(columns int) { b.s.SetTabWidth(columns) }

// TabWidth returns how many columns apart the tab stops are. See
// [Buffer.SetTabWidth].
func (b *Buffer) TabWidth() int { return b.s.TabWidth() }

// SetContent replaces the buffer's lines with those of s, split at its
// newlines. A newline at the end of s ends its last line and does not start
// an empty line after it. Setting "" leaves the buffer empty.
func (b *Buffer) SetContent(s string) {
	b.open, b.cr = false, false
	b.s.Clear()
	if s != "" {
		b.s.AppendText(s)
	}
	b.log.Reset(b.s.Rev())
}

// SetLines replaces the buffer's lines with lines. A line holding newlines
// is split at them.
func (b *Buffer) SetLines(lines ...string) {
	b.open, b.cr = false, false
	b.s.Clear()
	b.Append(lines...)
	b.log.Reset(b.s.Rev())
}

// Append adds lines to the end of the buffer. A line holding newlines is
// split at them. A newline at the end of a line only ends it, so lines read
// from a program's output can be passed on unchanged. "" adds an empty line.
// If a [Buffer.Write] left a line open, that line is ended first.
func (b *Buffer) Append(lines ...string) {
	b.open, b.cr = false, false
	b.s.AppendLines(lines...)
}

// Write appends p to the end of the buffer, the way a terminal shows what a
// program writes. Use the buffer as the destination of anything that writes
// its output in parts, for example [fmt.Fprintf] or the Stdout of an
// [os/exec.Cmd]. Write always writes all of p and never returns an error.
//
// A newline ends a line. Text after the last newline is left open, and the
// next Write continues it. [Buffer.Append], and the methods that replace or
// clear the lines, end a line left open.
//
// A carriage return that is not before a newline starts its line over, and
// only the text written after it is kept. A progress meter redraws itself
// this way. "\r\n" ends a line like "\n" does, even when the two bytes are
// written apart. Escape sequences are kept, as with [Buffer.Append], and can
// be written in parts too.
//
// Like the buffer's other methods, Write must not be called from another
// goroutine. A program running a command in the background sends the output
// to Update, for example a line at a time, and writes it to the buffer
// there.
func (b *Buffer) Write(p []byte) (int, error) {
	b.write(string(p))
	return len(p), nil
}

// WriteString is like [Buffer.Write], for a string.
func (b *Buffer) WriteString(s string) (int, error) {
	b.write(s)
	return len(s), nil
}

func (b *Buffer) write(s string) {
	keep := b.s.Literal() // keep carriage returns
	if b.cr {
		b.cr = false
		if !strings.HasPrefix(s, "\n") {
			s = "\r" + s
		}
	}
	if !keep && strings.HasSuffix(s, "\r") {
		s, b.cr = s[:len(s)-1], true
	}
	if s == "" {
		return
	}
	if b.open && b.Len() > 0 {
		head, rest, more := strings.Cut(s, "\n")
		// The line is added to as it was given, and not at the end of its
		// text, because it can end in an escape sequence, or in part of one.
		was, over := b.s.Line(b.Len()-1), false
		if !keep {
			head, over = startOver(head)
		}
		if !over {
			head = was + head
		}
		if head != was {
			c := b.s.SetLast(head)
			b.log.Add(b.s.Rev(), c)
		}
		if !more {
			return
		}
		s = rest
	}
	// The remaining lines are new, and are appended at once.
	b.open = false
	lines := make([]string, 0, strings.Count(s, "\n")+1)
	for s != "" {
		line, rest, more := strings.Cut(s, "\n")
		if !keep {
			line, _ = startOver(line)
		}
		lines = append(lines, line)
		b.open, s = !more, rest
	}
	if len(lines) > 0 {
		b.s.AppendLines(lines...)
	}
}

// startOver returns the part of a written line that is kept, which is the
// text after its last carriage return, and whether there was such a carriage
// return. Carriage returns at the end of the line are dropped first and
// don't count. A terminal that turns "\n" into "\r\n" can make a line end in
// "\r\r\n".
func startOver(line string) (string, bool) {
	line = strings.TrimRight(line, "\r")
	if k := strings.LastIndexByte(line, '\r'); k >= 0 {
		return line[k+1:], true
	}
	return line, false
}

// Clear removes every line.
func (b *Buffer) Clear() {
	b.open, b.cr = false, false
	b.s.Clear()
	b.log.Reset(b.s.Rev())
}

// Replace replaces the text from from up to to with text, and returns the
// change. Use the change to update positions kept in the text, for example a
// caret's.
//
// Text is split into lines at its newlines, and a carriage return before a
// newline is dropped. Unlike with [Buffer.Append], a newline at the end of
// text starts an empty line. Removing a newline joins the lines on either
// side of it.
//
// Both positions are clamped to the text as by [Buffer.Clamp], and swapped
// when from comes after to. A buffer with no lines is treated as holding one
// empty line. After a change, a buffer keeps at least one line, so removing
// all of its text leaves an empty line.
//
// Text is inserted unchanged and may hold escape sequences, as an appended
// line may. The text after the change keeps the style it was drawn in.
// Escape sequences in the removed text are replaced by one that sets the
// style they led to, unless the text before the change is already in that
// style. Removing a word that starts a color therefore does not lose the
// color of the words after it.
//
// The cost grows with the depth of the buffer's tree of lines, not with how
// many lines are removed. Only the changed lines are measured again.
func (b *Buffer) Replace(from, to Pos, text string) Change {
	return b.edit(linebuf.TextEdit{From: linebuf.Pos(from), To: linebuf.Pos(to), Text: text})
}

// Insert inserts text at at and returns the change. It treats text as
// [Buffer.Replace] does.
func (b *Buffer) Insert(at Pos, text string) Change { return b.Replace(at, at, text) }

// Delete removes the text from from up to to and returns the change. It
// treats the positions and styles as [Buffer.Replace] does.
func (b *Buffer) Delete(from, to Pos) Change { return b.Replace(from, to, "") }

// Edit makes several edits as one change, for example to insert typed text
// at each of several carets. Each edit works like [Buffer.Replace].
//
// The positions of every edit are those of the buffer before any of the
// edits, and the edits may be given in any order. Edits may touch but must
// not overlap. If two overlap, the one given later is dropped. Texts
// inserted at the same position are inserted in the order given.
func (b *Buffer) Edit(edits ...Edit) Change {
	tes := make([]linebuf.TextEdit, len(edits))
	for i, e := range edits {
		tes[i] = linebuf.TextEdit{From: linebuf.Pos(e.From), To: linebuf.Pos(e.To), Text: e.Text}
	}
	return b.edit(tes...)
}

// edit makes edits with [linebuf.Store.Edit] and logs the change, so that
// positions kept in the buffer can be updated later (see
// [Buffer.changesSince]).
func (b *Buffer) edit(edits ...linebuf.TextEdit) Change {
	c, changed := b.s.Edit(edits...)
	if changed {
		b.log.Add(b.s.Rev(), c)
	}
	return Change{c: c}
}

// Change describes what [Buffer.Replace] or another edit did to a buffer.
// Use it to update positions kept in the text, for example a selection or
// the carets of an editor. Its methods take positions in the buffer as it
// was before the change, and return the matching positions in the buffer
// after it. The zero value is a change that moves no position.
type Change struct{ c linebuf.Change }

// Map returns where position p of the buffer before the change is after it:
//
//   - A position before the changed text, or at its start, stays where it
//     is.
//   - A position after the changed text moves with the text around it.
//   - A position within the replaced text goes to the end of the new text.
//   - A position where text was inserted stays before that text. To put it
//     after the text, use [Change.MapAfter].
func (c Change) Map(p Pos) Pos { return Pos(c.c.Map(linebuf.Pos(p), false)) }

// MapAfter is like [Change.Map], except that a position where text was
// inserted goes after that text, like a caret where text is typed.
func (c Change) MapAfter(p Pos) Pos { return Pos(c.c.Map(linebuf.Pos(p), true)) }

// MapRange returns where range r is after the change. Text inserted at
// either end of the range is left out of it. An empty range, which is a
// caret, is mapped like [Change.Map] maps a position. EndOfRow is kept.
func (c Change) MapRange(r Range) Range {
	a, h := c.c.MapSpan(linebuf.Pos(r.Anchor), linebuf.Pos(r.Head))
	return Range{Anchor: Pos(a), Head: Pos(h), EndOfRow: r.EndOfRow}
}

// End returns the end of the text inserted by the change's last edit, as a
// position in the buffer after the change. This is where a caret goes after
// typing.
func (c Change) End() Pos { return Pos(c.c.End()) }

// Span returns the text that the change replaced, as from and to in the buffer
// before it, and the end of the text put in its place, in the buffer after it.
// Both start at from. For an edit made of several, that's the text from the
// first to the last, including what's between them.
//
// Use it to work out again only what the change touched, such as the colors of
// a syntax highlighter, or to tell another program about it, such as a language
// server.
func (c Change) Span() (from, to, end Pos) {
	f, t, e := c.c.Span()
	return Pos(f), Pos(t), Pos(e)
}

// Changes returns the changes made to the buffer's text since [Buffer.Rev]
// returned rev, in order. Use it to keep up with a buffer that other code edits,
// for example to move marks along with the text. Lines that were appended move
// no position, so they aren't listed.
//
// It returns false if positions can't be followed from then to now. That is so
// once the text was set, cleared, or restored, and when more changes were made
// than the buffer keeps, which is a few dozen.
func (b *Buffer) Changes(rev uint64) ([]Change, bool) {
	cs, ok := b.changesSince(rev)
	if len(cs) == 0 {
		return nil, ok
	}
	out := make([]Change, len(cs))
	for i, c := range cs {
		out[i] = Change{c: c}
	}
	return out, ok
}

// changesSince returns the changes made to the buffer's text after revision
// rev, in order, and true. Lines appended move no position, so they are not
// listed.
//
// It returns false when positions from revision rev can't be updated to the
// current text. That happens when the text was set, cleared, or restored
// since then, or when more changes were made than the buffer keeps.
func (b *Buffer) changesSince(rev uint64) ([]linebuf.Change, bool) {
	return b.log.Since(rev, b.s.Rev())
}

// Len returns the number of lines.
func (b *Buffer) Len() int { return b.s.Len() }

// Line returns line i as it was given, with its styles, or "" when there is
// no such line.
func (b *Buffer) Line(i int) string {
	if i < 0 || i >= b.s.Len() {
		return ""
	}
	return b.s.Line(i)
}

// Text returns the text of line i without its styles and with its tabs, or
// "" when there is no such line. The function given to [ViewportNode.Marks]
// gets the same text.
func (b *Buffer) Text(i int) string {
	if i < 0 || i >= b.s.Len() {
		return ""
	}
	return b.s.Text(i)
}

// String returns the buffer's lines, joined with newlines.
func (b *Buffer) String() string { return b.s.String() }

// WriteTo writes the buffer's lines to w, joined with newlines as by
// [Buffer.String], without building one string of them all. It implements
// [io.WriterTo]. To write from another goroutine, for example to save the
// text in a command, use [Snapshot.WriteTo].
func (b *Buffer) WriteTo(w io.Writer) (int64, error) { return b.s.Snapshot().WriteTo(w) }

// Rev returns a number that grows each time the buffer changes: when it is
// edited, appended to, set, or restored. Compare it with an earlier value to
// tell whether something worked out from the text, for example the matches
// of a search, is still up to date.
func (b *Buffer) Rev() uint64 { return b.s.Rev() }

// Clamp returns the position in the buffer's text nearest to p. Every method
// that takes a position clamps it this way:
//
//   - For a line before the first, the start of the buffer.
//   - For a line past the last, the end of the buffer.
//   - For a Col past the end of its line, the end of the line.
//   - For a Col within a character, the start of the character. A character
//     may be several bytes, or a grapheme cluster such as a letter and the
//     accent on it.
func (b *Buffer) Clamp(p Pos) Pos { return Pos(b.s.Clamp(linebuf.Pos(p))) }

// End returns the end of the buffer's text, which is the end of its last
// line.
func (b *Buffer) End() Pos { return Pos(b.s.End()) }

// Column returns the column that the character at p is drawn at when its line isn't
// wrapped, from 0. Tabs, wide characters, and the codes that a literal buffer shows (see
// [Buffer.SetLiteral]) all take as many columns as they do on screen. p is clamped first.
func (b *Buffer) Column(p Pos) int {
	p = b.Clamp(p)
	if p.Line >= b.s.Len() {
		return 0
	}
	return b.s.CellOf(p.Line, ansi.GraphemeWidth, p.Col)
}

// RowsOf returns how many rows a line takes in a [Viewport] that wraps it to columns, which
// is [ViewportView.Width]. method is how characters are measured, as [Context.WidthMethod]
// returns it. Use it to keep other lines beside those that wrap, as a diff does.
//
// The rows of all lines are counted the first time, and kept for the viewport to use. It
// returns 0 for a line that isn't in the buffer.
func (b *Buffer) RowsOf(line, columns int, wrap WrapMode, method ansi.Method) int {
	if line < 0 || line >= b.s.Len() {
		return 0
	}
	return b.s.Index(method, linebuf.Mode(wrap), columns).RowsOf(line)
}

// Widest returns how many columns the widest line takes when it isn't wrapped, as
// [ViewportView.Widest] does. method is how characters are measured.
func (b *Buffer) Widest(method ansi.Method) int { return b.s.Measure(method).Widest }

// AtColumn returns the position of the character that is drawn at a column of line (see
// [Buffer.Column]), or the end of the line for a column past it. line is clamped first.
func (b *Buffer) AtColumn(line, column int) Pos {
	p := b.Clamp(Pos{Line: line})
	if p.Line >= b.s.Len() {
		return p
	}
	p.Col = b.byteAt(p.Line, ansi.GraphemeWidth, column)
	return p
}

// Next returns the position one character after p, which is clamped first.
// It moves like a caret does for the right arrow. A grapheme cluster, such
// as a letter and the accent on it, counts as one character, and so does a
// tab. From the end of a line, it goes to the start of the next line. At the
// end of the buffer, it stays there.
func (b *Buffer) Next(p Pos) Pos {
	p = b.Clamp(p)
	text := b.Text(p.Line)
	if p.Col >= len(text) {
		if p.Line+1 < b.Len() {
			return Pos{Line: p.Line + 1}
		}
		return p
	}
	return b.Clamp(Pos{Line: p.Line, Col: b.s.Next(text, p.Col)})
}

// Prev returns the position one character before p, which is clamped first.
// It moves like a caret does for the left arrow. From the start of a line,
// it goes to the end of the line before. At the start of the buffer, it
// stays there.
func (b *Buffer) Prev(p Pos) Pos {
	p = b.Clamp(p)
	switch {
	case p.Col > 0:
		return b.Clamp(Pos{Line: p.Line, Col: p.Col - 1})
	case p.Line > 0:
		return b.Clamp(Pos{Line: p.Line - 1, Col: math.MaxInt})
	}
	return p
}

// SetWordChars sets which characters, besides letters and digits, are part
// of words in the buffer's text. It affects [Buffer.WordAt],
// [Buffer.NextWord], and [Buffer.PrevWord], and what a double click selects
// in a [Viewport] of the buffer.
//
// Words are found by Unicode text segmentation (UAX #29), and are then
// joined across these characters. For example, "_" keeps snake_case one
// word, which suits an editor of code. With "", words are exactly those
// Unicode finds.
//
// If SetWordChars is never called, the buffer uses the characters of the
// [Root] that shows it in a viewport, set with [WithWordChars]. A double
// click and these methods then find the same words. This starts with the
// first frame the buffer is drawn in. Until then, and in a buffer that is
// never shown, bloom's default set is used: "@-./_~?&=%+#". The default
// keeps a path, a URL, or an email address one word.
func (b *Buffer) SetWordChars(chars string) { b.wordChars, b.wordCharsSet = chars, true }

// shownWith records the word characters of the Root drawing the buffer,
// which the buffer uses while SetWordChars was not called.
func (b *Buffer) shownWith(chars string) { b.rootChars, b.rootCharsSet = chars, true }

// ownChars returns the characters that join the buffer's words when a method
// of the buffer needs them, rather than a Root. They are the characters set
// with SetWordChars, or else those of the Root that last showed the buffer,
// or else bloom's default.
func (b *Buffer) ownChars() string {
	if b.rootCharsSet {
		return b.chars(b.rootChars)
	}
	return b.chars(defaultWordChars)
}

// chars returns the characters that join the buffer's words: those set with
// SetWordChars, or def when it was not called.
func (b *Buffer) chars(def string) string {
	if b.wordCharsSet {
		return b.wordChars
	}
	return def
}

// WordAt returns the start and end of the word at p, which is clamped first,
// and whether there is one. Use it, for example, to select the word under a
// caret. It looks for the word holding the character after p, and if there
// is none, for a word that ends at p. Words are described in
// [Buffer.SetWordChars].
//
// Only the text around p, up to the nearest whitespace on either side, is
// read, however long the line is.
func (b *Buffer) WordAt(p Pos) (from, to Pos, ok bool) {
	p = b.Clamp(p)
	return b.wordAt(p, b.ownChars(), true)
}

// wordAt returns the word holding the character after p, where p is clamped
// and chars joins words. If there is none and before is set, it returns the
// word that ends at p.
func (b *Buffer) wordAt(p Pos, chars string, before bool) (from, to Pos, ok bool) {
	text := b.Text(p.Line)
	f, t, ok := textsel.Word(text, p.Col, chars)
	if !ok && before && p.Col > 0 {
		if f, t, ok = textsel.Word(text, p.Col-1, chars); ok && t != p.Col {
			ok = false
		}
	}
	if !ok {
		return Pos{}, Pos{}, false
	}
	return Pos{Line: p.Line, Col: f}, Pos{Line: p.Line, Col: t}, true
}

// NextWord returns the end of the word p is in, or of the next word if p is
// not in one. p is clamped first. It moves like ctrl+right moves a caret in
// most editors: it skips the spaces and punctuation between words, and
// crosses line ends. When no word follows p, it returns the end of the
// buffer.
//
// Words are described in [Buffer.SetWordChars]. "don't" and "3.14" are one
// word each.
func (b *Buffer) NextWord(p Pos) Pos {
	p = b.Clamp(p)
	chars := b.ownChars()
	for line := p.Line; line < b.Len(); line++ {
		from := 0
		if line == p.Line {
			from = p.Col
		}
		if to, ok := textsel.WordEnd(b.Text(line), from, chars); ok {
			return Pos{Line: line, Col: to}
		}
	}
	return b.End()
}

// PrevWord returns the start of the word p is in, or of the word before if p
// is not in one. p is clamped first. It moves like ctrl+left moves a caret,
// and skips the same text as [Buffer.NextWord]. When no word comes before p,
// it returns the start of the buffer.
func (b *Buffer) PrevWord(p Pos) Pos {
	p = b.Clamp(p)
	chars := b.ownChars()
	for line := p.Line; line >= 0; line-- {
		text := b.Text(line)
		to := len(text)
		if line == p.Line {
			to = p.Col
		}
		if at, ok := textsel.WordStart(text, to, chars); ok {
			return Pos{Line: line, Col: at}
		}
	}
	return Pos{}
}

// TextIn returns the text from from up to to, without styles, for example to
// copy a selection. Lines are joined with newlines, each as [Buffer.Text]
// returns it. The positions are clamped, and swapped when from comes after
// to.
func (b *Buffer) TextIn(from, to Pos) string {
	from, to = b.Clamp(from), b.Clamp(to)
	if to.Before(from) {
		from, to = to, from
	}
	if from == to {
		return ""
	}
	if from.Line == to.Line {
		return b.Text(from.Line)[from.Col:to.Col]
	}
	var s strings.Builder
	s.WriteString(b.Text(from.Line)[from.Col:])
	for i := from.Line + 1; i < to.Line; i++ {
		s.WriteByte('\n')
		s.WriteString(b.Text(i))
	}
	s.WriteByte('\n')
	s.WriteString(b.Text(to.Line)[:to.Col])
	return s.String()
}

// Offset returns the byte offset in [Buffer.String] of position p, which is
// clamped first. The offset counts styles and newlines. The size of the
// lines before p's line comes from what the buffer keeps about them, so they
// are not read again.
func (b *Buffer) Offset(p Pos) int { return b.s.Offset(b.s.Clamp(linebuf.Pos(p))) }

// PosOf returns the position at a byte offset in [Buffer.String]. It is the
// inverse of [Buffer.Offset]:
//
//   - For a byte in a character, the start of the character.
//   - For a byte in an escape sequence, the start of the next character.
//   - For a newline, the end of its line.
//   - For an offset before or past the text, the start or end of the buffer.
func (b *Buffer) PosOf(offset int) Pos { return Pos(b.s.PosOf(offset)) }

// Snapshot is the text of a [Buffer] at the time [Buffer.Snapshot] was
// called. It stays the same while the buffer goes on changing. Use it to
// undo a change with [Buffer.Restore], or to save or search the text in
// another goroutine. Unlike the buffer's methods, a Snapshot's methods are
// safe to call from any goroutine. The zero value holds no lines.
type Snapshot struct{ s linebuf.Snapshot }

// Snapshot returns the buffer's current text as a [Snapshot], in constant
// time however many lines it holds. The snapshot shares the buffer's lines.
// An edit made after it copies the few parts of the buffer it changes
// instead of changing them in place.
func (b *Buffer) Snapshot() Snapshot { return Snapshot{s: b.s.Snapshot()} }

// Restore sets the buffer's text back to snapshot s, in constant time. The
// buffer keeps what it worked out about the snapshot's lines, such as how
// wide each one is, so undoing a change to a million lines measures nothing
// again.
//
// A snapshot of another buffer may be restored too. The two buffers then
// share their lines and what they work out about them, so both must be
// changed on the same goroutine, like the rest of a model.
//
// A restore returns no [Change], so positions can't be followed through it.
func (b *Buffer) Restore(s Snapshot) {
	b.s.Restore(s.s)
	b.log.Reset(b.s.Rev())
}

// Len returns the number of lines.
func (s Snapshot) Len() int { return s.s.Len() }

// Line returns line i as it was given, with its styles, or "" when there
// is no such line.
func (s Snapshot) Line(i int) string {
	if i < 0 || i >= s.s.Len() {
		return ""
	}
	return s.s.Line(i)
}

// Text returns the text of line i without its styles, like [Buffer.Text], or
// "" when there is no such line.
func (s Snapshot) Text(i int) string {
	if i < 0 || i >= s.s.Len() {
		return ""
	}
	return s.s.Text(i)
}

// String returns the lines, joined with newlines.
func (s Snapshot) String() string { return s.s.String() }

// WriteTo writes the lines to w, joined with newlines as by
// [Snapshot.String], without building one string of them all. It implements
// [io.WriterTo].
func (s Snapshot) WriteTo(w io.Writer) (int64, error) { return s.s.WriteTo(w) }

// Lines returns an iterator over the line numbers and the lines, each as it
// was given, with its styles.
func (s Snapshot) Lines() iter.Seq2[int, string] { return s.s.Lines(0) }

// byteAt returns the byte offset, in the text of line i as [Buffer.Text]
// returns it, of the glyph drawn at cell x. Cells are measured with method.
// Every cell of a wide glyph or a tab gives the glyph's first byte. A cell
// past the line's last glyph gives the end of the text.
func (b *Buffer) byteAt(i int, method ansi.Method, x int) int { return b.s.ByteAt(i, method, x) }

// Match is where a regular expression matched in the text of a line, as
// returned by [Buffer.Find]. Start and End are byte offsets in the line's
// [Buffer.Text], and End is exclusive.
type Match struct {
	Line, Start, End int
}

// Find returns the first match of re that starts at or after byte at in the
// text of line, and whether there is one. It searches the lines after line
// in turn, and does not wrap around to the first line. To find the match
// after m, pass m.Line and m.End, or m.Start+1 for an empty match.
func (b *Buffer) Find(re *regexp.Regexp, line, at int) (Match, bool) {
	if re == nil {
		return Match{}, false
	}
	for i := max(line, 0); i < b.s.Len(); i++ {
		text := b.Text(i)
		from := 0
		if i == line {
			from = min(max(at, 0), len(text))
		}
		if loc := re.FindStringIndex(text[from:]); loc != nil {
			return Match{Line: i, Start: from + loc[0], End: from + loc[1]}, true
		}
	}
	return Match{}, false
}

// FindBefore returns the last match of re that starts before byte at in the
// text of line, and whether there is one. It searches the lines before line
// in turn. To find the match before m, pass m.Line and m.Start.
func (b *Buffer) FindBefore(re *regexp.Regexp, line, at int) (Match, bool) {
	if re == nil {
		return Match{}, false
	}
	for i := min(line, b.s.Len()-1); i >= 0; i-- {
		text := b.Text(i)
		limit := len(text) + 1
		if i == line {
			limit = min(max(at, 0), len(text)+1)
		}
		var last []int
		for _, loc := range re.FindAllStringIndex(text, -1) {
			if loc[0] >= limit {
				break
			}
			last = loc
		}
		if last != nil {
			return Match{Line: i, Start: last[0], End: last[1]}, true
		}
	}
	return Match{}, false
}
