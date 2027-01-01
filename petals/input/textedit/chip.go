// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textedit

import (
	"slices"
	"strconv"
	"strings"

	"bloomfx.dev/petals/internal/safe"

	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
)

// nbsp is a no-break space. A row wrapped at words doesn't break at one, and
// it's never part of a word.
const nbsp = "\u00a0"

// Chip is a piece of the text that's drawn as a short label and stands for
// something else, such as a long paste, a mention or an attached file. The
// caret steps over it as if it were one character, and it's selected, deleted
// and undone whole.
//
// Put one in with [Model.InsertChip], or have long pastes become chips with
// [Model.FoldPastes].
type Chip struct {
	// Label is what's drawn. It's one line: line breaks and tabs in it become
	// spaces.
	Label string
	// Text is what the chip stands for in [Model.Value]. It's cleaned, as all
	// text put in is. It can be empty, for example for a file that the program
	// sends apart from the text.
	Text string
	// Opens sets whether [Model.OpenChip], and so the open key, can turn the
	// chip back into its Text. It suits a Text that the user may want to read
	// or edit, such as a paste.
	Opens bool
	// Data is the program's own, for example the file attached. The model only
	// keeps it.
	Data any
}

// PlacedChip is a [Chip] and where its label is in the text.
type PlacedChip struct {
	Chip

	From, To Pos
}

// Snapshot is the text, its chips and the selection at the time
// [Model.Snapshot] was called. Use it to put a draft aside and bring it back
// with [Model.Restore], which a string from [Model.Value] can't do for the
// chips in it.
type Snapshot struct {
	text  bloom.Snapshot
	chips []PlacedChip
	sel   Range
}

// Snapshot returns the text as it is now, with its chips and the selection. It
// takes no longer for a long text than for a short one.
func (m *Model) Snapshot() Snapshot {
	// Every change to the chips makes a new slice, so this one can be shared.
	return Snapshot{text: m.buf.Snapshot(), chips: m.chips, sel: m.sel}
}

// Restore brings back the text, the chips and the selection of s, and clears
// the undo history, as [Model.Reset] does. s must come from a model, and isn't
// checked against this one's limit.
func (m *Model) Restore(s Snapshot) *Model {
	m.restore(s)
	m.undo, m.redo = nil, nil
	return m
}

func (m *Model) restore(s Snapshot) {
	m.buf.Restore(s.text)
	m.chips = s.chips
	m.sel = m.clampRange(s.sel)
	m.goal, m.last = -1, editNone
	m.changed()
}

// FoldPastes has a long paste become a [Chip] that says how long it is, so that
// it doesn't bury the rest of the text. A paste is long if it has more than
// lines lines, as "Pasted text · 48 lines", or else more than chars characters,
// as "Pasted text · 5000 characters". Set both, since a few long lines, such as
// minified JSON, can wrap to as many rows as a lot of short ones. Zero turns
// that limit off, and both are off by default.
//
// The chip stands for the text pasted, and the open key turns it back into
// that. Only text pasted by the user is folded, in [Model.Update], and only in
// a multiline model.
func (m *Model) FoldPastes(lines, chars int) *Model {
	m.foldLines, m.foldChars = max(lines, 0), max(chars, 0)
	return m
}

// folds reports whether any paste becomes a chip.
func (m *Model) folds() bool { return m.multiline && (m.foldLines > 0 || m.foldChars > 0) }

// InsertChip puts c at the caret and replaces the selection, as an edit that
// can be undone. It reports whether it did. It doesn't if c's Text would take
// the value past its [Model.Limit], since a chip can't be cut to fit, or if
// [Model.Accept] doesn't accept the result. [Model.Restrict] isn't applied.
//
// To replace a part of the text with a chip, for example "@mar" with the
// mention it was completed to, select it first with [Model.Select].
func (m *Model) InsertChip(c Chip) bool {
	c.Label, c.Text = clean(c.Label, false), m.clean(c.Text, 0)
	if m.visible {
		c.Label, _ = safe.Visible(c.Label, 0)
	}
	if m.limit > 0 && m.Count()-graphemes(m.SelectedText())+graphemes(c.Text) > m.limit {
		return false
	}
	return m.edit(m.sel.From(), m.sel.To(), c.Text, &c, editNone)
}

