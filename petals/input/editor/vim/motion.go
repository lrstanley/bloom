// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // Keys are clearest by their names.
package vim

import (
	"image"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/input/editor"
	"bloomfx.dev/petals/input/editor/internal/columns"
)

type pos = bloom.Pos

// motion is where a key goes to.
type motion struct {
	to pos
	// lines is set if an operator takes whole lines, and past if it also takes the
	// character at to.
	lines, past bool
	from        *pos // for a text object, where it starts
	jump        bool // whether ctrl+o comes back from it
	goal        bool // whether it keeps the column to go up and down in
}

// endGoal is the column after $, which is the end of every line.
const endGoal = math.MaxInt

// text reads the buffer a character at a time.
type text struct{ *bloom.Buffer }

// at returns the character at p, which is "\n" at the end of a line.
func (t text) at(p pos) rune {
	s := t.Text(p.Line)
	if p.Col >= len(s) {
		return '\n'
	}
	r, _ := utf8.DecodeRuneInString(s[p.Col:])
	return r
}

// columnsOf returns where the characters of the text are drawn, until it changes.
func columnsOf(e *editor.Editor) columns.Columns { return columns.Of(e.View(), e.Frame()) }

func (t text) end(line int) pos { return pos{Line: line, Col: len(t.Text(line))} }

// last returns the last character of a line, which the caret can be on.
func (t text) last(line int) pos {
	e := t.end(line)
	if e.Col == 0 {
		return e
	}
	return t.Prev(e)
}

func (t text) first(line int) pos {
	s := t.Text(line)
	return pos{Line: line, Col: len(s) - len(strings.TrimLeft(s, " \t"))}
}

type class uint8

const (
	blank class = iota
	punct
	letter
	// Scripts that are written without spaces are words of their own.
	han
	hiragana
	katakana
	hangul
	symbol
)

func scriptOf(r rune) class {
	switch {
	case unicode.Is(unicode.Han, r):
		return han
	case unicode.Is(unicode.Hiragana, r):
		return hiragana
	case unicode.Is(unicode.Katakana, r):
		return katakana
	case unicode.Is(unicode.Hangul, r):
		return hangul
	}
	return letter
}

func (t text) class(p pos, big bool) class {
	switch r := t.at(p); {
	case unicode.IsSpace(r):
		return blank
	case big:
		return letter
	case r > unicode.MaxLatin1 && unicode.IsSymbol(r):
		return symbol
	case r > unicode.MaxLatin1 && unicode.IsLetter(r):
		return scriptOf(r)
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
		return letter
	}
	return punct
}

// empty reports whether p is an empty line, which counts as a word.
func (t text) empty(p pos) bool { return p.Col == 0 && t.Text(p.Line) == "" }

func (t text) wordForward(p pos, big bool) pos {
	for c := t.class(p, big); c != blank && t.class(p, big) == c; {
		p = t.Next(p)
	}
	for start := p; t.class(p, big) == blank; {
		q := t.Next(p)
		if q == p || p != start && t.empty(p) {
			break
		}
		p = q
		if t.empty(p) {
			break
		}
	}
	return p
}

func (t text) wordEnd(p pos, big bool) pos {
	q := t.Next(p)
	for q != p && t.class(q, big) == blank {
		p, q = q, t.Next(q)
	}
	p = q
	for c := t.class(p, big); c != blank; p = q {
		if q = t.Next(p); q == p || t.class(q, big) != c {
			break
		}
	}
	return p
}

func (t text) wordBack(p pos, big bool) pos {
	q := t.Prev(p)
	for q != p && t.class(q, big) == blank && !t.empty(q) {
		p, q = q, t.Prev(q)
	}
	p = q
	for c := t.class(p, big); c != blank; p = q {
		if q = t.Prev(p); q == p || t.class(q, big) != c {
			break
		}
	}
	return p
}

