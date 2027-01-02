// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//nolint:goconst // Keys are clearest by their names.
package vim

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

// maxPlaying is how deep macros can run each other.
const maxPlaying = 20

// do runs a command, and reports whether there is one for the key.
func (k *Keys) do(e *editor.Editor, c *command) (tea.Cmd, bool) {
	keys, rev, mode := slices.Clone(k.since), e.Buffer().Rev(), k.mode
	extent := k.extent(e)
	cmd, used := k.run(e, c)
	if used && !k.redoes && e.Buffer().Rev() != rev && k.mode == Normal &&
		(mode.visual() && c.key == "u" || !slices.Contains([]string{"u", "ctrl+r", ".", "@", ":", "&"}, c.key)) {
		k.dot = repeat{keys: keys}
	}
	if used && !k.redoes && mode.visual() && (k.mode == Insert || k.mode == Normal && c.key != ":" && e.Buffer().Rev() != rev) {
		k.dot.mode, k.dot.lines, k.dot.cols = mode, extent[0], extent[1]
	} else if used && !k.redoes && k.mode != mode && !mode.visual() && !k.mode.visual() {
		k.dot.mode = Normal
	}
	return cmd, used
}

// extent returns over how many lines and characters the visual mode selects.
func (k *Keys) extent(e *editor.Editor) [2]int {
	if !k.mode.visual() {
		return [2]int{}
	}
	cols := columnsOf(e)
	a, b := k.anchor, k.head(e)
	if b.Before(a) {
		a, b = b, a
	}
	if k.mode == VisualBlock {
		left, right := k.columns(e)
		if right == endGoal {
			return [2]int{b.Line - a.Line, endGoal}
		}
		return [2]int{b.Line - a.Line, right - left}
	}
	if a.Line == b.Line {
		return [2]int{0, cols.Column(b) - cols.Column(a)}
	}
	return [2]int{b.Line - a.Line, cols.Column(b)}
}

func (k *Keys) run(e *editor.Editor, c *command) (tea.Cmd, bool) {
	if k.mode.visual() {
		if cmd, used := k.visual(e, c); used {
			return cmd, true
		}
	} else if c.op != "" {
		return k.operate(e, c), true
	}
	if m, ok := k.motion(e, c); ok {
		if m.jump {
			k.jumped(e)
		}
		if !m.goal {
			k.goal = -1
		} else if c.key == "$" || c.key == "end" {
			k.goal = endGoal
		}
		k.settle(e, m.to)
		return nil, true
	}
	if k.scroll(e, c) {
		return nil, true
	}
	if cmd, used := k.ask(e, c); used {
		return cmd, true
	}
	if k.mode.visual() {
		return nil, false
	}
	k.goal = -1
	return k.normal(e, c)
}

// scroll handles the keys that scroll.
func (k *Keys) scroll(e *editor.Editor, c *command) bool {
	page := func(n float64) bool {
		k.moved(e, func() { e.Page(n, false) })
		return true
	}
	switch c.key {
	case "ctrl+f", "pgdown":
		return page(float64(c.times()))
	case "ctrl+b", "pgup":
		return page(-float64(c.times()))
	case "ctrl+d":
		return page(0.5)
	case "ctrl+u":
		return page(-0.5)
	case "gj", "gk":
		n := c.times()
		if c.key == "gk" {
			n = -n
		}
		k.moved(e, func() { e.MoveRows(n, false) })
		return true
	}
	if e.View().Folds() && k.fold(e, c) {
		return true
	}
	vp, ok := e.View().Viewport(e.Frame())
	if !ok {
		return false
	}
	to := func(at bloom.ViewportPos) bool { e.View().ScrollTo(at); return true }
	at := caret(k.head(e))
	cell, _ := vp.CaretCell(at)
	row := vp.Row + cell.Y
	switch c.key {
	case "zt", "zenter":
		return to(vp.AtRow(row))
	case "zz", "z.":
		return to(vp.AtRow(row - vp.Rows/2))
	case "zb", "z-":
		return to(vp.AtRow(row - vp.Rows + 1))
	case "ctrl+e", "ctrl+y":
		n := c.times()
		if c.key == "ctrl+y" {
			n = -n
		}
		vp.Pos = vp.Down(n)
		e.View().ScrollTo(vp.Pos)
		if vp.Show(at) != vp.Pos { // the caret stays in sight
			k.moved(e, func() { e.MoveRows(n, false) })
		}
		return true
	}
	return false
}

