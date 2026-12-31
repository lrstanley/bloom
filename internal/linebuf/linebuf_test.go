// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"bloomfx.dev/bloom/canvas"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// newStore returns a store holding the lines of s.
func newStore(s string) *Store {
	b := &Store{}
	if s != "" {
		b.AppendText(s)
	}
	return b
}

// appendAll appends each of lines to b.
func appendAll(b *Store, lines ...string) {
	for _, l := range lines {
		b.AppendText(l)
	}
}

func TestStoreCarriesStyles(t *testing.T) {
	t.Parallel()

	b := newStore("\x1b[31mred\nstill red\x1b[0m\nplain\n\x1b]8;;https://x.dev\x1b\\link\nstill link\x1b]8;;\x1b\\ done\nafter")
	if p := b.penOf(0); !p.zero() {
		t.Fatal("the first line starts styled")
	}
	if p := b.penOf(1); p.style.Fg != ansi.Red {
		t.Fatal("the red was not carried to the second line")
	}
	if p := b.penOf(2); !p.zero() {
		t.Fatal("the reset was not carried to the third line")
	}
	if p := b.penOf(4); p.link.URL != "https://x.dev" {
		t.Fatalf("the link was not carried: %+v", p.link)
	}
	if p := b.penOf(5); p.link.URL != "" {
		t.Fatalf("the closed link was carried: %+v", p.link)
	}
}

func TestWrapLine(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		s    string
		w    int
		mode Mode
		want []int
	}{
		{"two is a longer line", 14, Words, []int{0, 9}},
		{"two is a longer line", 14, Chars, []int{0, 14}},
		{"abcdefghij", 4, Words, []int{0, 4, 8}},
		{"ab abcdefghij", 4, Words, []int{0, 3, 7, 11}},
		// Spaces hang past the width rather than starting a row.
		{"abcd     efgh", 4, Words, []int{0, 9}},
		{"  indented words", 10, Words, []int{0, 11}},
		// A wide glyph that would cross the width starts the next row.
		{"日本語", 5, Chars, []int{0, 4}},
		{"日本語", 1, Chars, []int{0, 2, 4}},
		{"a\tb", 3, Chars, []int{0, 3}},
		{"\x1b[1mbold\x1b[m words", 5, Words, []int{0, 5}},
		// A row may start after a hyphen, as in a Text.
		{"hello-world", 8, Words, []int{0, 6}},
		{"a-b-c-d-e-f", 4, Words, []int{0, 4, 8}},
		{"self-contained text here", 10, Words, []int{0, 5, 15}},
		{"--flag-name value", 6, Words, []int{0, 2, 7, 12}},
		{"a-\x1b[1mbcdef", 4, Words, []int{0, 2, 6}},
		// A row may start after other Unicode spaces too, except those meant
		// not to break.
		{"ab\u2003cde", 4, Words, []int{0, 3}},
		{"ab\u00a0cde", 4, Words, []int{0, 4}},
		{"hello-world", 8, Chars, []int{0, 8}},
	} {
		_, got := wrapLine(tc.s, ansi.GraphemeWidth, tc.w, tc.mode, nil)
		if !slices.Equal(got, tc.want) {
			t.Errorf("wrapLine(%q, %d, %d): got %v, want %v", tc.s, tc.w, tc.mode, got, tc.want)
		}
	}
}

func TestCellsMatchParse(t *testing.T) {
	t.Parallel()

	// The widths that the store computes match the cells that the canvas
	// parses for the same lines.
	for _, s := range []string{
		"plain", "日本語", "é combining", "\x1b[31mred\x1b[m", "a\x1b[31ḿb", "emoji 👨‍👩‍👧 family", "tab\tstop\t!",
	} {
		w, _ := lineWidth32(s, ansi.GraphemeWidth)
		drawn := cutRow(s, checkpoint{}, measureLine(s, ansi.GraphemeWidth), ansi.GraphemeWidth, 0, 1<<20, nil)
		c := canvas.Parse(drawn, ansi.GraphemeWidth)
		if c.Width() != w {
			t.Errorf("%q: measured %d cells, parsed %d", s, w, c.Width())
		}
	}
}