// wordEndBack goes to the end of the word before.
func (t text) wordEndBack(p pos, big bool) pos {
	c := t.class(p, big)
	q := t.Prev(p)
	for q != p && c != blank && t.class(q, big) == c && q.Line == p.Line {
		p, q = q, t.Prev(q)
	}
	for q != p && t.class(q, big) == blank && !t.empty(q) {
		p, q = q, t.Prev(q)
	}
	return q
}

// wordFor is wordForward for an operator, which doesn't go past the end of a line that
// the word ends at.
func (t text) wordFor(p pos, big bool) pos {
	c, q := t.class(p, big), t.Next(p)
	if q.Line != p.Line || q == t.end(q.Line) {
		return q
	}
	if c != blank {
		for t.class(q, big) == c {
			q = t.Next(q)
		}
		if q == t.end(q.Line) {
			return q
		}
	}
	for q != t.end(q.Line) && t.class(q, big) == blank {
		q = t.Next(q)
	}
	return q
}

// paragraph returns the next blank line, or the one before.
func (t text) paragraph(line, step int) pos {
	is := func(l int) bool { return t.Text(l) == "" }
	for line >= 0 && line < t.Len() && is(line) {
		line += step
	}
	for line >= 0 && line < t.Len() && !is(line) {
		line += step
	}
	if line >= t.Len() {
		return t.end(t.Len() - 1)
	}
	return pos{Line: max(line, 0)}
}

// folded returns the lines of the closed fold that line is in, or else line.
func folded(e *editor.Editor, line int) (from, to int) {
	if f, ok := e.View().FoldedAt(line); ok {
		return f.From, f.To
	}
	return line, line
}

// down returns the line d lines down from line, or the last one before that. A closed fold
// is one line. It's false if there's none at all.
func down(e *editor.Editor, line, d int) (int, bool) {
	n := max(e.Buffer().Len(), 1)
	to := min(max(line+d, 0), n-1)
	if e.View().Folds() {
		to = line
		for ; d > 0; d-- {
			_, end := folded(e, to)
			if end+1 >= n {
				break
			}
			to = end + 1
		}
		for ; d < 0; d++ {
			start, _ := folded(e, to)
			if start == 0 {
				break
			}
			to, _ = folded(e, start-1)
		}
	}
	return to, d == 0 || to != line
}

// find returns where the nth c is after p on its line, or before it.
func (t text) find(p pos, c string, n int, back bool) (pos, bool) {
	s := t.Text(p.Line)
	at := p.Col
	for range n {
		var i int
		if back {
			i = strings.LastIndex(s[:at], c)
		} else {
			from := t.Next(pos{Line: p.Line, Col: at})
			if from.Line != p.Line {
				return p, false
			}
			if i = strings.Index(s[from.Col:], c); i >= 0 {
				i += from.Col
			}
		}
		if i < 0 {
			return p, false
		}
		at = i
	}
	return pos{Line: p.Line, Col: at}, true
}

// aim keeps the column of p to go up and down in.
func (k *Keys) aim(e *editor.Editor, p pos) {
	if k.goal >= 0 {
		return
	}
	t, cols := text{e.Buffer()}, columnsOf(e)
	switch {
	case t.at(p) == '\t' && (!k.mode.visual() || k.anchor.Before(p)):
		k.goal = cols.Column(t.Next(p)) - 1 // a tab has the caret at its end
	default:
		k.goal = cols.Column(p)
	}
}