// fold handles the keys that open and close folds.
func (k *Keys) fold(e *editor.Editor, c *command) bool {
	switch c.key {
	case "za":
		if !e.Fold(false) {
			e.Fold(true)
		}
	case "zo", "zO":
		e.Fold(false)
	case "zc", "zC":
		for range c.times() {
			e.Fold(true)
		}
	case "zM":
		e.FoldAll(true)
	case "zR":
		e.FoldAll(false)
	case "zv":
		e.View().Unfold(k.head(e).Line)
	default:
		return false
	}
	k.settle(e, k.head(e))
	return true
}

func caret(p pos) bloom.Range { return bloom.Range{Anchor: p, Head: p} }

// moved runs a method of the editor that moves the caret, and keeps to a visual mode.
func (k *Keys) moved(e *editor.Editor, fn func()) {
	fn()
	p := e.Caret()
	if last := (text{e.Buffer()}).last(p.Line); last.Before(p) && k.mode != Visual && k.mode != VisualLine {
		e.MoveTo(last, false)
	}
	k.show(e)
}

// ask handles the keys that search, and those that ask the assistant or the program.
func (k *Keys) ask(e *editor.Editor, c *command) (tea.Cmd, bool) {
	switch c.key {
	case "/", "?":
		k.back = c.key == "?"
		k.jumped(e)
		if k.playing > 0 {
			k.findAgain(e, k.stroke.find)
			break
		}
		e.View().OpenFind()
	case ":":
		start := ""
		if k.mode.visual() {
			start = "'<,'>"
			k.leaveVisual(e)
		} else if c.n > 0 {
			start = ".,.+" + strconv.Itoa(c.n-1)
		}
		if k.playing > 0 {
			return k.command(e, k.stroke.answer), true
		}
		e.Ask(":", start, func(s string) tea.Cmd {
			if r := k.recorded(); r != nil {
				r.answer = s
			}
			return k.command(e, s)
		})
	case "K":
		return e.Hover(), true
	case "gd", "ctrl+]":
		k.jumped(e)
		return e.Definition(), true
	case "]d", "[d":
		k.jumped(e)
		if !e.NextProblem(c.key == "]d") {
			said(e, "no problems")
		}
	case "ctrl+o":
		k.goBack(e, -1)
	case "ctrl+i", "tab":
		k.goBack(e, 1)
	default:
		return nil, false
	}
	return nil, true
}

// findAgain goes to the first match of q at the caret or after it, as the find bar does.
func (k *Keys) findAgain(e *editor.Editor, q code.Query) {
	v, p := e.View(), k.head(e)
	if q.Text == "" || v.Find(q, nil) != nil || !v.Next(p, e.Frame()) {
		return
	}
	m, _ := v.Match()
	k.settle(e, pos{Line: m.Line, Col: m.Start})
}

