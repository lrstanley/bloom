// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"image/color"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/lexed"
	"charm.land/lipgloss/v2"
)

// far is how many lines are searched for where a block starts and ends.
const far = 5000

// scopes keeps what was last found of the blocks around a line.
type scopes struct {
	of    scopesOf
	lines []int
}

type scopesOf struct {
	rev  uint64
	line int
	by   bool
}

// Scopes returns the lines that start the blocks that line is in, the outermost first,
// such as those of the function and the loop around it. Use it to show where the user is
// in a file, for example. Blocks are told by their indentation. The result is valid until
// the next call.
func (v *View) Scopes(line int) []int {
	line = min(max(line, 0), v.buf.Len()-1)
	d := &v.drawn.scopes
	of := scopesOf{rev: v.buf.Rev(), line: line, by: true}
	if of == d.of {
		return d.lines
	}
	d.of, d.lines = of, d.lines[:0]
	n, ok := v.indentAt(line)
	if !ok {
		n = v.blankIndent(line)
	}
	for i := line - 1; i >= max(line-far, 0) && n > 0; i-- {
		if m, text := v.indentAt(i); text && m < n {
			n = m
			i = v.header(i, m)
			d.lines = append(d.lines, i)
		}
	}
	slices.Reverse(d.lines)
	return d.lines
}

// header returns the line that says what the block is that starts after line, which is
// indented by indent. It's an earlier one if line only has a bracket, or ends a list of
// parameters.
func (v *View) header(line, indent int) int {
	s := strings.TrimSpace(v.buf.Text(line))
	if s == "" || s[0] != ')' && s[0] != ']' && s != "{" {
		return line
	}
	for i := line - 1; i >= max(line-far, 0); i-- {
		if m, text := v.indentAt(i); text && m <= indent {
			if m == indent {
				return i
			}
			break
		}
	}
	return line
}

// block is the block that the caret is in, whose guide is in column col of its lines.
type block struct {
	of            scopesOf
	from, to, col int
}

// guide reports whether the block's guide is in column col of line.
func (b *block) guide(line, col int) bool { return col == b.col && line >= b.from && line <= b.to }

// scope finds the block that the caret is in, if on is set. On the first line of a block
// or on its last one, it's that block.
func (v *View) scope(on bool) {
	b := &v.drawn.block
	of := scopesOf{rev: v.buf.Rev(), line: v.sel.Head.Line, by: on}
	if of == b.of {
		return
	}
	*b = block{of: of, to: -1}
	if !on {
		return
	}
	line := of.line
	n, ok := v.indentAt(line)
	if !ok {
		n = v.blankIndent(line)
	}
	near := func(step int) (int, int) {
		for i := line + step; i >= 0 && i < v.buf.Len() && i != line+step*far; i += step {
			if m, text := v.indentAt(i); text {
				return i, m
			}
		}
		return line, 0
	}
	start, col := line, -1
	if i, m := near(1); ok && m > n {
		start, col = i, n
	} else if i, m = near(-1); ok && m > n && strings.ContainsRune(")]}", rune(strings.TrimLeft(v.buf.Text(line), " \t")[0])) {
		start, col = i, n
	} else {
		for i = line - 1; i >= max(line-far, 0) && n > 0; i-- {
			if m, ok = v.indentAt(i); ok && m < n {
				col = m
				break
			}
		}
	}
	if col < 0 {
		return
	}
	b.col, b.from, b.to = col, start, start
	for i := start - 1; i >= max(start-far, 0); i-- {
		if m, text := v.indentAt(i); text && m <= col {
			break
		}
		b.from = i
	}
	for i := start + 1; i < min(start+far, v.buf.Len()); i++ {
		m, text := v.indentAt(i)
		if text && m <= col {
			break
		}
		if text {
			b.to = i
		}
	}
}

// stuck returns the lines that stay in sight above the text (see [View.Sticky]), which is
// scrolled to pos.
func (v *View) stuck(pos bloom.ViewportPos) (lines []int) {
	if v.sticky <= 0 {
		return nil
	}
	for {
		// The first line that's in sight is the one under those that stick.
		all := v.Scopes(v.after(pos.Line, len(lines)))
		if all = all[:min(len(all), v.sticky)]; len(all) <= len(lines) {
			return lines
		}
		lines = append(lines[:0], all[:len(lines)+1]...)
	}
}

