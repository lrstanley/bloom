// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
)

// undoLimit is how many steps can be undone.
const undoLimit = 1000

// kind is what an edit is, which says whether it's undone along with the one before.
type kind uint8

const (
	alone kind = iota
	typing
	deleting
)

// step is what's undone at once.
type step struct {
	// back are the edits that undo it, the last of which goes first. Each is a list of
	// edits that are made together.
	back          [][]bloom.Edit
	before, after bloom.Range
	was           uint64 // the state of the text before it
}

// history is the text's edits, to undo.
type history struct {
	undo, redo []step
	last       kind
	group      int         // how many groups are open
	fresh      bool        // the open group has no edit yet
	from       bloom.Range // the selection when it was opened

	state, states uint64 // which state the text is in, and how many there were
	saved         uint64
}

// ordered returns the edits in the order they are in the text, inside its ends, without
// those that overlap the one before or change nothing.
func (e *Editor) ordered(edits []bloom.Edit) []bloom.Edit {
	out := make([]bloom.Edit, 0, len(edits))
	for _, d := range edits {
		d.From, d.To = e.buf.Clamp(d.From), e.buf.Clamp(d.To)
		if d.To.Before(d.From) {
			d.From, d.To = d.To, d.From
		}
		if d.From != d.To || d.Text != "" {
			out = append(out, d)
		}
	}
	slices.SortStableFunc(out, func(a, b bloom.Edit) int {
		return cmp.Or(a.From.Compare(b.From), a.To.Compare(b.To))
	})
	var end bloom.Pos
	return slices.DeleteFunc(out, func(d bloom.Edit) bool {
		if d.From.Before(end) {
			return true
		}
		end = d.To
		return false
	})
}

// after returns where the text put in at p ends.
func after(p bloom.Pos, text string) bloom.Pos {
	n := strings.Count(text, "\n")
	if n == 0 {
		return bloom.Pos{Line: p.Line, Col: p.Col + len(text)}
	}
	return bloom.Pos{Line: p.Line + n, Col: len(text) - strings.LastIndexByte(text, '\n') - 1}
}

// apply makes edits, which [Editor.ordered] returned, and returns those that undo them.
func (e *Editor) apply(edits []bloom.Edit) ([]bloom.Edit, bloom.Change) {
	back := make([]bloom.Edit, len(edits))
	var to, end bloom.Pos // where the edit before ended, before it and after
	for i, d := range edits {
		from := d.From
		if from.Line == to.Line {
			from.Col += end.Col - to.Col
		}
		from.Line += end.Line - to.Line
		back[i] = bloom.Edit{From: from, To: after(from, d.Text), Text: e.buf.TextIn(d.From, d.To)}
		to, end = d.To, back[i].To
	}
	return back, e.buf.Edit(edits...)
}

// Edit makes several edits as one step that can be undone, and reports whether that
// changed the text. All of their positions are those from before. Those that overlap
// an earlier one are left out. The caret stays on the text it was on, and
// [Editor.Select] can move it after.
//
// It does nothing in an editor that's read-only.
func (e *Editor) Edit(edits ...bloom.Edit) bool { return e.edit(alone, edits...) }

func (e *Editor) edit(k kind, edits ...bloom.Edit) bool {
	if e.readOnly {
		return false
	}
	edits = e.ordered(edits)
	if len(edits) == 0 {
		return false
	}
	h := &e.history
	before, was := e.sel, e.sel
	back, c := e.apply(edits)
	joined := len(h.undo) > 0 && (h.group > 0 && !h.fresh || h.group == 0 && k != alone && k == h.last)
	if !joined {
		if h.group > 0 {
			before = h.from
		}
		h.undo = append(h.undo, step{before: before, was: h.state})
		if len(h.undo) > undoLimit {
			h.undo = slices.Delete(h.undo, 0, len(h.undo)-undoLimit)
		}
	}
	h.fresh, h.last, h.redo = false, k, nil
	h.states++
	h.state = h.states
	e.sel = c.MapRange(e.sel)
	if e.sel.Empty() {
		p := c.MapAfter(was.Head)
		e.sel = bloom.Range{Anchor: p, Head: p}
	}
	s := &h.undo[len(h.undo)-1]
	s.back, s.after = append(s.back, back), e.sel
	e.goal = -1
	return true
}

// Group has the edits that fn makes undone as one step.
func (e *Editor) Group(fn func()) {
	e.Begin()
	defer e.End()
	fn()
}

