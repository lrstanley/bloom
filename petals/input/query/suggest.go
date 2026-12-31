// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/internal/match"

	tea "charm.land/bubbletea/v2"
)

// place is what the menu completes: the text from from up to to, where the caret is.
type place struct {
	ok       bool
	from, to int
	typed    string // the part of it before the caret

	// filter is the filter whose value it is, if field isn't nil. Otherwise it's the name
	// of a field.
	field  *Field
	filter Filter
	known  bool // it's one of the field's values
}

// suggestion is a row of the menu.
type suggestion struct {
	text, detail string
	count        int
	pos          []int // what of text matched
	score        int
}

// caretPlace returns what can be completed at the caret.
func (m *Model) caretPlace() place {
	if m.disabled || !m.ed.Range().Empty() {
		return place{}
	}
	line, caret := m.ed.Line(0), m.ed.Cursor().Col
	start, end := 0, len(line) // the text around the caret, up to the chips beside it
	parts := m.filters()
	for i := range parts {
		p := &parts[i]
		switch {
		case p.chip && p.to <= caret:
			start = p.to
		case p.chip:
			end = min(end, p.from)
		case p.touches(caret) && caret >= p.op:
			typed := line[p.value:max(caret, p.value)]
			if strings.HasPrefix(typed, `"`) {
				typed, _, _ = unquote(typed)
			}
			return place{ok: true, from: p.from, to: p.to, typed: typed, field: p.field, filter: p.filter, known: p.known}
		case p.touches(caret):
			end = min(end, p.op) // the caret is in the name
		}
	}
	if i := strings.LastIndexFunc(line[start:caret], unicode.IsSpace); i >= 0 {
		_, size := utf8.DecodeRuneInString(line[start+i:])
		start += i + size
	}
	end = caret + word(line[caret:end])
	return place{ok: true, from: start, to: end, typed: line[start:caret]}
}

// suggest brings the menu in line with what's at the caret. After an edit, it opens the menu if
// there's something to suggest. Otherwise it only closes it if there's nothing.
func (m *Model) suggest(edited bool) {
	m.find(false)
	if edited {
		m.moved = false
		m.home()
	}
	switch {
	case !m.place.ok || m.place.field == nil && m.place.typed == "" || !m.canShow():
		m.menu.Close()
	case edited && m.Focused():
		m.menu.Open()
	}
}

// canShow reports whether the menu would have anything in it.
func (m *Model) canShow() bool {
	return len(m.rows) > 0 || m.place.field != nil && (m.place.field.Strict || len(m.hints()) > 0)
}

// canOpen reports whether the user can open the menu where the caret is.
func (m *Model) canOpen() bool {
	m.find(false)
	return m.place.ok && m.canShow()
}

// refresh updates the menu once the caret was moved with the mouse, or the fields have changed.
func (m *Model) refresh() {
	m.find(true)
	if !m.canOpen() {
		m.menu.Close()
	}
}

// found is what the suggestions were last looked up for.
type found struct {
	version uint64
	at      textedit.Range
}

// find looks up what to suggest at the caret. Unless again is set, it does nothing if that's
// where it last did.
func (m *Model) find(again bool) {
	now := found{m.ed.Version(), m.ed.Range()}
	if !again && now == m.found {
		return
	}
	m.found = now
	m.place, m.rows, m.wide = m.caretPlace(), m.rows[:0], widths{}
	switch p := &m.place; {
	case !p.ok:
	case p.field == nil:
		for i := range m.fields {
			f := &m.fields[i]
			m.wide.add(f.Name+":", f.Detail, 0)
			if n, ok := match.PrefixFold(f.Name, p.typed); ok {
				m.rows = append(m.rows, suggestion{text: f.Name + ":", detail: f.Detail, pos: upTo(f.Name, n)})
			}
		}
	default:
		m.findValues(p)
	}
	m.list.SetSource(list.Of(m.rows, func(s suggestion) list.Item { return list.Item{Key: s.text, Title: s.text} }))
}