// search goes to a match of the search. For * and #, that's of the word at the caret.
func (k *Keys) search(e *editor.Editor, c *command) (motion, bool) {
	t, p := text{e.Buffer()}, k.head(e)
	next := c.key == "n" || c.key == "*"
	if c.key == "*" || c.key == "#" {
		for t.class(p, false) != letter {
			if p == t.end(p.Line) {
				return motion{}, false
			}
			p = t.Next(p)
		}
		from, to := t.word(p, false, true, 1)
		if err := e.View().Find(code.Query{Text: t.TextIn(from, to), Word: true, Case: true}, nil); err != nil {
			return motion{}, false
		}
		k.back = false
		p = from
	} else if k.back {
		next = !next
	}
	v := e.View()
	if _, n := v.Matches(); n == 0 {
		if q := v.Query(); q.Text != "" { // it was closed
			_ = v.Find(q, nil)
		}
	}
	for range c.times() {
		step := v.Prev
		if next {
			step, p = v.Next, t.Next(p)
		}
		if !step(p, e.Frame()) {
			failed(e, "no matches")
			return motion{}, false
		}
		m, _ := v.Match()
		p = pos{Line: m.Line, Col: m.Start}
	}
	return motion{to: p, jump: true}, true
}

// operate runs an operator over a motion or a text object.
func (k *Keys) operate(e *editor.Editor, c *command) tea.Cmd {
	t, p := text{e.Buffer()}, k.head(e)
	var m motion
	ok := true
	switch {
	case c.key == "line":
		m.lines = true
		m.to.Line, ok = down(e, p.Line, c.times()-1)
	case len(c.key) > 1 && (c.key[0] == 'i' || c.key[0] == 'a'):
		m, ok = k.object(e, c)
	case c.op == "c" && (c.key == "w" || c.key == "W") && t.class(p, false) != blank:
		// cw doesn't take the spaces after the word.
		_, end := t.word(p, c.key == "W", true, 1)
		for range c.times() - 1 {
			end = t.Next(t.wordEnd(end, c.key == "W"))
		}
		m = motion{to: end}
	default:
		if c.key == "w" || c.key == "W" {
			m.to = p
			for range c.times() - 1 {
				m.to = t.wordForward(m.to, c.key == "W")
			}
			m.to = t.wordFor(m.to, c.key == "W")
			break
		}
		m, ok = k.motion(e, c)
		if ok && c.key == "%" && m.to.Before(p) {
			q := t.Next(p)
			m.from, m.past = &q, false
		}
	}
	k.goal = -1
	if !ok {
		return nil
	}
	from := p
	if m.from != nil {
		from = *m.from
	}
	to := m.to
	if to.Before(from) {
		from, to = to, from
	}
	if m.past {
		to = t.Next(to)
		if to.Line > from.Line && to.Col == 0 && m.to.Line < to.Line {
			to = t.end(m.to.Line)
		}
	}
	bare := !t.first(from.Line).Before(from) // it starts with the text of its line
	if !m.lines && !m.past && to.Line > from.Line && to.Col == 0 {
		// Up to the start of a line is up to the end of the one before.
		to = t.end(to.Line - 1)
		m.lines = bare
	}
	if c.op == "d" && !m.lines && to.Line > from.Line && bare && strings.TrimSpace(t.Text(to.Line)[to.Col:]) == "" {
		m.lines = true // nothing would be left of them
	}
	return k.apply(e, c, []bloom.Range{{Anchor: from, Head: to}}, Normal, m.lines)
}