// Begin has all edits until [Editor.End] undone as one step, such as all that's typed
// in the insert mode of vim. Undoing them selects what was selected at Begin. They can be
// nested.
func (e *Editor) Begin() {
	if e.history.group == 0 {
		e.history.fresh, e.history.from = true, e.sel
	}
	e.history.group++
}

// End ends what [Editor.Begin] started.
func (e *Editor) End() {
	h := &e.history
	h.group = max(h.group-1, 0)
	if h.group == 0 {
		h.last, h.fresh = alone, false
		if n := len(h.undo); n > 0 {
			h.undo[n-1].after = e.sel
		}
	}
}

// Undo undoes the last step, and reports whether there was one.
func (e *Editor) Undo() bool { return e.revert(&e.history.undo, &e.history.redo, true) }

// Redo does the last step again that was undone, and reports whether there was one.
func (e *Editor) Redo() bool { return e.revert(&e.history.redo, &e.history.undo, false) }

func (e *Editor) revert(from, to *[]step, undo bool) bool {
	n := len(*from)
	if n == 0 || e.readOnly {
		return false
	}
	s := (*from)[n-1]
	*from = (*from)[:n-1]
	h := &e.history
	opposite := step{before: s.before, after: s.after, was: h.state}
	for _, edits := range slices.Backward(s.back) {
		back, _ := e.apply(edits)
		opposite.back = append(opposite.back, back)
	}
	*to = append(*to, opposite)
	h.state, h.last = s.was, alone
	sel := s.after
	if undo {
		sel = s.before
	}
	e.Select(sel)
	return true
}

// CanUndo reports whether there's a step to undo.
func (e *Editor) CanUndo() bool { return len(e.history.undo) > 0 && !e.readOnly }

// CanRedo reports whether there's a step that was undone.
func (e *Editor) CanRedo() bool { return len(e.history.redo) > 0 && !e.readOnly }

// Modified reports whether the text differs from when it was set or last saved. After
// undoing everything since, it doesn't.
func (e *Editor) Modified() bool { return e.history.state != e.history.saved }

// Saved says that the text was saved as it is now, for [Editor.Modified].
func (e *Editor) Saved() *Editor {
	e.history.saved, e.history.last = e.history.state, alone
	return e
}

// Insert puts text in place of the selection, and the caret after it. The characters
// of a word that are typed one after another are undone together.
func (e *Editor) Insert(text string) bool {
	k := typing
	if !e.sel.Empty() || utf8.RuneCountInString(text) != 1 || strings.TrimSpace(text) == "" {
		k = alone
	}
	from := e.sel.From()
	if !e.edit(k, bloom.Edit{From: from, To: e.sel.To(), Text: text}) {
		return false
	}
	e.settle(after(from, text))
	return true
}

// Delete deletes the text between a and b, in either order, and leaves the caret there.
func (e *Editor) Delete(a, b bloom.Pos) bool {
	if b.Before(a) {
		a, b = b, a
	}
	k := deleting
	if !e.sel.Empty() {
		k = alone
	}
	if !e.edit(k, bloom.Edit{From: a, To: b}) {
		return false
	}
	e.settle(a)
	return true
}

// settle puts the caret at p after an edit, as a part of its step.
func (e *Editor) settle(p bloom.Pos) { e.settleOn(caretAt(p)) }

func (e *Editor) settleOn(sel bloom.Range) {
	e.sel = bloom.Range{Anchor: e.buf.Clamp(sel.Anchor), Head: e.buf.Clamp(sel.Head)}
	if n := len(e.history.undo); n > 0 {
		e.history.undo[n-1].after = e.sel
	}
	e.goal = -1
}

// lines returns the first line of the selection and the last. One that ends at the start
// of a line doesn't count that line. A closed fold counts as a whole.
func (e *Editor) lines() (from, to int) {
	a, b := e.sel.From(), e.sel.To()
	if b.Line > a.Line && b.Col == 0 {
		b.Line--
	}
	from, _ = e.folded(a.Line)
	_, to = e.folded(b.Line)
	return from, to
}

// folded returns the lines of the closed fold that line i is in, or else i.
func (e *Editor) folded(i int) (from, to int) {
	if f, ok := e.view.FoldedAt(i); ok {
		return f.From, f.To
	}
	return i, i
}

