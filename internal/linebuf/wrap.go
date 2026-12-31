// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Mode is how lines wider than a viewport are fit to it.
type Mode uint8

const (
	// None does not wrap. Each line takes one row.
	None Mode = iota
	// Words wraps lines at the spaces between words, and after hyphens. It
	// breaks a word only when the word is wider than the viewport.
	Words
	// Chars wraps lines at the viewport's width, wherever that falls.
	Chars
)

// wrapLine wraps line s to w cells with mode. It appends to starts the cell
// that each row starts at, the first at 0, and returns how many rows the
// line takes.
//
// With mode [Words], a row ends at the start of the first word that does not
// fit, or just after the last hyphen that fits. The spaces before that word
// belong to the row. They hang past its width and are not seen. A glyph
// wider than w takes a row of its own.
func wrapLine(s string, method ansi.Method, w int, mode Mode, starts []int) (rows int, out []int) {
	starts = append(starts, 0)
	if w <= 0 {
		return 1, starts
	}
	if fast, ok := asciiWrap(s, method, w, mode, starts); ok {
		return len(fast), fast
	}
	starts = scanWrap(s, method, w, mode, starts)
	return len(starts), starts
}

// breakable reports whether glyph g is a space that a row wrapped at words
// may end with, so that the next row starts after it. Such a space may hang
// off the end of its row. Any Unicode space counts, except those meant not
// to break a line. x/ansi wraps text the same way.
func breakable(g string) bool {
	if g == " " {
		return true
	}
	if g == "" || g[0] < utf8.RuneSelf {
		return false
	}
	// A space with a mark on it is a glyph that must be kept.
	r, n := utf8.DecodeRuneInString(g)
	return n == len(g) && unicode.IsSpace(r) && r != '\u00a0' && r != '\u2007' && r != '\u202f'
}

// scanWrap is [wrapLine] for any line. It reads one glyph at a time.
func scanWrap(s string, method ansi.Method, w int, mode Mode, starts []int) []int {
	words := mode == Words
	// open is set when a row may start at the next glyph: after spaces (see
	// [breakable]) or after a hyphen.
	start, brk, open := 0, -1, false
	sc := newScanner(s, method)
	for sc.next() != glyphEnd {
		x, gw := sc.x, sc.w
		if gw == 0 {
			continue
		}
		if words {
			if breakable(sc.g) {
				open = true
				continue
			}
			if open {
				brk = x
			}
			open = sc.g == "-"
		}
		if x+gw-start <= w || x == start {
			continue
		}
		if words && brk > start {
			start = brk
			starts = append(starts, start)
		}
		if x+gw-start > w && x > start {
			start = x
			starts = append(starts, start)
		}
	}
	return starts
}

// asciiWrap is [wrapLine] for a line that [asciiWidth] can measure, in which
// each printable byte is one cell. It wraps a word at a time rather than a
// glyph at a time. For any other line it returns false, with starts as it
// was given.
func asciiWrap(s string, method ansi.Method, w int, mode Mode, starts []int) ([]int, bool) {
	given := len(starts)
	if mode == Chars {
		// Every glyph is one cell wide, so a row starts every w cells.
		width, ok := asciiWidth(s, method)
		if !ok {
			return starts, false
		}
		for at := w; at < width; at += w {
			starts = append(starts, at)
		}
		return starts, true
	}
	start := 0
	// fit breaks the run of cells from ws up to we into rows. spaced is
	// whether a row may start at ws.
	fit := func(ws, we int, spaced bool) {
		if we-start <= w {
			return
		}
		if spaced && ws > start {
			start = ws
			starts = append(starts, start)
		}
		for we-start > w {
			start += w
			starts = append(starts, start)
		}
	}
	// ws is the cell where the current run of a word starts, or -1 between
	// runs. spaced is set once a row may start at a run. hyphen is set when
	// the last run ended with a hyphen, after which a row may start.
	x, ws, spaced, hyphen := 0, -1, false, false
	tab := tabOf(method)
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c > ' ' && c < 0x7f:
			if hyphen && ws >= 0 {
				fit(ws, x, spaced)
				ws, spaced = -1, true
			}
			// Read a run of a word's characters, one cell each, up to and
			// including a hyphen.
			j := i + 1
			for j < len(s) && s[j] > ' ' && s[j] < 0x7f && s[j-1] != '-' {
				j++
			}
			if ws < 0 {
				ws = x
			}
			x += j - i
			i = j
			hyphen = s[j-1] == '-'
			continue
		case c == ' ' || c == '\t':
			if ws >= 0 {
				fit(ws, x, spaced)
				ws = -1
			}
			hyphen = false
			if c == '\t' {
				x += tab - x%tab
			} else {
				x++
			}
			spaced = true
			i++
			continue
		case c == ansi.ESC && method&Literal == 0:
			if i = skipSeq(s, i); i >= 0 {
				continue
			}
		}
		return starts[:given], false
	}
	if ws >= 0 {
		fit(ws, x, spaced)
	}
	return starts, true
}