// apply runs an operator over ranges, or the lines they're on. mode is the one they were
// selected in, or [Normal].
func (k *Keys) apply(e *editor.Editor, c *command, rs []bloom.Range, mode Mode, lines bool) tea.Cmd {
	t := text{e.Buffer()}
	from, to := rs[0].Anchor, rs[len(rs)-1].Head
	first, last := from.Line, to.Line
	if mode == Visual && to.Col == 0 && last > first {
		last-- // it ends with the end of the line before
	}
	if lines {
		first, _ = folded(e, first)
		_, last = folded(e, last)
	}
	var parts []string
	for _, r := range rs {
		parts = append(parts, t.TextIn(r.From(), r.To()))
	}
	taken := strings.Join(parts, "\n")
	if lines {
		taken = t.TextIn(pos{Line: first}, t.end(last)) + "\n"
	}
	var cmd tea.Cmd
	switch c.op {
	case "y":
		cmd = tea.Batch(k.keep(e, c, taken, lines, true), e.Flash(rs...))
		switch object := len(c.key) == 2 && strings.IndexByte("ia", c.key[0]) >= 0; {
		case lines && (object || mode == VisualLine):
			from.Col = 0
		case lines && first == k.head(e).Line:
			from = k.head(e)
		case lines:
			from.Col = min(k.head(e).Col, from.Col)
		}
		k.settle(e, from)
		if n := last - first + 1; n > 2 {
			said(e, strconv.Itoa(n)+" lines copied")
		}
	case "d":
		if e.IsReadOnly() {
			return nil
		}
		cmd = k.keep(e, c, taken, lines, false)
		if lines {
			e.DeleteLines(first, last)
			k.settle(e, t.first(min(first, t.Len()-1)))
			break
		}
		k.cut(e, rs)
		k.settle(e, from)
	case "c":
		if e.IsReadOnly() {
			return nil
		}
		cmd = k.keep(e, c, taken, lines, false)
		k.open(e)
		if lines { // the first line stays, with its indent
			from = t.first(first)
			rs = []bloom.Range{{Anchor: from, Head: t.end(last)}}
		}
		block := len(rs) > 1
		cols := columnsOf(e)
		col := cols.Column(from)
		k.cut(e, rs)
		if block {
			k.insert.col, k.insert.home = col, from
			for l := first + 1; l <= last; l++ {
				k.insert.block = append(k.insert.block, l)
			}
		}
		k.begin(e, from, 1)
	case ">", "<":
		n := 1
		if mode.visual() {
			n = c.times()
		}
		if c.op == "<" {
			n = -n
		}
		e.Indent(first, last, n)
		k.settle(e, t.first(first))
	case "gc":
		if !e.ToggleComment(first, last) && !e.IsReadOnly() {
			failed(e, "this language has no line comments")
		}
		k.settle(e, from)
	case "gu", "gU", "g~":
		if lines {
			rs = []bloom.Range{{Anchor: pos{Line: first}, Head: t.end(last)}}
		}
		k.letters(e, rs, c.op)
		k.settle(e, from)
	}
	return cmd
}

func (k *Keys) cut(e *editor.Editor, rs []bloom.Range) {
	edits := make([]bloom.Edit, 0, len(rs))
	for _, r := range rs {
		edits = append(edits, bloom.Edit{From: r.From(), To: r.To()})
	}
	e.Edit(edits...)
}

// letters changes the case of the letters in rs.
func (k *Keys) letters(e *editor.Editor, rs []bloom.Range, op string) {
	turn := func(r rune) rune {
		switch {
		case op == "gu" || op == "g~" && unicode.IsUpper(r):
			return unicode.ToLower(r)
		}
		return unicode.ToUpper(r)
	}
	edits := make([]bloom.Edit, 0, len(rs))
	for _, r := range rs {
		old := e.Buffer().TextIn(r.From(), r.To())
		if s := mapValid(turn, old); s != old {
			edits = append(edits, bloom.Edit{From: r.From(), To: r.To(), Text: s})
		}
	}
	e.Edit(edits...)
}

// mapValid is [strings.Map], but keeps bytes that aren't UTF-8.
func mapValid(fn func(r rune) rune, s string) string {
	var b strings.Builder
	for i, r := range s {
		if r == '\uFFFD' {
			n := len(string(r))
			if !strings.HasPrefix(s[i:], "\uFFFD") {
				n = 1
			}
			b.WriteString(s[i : i+n])
			continue
		}
		b.WriteRune(fn(r))
	}
	return b.String()
}