// motion returns where the command's key goes to, and whether it's a motion that goes
// anywhere.
//
//nolint:funlen // It's a list of the keys.
func (k *Keys) motion(e *editor.Editor, c *command) (motion, bool) {
	t, p := text{e.Buffer()}, k.head(e)
	n := c.times()
	repeat := func(fn func(p pos) pos) motion {
		q := p
		for range n {
			r := fn(q)
			if r == q {
				break
			}
			q = r
		}
		return motion{to: q}
	}
	upDown := func(d int) (motion, bool) {
		line, ok := down(e, p.Line, d)
		if !ok {
			return motion{}, false
		}
		k.aim(e, p)
		cols := columnsOf(e)
		return motion{to: cols.At(line, k.goal), lines: true, goal: true}, true
	}
	lineAt := func(line int) motion {
		line, _ = folded(e, min(max(line, 0), t.Len()-1))
		return motion{to: t.first(line), lines: true, jump: true}
	}
	switch c.key {
	case "h", "left", "backspace":
		return repeat(func(p pos) pos {
			if p.Col == 0 {
				return p
			}
			return t.Prev(p)
		}), p.Col > 0
	case "l", "right", "space", " ":
		m := repeat(func(p pos) pos {
			if p.Col == len(t.Text(p.Line)) {
				return p
			}
			return t.Next(p)
		})
		return m, m.to != p
	case "j", "down", "ctrl+n":
		return upDown(n)
	case "k", "up", "ctrl+p":
		return upDown(-n)
	case "+", "enter", "-", "_":
		d := map[string]int{"-": -n, "_": n - 1}
		if _, ok := d[c.key]; !ok {
			d[c.key] = n
		}
		line, ok := down(e, p.Line, d[c.key])
		return motion{to: t.first(line), lines: true}, ok
	case "0", "home":
		return motion{to: pos{Line: p.Line}}, true
	case "^":
		return motion{to: t.first(p.Line)}, true
	case "$", "end":
		line, ok := down(e, p.Line, n-1)
		return motion{to: t.last(line), past: t.Text(line) != "", goal: true}, ok
	case "g_":
		line := min(p.Line+n-1, t.Len()-1)
		s := strings.TrimRight(t.Text(line), " \t")
		if s == "" {
			return motion{to: pos{Line: line}}, true
		}
		return motion{to: t.Prev(pos{Line: line, Col: len(s)}), past: true}, true
	case "|":
		cols := columnsOf(e)
		return motion{to: cols.At(p.Line, n-1)}, true
	case "w", "W":
		return repeat(func(p pos) pos { return t.wordForward(p, c.key == "W") }), true
	case "b", "B":
		return repeat(func(p pos) pos { return t.wordBack(p, c.key == "B") }), true
	case "e", "E":
		m := repeat(func(p pos) pos { return t.wordEnd(p, c.key == "E") })
		m.past = true
		return m, true
	case "ge", "gE":
		m := repeat(func(p pos) pos { return t.wordEndBack(p, c.key == "gE") })
		m.past = true
		return m, true
	case "}":
		m := repeat(func(p pos) pos { return t.paragraph(p.Line, 1) })
		m.jump = true
		return m, true
	case "{":
		m := repeat(func(p pos) pos { return t.paragraph(p.Line, -1) })
		m.jump = true
		return m, true
	case "gg":
		return lineAt(n - 1), true
	case "G":
		if c.n == 0 {
			n = t.Len()
		}
		return lineAt(n - 1), true
	case "%":
		return k.bracket(e, p)
	case "f", "F", "t", "T":
		k.last = *c
		return k.findChar(t, p, *c, n, false)
	case ";", ",":
		last := k.last
		if last.key == "" {
			return motion{}, false
		}
		if c.key == "," {
			last.key = string(last.key[0] ^ 0x20)
		}
		return k.findChar(t, p, last, n, true)
	case "n", "N", "*", "#":
		return k.search(e, c)
	case "`", "'":
		m, ok := k.marks[c.arg]
		if !ok {
			return motion{}, false
		}
		m = t.Clamp(m)
		if c.key == "'" {
			return motion{to: t.first(m.Line), lines: true, jump: true}, true
		}
		return motion{to: m, jump: true}, true
	case "H", "M", "L":
		vp, ok := e.View().Viewport(e.Frame())
		if !ok {
			return motion{}, false
		}
		top := vp.Pos.Line
		bottom := min(vp.AtRow(vp.Row+vp.Rows-1).Line, t.Len()-1)
		if last := vp.PosAt(image.Pt(0, vp.Rows-1)).Line; last >= top {
			bottom = last
		}
		switch c.key {
		case "H":
			return lineAt(min(top+n-1, bottom)), true
		case "L":
			return lineAt(max(bottom-n+1, top)), true
		}
		return lineAt((top + bottom) / 2), true
	}
	return motion{}, false
}

