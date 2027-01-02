// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"strings"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// Clear empties what's selected.
func (v *View) Clear() tea.Cmd {
	var cs []change
	for at := range v.sheet.within(v.Selection()) {
		cs = append(cs, change{at: at})
	}
	return v.apply(cs)
}

// used returns the part of what's selected that's in use, which for whole columns is a lot less.
func (v *View) used() Range {
	r, last := v.Selection(), v.extent().To
	r.To = Ref{max(min(r.To.Col, last.Col), r.From.Col), max(min(r.To.Row, last.Row), r.From.Row)}
	return r
}

// FillDown copies the first row of what's selected to the others. Formulas refer to the cells of their
// own row then. If only one row is selected, it gets the one above.
func (v *View) FillDown() tea.Cmd { return v.fill(0, 1) }

// FillRight copies the first column of what's selected to the others, or to the only one, the one before
// it.
func (v *View) FillRight() tea.Cmd { return v.fill(1, 0) }

func (v *View) fill(cols, rows int) tea.Cmd {
	r := v.Selection()
	from := r.From
	if w, h := r.Size(); cols > 0 && w == 1 || rows > 0 && h == 1 {
		from = from.add(-cols, -rows)
	}
	if !from.valid() {
		return nil
	}
	var cs []change
	for row := r.From.Row; row <= r.To.Row; row++ {
		for col := r.From.Col; col <= r.To.Col; col++ {
			at, of := Ref{col, row}, Ref{col, from.Row}
			if cols > 0 {
				of = Ref{from.Col, row}
			}
			if text := v.sheet.Text(of); text != "" || v.sheet.cell(at) != nil {
				cs = append(cs, change{at: at, to: moved(text, at.Col-of.Col, at.Row-of.Row)})
			}
		}
	}
	return v.apply(cs)
}

// clipboard is what was last copied in the view.
type clipboard struct {
	text  string // as it was copied
	cells [][]copied
	cut   bool

	// waiting is the number of the paste that waits for the terminal, or 0.
	waiting, pastes int
}

// copied is what's written in a cell that was copied, and where that is.
type copied struct {
	text string
	of   Ref
}

// shift has what was copied follow rows or columns that are inserted or deleted. What undoing that wouldn't
// bring back is forgotten, and then only values can be pasted. What was cut is no longer where it was, so
// that can be deleted.
func (c *clipboard) shift(by shift) {
	for _, row := range c.cells {
		for i, was := range row {
			of, held := by.ref(was.of)
			text := by.text(was.text)
			if !held && !c.cut || !strings.EqualFold(by.back().text(text), was.text) {
				c.cells = nil
				return
			}
			row[i] = copied{text, of}
		}
	}
}

// Copy copies what's selected, as lines with tabs between the values. That's what other spreadsheets
// take. Pasted into the view again, formulas are still formulas, for the cells next to
// their new place.
func (v *View) Copy() tea.Cmd { return v.copy(false) }

// Cut copies what's selected, and empties it. Pasted again, formulas stay as they are.
func (v *View) Cut() tea.Cmd {
	cmd := v.copy(true)
	return tea.Batch(cmd, v.Clear())
}

func (v *View) copy(cut bool) tea.Cmd {
	r := v.used()
	cols, rows := r.Size()
	v.clip = clipboard{cut: cut, pastes: v.clip.pastes}
	var b strings.Builder
	for row := range rows {
		cells := make([]copied, cols)
		for col := range cols {
			at := r.From.add(col, row)
			cells[col] = copied{v.sheet.Text(at), at}
			if col > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(quoted(v.sheet.Value(at).String()))
		}
		v.clip.cells = append(v.clip.cells, cells)
		if row < rows-1 {
			b.WriteByte('\n')
		}
	}
	v.clip.text = lineEnds.Replace(b.String())
	if v.onCopy == nil {
		return nil
	}
	return v.onCopy(v.clip.text)
}

// quoted returns a value for a line with tabs. One with a tab or a line break goes in quotes.
func quoted(s string) string {
	if !strings.ContainsAny(s, "\t\n\r") && !strings.HasPrefix(s, `"`) {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// split is the opposite of what Copy does.
func split(text string) [][]copied {
	text = strings.TrimSuffix(text, "\n")
	rows := [][]copied{nil}
	for {
		value, rest := "", text
		if strings.HasPrefix(text, `"`) {
			if kind, in, n := scanText(text); kind == tokText && (n == len(text) || text[n] == '\t' || text[n] == '\n') {
				value, rest = in, text[n:]
			}
		}
		if len(rest) == len(text) {
			n := strings.IndexAny(text, "\t\n")
			if n < 0 {
				n = len(text)
			}
			value, rest = text[:n], text[n:]
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], copied{text: value})
		if rest == "" {
			return rows
		}
		if rest[0] == '\n' {
			rows = append(rows, nil)
		}
		text = rest[1:]
	}
}

// lineEnds replaces other line ends, which some terminals send.
var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// pasteWait is how long the terminal has to say what's on the clipboard.
const pasteWait = 200 * time.Millisecond

type pasteMsg struct {
	id bloom.ID
	n  int
}

// Paste asks for the clipboard, and puts what's on it into the cells from the first that's selected on
// (see [View.OnPaste]).
func (v *View) Paste() tea.Cmd {
	if v.readOnly {
		return nil
	}
	v.clip.pastes++
	v.clip.waiting = v.clip.pastes
	msg := pasteMsg{v.id, v.clip.pastes}
	if v.onPaste == nil {
		return func() tea.Msg { return msg }
	}
	return tea.Batch(v.onPaste(), tea.Tick(pasteWait, func(time.Time) tea.Msg { return msg }))
}

// pasteLate pastes what was copied here, if the terminal didn't answer.
func (v *View) pasteLate(msg pasteMsg) (tea.Cmd, bool) {
	if msg.id != v.id {
		return nil, false
	}
	if v.clip.waiting != msg.n || v.readOnly || v.edit != nil {
		return nil, true
	}
	return v.PasteText(v.clip.text), true
}

// PasteText puts a text into the cells from the first that's selected on, as pasting it does. Tabs go to
// the next column, and line breaks to the next row. A single value goes into all cells that are selected.
func (v *View) PasteText(text string) tea.Cmd {
	v.clip.waiting = 0
	if text == "" {
		return nil
	}
	text = lineEnds.Replace(text)
	own := v.clip.cells != nil && text == v.clip.text
	cells := v.clip.cells
	if !own {
		cells = split(text)
	}
	var cs []change
	// put adds a change of a cell to what was copied.
	put := func(at Ref, c copied) {
		if own && !v.clip.cut {
			c.text = moved(c.text, at.Col-c.of.Col, at.Row-c.of.Row)
		}
		cs = append(cs, change{at: at, to: c.text})
	}
	r := v.Selection()
	if len(cells) == 1 && len(cells[0]) == 1 {
		for row := r.From.Row; row <= r.To.Row; row++ {
			for col := r.From.Col; col <= r.To.Col; col++ {
				put(Ref{col, row}, cells[0][0])
			}
		}
		return v.apply(cs)
	}
	to := r.From
	for row := range cells {
		for col, c := range cells[row] {
			if at := r.From.add(col, row); at.valid() {
				put(at, c)
				to = Ref{max(to.Col, at.Col), at.Row}
			}
		}
	}
	cmd := v.apply(cs)
	return tea.Batch(cmd, v.moving(func() { v.Select(Range{to, r.From}) }))
}