// visual runs a command on what's selected.
//
//nolint:gocognit,funlen // It's a list of the keys.
func (k *Keys) visual(e *editor.Editor, c *command) (tea.Cmd, bool) {
	t := text{e.Buffer()}
	lines := k.mode == VisualLine
	// Only what works on the text needs these, as a block has one for each line.
	selected := func() []bloom.Range {
		rs := k.selected(e)
		if lines {
			rs[0].Head = t.end(rs[0].Head.Line - 1)
		}
		return rs
	}
	apply := func(op string, whole bool) tea.Cmd {
		if e.IsReadOnly() && op != "y" {
			return nil
		}
		c.op = op
		mode, rs := k.mode, selected()
		k.leaveVisual(e)
		k.settle(e, k.was.anchor) // undoing it goes back to there
		var cmd tea.Cmd
		e.Group(func() { cmd = k.apply(e, c, rs, mode, lines || whole) })
		k.settle(e, k.head(e))
		return cmd
	}
	if len(c.key) == 2 && (c.key[0] == 'i' || c.key[0] == 'a') {
		m, ok := k.object(e, c)
		if !ok {
			return nil, true
		}
		if m.lines {
			k.mode = VisualLine
		}
		k.anchor = *m.from
		if !m.lines && m.from.Before(m.to) {
			m.to = t.Prev(m.to)
		}
		k.settle(e, m.to)
		return nil, true
	}
	switch c.key {
	case "v":
		k.enterVisual(e, Visual)
	case "V":
		k.enterVisual(e, VisualLine)
	case "ctrl+v":
		k.enterVisual(e, VisualBlock)
	case "o", "O":
		p := k.anchor
		k.anchor = k.head(e)
		k.settle(e, p)
	case "gv":
		k.reselect(e)
	case "d", "x", "delete", "backspace":
		return apply("d", false), true
	case "D", "X":
		return apply("d", k.mode != VisualBlock), true
	case "y":
		return apply("y", false), true
	case "Y":
		return apply("y", true), true
	case "c", "s":
		return apply("c", false), true
	case "C", "S", "R":
		return apply("c", true), true
	case ">", "<", "gc":
		return apply(c.key, false), true
	case "u", "gu":
		return apply("gu", false), true
	case "U", "gU":
		return apply("gU", false), true
	case "~", "g~":
		return apply("g~", false), true
	case "J", "gJ":
		from, to := k.span(e)
		k.leaveVisual(e)
		e.JoinLines(from, to, c.key == "J")
		k.settle(e, k.head(e))
	case "r":
		rs := selected()
		edits := make([]bloom.Edit, 0, len(rs))
		for _, r := range rs {
			s := mapValid(func(q rune) rune {
				if q == '\n' {
					return q
				}
				return -2
			}, t.TextIn(r.From(), r.To()))
			edits = append(edits, bloom.Edit{From: r.From(), To: r.To(), Text: strings.ReplaceAll(s, "\uFFFD", c.arg)})
		}
		k.leaveVisual(e)
		e.Edit(edits...)
		k.settle(e, rs[0].Anchor)
	case "p", "P":
		if e.IsReadOnly() {
			return nil, true
		}
		r := k.registers[orUnnamed(c.reg)]
		var cmd tea.Cmd
		e.Group(func() {
			// What was there goes to the unnamed register, or with P to none.
			if c.reg = 0; c.key == "P" {
				c.reg = '_'
			}
			rs := selected()
			at := rs[0].Anchor
			end := rs[len(rs)-1].Head
			atEnd := end == t.end(end.Line) && end.Col > 0
			last := lines && end.Line == t.Len()-1
			all := lines && at.Line == 0 && last || t.Len() == 1 && t.Text(0) == ""
			cmd = apply("d", false)
			switch {
			case lines && !r.lines: // it gets a line of its own
				k.put(e, register{text: r.text + "\n", lines: true}, c.times(), last, at)
				k.settle(e, t.first(min(at.Line, t.Len()-1)))
			case r.lines && !lines: // it parts the line
				s := "\n" + repeated(r.text, c.times())
				e.Edit(bloom.Edit{From: at, To: at, Text: s})
				k.settle(e, t.first(at.Line+1))
			default:
				k.put(e, r, c.times(), last || atEnd && !lines && at.Col > 0, at)
			}
			switch p := k.head(e); { // the line that a text always has isn't one of its own
			case all && lines && t.Text(0) == "" && t.Len() > 1:
				e.DeleteLines(0, 0)
				k.settle(e, pos{Line: p.Line - 1, Col: p.Col})
			case all && !lines && r.lines && t.Text(t.Len()-1) == "":
				e.DeleteLines(t.Len()-1, t.Len()-1)
				k.settle(e, p)
			}
		})
		return cmd, true
	case "I", "A":
		if k.mode != VisualBlock {
			return nil, true
		}
		left, right := k.columns(e)
		first, last := k.span(e)
		k.leaveVisual(e)
		k.open(e)
		k.insert.end = c.key == "A"
		cols := columnsOf(e)
		k.insert.col, k.insert.home = left, cols.At(first, left)
		if c.key == "A" {
			if k.insert.col = right; right != endGoal {
				k.insert.col++
			}
		}
		for l := first + 1; l <= last; l++ {
			k.insert.block = append(k.insert.block, l)
		}
		k.begin(e, cols.At(first, k.insert.col), 1)
	default:
		return nil, false
	}
	return nil, true
}

