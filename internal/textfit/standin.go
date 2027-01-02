// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textfit

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// The stand-ins are characters of the last private use plane, which are one
// cell wide to every method. All of its characters, and no others, start with
// the byte standInByte in UTF-8.
const (
	firstStandIn = 0x100000
	filler       = 0x10fffd // stands for each cell of a glyph after its first
	standInByte  = 0xf4
)

// glyph is a grapheme cluster that stand-ins are drawn for, and how many
// cells it takes.
type glyph struct {
	s string
	w int
}

// standIns returns s with each glyph that isn't as wide to method as it is to
// Lip Gloss replaced by as many one-cell characters as method measures it at.
// Lip Gloss then aligns, pads, and cuts s as method measures it, and
// [restore] puts the glyphs back in what it rendered.
//
// If there is no such glyph, or s has characters that the stand-ins would be
// mistaken for, it returns s itself and no glyphs.
func standIns(s string, method ansi.Method) (string, []glyph) {
	if isASCII(s) || strings.IndexByte(s, standInByte) >= 0 {
		return s, nil
	}
	var (
		b      strings.Builder
		glyphs []glyph
		state  byte
		done   int // the bytes of s written to b
	)
	for i := 0; i < len(s); {
		seq, w, n, next := method.DecodeSequenceInString(s[i:], state, nil)
		if state == 0 && n == 1 && w == 1 && i+1 < len(s) && s[i+1] >= utf8.RuneSelf {
			// The decoder doesn't look for marks that combine with an ASCII
			// character, as in a keycap.
			seq, w = ansi.FirstGraphemeCluster(s[i:], method)
			n = len(seq)
		}
		if n <= 0 {
			break
		}
		if w > 0 && n > 1 && w != ansi.StringWidth(seq) && firstStandIn+len(glyphs) < filler {
			b.WriteString(s[done:i])
			b.WriteRune(rune(firstStandIn + len(glyphs))) //nolint:gosec // It is below filler.
			for range w - 1 {
				b.WriteRune(filler)
			}
			glyphs = append(glyphs, glyph{s: seq, w: w})
			done = i + n
		}
		i, state = i+n, next
	}
	if len(glyphs) == 0 {
		return s, nil
	}
	b.WriteString(s[done:])
	return b.String(), glyphs
}

// restore returns s with the stand-ins that [standIns] made for glyphs
// replaced by those. A glyph that was cut in the middle is left blank, as a
// wide glyph is where it doesn't fit.
func restore(s string, glyphs []glyph) string {
	if len(glyphs) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	drop := 0 // fillers still to come of the glyph written last
	for {
		i := strings.IndexByte(s, standInByte)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		r, n := utf8.DecodeRuneInString(s[i:])
		s = s[i+n:]
		if r == filler {
			if drop > 0 {
				drop--
			} else {
				b.WriteByte(' ')
			}
			continue
		}
		drop = 0
		if k := int(r) - firstStandIn; k >= 0 && k < len(glyphs) && fillers(s) >= glyphs[k].w-1 {
			b.WriteString(glyphs[k].s)
			drop = glyphs[k].w - 1
		} else {
			b.WriteByte(' ')
		}
	}
}

// fillers returns how many fillers s has before its line ends or another
// glyph starts. A style can put escape sequences between them.
func fillers(s string) (n int) {
	if end := strings.IndexByte(s, '\n'); end >= 0 {
		s = s[:end]
	}
	for {
		i := strings.IndexByte(s, standInByte)
		if i < 0 {
			return n
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r != filler {
			return n
		}
		n++
		s = s[i+size:]
	}
}

// isASCII reports whether s has no other characters than those of ASCII.
func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
