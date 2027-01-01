// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"image/color"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// paintBytes is how much of a line has marks. A line is rarely longer, and reading
// all of one that is would take too long for a frame.
const paintBytes = 64 << 10

// over is what's drawn over a character, on top of its color.
type over uint32

const (
	isUnused over = 1 << iota
	isDeprecated
	isHint
	isInfo
	isWarning
	isDanger
	isBracket
	isMatch
	isCurrent
	isSpace
	isTab
	isNoBreak
	isGuide
	isScope // the guide of the caret's block
	isSame
	isSelected
	isFlash
	isSwatch

	isProblem = isHint | isInfo | isWarning | isDanger
	isDrawn   = isSpace | isTab | isNoBreak | isGuide // something is drawn in its place
)

// look is what a character is drawn in: its kind, what's over it, and the line it's
// on. It's small, so that the style of each can be made once.
type look struct {
	kind syntax.Kind
	line uint8 // see marker.lines
	over over
}

// marker makes the marks of the lines in sight. There can't be two marks on a
// character, so it works out what goes on each, and marks those that are the same
// together.
type marker struct {
	kinds []syntax.Kind // of each byte of the line
	overs []over
	out   []bloom.Mark
	looks map[look]lipgloss.Style
	dots  string // enough of the glyph for spaces
	// swatches are the colors that are written in the line.
	swatches []swatch
}

// The lines of a look.
const (
	plainLine = 0
	caretLine = 1
	toneLine  = 2 // plus the tone
)

// lineOf returns what line is drawn on, for a [look].
func (v *View) lineOf(line int) uint8 {
	for _, l := range slices.Backward(v.lines) {
		if line >= l.From && line <= l.To {
			return toneLine + uint8(l.Tone)
		}
	}
	if v.caret && line == v.sel.Head.Line {
		return caretLine
	}
	return plainLine
}

// lineLook returns the style of a line.
func (d *drawn) lineLook(l uint8) lipgloss.Style {
	switch l {
	case plainLine:
		return lipgloss.Style{}
	case caretLine:
		return d.st.Line
	}
	return at(d.st.Lines, int(l-toneLine))
}

// style returns the style of k.
func (d *drawn) style(k look) lipgloss.Style {
	m := &d.marks
	if st, ok := m.looks[k]; ok {
		return st
	}
	line := d.lineLook(k.line)
	bg := blend.Background(&line)
	if bg == nil {
		bg = d.bg
	}
	st := d.code.Of(k.kind)
	put := func(on over, s lipgloss.Style) {
		if k.over&on != 0 {
			st = s.Inherit(st)
			if c := blend.Background(&s); c != nil {
				bg = c
			}
		}
	}
	put(isUnused, d.sc.Subtle())
	put(isDeprecated, lipgloss.NewStyle().Strikethrough(true))
	put(isHint, at(d.st.Underlines, int(style.Neutral)))
	put(isInfo, at(d.st.Underlines, int(style.Info)))
	put(isWarning, at(d.st.Underlines, int(style.Warning)))
	put(isDanger, at(d.st.Underlines, int(style.Danger)))
	put(isSame, d.st.Same)
	put(isBracket, d.st.Bracket)
	put(isMatch, d.st.Match)
	put(isCurrent, d.st.MatchCurrent)
	put(isSelected, d.st.Selection)
	put(isFlash, d.st.Flash)
	switch {
	case k.over&isScope != 0:
		st = faint(d.st.GuideCurrent, bg)
	case k.over&isGuide != 0:
		st = faint(d.st.Guide, bg)
	case k.over&isDrawn != 0:
		// It keeps what's behind it, such as a match.
		st = faint(d.st.Whitespace, bg).Inherit(st.UnsetForeground())
	default:
		if fg := st.GetForeground(); style.HasColor(fg) {
			st = st.Foreground(style.Readable(fg, bg, syntax.Contrast))
		}
	}
	if m.looks == nil {
		m.looks = map[look]lipgloss.Style{}
	}
	m.looks[k] = st
	return st
}

// faint returns st with a color that can just be seen on bg.
func faint(st lipgloss.Style, bg color.Color) lipgloss.Style {
	if fg := st.GetForeground(); style.HasColor(fg) {
		return st.Foreground(style.Readable(fg, bg, 1.4))
	}
	return st
}

