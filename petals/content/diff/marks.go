// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// paintBytes is how much of a line has marks. A line is rarely longer, and reading all of one
// that is would take too long for a frame.
const paintBytes = 64 << 10

// look is what a character is drawn in. It's small, so that the style of each can be made
// once.
type look struct {
	kind syntax.Kind
	op   Op
	word bool // it's part of a word that differs
}

// marker makes the marks of the lines in sight.
type marker struct {
	looks []look // of each byte of the line
	out   []bloom.Mark
	made  map[look]lipgloss.Style
}

// side returns the styles of lines that changed, or nil.
func (st *Styles) side(op Op) *SideStyles {
	switch op {
	case Removed:
		return &st.Removed
	case Added:
		return &st.Added
	case Same:
	}
	return nil
}

// opOf returns what happened to the line of an item on a side.
func (t *table) opOf(it *item, side int) Op {
	switch {
	case it.op == Same || !t.split:
		return it.op
	case it.cells[side].number == 0:
		return Same
	case side == before:
		return Removed
	}
	return Added
}

// line returns the style of a line of a side.
func (v *View) line(t *table, it *item, side int) lipgloss.Style {
	switch st := v.drawn.st; {
	case it == nil || it.kind != codeRow:
	case t.split && it.cells[side].number == 0:
		return st.Blank // the row that stands for a side without lines
	default:
		if s := st.side(t.opOf(it, side)); s != nil {
			return s.Line
		}
	}
	return lipgloss.Style{}
}

// style returns the style of k.
func (d *drawn) style(k look) lipgloss.Style {
	if st, ok := d.marks.made[k]; ok {
		return st
	}
	st, bg := d.st.Code.Of(k.kind), blend.Background(&d.st.Text)
	if bg == nil {
		bg = blend.PageOf(d.sc)
	}
	if s := d.st.side(k.op); s != nil {
		if fg := s.Line.GetForeground(); style.HasColor(fg) {
			st = lipgloss.NewStyle().Foreground(fg)
		}
		if c := blend.Background(&s.Line); c != nil {
			bg = c
		}
		if k.word {
			st = s.Word.Inherit(st)
			if c := blend.Background(&s.Word); c != nil {
				bg = c
			}
		}
	}
	if fg := st.GetForeground(); style.HasColor(fg) {
		st = st.Foreground(style.Readable(fg, bg, syntax.Contrast))
	}
	if d.marks.made == nil {
		d.marks.made = map[look]lipgloss.Style{}
	}
	d.marks.made[k] = st
	return st
}

// marks returns the marks of a line of a side. They're valid until the next call.
func (v *View) marks(t *table, line, side int, text string) []bloom.Mark {
	it, m := t.item(side, line), &v.drawn.marks
	if it == nil || it.kind != codeRow || text == "" {
		return nil
	}
	if !t.split {
		side = it.side()
	}
	op, n := t.opOf(it, side), min(len(text), paintBytes)
	m.looks, m.out = slices.Grow(m.looks[:0], n)[:n], m.out[:0]
	clear(m.looks)
	for j := range m.looks {
		m.looks[j].op = op
	}
	if v.language != nil {
		src, at := v.source(it, side)
		for _, tok := range src.Line(at) {
			for j := tok.Start; j < min(tok.End, n); j++ {
				m.looks[j].kind = tok.Kind
			}
		}
	}
	if h := it.hunk(); h >= 0 && op != Same {
		f := &v.files[it.file]
		for _, w := range f.detail(h).wordsOf(&f.Hunks[h], it.cells[side].line) {
			for j := w.from; j < min(w.to, n); j++ {
				m.looks[j].word = true
			}
		}
	}
	for j := 0; j < n; {
		k, from := m.looks[j], j
		for j < n && m.looks[j] == k {
			j++
		}
		if k != (look{op: k.op}) {
			m.out = append(m.out, bloom.Mark{Start: from, End: j, Style: v.drawn.style(k)})
		}
	}
	return m.out
}