// TestASCIIFastPaths checks the paths that measure and wrap a line of ASCII
// one byte at a time. They must agree with the scanner, which reads one
// glyph at a time, and with the cells that the canvas parses.
func TestASCIIFastPaths(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(3, 4))
	parts := []string{"a", "bc", "def", " ", "  ", "\t", "\x1b[1m", "\x1b[m", "\x1b[38;5;196m", "\x1b]8;;https://x\x1b\\", "\x1b]8;;\x07", "longword", "-", "x-y", "--"}
	for range 3000 {
		var b strings.Builder
		for range rng.IntN(16) {
			b.WriteString(parts[rng.IntN(len(parts))])
		}
		s := b.String()
		fast, ok := asciiWidth(s, ansi.WcWidth)
		if !ok {
			t.Fatalf("asciiWidth(%q) took the slow path", s)
		}
		if slow, _ := scanWidth(s, ansi.GraphemeWidth); fast != slow {
			t.Fatalf("width of %q: fast %d, scanned %d", s, fast, slow)
		}
		if c := canvas.Parse(cutRow(s, checkpoint{}, 0, ansi.GraphemeWidth, 0, 1<<20, nil), ansi.GraphemeWidth); c.Width() != fast {
			t.Fatalf("width of %q: %d, parsed %d", s, fast, c.Width())
		}
		// Cutting a row from the line draws the cells that the scanner does.
		start := pen{}
		if rng.IntN(2) == 0 {
			start.style.Attrs = uv.AttrItalic
		}
		for range 4 {
			a := rng.IntN(fast + 1)
			b := a + rng.IntN(fast-a+2)
			line := strings.ReplaceAll(s, "\t", " ")
			if measureLine(line, ansi.GraphemeWidth)&asciiLine == 0 {
				t.Fatalf("%q is not marked as ASCII", line)
			}
			got := asciiCut(line, checkpoint{pen: start}, a, b)
			// The scanner is used when flags is 0 and there is a mark, here
			// one out of the way.
			want := cutRow(line, checkpoint{pen: start}, 0, ansi.GraphemeWidth, a, b, &RowStyle{Marks: []Overlay{{Start: 1 << 20, End: 1 << 21, SGR: "\x1b[0m"}}})
			gc, wc := canvas.Parse(got, ansi.GraphemeWidth), canvas.Parse(want, ansi.GraphemeWidth)
			if gc.Width() != wc.Width() {
				t.Fatalf("cut %q from %d to %d: %d cells, scanned %d", s, a, b, gc.Width(), wc.Width())
			}
			for x := range gc.Width() {
				g, w := gc.CellAt(x, 0), wc.CellAt(x, 0)
				if g.Content != w.Content || !g.Style.Equal(&w.Style) || g.Link != w.Link {
					t.Fatalf("cut %q from %d to %d: cell %d is %+v, scanned %+v", s, a, b, x, g, w)
				}
			}
		}
		for _, mode := range []Mode{Words, Chars} {
			for w := 1; w <= 9; w++ {
				got, fast := asciiWrap(s, ansi.WcWidth, w, mode, []int{0})
				want := scanWrap(s, ansi.GraphemeWidth, w, mode, []int{0})
				if !fast || !slices.Equal(got, want) {
					t.Fatalf("wrap %q at %d mode %d: fast %v (%v), scanned %v", s, w, mode, got, fast, want)
				}
			}
		}
	}
	for _, s := range []string{"\x1bc", "\x1b[", "a\rb", "\x1b]8;;x", "日本"} {
		if _, ok := asciiWidth(s, ansi.WcWidth); ok {
			t.Errorf("asciiWidth(%q) took the fast path", s)
		}
		if _, ok := asciiWrap(s, ansi.WcWidth, 4, Words, nil); ok {
			t.Errorf("asciiWrap(%q) took the fast path", s)
		}
	}
}