func (k *Keys) findChar(t text, p pos, c command, n int, again bool) (motion, bool) {
	arg := c.arg
	back := c.key == "F" || c.key == "T"
	from := p
	if again && c.key == "t" { // the one it's in front of doesn't count
		from = t.Next(p)
		if from.Line != p.Line || !strings.HasPrefix(t.Text(p.Line)[from.Col:], arg) {
			from = p
		}
	}
	if again && c.key == "T" && p.Col > 0 {
		if q := t.Prev(p); strings.HasPrefix(t.Text(p.Line)[q.Col:], arg) {
			from = q
		}
	}
	to, ok := t.find(from, arg, n, back)
	if !ok {
		return motion{}, false
	}
	switch c.key {
	case "t":
		to = t.Prev(to)
	case "T":
		to = t.Next(to)
	}
	return motion{to: to, past: !back}, true
}

// bracket goes from the first bracket at or after p on its line to the one that matches.
func (k *Keys) bracket(e *editor.Editor, p pos) (motion, bool) {
	s := e.Buffer().Text(p.Line)
	i := strings.IndexAny(s[p.Col:], "()[]{}")
	if i < 0 {
		return motion{}, false
	}
	to, ok := e.View().Pair(pos{Line: p.Line, Col: p.Col + i})
	return motion{to: to, past: true, jump: true}, ok
}

// object returns the text that a text object is, such as "iw".
func (k *Keys) object(e *editor.Editor, c *command) (motion, bool) {
	t, p := text{e.Buffer()}, k.head(e)
	inner, what := c.key[0] == 'i', c.key[1:]
	span := func(from, to pos) (motion, bool) { return motion{from: &from, to: to}, true }
	switch what {
	case "w", "W":
		from, to := t.word(p, what == "W", inner, c.times())
		if !inner && t.class(p, false) == blank && t.Next(to) == to && t.class(t.Prev(to), false) == blank {
			return motion{}, false // there's no word after the spaces
		}
		return span(from, to)
	case `"`, "'", "`":
		return k.quotes(t, p, what, inner)
	case "p":
		from, to, ok := t.paragraphAt(p.Line, inner)
		if !ok {
			return motion{}, false
		}
		return motion{from: &pos{Line: from}, to: pos{Line: to}, lines: true}, true
	}
	i := strings.Index("()b{}B[]r<>a", what)
	if len(what) != 1 || i < 0 || what == "r" || what == "a" {
		return motion{}, false
	}
	open := []string{"(", "{", "[", "<"}[i/3]
	from, to, ok := t.around(e, p, open, c.times())
	for q := p; !ok; { // without one around the caret, it's the next
		r := t.Next(q)
		if r == q || r.Line-p.Line > maxLines {
			return motion{}, false
		}
		if q = r; strings.HasPrefix(t.Text(q.Line)[q.Col:], open) {
			if from, to, ok = t.around(e, q, open, 1); !ok {
				return motion{}, false
			}
		}
	}
	if !inner {
		return span(from, t.Next(to))
	}
	from = t.Next(from)
	if strings.TrimSpace(t.Text(to.Line)[:to.Col]) == "" && to.Line > from.Line {
		// A block's lines, without those of its brackets.
		if t.at(from) != '\n' {
			return span(from, pos{Line: to.Line})
		}
		if to.Line == from.Line+1 {
			return motion{}, false
		}
		return motion{from: &pos{Line: from.Line + 1}, to: pos{Line: to.Line - 1}, lines: true}, true
	}
	return span(from, to)
}

