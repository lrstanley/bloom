// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"testing"

	"bloomfx.dev/petals/collection"
)

// Local functions only come first among those that match equally well.
func TestLocalFirst(t *testing.T) {
	t.Parallel()

	const local, other, worse = "store.Join example.com/notes/store", "strings.Join strings", "store.JsonIn example.com/notes/store"
	plain := collection.Fuzzy("join")
	match := localFirst(plain, map[string]bool{local: true, worse: true})
	score := func(match collection.MatchFunc, text string) int {
		s, _, ok := match(text, nil)
		if !ok {
			t.Fatalf("%q doesn't match", text)
		}
		return s
	}
	if a, b := score(plain, local), score(plain, other); a != b {
		t.Fatalf("the plain scores are %d and %d, want a tie", a, b)
	}
	if a, b := score(match, local), score(match, other); a <= b {
		t.Errorf("the local function scores %d, want more than %d", a, b)
	}
	if a, b := score(match, worse), score(match, other); a >= b {
		t.Errorf("the worse match scores %d, want less than %d", a, b)
	}
}