func orUnnamed(r rune) rune {
	switch {
	case r == 0:
		return '"'
	case r >= 'A' && r <= 'Z':
		return r + 'a' - 'A'
	}
	return r
}

func (k *Keys) reselect(e *editor.Editor) {
	if k.was.mode.visual() {
		k.mode, k.anchor = k.was.mode, e.Buffer().Clamp(k.was.anchor)
		if k.mode != VisualBlock {
			k.goal = -1
		}
		k.settle(e, k.was.head)
	}
}

// maxPut is how many bytes a count can make of a text.
const maxPut = 16 << 20

// repeated returns s n times, or as often as it fits in [maxPut].
func repeated(s string, n int) string {
	return strings.Repeat(s, min(n, max(maxPut/max(len(s), 1), 1)))
}

// put puts a register in at p, or after it.
func (k *Keys) put(e *editor.Editor, r register, n int, after bool, p pos) {
	t := text{e.Buffer()}
	if r.text == "" || e.IsReadOnly() {
		return
	}
	s := repeated(r.text, n)
	p = t.Clamp(p)
	if !r.lines {
		if after && p != t.end(p.Line) {
			p = t.Next(p)
		}
		if !e.Edit(bloom.Edit{From: p, To: p, Text: s}) {
			return
		}
		if strings.Contains(s, "\n") {
			k.settle(e, p)
			return
		}
		k.settle(e, t.Prev(pos{Line: p.Line, Col: p.Col + len(s)}))
		return
	}
	line := p.Line
	at := pos{Line: line}
	if after {
		line++
		at.Line++
		if line >= t.Len() {
			at = t.end(t.Len() - 1)
			s = "\n" + strings.TrimSuffix(s, "\n")
		}
	}
	e.Edit(bloom.Edit{From: at, To: at, Text: s})
	k.settle(e, t.first(line))
}