// marks returns the marks of a line. They're valid until the next call.
func (v *View) marks(line int, text string) []bloom.Mark {
	m := &v.drawn.marks
	text = text[:min(len(text), paintBytes)]
	n := len(text)
	m.kinds, m.overs, m.out = slices.Grow(m.kinds[:0], n)[:n], slices.Grow(m.overs[:0], n)[:n], m.out[:0]
	clear(m.kinds)
	clear(m.overs)
	for _, t := range v.colors.Line(line) {
		for i := max(t.Start, 0); i < min(t.End, n); i++ {
			m.kinds[i] = t.Kind
		}
	}
	put := func(from, to int, o over) {
		for i := max(from, 0); i < min(to, n); i++ {
			m.overs[i] |= o
		}
	}
	for _, t := range v.colors.Meaning(line) {
		for i := max(t.Start, 0); i < min(t.End, n); i++ {
			m.kinds[i] = t.Kind
		}
	}
	v.spaces(line, text, put)
	v.underline(line, n, put)
	v.drawn.same.on(line, text, put)
	if b := v.drawn.brackets; b[0] != b[1] {
		for _, p := range b {
			if p.Line == line {
				put(p.Col, p.Col+1, isBracket)
			}
		}
	}
	found, first := v.search.line(line)
	for i, f := range found {
		if first+i == v.search.at {
			put(f.Start, f.End, isCurrent)
		} else {
			put(f.Start, f.End, isMatch)
		}
	}

	for _, r := range v.selectedOn(line) {
		if from, to, _, ok := onLine(r, line, n); ok {
			put(from, to, isSelected)
		}
	}

	for _, r := range v.flash {
		if from, to, _, ok := onLine(r, line, n); ok {
			put(from, to, isFlash)
		}
	}

	if m.swatches = m.swatches[:0]; v.swatches && v.drawn.sc.Theme().Depth() != style.DepthNone {
		m.swatches = swatches(text, m.swatches)
		for _, s := range m.swatches {
			put(s.from, s.to, isSwatch)
		}
	}

	on := v.lineOf(line)
	for i := 0; i < n; {
		k := look{kind: m.kinds[i], over: m.overs[i], line: on}
		j := i + 1
		for j < n && m.kinds[j] == k.kind && m.overs[j] == k.over && (k.over&(isTab|isNoBreak|isGuide) == 0 || text[j]&0xc0 == 0x80) {
			j++
		}
		if k.kind != syntax.Plain || k.over != 0 {
			st := v.drawn.style(k)
			if k.over&isSwatch != 0 && k.over&(isSelected|isFlash|isMatch|isCurrent) == 0 {
				st = m.tint(st, i)
			}
			m.out = append(m.out, bloom.Mark{Start: i, End: j, Style: st, Text: v.instead(k.over, j-i)})
		}
		i = j
	}
	return m.out
}

// instead returns what's drawn in place of n characters.
func (v *View) instead(o over, n int) string {
	st, m := v.drawn.st, &v.drawn.marks
	switch {
	case o&isDrawn == 0:
		return ""
	case o&isGuide != 0:
		return st.Rule
	case o&isTab != 0:
		return st.Tab
	case o&isNoBreak != 0:
		return st.NoBreakSpace
	}
	if len(m.dots) < n*len(st.Space) {
		m.dots = strings.Repeat(st.Space, n)
	}
	return m.dots[:n*len(st.Space)]
}

// spaces marks the spaces that are shown, and where the guides go.
func (v *View) spaces(line int, text string, put func(from, to int, o over)) {
	if v.space == HideWhitespace && v.guides == NoGuides {
		return
	}
	indent := len(text) - len(strings.TrimLeft(text, " \t"))
	if v.guides != NoGuides {
		// A guide goes at each indent but the last, which the text itself shows.
		col, tab := 0, v.buf.TabWidth()
		for i := range indent {
			switch {
			case v.drawn.block.guide(line, col):
				put(i, i+1, isGuide|isScope)
			case v.guides == AllGuides && col%v.indent == 0:
				put(i, i+1, isGuide)
			}
			if text[i] == '\t' {
				col += tab - col%tab
			} else {
				col++
			}
		}
	}
	if v.space == HideWhitespace {
		return
	}
	from := 0
	if v.space == TrailingWhitespace {
		from = len(strings.TrimRight(text, " \t"))
	}
	for i := from; i < len(text); i++ {
		switch text[i] {
		case ' ':
			put(i, i+1, isSpace)
		case '\t':
			put(i, i+1, isTab)
		case 0xc2:
			if strings.HasPrefix(text[i:], "\u00a0") {
				put(i, i+2, isNoBreak)
			}
		}
	}
}

// underline marks what the diagnostics on a line of n bytes are about.
func (v *View) underline(line, n int, put func(from, to int, o over)) {
	for i := range v.problems {
		d := &v.problems[i]
		if d.From.Line > line {
			break
		}
		if d.To.Line < line {
			continue
		}
		from, to := 0, n
		if d.From.Line == line {
			from = d.From.Col
		}
		if d.To.Line == line {
			to = d.To.Col
		}
		if from == to && d.From == d.To {
			from = min(from, max(n-1, 0))
			to = v.buf.Next(bloom.Pos{Line: line, Col: from}).Col
		}
		o := [...]over{isHint, isInfo, isWarning, isDanger}[severity(d.Tone)]
		if d.Unused {
			o = isUnused
		}
		if d.Deprecated {
			o = isDeprecated
		}
		put(from, to, o)
	}
}

// onLine returns the part of r on a line of n bytes, whether it goes on past the
// line's end, and whether there is any.
func onLine(r bloom.Range, line, n int) (from, to int, past, ok bool) {
	a, b := r.From(), r.To()
	if line < a.Line || line > b.Line || a == b || b.Line == line && b.Col == 0 {
		return 0, 0, false, false
	}
	to = n
	if a.Line == line {
		from = a.Col
	}
	if b.Line == line {
		to = b.Col
	}
	return from, to, b.Line > line, true
}
