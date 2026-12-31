// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package linebuf keeps the lines of text that a viewport shows, and
// computes what to draw of them. It finds how wide each line is, the rows it
// wraps to, and the cells of a row as a string that draws them. It is fast
// enough for a log a million lines long.
//
// The package also edits the lines, follows positions in them through the
// edits, and finds the positions that the cells of the rows show.
package linebuf

import (
	"strings"

	"bloomfx.dev/bloom/internal/escape"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// defaultTab is how many columns apart the tab stops of a line in a [Store]
// are, unless [Store.SetTabWidth] is called. Lip Gloss likewise draws a tab four
// spaces wide.
const defaultTab = 4

// MaxTab is the most columns apart that tab stops can be.
const MaxTab = len(tabSpaces)

// glyphKind is what [scanner.next] found.
type glyphKind uint8

const (
	glyphEnd  glyphKind = iota
	glyphText           // a glyph, or one of the spaces that a tab is drawn as
	glyphSeq            // a style or hyperlink sequence
	glyphPass           // a command passed to the terminal, found only when pass is set
)

// scanner walks a line of a store glyph by glyph, as a viewport draws it.
// Glyphs are measured as the canvas measures them when it parses a string.
// Tabs are drawn as spaces to the next stop. Control characters are dropped,
// and so are escape sequences other than styles and hyperlinks.
//
// With a parser p, the scanner also follows the style that text is drawn in,
// from the style the line starts in. With pass set, it also finds the
// commands that [escape.PassThrough] accepts.
type scanner struct {
	s      string
	i      int
	state  byte
	method ansi.Method
	p      *ansi.Parser
	pass   bool
	pen    pen
	adv    int    // cells the last glyph took, to skip before the next
	rest   string // cells still to return of a character drawn as several

	// These are what next found. For a glyph, g is its text, w its width, x
	// the cell it starts at, and at the byte of s it starts at. For a
	// sequence, g is its text.
	g        string
	w, x, at int
	// part is set when g is a cell of a character drawn as several, which is a
	// tab, or in a literal line one that can't be shown as itself. first is set
	// for the first of the cells, and raw is the character. special is set for
	// the cells of any but a tab.
	part, first, special bool
	raw                  string
}

// tabSpaces has as many spaces as the widest tab.
const tabSpaces = "                "

// toStop returns the spaces that a tab in column x is drawn as.
func toStop(x int, method ansi.Method) string {
	tab := tabOf(method)
	return tabSpaces[:tab-x%tab]
}

func newScanner(s string, method ansi.Method) scanner {
	return scanner{s: s, method: method}
}

// next finds the next glyph or sequence of the line, and returns its kind.
func (sc *scanner) next() glyphKind {
	sc.x += sc.adv
	sc.adv = 0
	if sc.rest != "" {
		sc.g, sc.rest = sc.rest[:1], sc.rest[1:]
		sc.w, sc.adv, sc.part, sc.first = 1, 1, true, false
		return glyphText
	}
	sc.part, sc.first, sc.special = false, false, false
	for sc.i < len(sc.s) {
		at := sc.i
		if c := sc.s[at]; sc.state == 0 && c >= 0x20 && c < 0x7f && (at+1 == len(sc.s) || sc.s[at+1] < 0x80) {
			sc.i++
			sc.g, sc.w, sc.adv, sc.at = sc.s[at:at+1], 1, 1, at
			return glyphText
		}
		if sc.method&Literal != 0 {
			if sc.s[at] == '\t' {
				sc.i++
				return sc.parts("\t", toStop(sc.x, sc.method), at)
			}
			n, w, shown := literalGlyph(sc.s[at:], widthMethod(sc.method))
			sc.i += n
			if shown != "" {
				sc.special = true
				return sc.parts(sc.s[at:at+n], shown, at)
			}
			sc.g, sc.w, sc.adv, sc.at = sc.s[at:at+n], w, w, at
			return glyphText
		}
		// Decode a sequence with too many parameters without the parser, so
		// that the sequence is dropped. See [escape.Overflows].
		p := sc.p
		if c := sc.s[at]; (c == ansi.ESC || c == ansi.CSI || c == ansi.DCS) && escape.Overflows(sc.s[at:]) {
			p = nil
		}
		seq, width, n, state := widthMethod(sc.method).DecodeSequenceInString(sc.s[at:], sc.state, p)
		// The decoder has a fast path for ASCII that does not look for
		// combining marks after the character. The canvas does look for them
		// when it parses.
		if n == 1 && seq[0] > 0x1f && seq[0] < 0x7f && len(sc.s) > at+1 && sc.s[at+1] >= 0xc0 {
			if cluster, cw := ansi.FirstGraphemeCluster(sc.s[at:], widthMethod(sc.method)); len(cluster) > 1 {
				seq, width, n = cluster, cw, len(cluster)
			}
		}
		if n <= 0 {
			n = 1
		}
		sc.i, sc.state = at+n, state
		switch {
		case width > 0:
			sc.g, sc.w, sc.adv, sc.at = seq, width, width, at
			return glyphText
		case seq == "\t":
			return sc.parts("\t", toStop(sc.x, sc.method), at)
		case sc.pass && escape.PassThrough(seq):
			sc.g, sc.at = seq, at
			return glyphPass
		case p != nil && ansi.HasCsiPrefix(seq) && p.Command() == 'm':
			uv.ReadStyle(p.Params(), &sc.pen.style)
			sc.g, sc.at = seq, at
			return glyphSeq
		case p != nil && ansi.HasOscPrefix(seq) && p.Command() == 8 && escape.CleanLink(seq):
			uv.ReadLink(p.Data(), &sc.pen.link)
			sc.g, sc.at = seq, at
			return glyphSeq
		case seq != "" && seq[0] >= 0xc0 && !escape.IsC1(seq):
			// This is a combining mark separated from its glyph by a
			// sequence. It takes no cells of its own. A C1 control is
			// dropped instead, because a terminal may read it as the start
			// of a sequence.
			sc.g, sc.w, sc.at = seq, 0, at
			return glyphText
		}
	}
	return glyphEnd
}

// parts returns the first cell of the character raw, at byte at, which is drawn
// as the ASCII characters of cells. The calls of next after this one return the
// others.
func (sc *scanner) parts(raw, cells string, at int) glyphKind {
	sc.raw, sc.g, sc.rest = raw, cells[:1], cells[1:]
	sc.w, sc.adv, sc.at, sc.part, sc.first = 1, 1, at, true, true
	return glyphText
}

// simpleLine reports whether s is only printable ASCII, so that each byte is
// one cell.
func simpleLine(s string) bool {
	for i := range len(s) {
		if c := s[i]; c < 0x20 || c >= 0x7f {
			return false
		}
	}
	return true
}

// lineWidth32 returns how many cells line s takes, and whether any glyph in
// it is wider than one cell.
func lineWidth32(s string, method ansi.Method) (w int, wide bool) {
	if n, ok := asciiWidth(s, method); ok {
		return n, false
	}
	return scanWidth(s, method)
}

// scanWidth is [lineWidth32] for any line. It reads one glyph at a time.
func scanWidth(s string, method ansi.Method) (w int, wide bool) {
	sc := newScanner(s, method)
	for sc.next() != glyphEnd {
		wide = wide || sc.w > 1
	}
	return sc.x + sc.adv, wide
}

// A measured width holds the cells that a line takes in its low bits, and
// these flags about the line in the bits above.
const (
	// wideLine marks a line with a glyph wider than one cell, which cannot
	// be wrapped by counting its cells alone.
	wideLine = 1 << 30
	// plainLine marks a line of only printable ASCII, one cell for each
	// byte.
	plainLine = 1 << 29
	// asciiLine marks a line of printable ASCII and whole control sequences
	// and commands, without tabs. [asciiCut] can cut such a line.
	asciiLine = 1 << 28
	// widthMask covers the bits that hold the cells a line takes.
	widthMask = asciiLine - 1
)

// measureLine returns how many cells line s takes, measured with method. The
// bits above widthMask hold the flags wideLine, plainLine, and asciiLine.
func measureLine(s string, method ansi.Method) int32 {
	w, wide := lineWidth32(s, method)
	flags := 0
	switch {
	case wide:
		flags = wideLine
	case simpleLine(s):
		flags = plainLine | asciiLine
	case strings.IndexByte(s, '\t') < 0:
		if _, ok := asciiWidth(s, method); ok {
			flags = asciiLine
		}
	}
	return int32(min(w, widthMask) | flags) //nolint:gosec // Bounded by the mask.
}

// LongLineBytes is how long a line must be for the store to keep checkpoints
// of it, and the rows it wraps to. A shorter line is scanned from its start
// for each of its rows that a viewport shows, every frame.
const LongLineBytes = 8 << 10

// CheckpointEvery is how many cells apart the checkpoints of a long line
// are. With checkpoints, cutting a row out of a line megabytes long scans
// little more than the row.
const CheckpointEvery = 1024

// checkpoint is a place to start scanning a line from. It is where a glyph
// of the line starts, with the style that the line is in there.
type checkpoint struct {
	x, i int // its cell, and its byte in the line
	t    int // its byte in the line's text, as PlainText gives it
	pen  pen
}

// scanner returns a scanner of line s that starts at cp, and follows the
// style from there.
func (cp checkpoint) scanner(s string, method ansi.Method, p *ansi.Parser) scanner {
	return scanner{s: s, i: cp.i, x: cp.x, method: method, p: p, pen: cp.pen}
}

// skipSeq returns the index just past the escape sequence that starts with
// the ESC at s[i]. It handles only a whole control sequence (CSI) or
// operating system command (OSC). For any other sequence it returns -1, and
// the line must be read with a [scanner].
func skipSeq(s string, i int) int {
	if i+1 >= len(s) {
		return -1
	}
	switch s[i+1] {
	case '[':
		j := i + 2
		for j < len(s) && s[j] >= 0x20 && s[j] <= 0x3f {
			j++
		}
		if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
			return j + 1
		}
	case ']':
		// Leave an OSC that holds anything but printable ASCII to the
		// scanner. For example, it may hold an escape that starts a sequence
		// of its own.
		return escape.OSCEnd(s, i+2)
	}
	return -1
}

