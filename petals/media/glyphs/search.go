// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"bloomfx.dev/petals/collection"
	"github.com/charmbracelet/x/ansi"
)

// item is a glyph in the grid, or the heading of a set if glyph is nil.
type item struct {
	glyph *Glyph // in the skin tone picked
	plain *Glyph // as it is in its set
	set   int
	key   string
	width int  // of the glyph, in cells
	odd   bool // the width isn't that of most in the set
	hit   bool // the search matches it, or there's no search
}

// tone puts the item in a skin tone, if it comes in them.
func (it *item) tone(t Tone) {
	it.glyph = it.plain
	if it.plain.Toned != nil && t != ToneNone {
		g := *it.plain
		g.Text, g.Name = g.Toned(t), g.Name+": "+t.String()
		it.glyph = &g
	}
	it.width = it.glyph.Width()
}

// face returns what shows for the glyph in the grid, whether that stands in for it, and
// how many cells it takes.
func (it *item) face(st *Styles) (face string, stand bool, width int) {
	face, stand = it.glyph.face(st, it.width)
	if face == it.glyph.Text {
		return face, stand, it.width
	}
	return face, stand, ansi.StringWidth(face)
}

// source is what the grid shows: items, by their positions in all of them.
type source struct {
	all   []item
	shown []int
	sets  []Set
}

func (s *source) Len() int { return len(s.shown) }

func (s *source) Item(i int) collection.Item {
	it := &s.all[s.shown[i]]
	if it.glyph == nil {
		return collection.Item{Key: it.key, Text: s.sets[it.set].Name, Inert: true}
	}
	// The cursor passes over what's disabled, which takes it from match to match.
	return collection.Item{Key: it.key, Text: it.glyph.Name, Disabled: !it.hit}
}

// query is what's searched for, ready to match glyphs.
type query struct {
	text string
	fn   collection.MatchFunc
	code rune // the code point that text is, or -1
}

// newQuery returns the query for text. Case doesn't matter in it, because the names
// in Unicode are all capitals.
func newQuery(text string, fn collection.Matcher) query {
	q := query{text: text, code: -1}
	if text == "" {
		return q
	}
	q.fn = fn(strings.ToLower(text))
	hex, prefixed := text, false
	if len(text) > 2 && (text[0] == 'U' || text[0] == 'u') && text[1] == '+' {
		hex, prefixed = text[2:], true
	}
	// Without the U+, fewer than four digits are more likely a word, or a number.
	if code, err := strconv.ParseUint(hex, 16, 32); err == nil && (prefixed || len(hex) >= 4) && code <= utf8.MaxRune {
		q.code = rune(code)
	}
	return q
}

// matches reports whether g has the words of q in its name or keywords, or is itself
// what q says.
func (q *query) matches(g *Glyph) bool {
	if q.text == "" || g.Text == q.text {
		return true
	}
	if q.code >= 0 {
		if r, n := utf8.DecodeRuneInString(g.Text); r == q.code && n == len(g.Text) {
			return true
		}
	}
	if _, _, ok := q.fn(g.Name, nil); ok || g.Keywords == "" {
		return ok
	}
	_, _, ok := q.fn(g.Name+" "+g.Keywords, nil)
	return ok
}

// letters returns where the name of g has the words of q.
func (q *query) letters(g *Glyph) []int {
	if q.text == "" {
		return nil
	}
	_, pos, _ := q.fn(g.Name, nil)
	return pos
}

// search shows what matches text, and moves the cursor to a match.
func (m *Model) search(text string) {
	was := m.query.text
	cur := m.at()
	if was == "" && cur != nil {
		m.origin = cur.key
	}
	from := m.origin
	if text == "" && cur != nil {
		from = cur.key // stay on what was found
	}
	m.query = newQuery(text, m.matcher)
	m.apply(from)
}

// apply matches every glyph, and puts the cursor on the first match from the one with
// key from on.
func (m *Model) apply(from string) {
	m.matched, m.pointing = 0, false
	clear(m.hits)
	start, first, next := -1, -1, -1
	text := m.query.text
	for i := range m.src.all {
		it := &m.src.all[i]
		if it.key == from {
			start = i
		}
		if it.glyph == nil {
			continue
		}
		if it.hit = m.query.matches(it.plain) || it.glyph.Text == text; !it.hit {
			continue
		}
		m.matched++
		m.hits[it.set]++
		if first < 0 {
			first = i
		}
		if next < 0 && start >= 0 {
			next = i
		}
	}
	m.src.shown = m.src.shown[:0]
	for i := range m.src.all {
		it := &m.src.all[i]
		if !m.only || it.hit || it.glyph == nil && m.hits[it.set] > 0 {
			m.src.shown = append(m.src.shown, i)
		}
	}
	m.rows.SetSource(m.src)
	if next < 0 {
		next = first
	}
	if next >= 0 {
		m.rows.SetCursor(m.src.all[next].key)
		m.reveal()
	}
	m.retab()
	m.sh.Counted()
}
