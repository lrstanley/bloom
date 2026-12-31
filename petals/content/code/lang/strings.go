// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import (
	"strings"
	"unicode/utf8"

	"bloomfx.dev/petals/content/code/syntax"
)

// quote reads a string, if one starts at at, colored from from on, where its prefix is. It
// isn't ended if it goes on past the line.
func (x *lexer) quote(from, at int, as prefix) (ended, ok bool) {
	s := x.s[at:]
	if h := x.l.HereDoc; h != "" && strings.HasPrefix(s, h) && x.hereDoc(at+len(h)) {
		return true, true
	}
	for k := range x.l.Strings {
		q := &x.l.Strings[k]
		if !strings.HasPrefix(s, q.Open) {
			continue
		}
		if q.Open == "'" && (x.l.Lifetimes && lifetime(s) || x.l.transposes && at > 0 && x.l.table.of[x.s[at-1]]&(isName|isDigit|isClose) != 0) {
			return true, false
		}
		return x.str(k, from, at+len(q.Open), as), true
	}
	return true, false
}

// lifetime reports whether s starts with one such as 'a, rather than a character.
func lifetime(s string) bool {
	if len(s) < 2 || s[1] == '\\' {
		return false
	}
	_, n := utf8.DecodeRuneInString(s[1:])
	return !strings.HasPrefix(s[1+n:], "'")
}

