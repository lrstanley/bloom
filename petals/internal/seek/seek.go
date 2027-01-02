// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package seek looks for text in other text, faster than a regular expression does.
package seek

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"github.com/charmbracelet/x/ansi"
)

// Needle is text that every match of a query has, or nothing if that isn't known, such as for
// a regular expression. Most texts don't have it, and so don't have to be looked at closer.
type Needle struct {
	text string
	fold bool // its letters are ASCII, and can be of either case
	rare int  // which of its bytes is likely the rarest
	odd  bool // it has a letter that one that isn't ASCII can stand for
}

// Exact reports whether it matters which letters are upper case, when what's looked for is
// text. It does if that has some, or if the user asked for it.
func Exact(text string, asked bool) bool { return asked || strings.ContainsFunc(text, unicode.IsUpper) }

// For returns the needle for text that's looked for as it is, where it matters which letters
// are upper case if exact is set.
func For(text string, exact bool) Needle {
	n := Needle{text: text, fold: !exact}
	if n.fold && strings.ContainsFunc(text, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return Needle{}
	}
	for i := range len(text) {
		c := lower(text[i])
		if n.odd = n.odd || n.fold && (c == 'k' || c == 's'); common(c) < common(lower(text[n.rare])) {
			n.rare = i
		}
	}
	return n
}

// common returns how often a byte is in text, compared to others.
func common(c byte) int { return strings.IndexByte("zqxjkvbywgpfmucdlhrsnioate ", c) }

// Known reports whether there's a text that every match has.
func (n Needle) Known() bool { return n.text != "" }

// Covers reports whether looking for the text finds every match in s. The Kelvin sign, for
// example, is a "k" in another case, which only a regular expression knows.
func (n Needle) Covers(s string) bool {
	return n.Known() && (!n.odd || !strings.Contains(s, "\u212a") && !strings.Contains(s, "\u017f"))
}

// In reports whether s can have a match.
func (n Needle) In(s string) bool { return !n.Covers(s) || n.Index(s) >= 0 }

// Index returns where in s the text is first, or -1.
func (n Needle) Index(s string) int {
	at := -1
	n.Each(s, func(i int) bool { at = i; return false })
	return at
}

// Each calls fn with each place in s that has the text, until it returns false. Those that
// overlap one before them are left out.
func (n Needle) Each(s string, fn func(at int) bool) {
	from := 0
	if !n.fold {
		for {
			i := strings.Index(s[from:], n.text)
			if i < 0 || !fn(from+i) {
				return
			}
			from += i + len(n.text)
		}
	}
	// Looking for a single byte is the fastest, so go from one of the rarest to the next, in
	// both cases.
	low := lower(n.text[n.rare])
	up := low
	if low >= 'a' && low <= 'z' {
		up -= 'a' - 'A'
	}
	next := func(c byte, i int) int {
		if j := strings.IndexByte(s[min(i, len(s)):], c); j >= 0 {
			return i + j
		}
		return len(s)
	}
	last := len(s) - len(n.text) + n.rare // where it can be at most
	a, b := next(low, n.rare), len(s)
	if up != low {
		b = next(up, n.rare)
	}
	for {
		i := min(a, b)
		if i > last {
			return
		}
		if at := i - n.rare; at >= from && folded(s[at:at+len(n.text)], n.text) {
			if !fn(at) {
				return
			}
			from = at + len(n.text)
		}
		if i == a {
			a = next(low, i+1)
		} else {
			b = next(up, i+1)
		}
	}
}

// folded reports whether a and b, which are as long, are the same in lower case.
func folded(a, b string) bool {
	for i := range len(a) {
		if a[i] != b[i] && lower(a[i]) != lower(b[i]) {
			return false
		}
	}
	return true
}

// Count returns how many times the text is in s, if [Needle.Covers] says that it's enough.
func (n Needle) Count(s string) (count int) {
	if !n.fold {
		return strings.Count(s, n.text)
	}
	n.Each(s, func(int) bool { count++; return true })
	return count
}

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		c += 'a' - 'A'
	}
	return c
}

// parts reports whether a row can end at r: at a space, other than those that keep words
// together, or after a hyphen.
func parts(r rune) bool {
	return r == '-' || unicode.IsSpace(r) && r != '\u00a0' && r != '\u2007' && r != '\u202f'
}

// Row returns which row of a line has byte at of it, counted from 0, when it's wrapped between
// words to columns, as in a [bloom.Viewport]. buf is an empty buffer that's set up as the
// viewport's is.
func Row(buf *bloom.Buffer, line string, at, columns int, method ansi.Method) int {
	// A word goes to the next row as a whole, so count the rows up to its end.
	end, back := len(line), 0
	if i := strings.IndexFunc(line[at:], parts); i >= 0 {
		if end = at + i; line[end] == '-' {
			end++ // it stays with its word
		}
	}
	// One that's too long for a row is broken, and then only what's before at counts. It has to
	// stay too long for that, or it would be on a row of its own.
	next := func(i int) int {
		_, n := utf8.DecodeRuneInString(line[i:])
		return i + n
	}
	from := 0
	if i := strings.LastIndexFunc(line[:at], parts); i >= 0 {
		from = next(i)
	}
	if method.StringWidth(line[from:end]) > columns {
		if end = next(at); method.StringWidth(line[from:end]) <= columns {
			for back = 1; method.StringWidth(line[from:end]) <= columns; {
				end = next(end)
			}
		}
	}
	buf.SetLines(line[:end])
	return max(buf.RowsOf(0, max(columns, 1), bloom.WrapWords, method)-1-back, 0)
}
