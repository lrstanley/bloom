// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"hash/maphash"
	"slices"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/internal/edits"
)

const (
	// likeBytes is how much of a line is read to tell which line it was before, and
	// wordBytes how long a line can be for its words to be compared.
	likeBytes, wordBytes = 1 << 10, 16 << 10
	// pairCells is how many pairs of lines are compared for one change. In a larger one,
	// the lines are paired in order.
	pairCells = 2500
	// alike is how much two lines need to have in common to be a pair, from 0 to 1.
	alike = 0.4
)

// span is a part of a line, in bytes.
type span struct{ from, to int }

// detail is what's worked out about a hunk to show it.
type detail struct {
	// pair has the index of the line that each line was before, or is now, or -1. It's
	// for the lines that were only changed a little.
	pair []int
	// words has the parts of each line that differ from its pair. A line that wasn't
	// compared yet has nil.
	words [][]span
}

// changes calls fn with each run of changed lines: those removed are from from up to mid,
// and those added from there up to to.
func (h *Hunk) changes(fn func(from, mid, to int)) {
	for i := 0; i < len(h.Lines); {
		mid, to := h.change(i)
		if to == i {
			i++
			continue
		}
		fn(i, mid, to)
		i = to
	}
}

// change returns where the lines removed from line from on end, and those added after them.
func (h *Hunk) change(from int) (mid, to int) {
	for mid = from; mid < len(h.Lines) && h.Lines[mid].Op == Removed; {
		mid++
	}
	for to = mid; to < len(h.Lines) && h.Lines[to].Op == Added; {
		to++
	}
	return mid, to
}

// detail pairs the lines of the hunk.
func (h *Hunk) detail() *detail {
	d := &detail{pair: make([]int, len(h.Lines)), words: make([][]span, len(h.Lines))}
	for i := range d.pair {
		d.pair[i] = -1
	}
	h.changes(func(from, mid, to int) {
		if mid > from && to > mid {
			h.match(d, from, mid, to)
		}
	})
	return d
}

// match pairs the lines from from up to mid with those from mid up to to, in order, so
// that the pairs have as much in common as they can.
func (h *Hunk) match(d *detail, from, mid, to int) {
	n, m := mid-from, to-mid
	were, are := make([]bag, n), make([]bag, m)
	for i := range were {
		were[i] = bagOf(h.Lines[from+i].Text)
	}
	for j := range are {
		are[j] = bagOf(h.Lines[mid+j].Text)
	}
	join := func(i, j int) { d.pair[from+i], d.pair[mid+j] = mid+j, from+i }
	if n*m > pairCells {
		for i := range min(n, m) {
			if were[i].like(are[i]) >= alike {
				join(i, i)
			}
		}
		return
	}
	// best[i][j] is how much the pairs of the lines from i and j on have in common.
	like := make([]float64, n*m)
	best := make([]float64, (n+1)*(m+1))
	at := func(i, j int) *float64 { return &best[i*(m+1)+j] }
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			b := max(*at(i+1, j), *at(i, j+1))
			if l := were[i].like(are[j]); l >= alike {
				like[i*m+j] = l
				b = max(b, l+*at(i+1, j+1))
			}
			*at(i, j) = b
		}
	}
	for i, j := 0, 0; i < n && j < m; {
		switch l := like[i*m+j]; {
		case l > 0 && *at(i, j) == l+*at(i+1, j+1):
			join(i, j)
			i, j = i+1, j+1
		case *at(i, j) == *at(i+1, j):
			i++
		default:
			j++
		}
	}
}

// bag is the words of a line, in no order, to tell how much two have in common.
type bag struct {
	words  []weighed
	weight int
}

type weighed struct {
	hash   uint64
	weight int
}

var seed = maphash.MakeSeed()

func bagOf(s string) bag {
	var b bag
	s = s[:min(len(s), likeBytes)]
	for s != "" {
		n, space := word(s)
		if !space {
			b.words = append(b.words, weighed{maphash.String(seed, s[:n]), n})
			b.weight += n
		}
		s = s[n:]
	}
	slices.SortFunc(b.words, func(x, y weighed) int {
		switch {
		case x.hash < y.hash:
			return -1
		case x.hash > y.hash:
			return 1
		}
		return 0
	})
	return b
}

// like returns how much of the longer one is in both.
func (b bag) like(o bag) float64 {
	if b.weight+o.weight == 0 {
		return 1 // both are blank
	}
	both := 0
	for i, j := 0, 0; i < len(b.words) && j < len(o.words); {
		switch x, y := b.words[i], o.words[j]; {
		case x.hash == y.hash:
			both += x.weight
			i, j = i+1, j+1
		case x.hash < y.hash:
			i++
		default:
			j++
		}
	}
	return float64(both) / float64(max(b.weight, o.weight))
}

// word returns how long the first word of s is, and whether it's spaces. A character that's
// neither a letter nor a digit is a word of its own.
func word(s string) (n int, space bool) {
	kind := func(r rune) int {
		switch {
		case r == ' ' || r == '\t':
			return 0
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			return 1
		}
		return 2
	}
	r, n := utf8.DecodeRuneInString(s)
	first := kind(r)
	for first != 2 && n < len(s) {
		next, size := utf8.DecodeRuneInString(s[n:])
		if kind(next) != first {
			break
		}
		n += size
	}
	return n, first == 0
}

// wordsOf returns the parts of line i of the hunk that differ from what it was before, or is
// now. There are none for a line without a pair.
func (d *detail) wordsOf(h *Hunk, i int) []span {
	if d.words[i] == nil {
		j := d.pair[i]
		if j < 0 {
			return nil
		}
		a, b := min(i, j), max(i, j) // the line that was removed is first
		d.words[a], d.words[b] = compare(h.Lines[a].Text, h.Lines[b].Text)
	}
	return d.words[i]
}

// compare returns the parts of a and b that differ. They aren't nil.
func compare(a, b string) (was, is []span) {
	was, is = []span{}, []span{}
	if len(a) > wordBytes || len(b) > wordBytes {
		return was, is
	}
	as, bs := cut(a), cut(b)
	endsA, endsB := ends(as), ends(bs)
	for _, e := range edits.Between(as, bs) {
		was = widen(was, span{endsA[e.FromA], endsA[e.ToA]}, a)
		is = widen(is, span{endsB[e.FromB], endsB[e.ToB]}, b)
	}
	return was, is
}

// widen adds a part to list, and joins it with the one before if there's next to nothing
// between them.
func widen(list []span, s span, text string) []span {
	if s.from == s.to {
		return list
	}
	if n := len(list); n > 0 {
		between := text[list[n-1].to:s.from]
		if k, space := word(between); len(between) <= 1 || space && k == len(between) {
			list[n-1].to = s.to
			return list
		}
	}
	return append(list, s)
}

func cut(s string) (words []string) {
	for s != "" {
		n, _ := word(s)
		words = append(words, s[:n])
		s = s[n:]
	}
	return words
}

// ends returns where each word starts, and where the last one ends.
func ends(words []string) []int {
	out := make([]int, len(words)+1)
	for i, w := range words {
		out[i+1] = out[i] + len(w)
	}
	return out
}