// str reads string k, colored from from on, whose text goes on at at. It reports whether
// what's after it can be read, since it ended, or doesn't go on past the line.
func (x *lexer) str(k, from, at int, as prefix) bool { //nolint:gocognit // Each case is short, and the order of them matters.
	q, s := &x.l.Strings[k], x.s
	raw := q.Raw || as&rawPrefix != 0
	code := q.Code
	if as&codePrefix != 0 && code[0] == "" {
		code = [2]string{"{", "}"}
	}
	escape := func(n int, kind syntax.Kind) {
		x.add(from, at, syntax.String)
		x.add(at, at+n, kind)
		at += n
		from = at
	}
	stops, bit := &x.l.table.stops, uint32(1)<<(k&31)
	for {
		for at < len(s) && stops[s[at]]&bit == 0 {
			at++
		}
		if at >= len(s) {
			break
		}
		c := s[at]
		switch {
		case strings.HasPrefix(s[at:], q.Close):
			if q.Doubled && strings.HasPrefix(s[at+len(q.Close):], q.Close) {
				escape(2*len(q.Close), syntax.Escape)
				continue
			}
			at += len(q.Close)
			x.i = at
			kind := syntax.String
			if x.l.Keys != "" && x.isKey(at) {
				kind = syntax.Tag
			}
			x.add(from, at, kind)
			return true
		case q.Format && c == '%':
			if n := verbLen(s[at:]); n > 0 {
				escape(n, syntax.Escape)
				continue
			}
		case code[0] != "" && strings.HasPrefix(s[at:], code[0]):
			if len(code[0]) == 1 && at+1 < len(s) && s[at+1] == c {
				escape(2, syntax.Escape) // {{ is a bracket in the text
				continue
			}
			open := at + len(code[0]) - 1
			if s[open] == '{' || s[open] == '(' {
				if n := closing(s[open:]); n > 0 && strings.HasPrefix(s[open+n-1:], code[1]) {
					x.add(from, at, syntax.String)
					end := open + n - 1
					x.code(at, open+1, end, end+len(code[1]), q.Placeholders)
					at = end + len(code[1])
					from = at
					continue
				}
			}
			if c == '\\' && !raw {
				escape(escapeLen(s[at:]), syntax.Escape)
				continue
			}
		case c == '}' && code[0] == "{" && at+1 < len(s) && s[at+1] == c:
			escape(2, syntax.Escape)
			continue
		case c == '\\' && !raw:
			escape(escapeLen(s[at:]), syntax.Escape)
			continue
		case c == '\\' && at+1 < len(s) && !q.Raw:
			at += 2 // it's raw by its prefix, but the quote after a \ still doesn't end it
			continue
		case q.Variables && strings.IndexByte(x.l.Variables, c) >= 0 && (code[0] != "${" || !x.digit(at+1)):
			if n := x.variable(at); n > 0 {
				escape(n, syntax.Variable)
				continue
			}
		}
		at++
	}
	at = min(at, len(s))
	x.add(from, len(s), syntax.String)
	x.i = len(s)
	if !q.Lines && (raw || !strings.HasSuffix(s, `\`)) {
		return true
	}
	x.open = openString | syntax.State(k)<<openBits //nolint:gosec // It's small.
	if raw && !q.Raw {
		x.open |= stringRaw << openBits
	}
	if as&codePrefix != 0 {
		x.open |= stringCode << openBits
	}
	return false
}

// What the state of a string has besides which one it is.
const (
	stringRaw  = 1 << 5
	stringCode = 1 << 6
)

// code reads the code in a string, which is between from and to. What starts it is at at,
// and what ends it ends at end. If it's only a placeholder, it isn't code.
func (x *lexer) code(at, from, to, end int, placeholder bool) {
	if placeholder || x.depth == maxCode {
		x.add(at, end, syntax.Variable)
		return
	}
	x.add(at, from, syntax.Escape)
	in := lexer{l: x.l, s: x.s[:to], i: from, dst: x.dst, depth: x.depth + 1}
	in.run()
	x.dst = in.dst
	x.add(to, end, syntax.Escape)
}

// skipSpaces returns where the next character of s is, from at on, that isn't a space.
func skipSpaces(s string, at int) int {
	for at < len(s) && s[at] == ' ' {
		at++
	}
	return at
}

// maxEscape is how long one such as \u{1F600} can be.
const maxEscape = 16

// escapeLen returns how long the escape is that s starts with.
func escapeLen(s string) int {
	if len(s) < 2 {
		return 1
	}
	var digits int
	base := byte(16)
	at := 2
	switch s[1] {
	case 'x':
		digits = 2
	case 'u':
		digits = 4
		if len(s) > 2 && s[2] == '{' {
			if end := strings.IndexByte(s[:min(len(s), maxEscape)], '}'); end > 0 {
				return end + 1
			}
		}
	case 'U':
		digits = 8
	case '0', '1', '2', '3', '4', '5', '6', '7':
		digits, base, at = 3, 8, 1
	default:
		_, n := utf8.DecodeRuneInString(s[1:])
		return 1 + n
	}
	for i := 0; i < digits && at < len(s); i++ {
		c := s[at]
		if c < '0' || c > '9' && base == 16 && (c|0x20 < 'a' || c|0x20 > 'f') || base == 8 && c > '7' {
			break
		}
		at++
	}
	return at
}

// verbLen returns how long the verb is that s starts with, such as %-5.2f, or 0.
func verbLen(s string) int {
	i := 1
	for i < len(s) && strings.IndexByte("+-# 0123456789.*[]", s[i]) >= 0 {
		i++
	}
	if i == len(s) || s[i-1] == ' ' || s[i] != '%' && (s[i]|0x20 < 'a' || s[i]|0x20 > 'z') {
		return 0
	}
	return i + 1
}

// hereDoc reads the name of what ends a string on the lines after this one.
func (x *lexer) hereDoc(at int) bool {
	s, from := x.s, x.i
	var tabs syntax.State
	if at < len(s) && (s[at] == '-' || s[at] == '~') {
		tabs = openTabs
		at++
	}
	if at < len(s) && s[at] == '<' { // <<< is something else, but not in PHP
		return false
	}
	for x.l.SpacedComments && at < len(s) && s[at] == ' ' {
		at++
	}
	quote := byte(0)
	if at < len(s) && (s[at] == '\'' || s[at] == '"') {
		quote = s[at]
		at++
	}
	name := at
	for at < len(s) && x.l.table.of[s[at]]&isName != 0 {
		at++
	}
	if at == name || x.l.table.of[s[name]]&isDigit != 0 {
		return false
	}
	word := s[name:at]
	if quote != 0 {
		if at == len(s) || s[at] != quote {
			return false
		}
		at++
	}
	x.add(from, at, syntax.String)
	x.i = at
	x.here = openHere | tabs | syntax.State(hash(word))<<openBits
	return true
}

// hash returns a number for a name, to find it again. FNV-1a does.
func hash(s string) uint32 {
	h := uint32(2166136261)
	for i := range len(s) {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return (h ^ h>>28) & hashMask
}

// resume reads the start of a line that's still in what the one before left open. It
// reports whether there's more to read on the line.
func (x *lexer) resume(prev syntax.State) bool {
	which := int(prev >> openBits & whichMax) //nolint:gosec // It's masked.
	switch prev & (1<<openBits - 1) {
	case openComment:
		if which < len(x.l.BlockComments) {
			return x.block(which, 0, 0, int(prev>>(openBits+5)&whichMax)) //nolint:gosec // It's masked.
		}
	case openString:
		if which < len(x.l.Strings) {
			var as prefix
			if prev>>openBits&stringRaw != 0 {
				as |= rawPrefix
			}
			if prev>>openBits&stringCode != 0 {
				as |= codePrefix
			}
			return x.str(which, 0, 0, as)
		}
	case openHere:
		line := strings.TrimRight(x.s, "\r")
		if prev&openTabs != 0 || x.l.HereDoc == hereString {
			line = strings.TrimLeft(line, " \t")
		}
		if n := len(line); x.l.HereDoc == hereString && n > 0 {
			line = strings.TrimRight(line, ";,)")
		}
		x.add(0, len(x.s), syntax.String)
		x.i = len(x.s)
		if line != "" && syntax.State(hash(line)) == prev>>openBits&hashMask {
			return true
		}
		x.open = prev
		return false
	}
	return true
}