// asciiWidth returns how many cells line s takes, and true, when the line
// holds only printable ASCII, tabs, and whole control sequences and
// commands. The sequences and commands take no cells. Most logs are made of
// such lines. For any other line it returns false, as for a literal line with
// an escape character in it.
func asciiWidth(s string, method ansi.Method) (w int, ok bool) {
	tab := tabOf(method)
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c >= 0x20 && c < 0x7f:
			w++
			i++
		case c == '\t':
			w += tab - w%tab
			i++
		case c == ansi.ESC && method&Literal == 0:
			if i = skipSeq(s, i); i < 0 {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	return w, true
}

// penAfter returns the style that text is drawn in at the end of line s,
// when the line starts in start. It reads only the line's escape sequences.
func penAfter(s string, start pen) pen {
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	at := start
	for i := strings.IndexByte(s, ansi.ESC); i >= 0 && i < len(s); {
		// Decode a sequence with too many parameters without the parser, and
		// ignore it, because it is not a style. See [escape.Overflows].
		q := p
		if escape.Overflows(s[i:]) {
			q = nil
		}
		seq, _, n, _ := ansi.GraphemeWidth.DecodeSequenceInString(s[i:], 0, q)
		switch {
		case q == nil:
		case ansi.HasCsiPrefix(seq) && p.Command() == 'm':
			uv.ReadStyle(p.Params(), &at.style)
		case ansi.HasOscPrefix(seq) && p.Command() == 8:
			uv.ReadLink(p.Data(), &at.link)
		}
		i += max(n, 1)
		next := strings.IndexByte(s[i:], ansi.ESC)
		if next < 0 {
			break
		}
		i += next
	}
	return at
}

// PlainText returns the text of line s, without its styles but with its
// tabs. All of a literal line is text.
func PlainText(s string, method ansi.Method) string {
	if method&Literal != 0 || simpleLine(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	sc := newScanner(s, method)
	for sc.next() != glyphEnd {
		switch {
		case sc.first:
			b.WriteString(sc.raw)
		case !sc.part:
			b.WriteString(sc.g)
		}
	}
	return b.String()
}

// pen is the style and hyperlink that text is drawn in at a point of a line.
type pen struct {
	style uv.Style
	link  uv.Link
}

func (p *pen) zero() bool { return ZeroStyle(&p.style) && p.link.URL == "" }

func (p *pen) equal(o *pen) bool { return p.style.Equal(&o.style) && p.link == o.link }

func ZeroStyle(s *uv.Style) bool {
	return s.Fg == nil && s.Bg == nil && s.UnderlineColor == nil && s.Underline == 0 && s.Attrs == 0
}
