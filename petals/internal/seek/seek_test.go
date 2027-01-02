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

	"bloomfx.dev/bloom"
	"github.com/charmbracelet/x/ansi"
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

// TestRow compares the row of each byte with the one that it's drawn on.
func TestRow(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(3, 4)) //nolint:gosec // It has to be the same each time.
	for range 3000 {
		var b strings.Builder
		for range 1 + r.IntN(8) {
			for range 1 + r.IntN(12) {
				b.WriteByte(byte('a' + r.IntN(26)))
			}
			b.WriteString([]string{" ", "-", "\u3000", "\u00a0"}[r.IntN(4)])
		}
		line, columns := strings.TrimSpace(b.String()), 1+r.IntN(14)
		buf := bloom.NewBuffer(line)
		rows := buf.RowsOf(0, columns, bloom.WrapWords, ansi.GraphemeWidth)
		for at := range len(line) {
			if line[at] < 'a' && line[at] != '-' || line[at] > 'z' {
				continue // a space can be at the end of a row, where it isn't drawn
			}
			text := line[:at] + "\x1b[5m" + line[at:at+1] + "\x1b[25m" + line[at+1:]
			want := -1
			for y, row := range strings.Split(bloom.Render(columns, rows, bloom.Viewport(bloom.NewBuffer(text)).Wrap(bloom.WrapWords)), "\n") {
				if strings.Contains(row, "\x1b[5m") {
					want = y
				}
			}
			if got := Row(&bloom.Buffer{}, line, at, columns, ansi.GraphemeWidth); got != want {
				t.Fatalf("%q in %d columns: byte %d is on row %d, and not %d", line, columns, at, want, got)
			}
		}
	}
}