// after returns the line that's n rows after line, if none wraps.
func (v *View) after(line, n int) int {
	if f, ok := v.FoldedAt(line); ok {
		line = f.From // where the row of a line that's folded away is
	}
	for ; n > 0; n-- {
		if f, ok := v.FoldedAt(line); ok {
			line = f.To
		}
		line++
	}
	return min(line, v.buf.Len()-1)
}

// same is the word at the caret, whose other uses are drawn in [Styles.Same].
type same struct {
	rev  uint64
	at   bloom.Pos
	word string
	from int // where the one at the caret starts
}

func wordy(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// findSame finds the word at the caret, if on is set.
func (v *View) findSame(on bool) {
	s := &v.drawn.same
	if !on {
		*s = same{}
		return
	}
	p := v.sel.Head
	if s.rev == v.buf.Rev() && s.at == p {
		return
	}
	*s = same{rev: v.buf.Rev(), at: p}
	text := lexed.Clip(v.buf.Text(p.Line))
	from, to := min(p.Col, len(text)), min(p.Col, len(text))
	for from > 0 {
		r, n := utf8.DecodeLastRuneInString(text[:from])
		if !wordy(r) {
			break
		}
		from -= n
	}
	for to < len(text) {
		r, n := utf8.DecodeRuneInString(text[to:])
		if !wordy(r) {
			break
		}
		to += n
	}
	if from == to {
		return
	}
	for _, t := range v.colors.Line(p.Line) {
		if t.Start <= from && from < t.End {
			switch t.Kind { //nolint:exhaustive // The others can be names.
			case syntax.Keyword, syntax.Comment, syntax.String, syntax.Number, syntax.Operator, syntax.Punctuation, syntax.Escape:
				return
			}
		}
	}
	s.word, s.from = text[from:to], from
}

// on marks where the word is in line, except at the caret.
func (s *same) on(line int, text string, put func(from, to int, o over)) {
	if s.word == "" {
		return
	}
	for i := 0; ; {
		k := strings.Index(text[i:], s.word)
		if k < 0 {
			return
		}
		from := i + k
		i = from + len(s.word)
		before, _ := utf8.DecodeLastRuneInString(text[:from])
		after, _ := utf8.DecodeRuneInString(text[i:])
		if wordy(before) || wordy(after) || line == s.at.Line && from == s.from {
			continue
		}
		put(from, i, isSame)
	}
}

// swatch is a color that's written in a line, such as #ff8800.
type swatch struct {
	from, to int
	color    color.RGBA
}

// swatches finds the colors that are written in text.
func swatches(text string, dst []swatch) []swatch {
	for i := 0; i < len(text); {
		k := strings.IndexByte(text[i:], '#')
		if k < 0 {
			break
		}
		from := i + k
		i = from + 1
		if before, _ := utf8.DecodeLastRuneInString(text[:from]); wordy(before) || before == '#' || before == '&' {
			continue
		}
		var v uint32
		for i < len(text) && i-from <= 8 {
			d, ok := hex(text[i])
			if !ok {
				break
			}
			v = v<<4 | d
			i++
		}
		if after, _ := utf8.DecodeRuneInString(text[i:]); wordy(after) {
			continue
		}
		const digits, bits = 0xf, 4
		switch i - from - 1 {
		case 4:
			v >>= bits // without how see-through it is
			fallthrough
		case 3:
			r, g, b := v>>8&digits, v>>4&digits, v&digits
			v = (r<<16 | g<<8 | b) * 0x11
		case 8:
			v >>= 2 * bits
		case 6:
		default:
			continue
		}
		dst = append(dst, swatch{from, i, color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}}) //nolint:gosec // Each is a byte.
	}
	return dst
}

func hex(c byte) (uint32, bool) {
	switch {
	case c >= '0' && c <= '9':
		return uint32(c - '0'), true
	case c >= 'a' && c <= 'f':
		return uint32(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return uint32(c-'A') + 10, true
	}
	return 0, false
}

// tint returns st in the color that's written at byte i.
func (m *marker) tint(st lipgloss.Style, i int) lipgloss.Style {
	for _, s := range m.swatches {
		if i >= s.from && i < s.to {
			fg := style.Readable(color.White, s.color, 2*syntax.Contrast)
			return st.Background(s.color).Foreground(fg)
		}
	}
	return st
}