// span returns the text of the lines from from to to, with the newline after them, or
// the one before them if they're the last.
func (e *Editor) span(from, to int) (a, b bloom.Pos) {
	a, b = bloom.Pos{Line: from}, bloom.Pos{Line: to + 1}
	if to+1 >= e.buf.Len() {
		b = e.buf.End()
		if from > 0 {
			a = bloom.Pos{Line: from - 1, Col: len(e.buf.Text(from - 1))}
		}
	}
	return a, b
}

// DeleteLines deletes the lines from from to to, and leaves the caret on the line after
// them.
func (e *Editor) DeleteLines(from, to int) bool {
	a, b := e.span(from, to)
	col := e.sel.Head.Col
	if !e.Edit(bloom.Edit{From: a, To: b}) {
		return false
	}
	e.settle(e.buf.Clamp(bloom.Pos{Line: from, Col: col}))
	return true
}

// lead returns what line i is indented with.
func (e *Editor) lead(i int) string {
	s := e.buf.Text(i)
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

// opens reports whether a line that ends in text has the next one indented more.
func (e *Editor) opens(text string) bool {
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRight(text, " \t"))
	return r != utf8.RuneError && strings.ContainsRune(cmp.Or(e.lang.IndentAfter, brackets), r)
}

// closers are the brackets that end a block, and brackets those that start one.
const (
	closers  = "}])"
	brackets = "{[("
)

// Newline starts a line at the caret, in place of the selection. With
// [Editor.AutoIndent], it's indented as the line is, and more after a bracket that
// opens a block.
func (e *Editor) Newline() bool {
	if !e.autoIndent {
		return e.Insert("\n")
	}
	from, to := e.sel.From(), e.sel.To()
	head, tail := e.buf.Text(from.Line)[:from.Col], strings.TrimLeft(e.buf.Text(to.Line)[to.Col:], " \t")
	lead := e.lead(from.Line)
	lead = lead[:min(len(lead), from.Col)]
	text := "\n" + lead
	at := after(from, text)
	if e.opens(head) {
		text += e.unit()
		at = after(from, text)
		if tail != "" && strings.IndexByte(closers, tail[0]) >= 0 {
			text += "\n" + lead
		}
	}
	// The spaces at the caret would add to the new line's, and those of a line that
	// has nothing else would be left behind.
	to.Col = len(e.buf.Text(to.Line)) - len(tail)
	if strings.TrimSpace(head) == "" {
		from.Col = 0
		text = "\n" + lead
		at = after(from, text)
	}
	if !e.Edit(bloom.Edit{From: from, To: to, Text: text}) {
		return false
	}
	e.settle(at)
	return true
}

// OpenLine starts a line below the caret's, or above it, and puts the caret there.
func (e *Editor) OpenLine(above bool) bool {
	line := e.sel.Head.Line
	lead := e.lead(line)
	if !e.autoIndent {
		lead = ""
	}
	p, text, at := bloom.Pos{Line: line}, lead+"\n", bloom.Pos{Line: line, Col: len(lead)}
	if !above {
		s := e.buf.Text(line)
		if e.autoIndent && e.opens(s) {
			lead += e.unit()
		}
		p, text = bloom.Pos{Line: line, Col: len(s)}, "\n"+lead
		at = after(p, text)
	}
	if !e.Edit(bloom.Edit{From: p, To: p, Text: text}) {
		return false
	}
	e.settle(at)
	return true
}

// pairs are the brackets and quotes that [Editor.AutoPairs] closes.
var pairs = map[string]string{"(": ")", "[": "]", "{": "}", `"`: `"`, "'": "'", "`": "`"}