// TestCountRowsInParallel checks a store that is big enough to be built,
// measured, and wrapped on several processors. The results must be the same
// as on one processor. The lines are appended one at a time to one store,
// and all at once to another.
func TestCountRowsInParallel(t *testing.T) {
	t.Parallel()
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("on one processor, nothing is shared between processors")
	}

	rng := rand.New(rand.NewPCG(5, 6))
	words := []string{"a", "word", "longerword", "\x1b[32mgreen\x1b[m", "日本", "tab\there"}
	// There are enough lines to share between four processors, and the spans
	// of lines differ.
	lines := make([]string, parallelLines+17)
	for i := range lines {
		var parts []string
		for range rng.IntN(24) {
			parts = append(parts, words[rng.IntN(len(words))])
		}
		lines[i] = strings.Join(parts, " ")
	}
	widths := make([]int32, len(lines))
	measureLines(lines, ansi.GraphemeWidth, widths)
	var one, all Store
	appendAll(&one, lines...)
	// The store built in parallel has the same leaves, with the same changes
	// to the style, as the lines appended one at a time.
	all.AppendLines(lines...)
	m := newModel()
	m.lines = lines
	checkTree(t, "built", all.root, true, m)
	for i, s := range lines {
		if got := all.Line(i); got != s {
			t.Fatalf("line %d built in parallel is %q, want %q", i, got, s)
		}
		if p, want := all.penOf(i), one.penOf(i); !p.equal(&want) {
			t.Fatalf("line %d built in parallel starts in %+v, want %+v", i, p, want)
		}
	}
	stores := map[string]*Store{"appended": &one, "built": &all}
	for name, b := range stores {
		b.Measure(ansi.GraphemeWidth)
		for i, w := range widths {
			if b.flags(i, ansi.GraphemeWidth) != w {
				t.Fatalf("%s: line %d: width measured in parallel differs", name, i)
			}
		}
	}
	for _, mode := range []Mode{Words, Chars} {
		rows := make([]int32, len(lines))
		countRowsOf(lines, widths, ansi.GraphemeWidth, 13, mode, rows)
		for name, b := range stores {
			x := b.Index(ansi.GraphemeWidth, mode, 13)
			for i, r := range rows {
				if x.RowsOf(i) != int(r) {
					t.Fatalf("%s: mode %d line %d: %d rows in parallel, %d on one", name, mode, i, x.RowsOf(i), r)
				}
			}
		}
	}
}

// sameCells fails t when strings a and b do not draw the same cells.
func sameCells(t *testing.T, what, a, b string) {
	t.Helper()
	ac, bc := canvas.Parse(a, ansi.GraphemeWidth), canvas.Parse(b, ansi.GraphemeWidth)
	if ac.Width() != bc.Width() {
		t.Fatalf("%s: %d cells, want %d", what, ac.Width(), bc.Width())
	}
	for x := range ac.Width() {
		g, w := ac.CellAt(x, 0), bc.CellAt(x, 0)
		if g.Content != w.Content || !g.Style.Equal(&w.Style) || g.Link != w.Link {
			t.Fatalf("%s: cell %d is %+v, want %+v", what, x, g, w)
		}
	}
}

