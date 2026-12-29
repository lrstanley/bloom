// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package match matches text to a query, so that every petal that filters,
// finds or suggests matches in the same way. [Fuzzy] and [Contains] are the
// matchers, and [Highlight] draws the letters they matched.
package match

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

// Func matches text, and reports whether it matched and how well: a higher
// score is a better match. It appends the byte offsets in text where it
// matched to pos, in order. If text doesn't match, it returns pos as it
// was given.
type Func func(text string, pos []int) (score int, matched []int, ok bool)

// Matcher compiles a query into a [Func] that matches texts.
type Matcher func(query string) Func

// Contains matches text that holds every word of query, ignoring case unless
// the query has capitals. Texts that hold the words earlier score higher.
func Contains(query string) Func { return containsAll(strings.Fields(query)) }

// Phrase matches text that holds query as it is, spaces and all, ignoring case
// unless the query has capitals. Texts that hold it earlier score higher.
func Phrase(query string) Func { return containsAll([]string{query}) }

// containsAll matches text that holds each of words, ignoring case unless one of
// them has capitals.
func containsAll(words []string) Func {
	fold := !slices.ContainsFunc(words, func(w string) bool { return strings.ToLower(w) != w })
	return func(text string, pos []int) (int, []int, bool) {
		start, score := len(pos), 0
		for _, w := range words {
			at, n := index(text, w, fold)
			if at < 0 {
				return 0, pos[:start], false
			}
			score -= at
			// Record where each matched rune starts in text, because folding
			// case can match a rune of another width.
			for i := range text[at : at+n] {
				pos = append(pos, at+i)
			}
		}
		if len(words) > 1 {
			slices.Sort(pos[start:])
			pos = append(pos[:start], slices.Compact(pos[start:])...)
		}
		return score, pos, true
	}
}

// index returns where w first appears in s, and how many bytes of s it
// matched. It ignores case if fold is set. at is -1 if w isn't in s.
func index(s, w string, fold bool) (at, n int) {
	if !fold {
		if at = strings.Index(s, w); at < 0 {
			return -1, 0
		}
		return at, len(w)
	}
	for i := range s {
		if size, ok := PrefixFold(s[i:], w); ok {
			return i, size
		}
	}
	return -1, 0
}

// HasPrefixFold reports whether s starts with prefix, ignoring case.
func HasPrefixFold(s, prefix string) bool {
	_, ok := PrefixFold(s, prefix)
	return ok
}

// PrefixFold reports whether s starts with prefix, ignoring case, and how
// many bytes of s matched. That can differ from the length of prefix.
func PrefixFold(s, prefix string) (int, bool) {
	n := 0
	for _, p := range prefix {
		r, size := utf8.DecodeRuneInString(s[n:])
		if size == 0 || (r != p && unicode.ToLower(r) != unicode.ToLower(p)) {
			return 0, false
		}
		n += size
	}
	return n, true
}

// Highlight returns text with the letters at pos drawn in match, and the
// others in base. pos holds byte offsets into text, as a [Func] returns
// them. Adjacent matched letters are drawn as one run.
func Highlight(text string, pos []int, base, match lipgloss.Style) string {
	if len(pos) == 0 {
		return base.Render(text)
	}
	var sb strings.Builder
	at, i := 0, 0
	for i < len(pos) {
		start := pos[i]
		if start < at || start >= len(text) {
			i++
			continue
		}
		end := start
		for i < len(pos) && pos[i] == end && end < len(text) {
			_, size := utf8.DecodeRuneInString(text[end:])
			end += size
			i++
		}
		if start > at {
			sb.WriteString(base.Render(text[at:start]))
		}
		sb.WriteString(match.Render(text[start:end]))
		at = end
	}
	if at < len(text) {
		sb.WriteString(base.Render(text[at:]))
	}
	return sb.String()
}