// Type inserts text as typed: it closes brackets with [Editor.AutoPairs], and
// takes back a level of indentation for one that ends a block.
func (e *Editor) Type(text string) bool {
	head := e.sel.Head
	line := e.buf.Text(head.Line)
	before, rest := line[:head.Col], line[head.Col:]
	closing := len(text) == 1 && strings.Contains(closers, text)
	if e.autoIndent && closing && e.sel.Empty() && before != "" && strings.TrimSpace(before) == "" {
		if lead := e.dedented(before); !e.autoPairs || !strings.HasPrefix(rest, text) {
			if !e.Edit(bloom.Edit{From: bloom.Pos{Line: head.Line}, To: head, Text: lead + text}) {
				return false
			}
			e.settle(bloom.Pos{Line: head.Line, Col: len(lead) + 1})
			return true
		}
	}
	if !e.autoPairs {
		return e.Insert(text)
	}
	quote := text == `"` || text == "'" || text == "`"
	if e.sel.Empty() && (closing || quote) && strings.HasPrefix(rest, text) {
		e.Select(caretAt(bloom.Pos{Line: head.Line, Col: head.Col + 1})) // it's there already
		return true
	}
	end, ok := pairs[text]
	if !ok {
		return e.Insert(text)
	}
	if !e.sel.Empty() { // put them around it
		from, to := e.sel.From(), e.sel.To()
		if !e.Edit(bloom.Edit{From: from, To: from, Text: text}, bloom.Edit{From: to, To: to, Text: end}) {
			return false
		}
		if from.Line == to.Line {
			to.Col++
		}
		from.Col++
		e.settleOn(bloom.Range{Anchor: from, Head: to})
		return true
	}
	next, _ := utf8.DecodeRuneInString(rest)
	prev, _ := utf8.DecodeLastRuneInString(before)
	if rest != "" && !unicode.IsSpace(next) && !strings.ContainsRune(closers+",;:.", next) || quote && wordy(prev) {
		return e.Insert(text)
	}
	if !e.edit(typing, bloom.Edit{From: head, To: head, Text: text + end}) {
		return false
	}
	e.settle(bloom.Pos{Line: head.Line, Col: head.Col + 1})
	return true
}