// TestLongLines checks rows that are cut out of a long line from its
// checkpoints, and the wrapped rows that are kept for it. Both must match
// the line scanned from its start.
func TestLongLines(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(7, 8))
	parts := []string{"word ", "a ", "\x1b[31m", "\x1b[1;4m", "\x1b[m", "\t", "日本 ", "\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\ ", "longerword "}
	var sb strings.Builder
	for sb.Len() < 6*LongLineBytes {
		sb.WriteString(parts[rng.IntN(len(parts))])
	}
	// The long line starts in the style the line before it left open.
	b := newStore("\x1b[32mopen\n" + sb.String() + "\nafter")
	s, start := b.Line(1), b.penOf(1)
	m := b.Measure(ansi.GraphemeWidth)
	width, flags := m.Width(1), b.flags(1, ansi.GraphemeWidth)
	// Checkpoints are made only as far along the line as they are needed.
	l := b.longLine(1, ansi.GraphemeWidth)
	b.cutFrom(1, ansi.GraphemeWidth, 3000)
	if len(l.cps) > 4 || l.done {
		t.Fatalf("%d checkpoints to reach cell 3000", len(l.cps))
	}
	b.cutFrom(1, ansi.GraphemeWidth, width)
	if len(l.cps) < width/CheckpointEvery {
		t.Fatalf("%d checkpoints for %d cells", len(l.cps), width)
	}
	for range 200 {
		a := rng.IntN(width)
		e := a + 1 + rng.IntN(150)
		got := cutRow(s, b.cutFrom(1, ansi.GraphemeWidth, a), flags, ansi.GraphemeWidth, a, e, nil)
		want := cutRow(s, checkpoint{pen: start}, 0, ansi.GraphemeWidth, a, e, nil)
		sameCells(t, fmt.Sprintf("cells %d to %d", a, e), got, want)
	}
	var scratch []int
	for _, w := range []int{40, 77, 40} {
		got := b.RowStarts(1, ansi.GraphemeWidth, w, Words, &scratch)
		_, want := wrapLine(s, ansi.GraphemeWidth, w, Words, nil)
		if !slices.Equal(got, want) {
			t.Fatalf("rows at %d kept as %d starts, want %d", w, len(got), len(want))
		}
		// Wrapping a short line afterward does not change what is kept for
		// the long one.
		b.RowStarts(2, ansi.GraphemeWidth, w, Words, &scratch)
		if !slices.Equal(got, want) {
			t.Fatal("working out a short line changed the long line's rows")
		}
	}
	b.Clear()
	if b.long != [4]*longLine{} {
		t.Fatal("Clear kept long lines")
	}
}

// TestCutRowToLineEnd checks a row that is cut to the end of a line, as a
// selection does to read the cells of a row. The size that is guessed for
// the row must not overflow.
func TestCutRowToLineEnd(t *testing.T) {
	t.Parallel()

	s := "日本語日本語日本語"
	if got := cutRow(s, checkpoint{}, measureLine(s, ansi.GraphemeWidth), ansi.GraphemeWidth, 8, math.MaxInt, nil); ansi.Strip(got) != "本語日本語" {
		t.Fatalf("got %q", got)
	}
}

// TestSGRsKeepsColorKinds checks the escape sequences kept for styles. A
// color of the terminal's palette and the RGB it stands for must give
// different sequences, whichever is looked up first.
func TestSGRsKeepsColorKinds(t *testing.T) {
	t.Parallel()

	palette := uv.Style{Fg: ansi.Red}
	r, g, b, _ := ansi.Red.RGBA()
	rgb := uv.Style{Fg: color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 0xff}}
	for _, order := range [][2]*uv.Style{{&palette, &rgb}, {&rgb, &palette}} {
		var c SGRs
		if a, b := c.Of(order[0]), c.Of(order[1]); a == b {
			t.Fatalf("both drawn with %q", a)
		}
	}
}

// TestSGRsIncomparableColors checks that styles with colors that cannot be
// compared are drawn. Looking them up must not panic.
func TestSGRsIncomparableColors(t *testing.T) {
	t.Parallel()

	var c SGRs
	s := uv.Style{Fg: wrappedColor{sliceColor{0xff}}}
	o := uv.Style{Fg: wrappedColor{sliceColor{0xff}}}
	if c.Of(&s) == "" || c.Of(&o) == "" {
		t.Fatal("no escape sequence for a color that cannot be compared")
	}
}

// wrappedColor is a color that can be compared, unless it holds one that
// cannot, such as a [sliceColor].
type wrappedColor struct{ color.Color }

// sliceColor is a valid [color.Color] that cannot be compared with ==.
type sliceColor []uint8

func (c sliceColor) RGBA() (r, g, b, a uint32) {
	v := uint32(c[0]) * 0x101
	return v, v, v, 0xffff
}

