// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package syntax

import (
	"slices"
	"strings"
	"testing"
)

// depth is the state of a lexer that counts brackets. Each has a pointer of its own.
type depth struct {
	n   int
	own *int
}

func (d depth) Equal(o depth) bool { return d.n == o.n }

func brackets(prev depth, line string, dst []Token) ([]Token, depth) {
	n := prev.n + strings.Count(line, "(") - strings.Count(line, ")")
	if prev.n > 0 {
		dst = append(dst, Token{End: len(line), Kind: String})
	}
	if n == 0 {
		return dst, depth{}
	}
	return dst, depth{n: n, own: new(int)}
}

func TestStateful(t *testing.T) {
	t.Parallel()

	h := Stateful(brackets)
	var got []State
	var prev State
	for _, line := range []string{"a", "b(", "c", "(", "d)", ")", "e"} {
		tokens, next := h.Line(prev, line, nil)
		if inside := len(tokens) > 0; inside != (prev != 0) {
			t.Errorf("%q after state %d has %v", line, prev, tokens)
		}
		got, prev = append(got, next), next
	}
	if want := []State{0, 1, 1, 2, 1, 0, 0}; !slices.Equal(got, want) {
		t.Errorf("the states are %v, want %v", got, want)
	}
	if tokens, next := h.Line(999, "x", nil); len(tokens) > 0 || next != 0 {
		t.Errorf("a state that isn't its own gives %v, %d", tokens, next)
	}
}

func TestStatefulLimit(t *testing.T) {
	t.Parallel()

	h := Stateful(func(prev int, _ string, dst []Token) ([]Token, int) { return dst, prev + 1 })
	var prev State
	for i := range mostStates + 2 {
		_, next := h.Line(prev, "", nil)
		if want := State(i+1) % mostStates; next != want && i < mostStates { //nolint:gosec // It's positive.
			t.Fatalf("line %d leaves state %d, want %d", i, next, want)
		}
		prev = next
	}
	if n := len(h.(*stateful[int]).states); n != mostStates {
		t.Errorf("it keeps %d states", n)
	}
}
