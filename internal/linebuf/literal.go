// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Literal is added to a width method for the lines of a literal store (see
// [Store.SetLiteral]). A line's escape sequences are then text, like the rest
// of it, and each character that can't be shown as itself is drawn as several
// that can (see [standIn]).
//
// What a store caches is kept by method, so having it there keeps what's
// cached for one kind of line from being used for the other.
const Literal ansi.Method = 1 << 7

// tabShift is where a width method has how far apart the tab stops are (see
// [Store.SetTabWidth]), in the tabMask bits. It's there for the same reason as
// [Literal]. Zero is for the default.
const (
	tabShift             = 1
	tabMask  ansi.Method = 0x1f << tabShift
)

// tabOf returns how many columns apart the tab stops are with m.
func tabOf(m ansi.Method) int {
	if t := int((m & tabMask) >> tabShift); t > 0 {
		return t
	}
	return defaultTab
}

// widthMethod returns m without what this package adds to it, to measure glyphs
// with.
func widthMethod(m ansi.Method) ansi.Method { return m &^ (Literal | tabMask) }

// maxMarks is how many combining marks are drawn on a character. More are
// only used to draw over the lines around, so the rest are shown as codes.
const maxMarks = 8

// special reports whether r can't be shown as itself: it's a control
// character, changes the direction of the text around it, or can't be seen.
//
// These are the characters that vim shows as codes, and some that it draws
// though nothing is seen of them: breaks that only some programs make, fillers,
// and the tags that can spell out hidden text.
func special(r rune) bool {
	switch {
	case r < 0x20, r >= 0x7f && r < 0xa0:
		return true
	case r < 0xad:
		return false
	case r == 0xad, // soft hyphen
		r == 0x34f,               // combining grapheme joiner
		r == 0x61c,               // Arabic letter mark
		r >= 0x600 && r <= 0x605, // Arabic signs that go around what follows
		r == 0x6dd, r == 0x890, r == 0x891, r == 0x8e2, r == 0x110bd, r == 0x110cd,
		r == 0x70f,               // Syriac abbreviation mark
		r == 0x115f, r == 0x1160, // Hangul fillers
		r == 0x17b4, r == 0x17b5, // Khmer inherent vowels
		r >= 0x180b && r <= 0x180f, // Mongolian selectors and separators
		r >= 0x200b && r <= 0x200f, // spaces without a width, joiners, and marks
		r >= 0x2028 && r <= 0x202e, // separators, and overrides of the direction
		r >= 0x2060 && r <= 0x206f,
		r == 0x3164, r == 0xffa0, // Hangul fillers
		r == 0xfeff,
		r >= 0xfff9 && r <= 0xfffb, // interlinear annotations
		r >= 0x1bca0 && r <= 0x1bca3,
		r >= 0x1d173 && r <= 0x1d17a,
		r >= 0xe0000 && r <= 0xe0fff, // tags, and variation selectors
		r&0xfffe == 0xfffe:           // not characters
		return true
	}
	return false
}

// selects reports whether r is a variation selector, which chooses how the
// character before it is drawn.
func selects(r rune) bool {
	return r >= 0xfe00 && r <= 0xfe0f || r >= 0xe0100 && r <= 0xe01ef || r >= 0x180b && r <= 0x180d
}

// controls are the stand-ins of the bytes that aren't printable ASCII.
var controls = func() (c [256]string) {
	for b := range c {
		switch {
		case b < 0x20:
			c[b] = "^" + string(rune(b+0x40))
		case b == 0x7f:
			c[b] = "^?"
		case b > 0x7f:
			c[b] = fmt.Sprintf("<%02x>", b)
		}
	}
	return c
}()

// standIn returns what is drawn for r, which is the n bytes that s starts
// with, in the notation of vim: "^[" for a control character, "<202e>" for
// others, and "<9b>" for a byte that isn't UTF-8.
func standIn(s string, r rune, n int) string {
	switch {
	case r == utf8.RuneError && n == 1:
		return controls[s[0]]
	case r < 0x100:
		return controls[r]
	case r <= 0xffff:
		return fmt.Sprintf("<%04x>", r)
	}
	return fmt.Sprintf("<%06x>", r)
}

// joins reports whether the characters before and after would be drawn as one.
func joins(before, after string) bool {
	var both [64]byte
	n := copy(both[:32], before[max(len(before)-32, 0):])
	end := n + copy(both[n:], after)
	g := graphemes.FromBytes(both[:end])
	for g.Next() {
		if g.End() >= n {
			return g.End() > n
		}
	}
	return false
}