func TestClampLongLine(t *testing.T) {
	t.Parallel()

	// Clamping starts from a checkpoint in a long line that is not plain. It
	// must give the same result as scanning the line from its start. The
	// line has characters of many bytes, wide ones, combining marks, tabs,
	// and styles.
	line := strings.Repeat("café \x1b[31m日本\x1b[m é\tok ", 4_000)
	var s Store
	s.AppendLines("short", line)
	// bounds is where the glyphs of the line's text start. It is computed
	// once, rather than by scanning the line from its start for each place.
	bounds := refBounds(refText(line))
	n := bounds[len(bounds)-1]
	if got := textLen(line, textMethod); got != n {
		t.Fatalf("the text is %d bytes, want %d", got, n)
	}
	// Check bounds at a few places, by scanning the line from its start.
	for _, col := range []int{1, 7, n / 2, n - 3, n + 2} {
		if _, got := textCol(line, textMethod, col); got != clampedCol(bounds, col) {
			t.Fatalf("byte %d is in the glyph at %d, scanned to %d", col, clampedCol(bounds, col), got)
		}
	}
	for col := 0; col <= n+3; col += 97 {
		want := clampedCol(bounds, col)
		if got := s.Clamp(Pos{Line: 1, Col: col}); got != (Pos{Line: 1, Col: want}) {
			t.Fatalf("byte %d clamps to %d, want %d", col, got.Col, want)
		}
	}
	// Clamp from the end backward, now that all of the checkpoints exist.
	for col := n; col >= 0; col -= 1_013 {
		want := clampedCol(bounds, col)
		if got := s.Clamp(Pos{Line: 1, Col: col}); got.Col != want {
			t.Fatalf("byte %d clamps to %d, want %d", col, got.Col, want)
		}
	}

	// Clamp more long lines than the store keeps checkpoints for, in turn,
	// twice over. Each line has its glyphs at different places. Each one is
	// dropped and computed again, and must never be clamped from another's
	// checkpoints.
	var many Store
	lines := make([]string, len(many.long)+1)
	for k := range lines {
		lines[k] = strings.Repeat(strings.Repeat("x", k+1)+"café \x1b[31m日本\x1b[m ok ", LongLineBytes/16)
	}
	many.AppendLines(lines...)
	at := make([][]int, len(lines))
	for k, line := range lines {
		at[k] = refBounds(refText(line))
	}
	// Every line has a different length, which tells what is kept for it.
	keeps := func(k int) bool {
		for _, l := range many.long {
			if l != nil && l.size == len(lines[k]) {
				return true
			}
		}
		return false
	}
	for round := range 2 {
		for k := range lines {
			end := at[k][len(at[k])-1]
			for _, col := range []int{end / 3, end/2 + 1, end - 2} {
				if got, want := many.Clamp(Pos{Line: k, Col: col}).Col, clampedCol(at[k], col); got != want {
					t.Fatalf("round %d: line %d: byte %d clamps to %d, want %d", round, k, col, got, want)
				}
			}
			if !keeps(k) {
				t.Fatalf("round %d: nothing is kept of line %d, just clamped", round, k)
			}
			// There is one line more than the store keeps. Once every slot
			// is used, the next line is therefore the one used longest ago,
			// and has been dropped.
			if next := (k + 1) % len(lines); (round > 0 || next == 0) && keeps(next) {
				t.Fatalf("round %d: line %d is still kept, %d lines since", round, next, len(many.long))
			}
		}
	}
}

// clampedCol returns the last of bounds, sorted, at or before col.
func clampedCol(bounds []int, col int) int {
	i, found := slices.BinarySearch(bounds, col)
	if !found {
		i--
	}
	return bounds[i]
}

