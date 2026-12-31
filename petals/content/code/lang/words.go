// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package lang

import "bloomfx.dev/petals/content/code/syntax"

// words are the names that mean something in a language. A lexer looks up every name there
// is, and most aren't in it, so it first checks whether any word that starts like it is as
// long.
type words struct {
	lengths [256]uint32 // by the first byte, with a bit for each length
	slots   []word      // as many as a power of two, at most half of them used
	longest int
}

type word struct {
	text string
	kind syntax.Kind // or 0 if it only says something about the name after it
	next syntax.Kind // what the name after it is
}

// newWords returns a table of list. The last of two that are the same counts.
func newWords(list map[string]word) words {
	size := 8
	for size < 2*len(list) {
		size *= 2
	}
	w := words{slots: make([]word, size)}
	for text, it := range list {
		it.text = text
		w.longest = max(w.longest, len(text))
		w.lengths[text[0]] |= 1 << (len(text) & 31)
		i := slot(text, size)
		for w.slots[i].text != "" {
			i = (i + 1) & (size - 1)
		}
		w.slots[i] = it
	}
	return w
}

// slot returns where text is in a table of size, or the first place to look.
func slot(text string, size int) int {
	n := len(text)
	h := uint32(text[0]) | uint32(text[n-1])<<8 | uint32(text[n/2])<<16 | uint32(n)<<24 //nolint:gosec // The length can be cut off.
	h *= 0x9E3779B1
	return int(h>>16) & (size - 1)
}

// find returns the word that's text, or none.
func (w *words) find(text string) *word {
	n := len(text)
	if n == 0 || n > w.longest || w.lengths[text[0]]&(1<<(n&31)) == 0 {
		return nil
	}
	for i := slot(text, len(w.slots)); ; i = (i + 1) & (len(w.slots) - 1) {
		switch it := &w.slots[i]; it.text {
		case text:
			return it
		case "":
			return nil
		}
	}
}
