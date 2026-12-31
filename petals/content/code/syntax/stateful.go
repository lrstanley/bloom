// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package syntax

import "sync"

const (
	// mostStates is how many states of a lexer a [Stateful] highlighter keeps.
	mostStates = 1 << 16
	// nearStates is how many of those are compared by their Equal method.
	nearStates = 512
)

// Stateful returns a highlighter for a lexer that reads one line at a time, but whose
// state between two lines has a type of its own. fn is like [Highlighter.Line] for it. The
// zero S is the state at the start of a text.
//
//	h := syntax.Stateful(func(prev mylexer.State, line string, dst []syntax.Token) ([]syntax.Token, mylexer.State) {
//		tokens, next := mylexer.Scan(prev, line)
//		for _, t := range tokens {
//			dst = append(dst, syntax.Token{Start: t.From, End: t.To, Kind: kinds[t.Type]})
//		}
//		return dst, next
//	})
//
// The highlighter keeps each state it comes across, and a [State] is the number of one. If S
// has pointers in it, give it an Equal(S) bool method, or states that are the same in all
// but those count as different, and more is read again after an edit than has to be. States
// past the first 65,536 are taken for the one at the start.
//
// fn runs in one goroutine at a time, so it can keep a buffer. Use a highlighter for one
// text, since it keeps the states for as long as it's used.
func Stateful[S comparable](fn func(prev S, line string, dst []Token) ([]Token, S)) Highlighter {
	var start S
	return &stateful[S]{fn: fn, states: []S{start}, numbers: map[S]State{start: 0}}
}

type stateful[S comparable] struct {
	fn func(S, string, []Token) ([]Token, S)

	mu      sync.Mutex
	states  []S
	numbers map[S]State
	last    State // most lines leave the same state as the one before
}

// Line implements [Highlighter].
func (h *stateful[S]) Line(prev State, line string, dst []Token) ([]Token, State) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if prev >= State(len(h.states)) {
		prev = 0
	}
	dst, next := h.fn(h.states[prev], line, dst)
	h.last = h.number(next)
	return dst, h.last
}

// number returns the number of a state.
func (h *stateful[S]) number(s S) State {
	if s == h.states[h.last] {
		return h.last
	}
	if n, ok := h.numbers[s]; ok {
		return n
	}
	if e, ok := any(s).(interface{ Equal(other S) bool }); ok {
		for n := len(h.states) - 1; n >= max(len(h.states)-nearStates, 0); n-- {
			if e.Equal(h.states[n]) {
				return State(n) //nolint:gosec // It's an index.
			}
		}
	}
	if len(h.states) == mostStates {
		return 0
	}
	n := State(len(h.states))
	h.states, h.numbers[s] = append(h.states, s), n
	return n
}