func TestWrap(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		s    string
		w    int
		want string
	}{
		{"two is a longer line", 14, "two is a\nlonger line"},
		{"abcdefghij", 4, "abcd\nefgh\nij"},
		// The spaces a row breaks at are dropped.
		{"abcd     efgh", 4, "abcd\nefgh"},
		{"  indented words", 10, "  indented\nwords"},
		{"first line\nsecond one", 6, "first\nline\nsecond\none"},
		// Spaces that end a line are dropped when they are past the width,
		// and kept when they fit.
		{"abc      \nd", 4, "abc\nd"},
		{"ab  \nd", 4, "ab  \nd"},
		// A tab counts as one space, because the canvas draws no spaces for
		// a tab.
		{"a\tbc de", 6, "a\tbc\nde"},
		{"a\tbcde fg", 6, "a\tbcde\nfg"},
		{"a\tb cc", 3, "a\tb\ncc"},
		{"abc\tdef", 3, "abc\ndef"},
		// Sequences stay where they were.
		{"\x1b[1mbold\x1b[m words", 5, "\x1b[1mbold\x1b[m\nwords"},
		{"bold \x1b[1mwords\x1b[m", 5, "bold\n\x1b[1mwords\x1b[m"},
		{"日本語 日本", 5, "日本\n語\n日本"},
		{"ab\u2003cde", 4, "ab\ncde"},
		{"日本\u3000語", 5, "日本\n語"},
		{"ab\u00a0cde", 4, "ab\u00a0c\nde"},
		{"a\u2003\u0301b", 2, "a\u2003\u0301\nb"},
		// A row breaks after a hyphen, also within a run of hyphens, and
		// never past the width.
		{"hello-world", 8, "hello-\nworld"},
		{"--flag-name value", 6, "--\nflag-\nname\nvalue"},
		{"a line of --- between", 12, "a line of --\n- between"},
		{"a line of --- between", 11, "a line of -\n-- between"},
		{"a-\x1b[1mbcdef", 4, "a-\n\x1b[1mbcde\nf"},
		{"a líne of --- between", 12, "a líne of --\n- between"},
		{"x -- y", 3, "x -\n- y"},
		{"x -- y", 0, "x -- y"},
	} {
		if got := Wrap(tc.s, ansi.GraphemeWidth, tc.w); got != tc.want {
			t.Errorf("Wrap(%q, %d): got %q, want %q", tc.s, tc.w, got, tc.want)
		}
	}

	// Text with no line longer than the width in bytes is not copied.
	s := "short\nlines"
	if got := Wrap(s, ansi.GraphemeWidth, 5); unsafe.StringData(got) != unsafe.StringData(s) {
		t.Error("text that fits was copied")
	}
}

// TestWrapKeepsGlyphs checks that wrapping text, plain or styled, drops only
// spaces and leaves no row wider than the width. The text has runs of
// hyphens of every length.
func TestWrapKeepsGlyphs(t *testing.T) {
	t.Parallel()

	var texts []string
	for _, dashes := range []string{"-", "--", "---"} {
		for _, s := range []string{
			"a line of %s between",
			"edit them in one editor, with a line of %s between each, since a line can't tell them apart",
			"x %s y",
			"%s",
			"well%sknown and %sflag-name",
		} {
			s = strings.ReplaceAll(s, "%s", dashes)
			texts = append(texts, s, strings.Replace(s, "i", "í", 1), "\x1b[1m"+strings.ReplaceAll(s, " ", " \x1b[m")+"\x1b[m")
		}
	}
	for _, s := range texts {
		want := strings.Join(strings.Fields(ansi.Strip(s)), "")
		for w := 1; w <= len(s); w++ {
			got := Wrap(s, ansi.GraphemeWidth, w)
			if kept := strings.Join(strings.Fields(ansi.Strip(got)), ""); kept != want {
				t.Fatalf("Wrap(%q, %d) = %q: kept %q, want %q", s, w, got, kept, want)
			}
			for row := range strings.SplitSeq(got, "\n") {
				if ansi.StringWidth(row) > w {
					t.Fatalf("Wrap(%q, %d) = %q: row %q wider than %d", s, w, got, row, w)
				}
			}
		}
	}
}