// word returns the n words at p, where spaces are words too. Unless inner is set, it's n
// words with the spaces after them, or before them if there are none.
func (t text) word(p pos, big, inner bool, n int) (from, to pos) {
	from = p
	on := t.class(p, big)
	for from.Col > 0 && t.class(t.Prev(from), big) == on {
		from = t.Prev(from)
	}
	to = from
	run := func() {
		end := t.end(to.Line)
		for c := t.class(to, big); to != end && t.class(to, big) == c; {
			to = t.Next(to)
		}
	}
	if inner {
		for range n {
			run()
		}
		return from, to
	}
	if on == blank { // the spaces come first, and can go on in the next lines
		for i := range n {
			if i > 0 && to != t.end(to.Line) {
				to = t.Prev(to)
			}
			to = t.Next(t.wordEndStop(to, big))
		}
		return from, to
	}
	spaced := false
	for range n {
		run()
		had := to
		if t.class(to, big) == blank {
			run()
		}
		spaced = to != had
	}
	if !spaced {
		at := from
		for at.Col > 0 && t.class(t.Prev(at), big) == blank {
			at = t.Prev(at)
		}
		if at.Col > 0 { // the indent of a line stays
			from = at
		}
	}
	return from, to
}

// wordEndStop is wordEnd, but stops at an empty line.
func (t text) wordEndStop(p pos, big bool) pos {
	q := t.Next(p)
	for q != p && t.class(q, big) == blank {
		if t.empty(q) {
			return q
		}
		p, q = q, t.Next(q)
	}
	if q == p {
		return p
	}
	return t.wordEnd(p, big)
}

// paragraphAt returns the lines of a paragraph or the blank ones between two. Unless
// inner is set, it's a paragraph with the blank lines after it, or else before it.
func (t text) paragraphAt(line int, inner bool) (from, to int, ok bool) {
	is := func(l int) bool { return strings.TrimSpace(t.Text(l)) == "" }
	from, to = line, line
	b := is(line)
	for from > 0 && is(from-1) == b {
		from--
	}
	for to < t.Len()-1 && is(to+1) == b {
		to++
	}
	if !inner {
		had := to
		for to < t.Len()-1 && is(to+1) != b {
			to++
		}
		if b && to == had {
			return from, to, false
		}
		for to == had && from > 0 && is(from-1) != b {
			from--
		}
	}
	return from, to, true
}

// quotes returns the string at p, or the next on its line.
func (k *Keys) quotes(t text, p pos, q string, inner bool) (motion, bool) {
	s := t.Text(p.Line)
	open := -1
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] != q[0] {
			continue
		}
		if open < 0 {
			open = i
			continue
		}
		if i >= p.Col {
			from, to := pos{Line: p.Line, Col: open}, pos{Line: p.Line, Col: i + 1}
			if inner {
				from.Col++
				to.Col--
			} else {
				for to.Col < len(s) && s[to.Col] == ' ' {
					to.Col++
				}
			}
			return motion{from: &from, to: to}, true
		}
		open = -1
	}
	return motion{}, false
}

// maxLines is how far away a bracket is looked for.
const maxLines = 5000

// around returns the nth pair of brackets around p.
func (t text) around(e *editor.Editor, p pos, open string, n int) (from, to pos, ok bool) {
	closing := map[string]rune{"(": ')', "{": '}', "[": ']', "<": '>'}[open]
	opening := rune(open[0])
	depth := n
	if t.at(p) == closing {
		if q, there := e.View().Pair(p); there && n == 1 {
			return q, p, true
		}
		depth++
	}
	q := p
	if t.at(p) == opening {
		depth--
	}
	for depth > 0 {
		r := t.Prev(q)
		if r == q || p.Line-r.Line > maxLines {
			return p, p, false
		}
		q = r
		switch t.at(q) {
		case opening:
			depth--
		case closing:
			depth++
		}
	}
	if end, there := e.View().Pair(q); there {
		return q, end, true
	}
	r := q // brackets that the view doesn't pair
	for depth = 1; depth > 0; {
		s := t.Next(r)
		if s == r || s.Line-q.Line > maxLines {
			return p, p, false
		}
		r = s
		switch t.at(r) {
		case opening:
			depth++
		case closing:
			depth--
		}
	}
	return q, r, true
}
