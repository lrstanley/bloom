// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/lexed"
)

// Indent returns what a level of indentation in buf is, a tab or a number of spaces,
// and how many columns wide it is. It looks at the first lines that are indented.
// Without any, it's a tab.
func Indent(buf *bloom.Buffer) (unit string, width int) {
	const lines, enough = 2000, 100
	var steps [9]int
	tabs, seen, last := 0, 0, 0
	for i := 0; i < min(buf.Len(), lines) && seen < enough; i++ {
		text := buf.Text(i)
		rest := strings.TrimLeft(text, " \t")
		if rest == "" {
			continue
		}
		n := len(text) - len(rest)
		if n > 0 {
			seen++
			if text[0] == '\t' {
				tabs++
			}
		}
		if d := n - last; n > 0 && text[0] == ' ' && d > 1 && d < len(steps) {
			steps[d]++
		}
		last = n
	}
	best := 0
	for d, n := range steps {
		if n > steps[best] {
			best = d
		}
	}
	if best == 0 || tabs*2 >= seen {
		return "\t", buf.TabWidth()
	}
	return strings.Repeat(" ", best), best
}

// indentOf returns how many columns the text of a line is indented by, and whether
// there is any text. Tabs are tab columns wide.
func indentOf(text string, tab int) (col int, ok bool) {
	for i := range len(text) {
		switch text[i] {
		case ' ':
			col++
		case '\t':
			col += tab - col%tab
		default:
			return col, true
		}
	}
	return col, false
}

// indentAt is [indentOf] for a line of the text.
func (v *View) indentAt(line int) (col int, ok bool) {
	return indentOf(v.buf.Text(line), v.buf.TabWidth())
}

// blankIndent returns how far the guides go on a blank line, which is as far as on
// the lines around it that have text.
func (v *View) blankIndent(line int) int {
	const near = 50
	find := func(step int) int {
		for i := line + step; i >= 0 && i < v.buf.Len() && i != line+near*step; i += step {
			if n, ok := v.indentAt(i); ok {
				return n
			}
		}
		return 0
	}
	return max(find(-1), find(1))
}

const (
	// pairLines is how many lines are searched for the other bracket.
	pairLines = 5000
	brackets  = "()[]{}"
)

// pairOf is what the brackets were looked for.
type pairOf struct {
	rev uint64
	at  bloom.Pos
	on  bool
}

// Pair returns the position of the bracket that matches the one at p, and whether
// there's one. The brackets in strings and comments don't count, if the view has a
// highlighter that knows them. A bracket that's too many lines away isn't found.
func (v *View) Pair(p bloom.Pos) (bloom.Pos, bool) {
	v.sync()
	p = v.buf.Clamp(p)
	k := -1
	if text := v.buf.Text(p.Line); p.Col < len(text) {
		k = strings.IndexByte(brackets, text[p.Col])
	}
	if k < 0 {
		return bloom.Pos{}, false
	}
	same, other, step := brackets[k], brackets[k^1], 1-2*(k%2)
	depth := 0
	quoted := v.quoted(p.Line, p.Col)
	for l := p.Line; l >= 0 && l < v.buf.Len() && l != p.Line+step*pairLines; l += step {
		text := lexed.Clip(v.buf.Text(l))
		i, end := 0, len(text)
		switch {
		case l == p.Line:
			i = p.Col
		case step < 0:
			i = len(text) - 1
		}
		if step < 0 {
			end = -1
		}
		tokens := v.colors.Line(l)
		for ; i != end && i < len(text); i += step {
			c := text[i]
			if c != same && c != other || quotes(tokens, i) != quoted {
				continue
			}
			if c == same {
				depth++
			} else {
				depth--
			}
			if depth == 0 {
				return bloom.Pos{Line: l, Col: i}, true
			}
		}
		if quoted {
			break // a string's brackets match on its line only
		}
	}
	return bloom.Pos{}, false
}

func (v *View) quoted(line, col int) bool { return quotes(v.colors.Line(line), col) }

// quotes reports whether the byte at col is in a string or a comment.
func quotes(tokens []syntax.Token, col int) bool {
	for _, t := range tokens {
		if t.Start > col {
			break
		}
		if col < t.End {
			return t.Kind == syntax.String || t.Kind == syntax.Comment || t.Kind == syntax.Escape
		}
	}
	return false
}

// match finds the brackets to highlight: the one after the caret, or else the one
// before it, and the one that belongs to it.
func (v *View) match(on bool) {
	d := &v.drawn
	of := pairOf{rev: v.buf.Rev(), at: v.sel.Head, on: on && v.sel.Empty()}
	if of == d.pair {
		return
	}
	d.pair, d.brackets = of, [2]bloom.Pos{}
	if !of.on {
		return
	}
	for _, p := range [2]bloom.Pos{of.at, {Line: of.at.Line, Col: of.at.Col - 1}} {
		if p.Col < 0 {
			break
		}
		if q, ok := v.Pair(p); ok {
			d.brackets = [2]bloom.Pos{p, q}
			return
		}
	}
}
