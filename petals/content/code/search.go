// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"bloomfx.dev/bloom"
)

// maxMatches is how many matches a search finds at most.
const maxMatches = 10_000

// search is what [View.Search] looks for, and where it is.
type search struct {
	re     *regexp.Regexp
	needle needle
	found  []bloom.Match // in order
	at     int           // the match that was gone to, or -1
	from   int           // the first line that changed since found was right
	to     int           // the line after the last
	lines  int           // how many lines the text had
}

// needle is text that every match has, or empty if that isn't known. Looking for it is much
// faster than a regular expression, which most lines then don't need. With fold, its letters
// are ASCII, and can be of either case.
type needle struct {
	text string
	fold bool
}

// maybeIn reports whether s can have the text. With fold, letters that aren't ASCII can stand
// for some that are, so a line with any of them always can.
func (n needle) maybeIn(s string) bool {
	if n.text == "" || !n.fold {
		return strings.Contains(s, n.text)
	}
	first := lower(n.text[0])
	for i := range len(s) {
		switch c := s[i]; {
		case c >= utf8.RuneSelf:
			return true
		case lower(c) == first && i+len(n.text) <= len(s) && strings.EqualFold(s[i:i+len(n.text)], n.text):
			return true
		}
	}
	return false
}

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		c += 'a' - 'A'
	}
	return c
}

// find finds all matches anew.
func (s *search) find(buf *bloom.Buffer) {
	s.found, s.at, s.from, s.to, s.lines = s.found[:0], -1, 0, 0, buf.Len()
	if s.re != nil {
		s.found = s.in(buf, 0, buf.Len(), s.found)
	}
}

// in appends the matches on the lines from from up to to.
func (s *search) in(buf *bloom.Buffer, from, to int, out []bloom.Match) []bloom.Match {
	for l := from; l < to && len(out) < maxMatches; l++ {
		text := buf.Text(l)
		if !s.needle.maybeIn(text) {
			continue
		}
		for _, m := range s.re.FindAllStringIndex(text, maxMatches-len(out)) {
			if m[1] > m[0] { // an empty match can't be seen
				out = append(out, bloom.Match{Line: l, Start: m[0], End: m[1]})
			}
		}
	}
	return out
}

// changed says that the lines from from to to were replaced by those up to end.
func (s *search) changed(from, to, end int) {
	if s.re == nil {
		return
	}
	d := end - to
	if s.from == s.to {
		s.from, s.to = from, end+1
	} else {
		if s.to > to {
			s.to += d
		}
		s.from, s.to = min(s.from, from), max(s.to, end+1)
	}
	s.lines += d
	i, _ := slices.BinarySearchFunc(s.found, from, func(m bloom.Match, l int) int { return m.Line - l })
	j, _ := slices.BinarySearchFunc(s.found, to+1, func(m bloom.Match, l int) int { return m.Line - l })
	switch {
	case s.at >= j:
		s.at -= j - i
	case s.at >= i:
		s.at = -1
	}
	s.found = slices.Delete(s.found, i, j)
	for k := i; k < len(s.found); k++ {
		s.found[k].Line += d
	}
}

// update finds the matches on the lines that changed, and on those added.
func (s *search) update(buf *bloom.Buffer) {
	if s.re == nil {
		return
	}
	if s.from < s.to {
		in := s.in(buf, s.from, min(s.to, buf.Len()), nil)
		i, _ := slices.BinarySearchFunc(s.found, s.from, func(m bloom.Match, l int) int { return m.Line - l })
		j, _ := slices.BinarySearchFunc(s.found, s.to, func(m bloom.Match, l int) int { return m.Line - l })
		switch {
		case s.at >= j:
			s.at += len(in) - (j - i)
		case s.at >= i:
			s.at = i + slices.Index(in, s.found[s.at]) // it didn't change
		}
		s.found = slices.Replace(s.found, i, j, in...)
		s.from, s.to = 0, 0
	}
	if s.lines < buf.Len() {
		s.found = s.in(buf, s.lines, buf.Len(), s.found)
		s.lines = buf.Len()
	}
}

// step goes to the first match at or after p, or the last before it, around the
// ends of the text.
func (s *search) step(p bloom.Pos, next bool) bool {
	n := len(s.found)
	if n == 0 {
		s.at = -1
		return false
	}
	i, _ := slices.BinarySearchFunc(s.found, p, func(m bloom.Match, p bloom.Pos) int {
		return bloom.Pos{Line: m.Line, Col: m.Start}.Compare(p)
	})
	if !next {
		i += n - 1
	}
	s.at = i % n
	return true
}

// line returns the matches on line l, and the index of the first of them.
func (s *search) line(l int) (found []bloom.Match, at int) {
	i, _ := slices.BinarySearchFunc(s.found, l, func(m bloom.Match, l int) int { return m.Line - l })
	j := i
	for j < len(s.found) && s.found[j].Line == l {
		j++
	}
	return s.found[i:j], i
}