// findValues looks up the values of the field at p. Those that the query already has are
// left out.
func (m *Model) findValues(p *place) {
	q := m.read()
	values := p.field.values(q)
	var f match.Func
	if p.typed != "" && p.typed != m.opened {
		f = match.Fuzzy(p.typed)
	}
	for _, v := range values {
		m.wide.add(v.Text, v.Detail, v.Count)
		if slices.Contains(q.Filters, Filter{Field: p.field.Name, Op: p.filter.Op, Value: v.Text}) {
			continue
		}
		s := suggestion{text: v.Text, detail: v.Detail, count: v.Count}
		if f != nil {
			var ok bool
			if s.score, s.pos, ok = f(v.Text, nil); !ok {
				continue
			}
		}
		m.rows = append(m.rows, s)
	}
	if f != nil {
		slices.SortStableFunc(m.rows, func(a, b suggestion) int { return b.score - a.score })
	}
}

// upTo returns where each letter of the first n bytes of s is.
func upTo(s string, n int) []int {
	var out []int
	for i := range s[:n] {
		out = append(out, i)
	}
	return out
}

// home puts the menu's cursor on the value that's typed, or on the first row.
func (m *Model) home() {
	if m.place.field == nil || !m.list.SetCursor(m.place.filter.Value) {
		m.list.Collection().Home()
	}
}

// cursor returns the row that the menu's cursor is on.
func (m *Model) cursor() int {
	_, k, ok := m.list.Cursor()
	if !ok {
		return -1
	}
	return slices.IndexFunc(m.rows, func(s suggestion) bool { return s.text == k })
}

// enters reports whether enter takes the suggestion under the cursor. That's so once the
// user has moved the cursor to it, and where what's typed can't be submitted: a field without a
// value, or part of a value of a strict field.
func (m *Model) enters() bool {
	if !m.menu.IsOpen() || len(m.rows) == 0 {
		return false
	}
	p := &m.place
	if m.moved || p.field == nil {
		return m.moved
	}
	return p.typed == "" || p.field.Strict && !p.known && p.filter.Op != Contains && p.filter.Op != NotContains
}

// next moves the menu's cursor down, or opens the menu.
func (m *Model) next() tea.Cmd {
	if !m.menu.IsOpen() {
		return m.Open()
	}
	m.moved = true
	return m.list.Collection().Step(1)
}

// prev moves the menu's cursor up. On the first row, it leaves the menu.
func (m *Model) prev() tea.Cmd {
	if m.cursor() <= 0 {
		m.moved = false
		return nil
	}
	return m.list.Collection().Step(-1)
}

// accept puts suggestion i in place of what's typed. After a field, the menu goes on to its
// values.
func (m *Model) accept(i int) tea.Cmd {
	if i < 0 || i >= len(m.rows) {
		return nil
	}
	s, p := m.rows[i].text, m.place
	m.ed.Select(textedit.Pos{Col: p.from}, textedit.Pos{Col: p.to})
	if p.field == nil {
		m.ed.Insert(s)
		return m.after(true)
	}
	p.filter.Value = s
	m.ed.InsertChip(chipOf(p.filter))
	if at := m.ed.Cursor(); strings.HasPrefix(m.ed.Line(0)[at.Col:], " ") {
		m.ed.SetCursor(textedit.Pos{Col: at.Col + 1}, false)
	} else {
		m.ed.Insert(" ")
	}
	return m.after(true)
}

// hints returns the lines under the suggestions: the field's hint, and until there's an operator
// or a value, the operators it can have.
func (m *Model) hints() []string {
	f := m.place.field
	if f == nil {
		return nil
	}
	var out []string
	if f.Hint != "" {
		out = append(out, f.Hint)
	}
	if m.place.typed == "" && m.place.filter.Op == Is {
		out = append(out, operators(f))
	}
	return out
}

// operators returns the line that says which operators f takes.
func operators(f *Field) string {
	if f.Ordered {
		return "! not · ~ contains · < less · > more"
	}
	return "! not · ~ contains"
}