func wordy(r rune) bool {
	return r == '_' || r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// Backspace deletes the selection, or the character before the caret. In the
// indentation, it goes back a level, and between a pair of brackets, it takes both.
func (e *Editor) Backspace() bool {
	p := e.sel.Head
	if !e.sel.Empty() {
		return e.Delete(e.sel.From(), e.sel.To())
	}
	line := e.buf.Text(p.Line)
	before, rest := line[:p.Col], line[p.Col:]
	switch {
	case before != "" && strings.Trim(before, " ") == "" && strings.Trim(e.unit(), " ") == "":
		w := len(e.unit())
		return e.Delete(bloom.Pos{Line: p.Line, Col: (len(before) - 1) / w * w}, p)
	case e.autoPairs && before != "" && rest != "":
		if end := pairs[before[len(before)-1:]]; end != "" && strings.HasPrefix(rest, end) {
			return e.Delete(bloom.Pos{Line: p.Line, Col: p.Col - 1}, bloom.Pos{Line: p.Line, Col: p.Col + 1})
		}
	}
	return e.Delete(e.buf.Prev(p), p)
}

// unit returns what a level of indentation is.
func (e *Editor) unit() string { return cmp.Or(e.indent, e.lang.Indent, "\t") }

// dedented returns s, the start of a line, without a level of indentation.
func (e *Editor) dedented(s string) string {
	unit := e.unit()
	if rest, ok := strings.CutPrefix(s, unit); ok {
		return rest
	}
	if rest, ok := strings.CutPrefix(s, "\t"); ok {
		return rest
	}
	width, n := len(unit), 0
	if unit == "\t" {
		width = e.buf.TabWidth()
	}
	for n < min(width, len(s)) && s[n] == ' ' {
		n++
	}
	return s[n:]
}

// Indent indents the lines from from to to by levels, or takes back as many if that's
// negative. Empty lines stay as they are.
func (e *Editor) Indent(from, to, levels int) bool {
	return e.eachLine(from, to, func(s string) string {
		if levels > 0 && s != "" {
			return strings.Repeat(e.unit(), levels) + s
		}
		for range -levels {
			s = e.dedented(s)
		}
		return s
	})
}

// eachLine replaces the start of each line from from to to with what fn makes of the
// line. fn can only change what comes before the rest of it.
func (e *Editor) eachLine(from, to int, fn func(s string) string) bool {
	var edits []bloom.Edit
	for i := max(from, 0); i <= min(to, e.buf.Len()-1); i++ {
		old := e.buf.Text(i)
		s := fn(old)
		if s == old {
			continue
		}
		// Replace only what differs, so that the caret and the marks stay on their text.
		n := 0
		for n < min(len(s), len(old)) && s[len(s)-1-n] == old[len(old)-1-n] {
			n++
		}
		k := 0
		for k < min(len(s), len(old))-n && s[k] == old[k] {
			k++
		}
		edits = append(edits, bloom.Edit{
			From: bloom.Pos{Line: i, Col: k}, To: bloom.Pos{Line: i, Col: len(old) - n}, Text: s[k : len(s)-n],
		})
	}
	return e.Edit(edits...)
}

// ToggleComment comments out the lines from from to to with [Language.LineComment], or if
// all of them are, takes that away.
func (e *Editor) ToggleComment(from, to int) bool {
	mark := e.lang.LineComment
	if mark == "" {
		return false
	}
	off, at := true, -1 // at is how far all of them are indented
	for i := from; i <= to; i++ {
		rest := strings.TrimLeft(e.buf.Text(i), " \t")
		if rest == "" {
			continue
		}
		off = off && strings.HasPrefix(rest, mark)
		if n := len(e.lead(i)); at < 0 || n < at {
			at = n
		}
	}
	if at < 0 {
		return false
	}
	return e.eachLine(from, to, func(s string) string {
		rest := strings.TrimLeft(s, " \t")
		if rest == "" {
			return s
		}
		if !off {
			return s[:at] + mark + " " + s[at:]
		}
		lead := s[:len(s)-len(rest)]
		rest = strings.TrimPrefix(rest, mark)
		return lead + strings.TrimPrefix(rest, " ")
	})
}

// MoveLines moves the selected lines a line up or down.
func (e *Editor) MoveLines(down bool) bool {
	from, to := e.lines()
	if from == 0 && !down || to+1 >= e.buf.Len() && down {
		return false
	}
	// It's the line beside them that's moved, so that what's marked in them stays.
	var gone, put bloom.Edit
	var d int
	if down {
		_, last := e.folded(to + 1)
		gone = bloom.Edit{From: bloom.Pos{Line: to, Col: len(e.buf.Text(to))}, To: bloom.Pos{Line: last, Col: len(e.buf.Text(last))}}
		put = bloom.Edit{From: bloom.Pos{Line: from}, To: bloom.Pos{Line: from}, Text: e.textOf(to+1, last) + "\n"}
		d = last - to
	} else {
		first, _ := e.folded(from - 1)
		end := bloom.Pos{Line: to, Col: len(e.buf.Text(to))}
		gone = bloom.Edit{From: bloom.Pos{Line: first}, To: bloom.Pos{Line: from}}
		put = bloom.Edit{From: end, To: end, Text: "\n" + e.textOf(first, from-1)}
		d = first - from
	}
	sel := e.sel
	if !e.Edit(put, gone) {
		return false
	}
	sel.Anchor.Line += d
	sel.Head.Line += d
	e.settleOn(sel)
	return true
}

func (e *Editor) textOf(from, to int) string {
	return e.buf.TextIn(bloom.Pos{Line: from}, bloom.Pos{Line: to, Col: len(e.buf.Text(to))})
}

// CopyLines puts a copy of the selected lines under them, or above them.
func (e *Editor) CopyLines(below bool) bool {
	from, to := e.lines()
	sel := e.sel
	p := bloom.Pos{Line: from}
	if !e.Edit(bloom.Edit{From: p, To: p, Text: e.textOf(from, to) + "\n"}) {
		return false
	}
	if below {
		sel.Anchor.Line += to - from + 1
		sel.Head.Line += to - from + 1
	}
	e.settleOn(sel)
	return true
}

// JoinLines joins the lines from from to to into one, or the line from with the next if
// they're the same. With spaces, a line's indent becomes one space, or none if the text
// before it ends with one already.
func (e *Editor) JoinLines(from, to int, spaces bool) bool {
	to = min(max(to, from+1), e.buf.Len()-1)
	var edits []bloom.Edit
	last := e.buf.Text(from)
	end := bloom.Pos{Line: from} // where the last join is, in the one line that's left
	size := len(last)
	for i := from + 1; i <= to; i++ {
		next := e.buf.Text(i)
		d := bloom.Edit{From: bloom.Pos{Line: i - 1, Col: len(e.buf.Text(i - 1))}, To: bloom.Pos{Line: i}}
		if spaces {
			rest := strings.TrimLeft(next, " \t")
			d.To.Col = len(next) - len(rest)
			if rest != "" && size > 0 && rest[0] != ')' && !strings.HasSuffix(last, " ") && !strings.HasSuffix(last, "\t") {
				d.Text = " "
			}
			if next = rest; rest == "" { // its spaces are gone already
				d.To.Col = len(e.buf.Text(i))
			}
		}
		end.Col = size
		size += len(d.Text) + len(next)
		last = next
		edits = append(edits, d)
	}
	if !e.Edit(edits...) {
		return false
	}
	e.settle(end)
	return true
}