// literalGlyph returns what a literal line draws for the character that s
// starts with, which is not a tab: how many bytes it takes, and either how
// wide it is, or the stand-in that is drawn for it. The character is a grapheme
// cluster, but ends before anything in it that would not be seen.
//
// Every character takes a cell or more, so that nothing in the line is hidden,
// and the caret has a place at each.
func literalGlyph(s string, method ansi.Method) (n, w int, shown string) {
	r, first := utf8.DecodeRuneInString(s)
	// Most text is of characters that always stand on their own. Any other must
	// not be drawn as a part of a code before it, or take in one after it.
	plain := r >= ' ' && r < 0x7f || r > 0xad && r < 0x300 || r >= 0x3400 && r < 0xa000 || r >= 0xac00 && r < 0xd7a4
	if !plain && (special(r) || r == utf8.RuneError && first == 1 || joins(">", s[:first])) {
		return first, 0, standIn(s, r, first)
	}
	cluster, w := ansi.FirstGraphemeCluster(s, method)
	if k := seen(cluster, r, first); k < len(cluster) {
		cluster, w = ansi.FirstGraphemeCluster(cluster[:k], method)
	}
	if w <= 0 || !plain && (ansi.StringWidth(cluster) <= 0 || ansi.StringWidthWc(cluster) <= 0 || joins(cluster, ">")) {
		// Nothing would be seen of it, in one of the ways that terminals measure
		// it. Where a character ends must not depend on which one is used.
		return first, 0, standIn(s, r, first)
	}
	return len(cluster), w, ""
}

// seen returns how many bytes of a cluster can be seen, or change how what's
// before them is drawn. base is its first character, of n bytes.
func seen(cluster string, base rune, n int) int {
	prev, marks := base, 0
	for i := n; i < len(cluster); {
		r, size := utf8.DecodeRuneInString(cluster[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			return i
		case selects(r):
			// More than one says nothing more, and neither does one after a
			// letter, but they can carry hidden data. One after a digit is seen
			// in the emoji of a key.
			key := strings.HasPrefix(cluster[i+size:], "\u20e3")
			if selects(prev) || base < 0x2000 && base != '©' && base != '®' && !key {
				return i
			}
		case r == 0x200d:
			// It joins two emoji, and otherwise is one more thing unseen.
			if i+size == len(cluster) || prev == r {
				return i
			}
		case r >= 0xe0020 && r <= 0xe007f:
			if base != 0x1f3f4 { // the flags of regions are spelled with tags
				return i
			}
		case special(r):
			return i
		case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r):
			marks++
			if marks > maxMarks {
				return i
			}
			prev = r
			i += size
			continue
		}
		marks, prev = 0, r
		i += size
	}
	return len(cluster)
}

// SetLiteral sets whether the store's lines are literal: every byte of them is
// text, including escape sequences, control characters, and a carriage return
// at the end. It's meant for a store without lines. Lines there are split again
// from what the store holds of them.
func (b *Store) SetLiteral(on bool) {
	if b.literal == on {
		return
	}
	s, lines := b.String(), b.Len()
	b.Clear()
	b.literal = on
	if lines > 0 {
		b.AppendText(s + "\n")
	}
}

// Literal reports whether the store's lines are literal.
func (b *Store) Literal() bool { return b.literal }

// Method returns method as the store's lines are read with it, for the
// functions of the package that are given a line and a method.
func (b *Store) Method(method ansi.Method) ansi.Method {
	method = widthMethod(method) | b.tab
	if b.literal {
		return method | Literal
	}
	return method
}

// SetTabWidth sets how many columns apart the tab stops are, from 1 to [MaxTab].
// The default is 4.
func (b *Store) SetTabWidth(n int) {
	b.tab = ansi.Method(min(max(n, 1), MaxTab)) << tabShift //nolint:gosec // It fits the mask.
	if n == defaultTab {
		b.tab = 0
	}
}

// TabWidth returns how many columns apart the tab stops are.
func (b *Store) TabWidth() int { return tabOf(b.tab) }

// text returns the method for cutting the text of the store's lines into
// glyphs (see [textMethod]).
func (b *Store) text() ansi.Method { return b.Method(textMethod) }

// change is [lineChange] for a line of the store. A literal line sets no style.
func (b *Store) change(s string) *penChange {
	if b.literal {
		return nil
	}
	return lineChange(s)
}

// Next returns the byte of text after the character at byte at, in the text of
// one of the store's lines. at is before the end of text.
func (b *Store) Next(text string, at int) int {
	switch {
	case !b.literal:
		g := graphemes.FromString(text[at:])
		g.Next()
		return at + g.End()
	case text[at] == '\t':
		return at + 1
	}
	n, _, _ := literalGlyph(text[at:], textMethod)
	return at + n
}
