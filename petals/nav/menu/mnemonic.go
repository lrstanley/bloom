// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/internal/match"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// mark is where the letter that picks an item is in its label. The letter is
// label[at:end], and r is what's typed for it, in lower case. An item without
// a letter has the zero mark.
type mark struct {
	at, end int
	r       rune
}

// render draws label in base, with its letter in over.
func (k mark) render(label string, base, over lipgloss.Style) string {
	var letter []int
	for i := range label[k.at:k.end] {
		letter = append(letter, k.at+i)
	}
	return match.Highlight(label, letter, base, over)
}

// marksOf returns the letter of each of items. The letters that the items ask
// for go first. After those, first letters of labels go before first letters
// of other words, which go before any other letter, so that the item whose
// letter is easiest to guess has it. An item that can't be picked now has a
// letter too, so that those of the others stay when that changes.
func marksOf(items []Item) []mark {
	marks := make([]mark, len(items))
	taken := map[rune]bool{}
	give := func(j int, may func(at int, r rune) bool) {
		label := items[j].Label
		if items[j].inert || marks[j].r != 0 {
			return
		}
		for at, c := range label {
			r := unicode.ToLower(c)
			if taken[r] || !unicode.IsLetter(r) && !unicode.IsDigit(r) || !may(at, r) {
				continue
			}
			cluster, _ := ansi.FirstGraphemeCluster(label[at:], ansi.GraphemeWidth)
			marks[j] = mark{at: at, end: at + max(len(cluster), utf8.RuneLen(c)), r: r}
			taken[r] = true
			return
		}
	}
	for _, may := range []func(it *Item, at int, r rune) bool{
		func(it *Item, _ int, r rune) bool { return it.Mnemonic != "" && r == lower(it.Mnemonic) },
		func(_ *Item, at int, _ rune) bool { return at == 0 },
		func(it *Item, at int, _ rune) bool { return at > 0 && it.Label[at-1] == ' ' },
		func(*Item, int, rune) bool { return true },
	} {
		for j := range items {
			give(j, func(at int, r rune) bool { return may(&items[j], at, r) })
		}
	}
	return marks
}

// markFor returns the index of the item that typing s picks, or -1.
func markFor(marks []mark, s string) int {
	r := lower(s)
	return slices.IndexFunc(marks, func(k mark) bool { return k.r != 0 && k.r == r })
}

// lower returns the first letter of s in lower case.
func lower(s string) rune {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.ToLower(r)
}
