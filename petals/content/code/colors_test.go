// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code/syntax"
)

// expect checks that the tokens the view has for line are those of reading all of
// the text up to it.
func expect(t *testing.T, step string, v *View, line int) {
	t.Helper()
	var state syntax.State
	var want []syntax.Token
	for i := range line + 1 {
		want, state = new(words).Line(state, v.buf.Text(i), want[:0])
	}
	if got := v.colors.line(line); !slices.Equal(got, want) {
		t.Fatalf("%s: line %d, %q: got %v, want %v", step, line, v.buf.Text(line), got, want)
	}
}

// TestColorsFollowEdits checks the tokens after random edits against those of
// reading all of the text again.
func TestColorsFollowEdits(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(1, 2))
	parts := []string{"func f() {\n", "/*", "*/", "\n", "\n\n", "return 1", "x", "", "a\n/* b\nc */ return\n"}
	v := New(strings.Repeat(src, 3)).Highlighter(&words{})
	for step := range 5000 {
		for range 1 + rng.IntN(3) {
			from := bloom.Pos{Line: rng.IntN(max(v.buf.Len(), 1)), Col: rng.IntN(20)}
			to := bloom.Pos{Line: from.Line + rng.IntN(3)*rng.IntN(3), Col: rng.IntN(20)}
			switch n := rng.IntN(20); {
			case n == 0:
				v.buf.Append("appended /*", "*/ int")
			case n == 1:
				s := v.buf.Snapshot()
				v.buf.Insert(from, "/*")
				v.buf.Restore(s)
			case n < 5:
				v.buf.Edit(bloom.Edit{From: from, To: from, Text: "/*"}, bloom.Edit{From: to, To: to, Text: parts[rng.IntN(len(parts))]})
			default:
				v.buf.Replace(from, to, parts[rng.IntN(len(parts))])
			}
		}
		if v.buf.Len() > 120 {
			v.buf.Delete(bloom.Pos{Line: 40}, bloom.Pos{Line: 80})
		}
		v.sync()
		if rng.IntN(4) == 0 {
			continue // more edits before anything is drawn
		}
		for range 3 {
			expect(t, fmt.Sprint("step ", step), v, rng.IntN(v.buf.Len()))
		}
	}
}

// TestColorsReadLittle checks that an edit has only the lines read that it changed.
func TestColorsReadLittle(t *testing.T) {
	t.Parallel()
	h := &words{}
	v := New(strings.Repeat(src, 1000)).Highlighter(h)
	n := v.buf.Len()
	v.colors.line(n - 1)
	for _, tc := range []struct {
		name string
		edit func()
		max  int
	}{
		{"nothing", func() {}, 1},
		{"a letter", func() { v.buf.Insert(bloom.Pos{Line: 10}, "x") }, 3},
		{"a line", func() { v.buf.Insert(bloom.Pos{Line: 10}, "x\n") }, 4},
		{"lines gone", func() { v.buf.Delete(bloom.Pos{Line: 23}, bloom.Pos{Line: 26}) }, 4},
		{"a comment that's closed", func() { v.buf.Insert(bloom.Pos{Line: 1}, "/* x") }, 8},
	} {
		tc.edit()
		v.sync()
		h.lines = 0
		v.colors.line(v.buf.Len() - 1)
		if h.lines > tc.max {
			t.Errorf("%s: %d lines were read, want at most %d", tc.name, h.lines, tc.max)
		}
	}
}

func TestWholeHighlighter(t *testing.T) {
	t.Parallel()
	calls := 0
	p := newPage(terminals()["truecolor"], 40, 8, src)
	p.v.Highlighter(whole(&calls))
	if got := p.v.colors.line(0); got != nil {
		t.Fatalf("there are tokens before it ran: %v", got)
	}
	p.run(p.v.Init())
	if calls != 1 {
		t.Fatalf("it ran %d times, want 1", calls)
	}
	expect(t, "first", p.v, 5)

	// The line that changes is read on its own, and the others move along. In the
	// background, all of it is read again.
	p.v.buf.Insert(bloom.Pos{Line: 0}, "return\nint ")
	p.draw()
	expect(t, "edited", p.v, 1)
	expect(t, "moved", p.v, 6)
	cmd, _ := p.v.Update(nil, nil)
	if again, _ := p.v.Update(nil, nil); cmd == nil || again != nil {
		t.Fatal("the text wasn't read again, or twice")
	}
	msg := cmd()
	p.v.buf.Insert(bloom.Pos{}, "/*")
	next, used := p.v.Update(msg, nil)
	if !used || next == nil {
		t.Fatal("a result that came too late didn't have the text read again")
	}
	expect(t, "too late", p.v, 0)
	p.run(next)
	expect(t, "in the end", p.v, 6)

	// One that's no longer needed stops.
	p.v.buf.Insert(bloom.Pos{}, "x")
	cmd, _ = p.v.Update(nil, nil)
	p.v.SetText("other")
	if msg = cmd(); msg != nil {
		t.Fatalf("reading went on after the text was replaced: %v", msg)
	}
}

func TestSearchFollowsEdits(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(3, 4))
	v := New("")
	want := New("")
	v.buf.SetLines("no", "a no", "", "nono", "b")
	re := mustMatch("no")
	v.Search(re)
	for step := range 3000 {
		v.Next(bloom.Pos{Line: rng.IntN(v.buf.Len())}, nil)
		was, ok := v.Match()
		for range 1 + rng.IntN(2) {
			from := bloom.Pos{Line: rng.IntN(v.buf.Len()), Col: rng.IntN(6)}
			to := bloom.Pos{Line: from.Line + rng.IntN(2), Col: rng.IntN(6)}
			v.buf.Replace(from, to, []string{"no", "\n", "", "x", "n", "o\nno"}[rng.IntN(6)])
		}
		if rng.IntN(5) == 0 {
			v.buf.Append("no")
		}
		at, n := v.Matches()
		want.buf.SetContent(v.buf.String() + "\n")
		want.Search(re)
		if !slices.Equal(v.search.found, want.search.found) {
			t.Fatalf("step %d: got %v, want %v", step, v.search.found, want.search.found)
		}
		if ok && at > 0 {
			if m, _ := v.Match(); at > n || m.Start != was.Start {
				t.Fatalf("step %d: %v became %v, %d of %d", step, was, m, at, n)
			}
		}
	}
}

// TestWholeGetsPlainText checks that a lexer that takes a return for the end of a line, or
// makes odd bytes longer, still finds everything where it is.
func TestWholeGetsPlainText(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"a\rb\ncaf\xe9 \xff\xfe\n": "a b\ncaf? ??\n",
		"é\r\u202e\ufffd":          "é \u202e\ufffd",
		"as it is\n\x1b":           "as it is\n\x1b",
	} {
		if got := lexable(in); got != want || len(got) != len(in) {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
	var got string
	p := newPage(terminals()["truecolor"], 30, 4, "x\ry\n// z\xe9")
	p.v.Highlighter(syntax.Whole(func(_ context.Context, text string) [][]syntax.Token {
		got = text
		return nil
	}))
	p.run(p.v.Init())
	if want := "x y\n// z?"; got != want {
		t.Errorf("the highlighter got %q, want %q", got, want)
	}
}