// Chips returns the chips in the text, in order, and where they are.
func (m *Model) Chips() []PlacedChip { return slices.Clone(m.chips) }

// OpenChip turns a chip back into the text it stands for, as an edit that can
// be undone, and puts the caret after it. The chip is the one selected, or if
// nothing is selected, the one before or after the caret. OpenChip reports
// whether there was one with Opens set.
func (m *Model) OpenChip() bool {
	c, ok := m.openable()
	if !ok {
		return false
	}
	// The value stays the same, so there's nothing to check against Accept.
	m.save(editNone)
	m.put(c.From, c.To, c.Text, nil)
	return true
}

// openable returns the chip that OpenChip opens.
func (m *Model) openable() (PlacedChip, bool) {
	from, to := m.whole(m.sel.From(), m.sel.To())
	for _, c := range m.chips { // the one before the caret comes first
		if !c.Opens {
			continue
		}
		if from == to && (c.To == from || c.From == from) || c.From == from && c.To == to {
			return c, true
		}
	}
	return PlacedChip{}, false
}

// ChipMarks returns a function for [bloom.ViewportNode.Marks] that draws the
// chips in st, or nil if there are none. A petal gives it to the viewport that
// it draws the text in.
func (m *Model) ChipMarks(st lipgloss.Style) func(line int, text string) []bloom.Mark {
	if len(m.chips) == 0 {
		return nil
	}
	return func(line int, _ string) []bloom.Mark {
		var out []bloom.Mark
		for _, c := range m.chips {
			if c.From.Line == line {
				out = append(out, bloom.Mark{Start: c.From.Col, End: c.To.Col, Style: st})
			}
		}
		return out
	}
}

// drawn returns c's label as it is in the buffer. It has a space on either
// side, which pads the chip and keeps the label's words apart from those around
// it. The spaces don't break, so the chip wraps to the next row whole.
func (c *Chip) drawn() string {
	return nbsp + strings.ReplaceAll(c.Label, " ", nbsp) + nbsp
}

// pastedLabel returns the label of the chip that s becomes when it's pasted, or
// "" if it isn't long enough to become one.
func (m *Model) pastedLabel(s string) string {
	if n := lineCount(s); m.foldLines > 0 && n > m.foldLines {
		return "Pasted text · " + strconv.Itoa(n) + " lines"
	}
	// A string has no more characters than bytes, so most need no counting.
	if m.foldChars > 0 && len(s) > m.foldChars {
		if n := graphemes(s); n > m.foldChars {
			return "Pasted text · " + strconv.Itoa(n) + " characters"
		}
	}
	return ""
}

// lineCount returns how many lines s has. A newline at its end doesn't start
// another.
func lineCount(s string) int { return strings.Count(strings.TrimSuffix(s, "\n"), "\n") + 1 }

// paste puts in text that the user pasted.
func (m *Model) paste(s string) {
	if m.folds() {
		// Fit the text first, so that the label counts what goes in.
		s = m.fitting(s)
		if label := m.pastedLabel(s); label != "" {
			m.InsertChip(Chip{Label: label, Text: s, Opens: true})
			return
		}
	}
	m.Insert(s)
}

// textIn returns the text from from up to to, with as in place of each chip.
// Both are outside of any chip.
func (m *Model) textIn(from, to Pos, as func(c *Chip) string) string {
	if len(m.chips) == 0 {
		return m.buf.TextIn(from, to)
	}
	from, to = m.buf.Clamp(from), m.buf.Clamp(to)
	next := slices.IndexFunc(m.chips, func(c PlacedChip) bool { return !c.From.Before(from) })
	var b strings.Builder
	for l := from.Line; l <= to.Line; l++ {
		line, at := m.Line(l), 0
		if l == from.Line {
			at = from.Col
		} else {
			b.WriteByte('\n')
		}
		end := len(line)
		if l == to.Line {
			end = to.Col
		}
		for ; next >= 0 && next < len(m.chips); next++ {
			c := &m.chips[next]
			if c.From.Line != l || c.To.Col > end {
				break
			}
			b.WriteString(line[at:c.From.Col])
			b.WriteString(as(&c.Chip))
			at = c.To.Col
		}
		b.WriteString(line[at:end])
	}
	return b.String()
}

func chipText(c *Chip) string  { return c.Text }
func chipLabel(c *Chip) string { return c.Label }

