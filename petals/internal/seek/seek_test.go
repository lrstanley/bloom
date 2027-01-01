// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package seek

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

// TestNeedle compares what's found with what a regular expression finds.
func TestNeedle(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // It's a test.
	word := func(from string, n int) string {
		letters := []rune(from)
		var b strings.Builder
		for range n {
			b.WriteRune(letters[r.IntN(len(letters))])
		}
		return b.String()
	}
	for range 20_000 {
		s := word("aAbBkKsS .é\u212a\u017f\n", r.IntN(40))
		text, exact := word("aAbBkKsS .", 1+r.IntN(4)), r.IntN(2) == 0
		n := For(text, exact)
		re := regexp.QuoteMeta(text)
		if !exact {
			re = "(?i)" + re
		}
		found := regexp.MustCompile(re).FindAllStringIndex(s, -1)
		what := fmt.Sprintf("%q in %q, exact %v", text, s, exact)
		if !n.In(s) && len(found) > 0 {
			t.Fatalf("%s isn't there", what)
		}
		if !n.Covers(s) {
			continue
		}
		if got := n.Count(s); got != len(found) {
			t.Fatalf("%s: found %d, want %d", what, got, len(found))
		}
		if got := n.Index(s); len(found) > 0 && got != found[0][0] {
			t.Fatalf("%s: it's at %d, want %d", what, got, found[0][0])
		}
	}
}

func TestUnknown(t *testing.T) {
	t.Parallel()
	for _, n := range []Needle{{}, For("é", false)} {
		if n.Known() || !n.In("something") || n.Covers("something") {
			t.Errorf("%+v says that it knows", n)
		}
	}
	if !For("é", true).Known() {
		t.Error("it's known if the case matters")
	}
}

func BenchmarkCount(b *testing.B) {
	s := strings.Repeat("ok  \tbloomfx.dev/petals/content/chat 100\n\tif err := s.http.Shutdown(ctx); err != nil {\n", 1<<13)
	for _, text := range []string{"shutdown", "e", "nothing"} {
		b.Run(text, func(b *testing.B) {
			n := For(text, false)
			b.SetBytes(int64(len(s)))
			for b.Loop() {
				n.Count(s)
			}
		})
	}
}