// Wrap returns text s with its lines wrapped at words to w cells, measured
// with method. The rows are those that a viewport wrapping with [Words]
// shows. A newline starts each row of a line after its first. It replaces
// the spaces that would hang off the row before. Spaces that end a line past
// w are dropped.
//
// A tab counts as one space, one cell wide, rather than as spaces up to the
// next stop. A viewport draws spaces for a tab, but the canvas draws none
// for one in a text.
//
// Wrap returns s itself, without a copy, when w is zero or less, or when no
// line is longer than w in bytes.
func Wrap(s string, method ansi.Method, w int) string {
	if w <= 0 || len(s) <= w {
		return s // a cell takes at least one byte, so every line fits
	}
	var (
		b       strings.Builder
		starts  []int
		blank   [][2]int // scratch for breakLine
		done    int      // the bytes of s written to b
		wrapped bool
	)
	for at := 0; at <= len(s); {
		end := strings.IndexByte(s[at:], '\n')
		if end < 0 {
			end = len(s)
		} else {
			end += at
		}
		if line := s[at:end]; len(line) > w {
			if !wrapped {
				b.Grow(len(s) + len(s)/16)
				wrapped = true
			}
			b.WriteString(s[done:at])
			// Measure the line with its tabs as spaces. A space is one byte,
			// like a tab, so byte offsets stay the same.
			probe := line
			if strings.IndexByte(line, '\t') >= 0 {
				probe = strings.ReplaceAll(line, "\t", " ")
			}
			_, starts = wrapLine(probe, method, w, Words, starts[:0])
			blank = breakLine(&b, line, probe, method, w, starts, blank[:0])
			done = end
		}
		at = end + 1
	}
	if !wrapped {
		return s
	}
	b.WriteString(s[done:])
	return b.String()
}

// breakLine writes line to b, wrapped as [Wrap] wraps it. starts are the
// cells that its rows start at, the first at 0. They are measured from
// probe, which is line with its tabs as spaces. blank is scratch, and
// breakLine returns it for reuse.
func breakLine(b *strings.Builder, line, probe string, method ansi.Method, w int, starts []int, blank [][2]int) [][2]int {
	// blank holds the byte ranges of the spaces since the last glyph that is
	// not a space. These spaces are dropped before a row that starts after
	// them, or at the end of a line too wide for them. A row starts just
	// past the last of those spaces, or past the last glyph if there are
	// none. Sequences after that point are therefore part of the new row.
	from, k, after := 0, 1, 0 // the bytes of line written, the next row, and the byte it may start at
	cut := func(to int) {
		for _, sp := range blank {
			b.WriteString(line[from:sp[0]])
			from = sp[1]
		}
		b.WriteString(line[from:to])
		from, blank = to, blank[:0]
	}
	sc := newScanner(probe, method)
	for kind := sc.next(); kind != glyphEnd; kind = sc.next() {
		switch {
		case kind != glyphText || sc.w == 0:
			continue
		case breakable(sc.g):
			blank = append(blank, [2]int{sc.at, sc.at + len(sc.g)})
			after = sc.at + len(sc.g)
			continue
		}
		// A row starts at a glyph that is not a space. starts holds that
		// glyph's cell.
		if k < len(starts) && sc.x == starts[k] {
			cut(after)
			b.WriteByte('\n')
			k++
		}
		blank, after = blank[:0], sc.i
	}
	// After the last glyph, sc.x is the end of the line.
	if len(blank) > 0 && sc.x-starts[len(starts)-1] > w {
		cut(len(line))
		return blank
	}
	b.WriteString(line[from:])
	return blank
}