// normal runs the other commands of the normal mode.
//
//nolint:funlen // It's a list of the keys.
func (k *Keys) normal(e *editor.Editor, c *command) (tea.Cmd, bool) {
	t, p := text{e.Buffer()}, k.head(e)
	n := c.times()
	short := func(op, key string) (tea.Cmd, bool) { // a command that's short for another
		return k.operate(e, &command{reg: c.reg, n: c.n, op: op, key: key}), true
	}
	begin := func(p pos) (tea.Cmd, bool) {
		k.begin(e, p, n)
		return nil, true
	}
	switch c.key {
	case "i", "insert":
		return begin(p)
	case "a":
		if p != t.end(p.Line) {
			k.mode = Insert // so that the caret can be past the last character
			p = t.Next(p)
		}
		return begin(p)
	case "I":
		return begin(t.first(p.Line))
	case "A":
		return begin(t.end(p.Line))
	case "gi":
		if at, ok := k.marks["^"]; ok {
			p = at
		}
		return begin(p)
	case "o", "O":
		if e.IsReadOnly() {
			return nil, true
		}
		k.open(e)
		e.OpenLine(c.key == "O")
		return begin(e.Caret())
	case "R":
		if _, ok := begin(p); ok && k.mode == Insert {
			k.mode = Replace
		}
	case "v":
		k.enterVisual(e, Visual)
	case "V":
		k.enterVisual(e, VisualLine)
	case "ctrl+v":
		k.enterVisual(e, VisualBlock)
	case "gv":
		k.reselect(e)
	case "x", "delete":
		if t.Text(p.Line) == "" {
			return nil, true
		}
		return short("d", "l")
	case "X":
		return short("d", "h")
	case "s":
		if t.Text(p.Line) == "" {
			return begin(p)
		}
		return short("c", "l")
	case "S":
		return short("c", "line")
	case "D":
		return short("d", "$")
	case "C":
		if t.Text(p.Line) == "" {
			return begin(p)
		}
		return short("c", "$")
	case "Y":
		return short("y", "$")
	case "r":
		k.replace(e, c)
	case "J", "gJ":
		e.JoinLines(p.Line, p.Line+max(n-1, 1), c.key == "J")
		k.settle(e, e.Caret())
	case "~":
		to := p
		for range n {
			if to == t.end(p.Line) {
				break
			}
			to = t.Next(to)
		}
		k.letters(e, []bloom.Range{{Anchor: p, Head: to}}, "g~")
		k.settle(e, to)
	case "p", "P":
		if c.reg == '+' || c.reg == '*' {
			if c.key == "p" && p != t.end(p.Line) {
				e.MoveTo(t.Next(p), false)
			}
			return e.Paste(), true
		}
		k.put(e, k.registers[orUnnamed(c.reg)], n, c.key == "p", p)
	case "u":
		for range n {
			if !e.Undo() {
				said(e, "already at the oldest change")
				break
			}
		}
		k.settle(e, e.Caret())
	case "ctrl+r":
		for range n {
			if !e.Redo() {
				said(e, "already at the newest change")
				break
			}
		}
		k.settle(e, e.Caret())
	case ".":
		return k.again(e, c), true
	case "m":
		k.marks[c.arg] = p
	case "q":
		k.recording = c.arg
		k.macros[c.arg] = nil
	case "@":
		return k.play(e, c), true
	case "ctrl+a", "ctrl+x":
		if c.key == "ctrl+x" {
			n = -n
		}
		k.add(e, n)
	case "ctrl+l":
		e.View().CloseFind()
	default:
		return nil, false
	}
	return nil, true
}

func (k *Keys) replace(e *editor.Editor, c *command) {
	t, p := text{e.Buffer()}, k.head(e)
	to := p
	for range c.times() {
		if to == t.end(p.Line) {
			return // there aren't as many
		}
		to = t.Next(to)
	}
	if c.arg == "\n" {
		line := t.Text(p.Line)
		for to != t.end(p.Line) && t.class(to, false) == blank {
			to = t.Next(to)
		}
		e.Edit(bloom.Edit{From: p, To: to, Text: "\n" + line[:t.first(p.Line).Col]})
		k.settle(e, t.first(p.Line+1))
		return
	}
	e.Edit(bloom.Edit{From: p, To: to, Text: repeated(c.arg, c.times())})
	k.settle(e, pos{Line: p.Line, Col: p.Col + len(c.arg)*(c.times()-1)})
}

var numbers = regexp.MustCompile(`0[xX][0-9a-fA-F]+|-?\d+`)