// around returns the chip that p is inside of, or nil if p is at the end of one
// or in none.
func (m *Model) around(p Pos) *PlacedChip {
	for i := range m.chips {
		if c := &m.chips[i]; c.From.Before(p) && p.Before(c.To) {
			return c
		}
	}
	return nil
}

// whole moves from back and to on, out of any chip they're inside of. If
// they're the same position, both go to the nearer end of the chip.
func (m *Model) whole(from, to Pos) (a, b Pos) {
	if from == to {
		p := m.nearest(from)
		return p, p
	}
	if c := m.around(from); c != nil {
		from = c.From
	}
	if c := m.around(to); c != nil {
		to = c.To
	}
	return from, to
}

// nearest returns p, or if it's inside a chip, the nearer end of the chip.
func (m *Model) nearest(p Pos) Pos {
	c := m.around(p)
	switch {
	case c == nil:
		return p
	case cellWidth(m.Line(p.Line)[c.From.Col:p.Col]) < cellWidth(m.Line(p.Line)[p.Col:c.To.Col]):
		return c.From
	}
	return c.To
}

// wholeRange returns r with its ends moved out of any chip, as whole does.
func (m *Model) wholeRange(r Range) Range {
	from, to := m.whole(r.From(), r.To())
	a, h := from, to
	if r.Head.Before(r.Anchor) {
		a, h = to, from
	}
	if h != r.Head {
		// If a row ends with the chip, the caret stays on that row rather than
		// going to the start of the next.
		r.EndOfRow = r.Head.Before(h)
	}
	r.Anchor, r.Head = a, h
	return r
}

// past returns p, where the caret would move to by a character or a word from
// the position from, neither of which goes inside a chip. A chip counts as one
// of either, whatever its label, so if there's one on the way, past returns the
// far end of the first.
func (m *Model) past(from, p Pos) Pos {
	if from.Before(p) {
		for _, c := range m.chips {
			if !c.From.Before(from) && c.From.Before(p) {
				return c.To
			}
		}
		return p
	}
	for _, c := range slices.Backward(m.chips) {
		if !from.Before(c.To) && p.Before(c.To) {
			return c.From
		}
	}
	return p
}

// put replaces the text from start to end with s, or with chip if it isn't nil,
// and leaves the caret after it.
func (m *Model) put(start, end Pos, s string, chip *Chip) {
	c := m.swap(start, end, s, chip)
	m.sel = Range{Anchor: c.End(), Head: c.End()}
	m.goal = -1
	m.changed()
}

// combining returns how many bytes at the start of s would combine with a space
// before it.
func combining(s string) int { return nextBoundary(nbsp+s, 0) - len(nbsp) }

// swap replaces the text from start to end with s, or with chip if it isn't nil,
// and keeps the chips in step with the text. Neither end is inside a chip.
func (m *Model) swap(start, end Pos, s string, chip *Chip) bloom.Change {
	// Replace moves the ends to the start of the character they're in. Do so
	// first, to know where the text goes.
	start, end = m.buf.Clamp(start), m.buf.Clamp(end)
	// A mark that combines with the character before it would become one with a
	// chip's last space, and the chip would no longer end between two characters.
	// Drop such marks from what goes after a chip.
	after := slices.ContainsFunc(m.chips, func(c PlacedChip) bool { return c.To == start })
	if after && chip == nil {
		s = s[combining(s):]
	}
	if chip != nil {
		s = chip.drawn()
	}
	if chip != nil || after && s == "" {
		end.Col += combining(m.Line(end.Line)[end.Col:])
	}
	change := m.buf.Replace(start, end, s)
	if len(m.chips) == 0 && chip == nil {
		return change
	}
	chips := make([]PlacedChip, 0, len(m.chips)+1)
	at := 0 // where the new chip goes
	for _, c := range m.chips {
		if start != end && !c.From.Before(start) && !end.Before(c.To) {
			continue // it was replaced
		}
		if c.From.Before(start) {
			at++
		}
		r := change.MapRange(Range{Anchor: c.From, Head: c.To})
		c.From, c.To = r.Anchor, r.Head
		chips = append(chips, c)
	}
	if chip != nil {
		chips = slices.Insert(chips, at, PlacedChip{Chip: *chip, From: start, To: change.End()})
	}
	m.chips = chips
	return change
}
