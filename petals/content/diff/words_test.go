// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"slices"
	"strings"
	"testing"
)

// marked returns s with the parts in brackets.
func marked(s string, parts []span) string {
	var b strings.Builder
	at := 0
	for _, p := range parts {
		b.WriteString(s[at:p.from] + "[" + s[p.from:p.to] + "]")
		at = p.to
	}
	return b.String() + s[at:]
}

func TestWords(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ a, b, was, is string }{
		{"return nil", "return err", "return [nil]", "return [err]"},
		{"f(a)", "f(a, b)", "f(a)", "f(a[, b])"},
		{"\tx := 1", "\t\tx := 1", "[\t]x := 1", "[\t\t]x := 1"},
		{"one two three", "one 2 3", "one [two three]", "one [2 3]"},
		{"a.b.c", "x.b.y", "[a].b.[c]", "[x].b.[y]"},
		{"größe = 1", "größen = 1", "[größe] = 1", "[größen] = 1"},
		{"same", "same", "same", "same"},
		{"", "x", "", "[x]"},
	} {
		was, is := compare(tt.a, tt.b)
		if a, b := marked(tt.a, was), marked(tt.b, is); a != tt.was || b != tt.is {
			t.Errorf("got %q and %q, want %q and %q", a, b, tt.was, tt.is)
		}
	}
}

func TestPairs(t *testing.T) {
	t.Parallel()
	hunk := func(lines string) *Hunk {
		h := &Hunk{}
		for l := range strings.Lines(lines) {
			h.Lines = append(h.Lines, Line{Op: Op(strings.IndexByte(" -+", l[0])), Text: strings.TrimSuffix(l[1:], "\n")})
		}
		return h
	}
	for _, tt := range []struct {
		name, lines string
		want        []int
	}{
		{"one", "-return nil\n+return err\n", []int{1, 0}},
		{"nothing alike", "-foo(bar)\n+if x == 1 {\n", []int{-1, -1}},
		{"skips one", " a\n-ctx := context.Background()\n+// Give it some time.\n+ctx := context.TODO()\n b\n", []int{-1, 3, -1, 1, -1}},
		{"in order", "-one two three\n-four five six\n+four five 6\n+one two 3\n", []int{-1, 2, 1, -1}},
		{"the nearest", "-name := \"world\"\n+name := \"bloom\"\n+name += \"!\"\n", []int{1, 0, -1}},
		{"apart", "-a b c\n x\n+a b d\n", []int{-1, -1, -1}},
	} {
		if got := hunk(tt.lines).detail().pair; !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
	// A large change is paired by its order.
	h := hunk(strings.Repeat("-a b c\n", 100) + strings.Repeat("+a b d\n", 90))
	if got := h.detail().pair; got[0] != 100 || got[89] != 189 || got[90] != -1 {
		t.Errorf("got %v", got)
	}
}