// add adds n to the number at the caret, or after it on its line.
func (k *Keys) add(e *editor.Editor, n int) {
	p := k.head(e)
	s := e.Buffer().Text(p.Line)
	for _, at := range numbers.FindAllStringIndex(s, -1) {
		if at[1] <= p.Col {
			continue
		}
		num := s[at[0]:at[1]]
		if num[0] == '-' && at[0] > 0 && (text{e.Buffer()}).class(pos{Line: p.Line, Col: at[0] - 1}, false) == letter {
			at[0]++ // it's a dash
			num = num[1:]
		}
		var out string
		if len(num) > 2 && num[1]|0x20 == 'x' {
			v, err := strconv.ParseUint(num[2:], 16, 64)
			if err != nil {
				return
			}
			out = strconv.FormatUint(v+uint64(n), 16) //nolint:gosec // It goes around, as in vim.
			out = num[:2] + strings.Repeat("0", max(len(num)-2-len(out), 0)) + out
		} else {
			v, err := strconv.ParseInt(num, 10, 64)
			if err != nil {
				return
			}
			out = strconv.FormatInt(v+int64(n), 10)
		}
		e.Edit(bloom.Edit{From: pos{Line: p.Line, Col: at[0]}, To: pos{Line: p.Line, Col: at[1]}, Text: out})
		k.settle(e, pos{Line: p.Line, Col: at[0] + len(out) - 1})
		return
	}
}

// again does the last change again.
func (k *Keys) again(e *editor.Editor, c *command) tea.Cmd {
	d := k.dot
	if len(d.keys) == 0 || k.redoes {
		return nil
	}
	k.redoes = true
	defer func() { k.redoes, k.since = false, nil }()
	if d.mode.visual() { // over as much text as before
		t, p, cols := text{e.Buffer()}, k.head(e), columnsOf(e)
		k.mode, k.anchor = d.mode, p
		to := cols.At(min(p.Line+d.lines, t.Len()-1), d.cols)
		switch {
		case d.cols == endGoal:
			k.goal = endGoal
		case d.lines == 0 || d.mode == VisualBlock:
			to = cols.At(to.Line, cols.Column(p)+d.cols)
			if last := t.last(to.Line); last.Before(to) {
				to = last
			}
		}
		k.settle(e, to)
	}
	keys := d.keys
	if c.n > 0 { // the count replaces that of the change
		names := make([]string, len(keys))
		for i, m := range keys {
			names[i] = name(m)
		}
		old, _ := parse(names, k.mode.visual())
		keys = slices.Clone(keys)
		for _, i := range slices.Backward(old.counts) {
			keys = slices.Delete(keys, i, i+1)
		}
		for _, r := range slices.Backward([]rune(strconv.Itoa(c.n))) {
			keys = slices.Insert(keys, 0, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	var cmds []tea.Cmd
	e.Group(func() {
		for _, m := range keys {
			cmd, _ := k.press(e, m)
			cmds = append(cmds, cmd)
		}
		if d.insert && k.mode == Insert {
			e.Insert(d.text)
			k.leave(e)
		}
	})
	return tea.Batch(cmds...)
}

// play runs the keys that were recorded in a register.
func (k *Keys) play(e *editor.Editor, c *command) tea.Cmd {
	name := c.arg
	if name == "@" {
		name = k.registers['@'].text
	}
	keys := k.macros[name]
	if len(keys) == 0 || k.playing >= maxPlaying {
		return nil
	}
	k.registers['@'] = register{text: name}
	k.playing++
	defer func() { k.playing-- }()
	var cmds []tea.Cmd
	e.Group(func() {
		for range c.times() {
			before, at := e.Buffer().Rev(), k.head(e)
			for _, s := range keys {
				k.stroke = s
				cmd, _ := k.press(e, s.key)
				cmds = append(cmds, cmd)
			}
			if e.Buffer().Rev() == before && k.head(e) == at {
				break // it does nothing anymore
			}
		}
	})
	return tea.Batch(cmds...)
}
