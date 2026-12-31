// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package linebuf

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom/canvas"
	"github.com/charmbracelet/x/ansi"
)

// literalStore returns a literal store holding the lines of s.
func literalStore(s string) *Store {
	b := &Store{}
	b.SetLiteral(true)
	if s != "" {
		b.AppendText(s)
	}
	return b
}

func TestLiteralDraws(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ in, want string }{
		{"plain", "plain"},
		{"a\tb", "a   b"},
		{"\x1b[31mred\x1b[m", "^[[31mred^[[m"},
		{"\x1b]0;title\x07", "^[]0;title^G"},
		{"dos\r", "dos^M"},
		{"\x00\x7f", "^@^?"},
		{"\u009b31m", "<9b>31m"},
		{"caf\xe9", "caf<e9>"},
		{"\xe2\x82", "<e2><82>"},
		{"a\u202eb", "a<202e>b"},
		{"a\u200bb", "a<200b>b"},
		{"\ufeffbom", "<feff>bom"},
		{"a\u2028b", "a<2028>b"},
		{"soft\u00adhyphen", "soft<ad>hyphen"},
		{"\u3164 = 1", "<3164> = 1"},
		// Tags spell out ASCII that can't be seen.
		{"x\U000e0068\U000e0069", "x<0e0068><0e0069>"},
		// So can runs of variation selectors, after the first.
		{"☺\ufe0f\ufe01\ufe02", "☺\ufe0f<fe01><fe02>"},
		{"☺\U000e0100\U000e0101", "☺\U000e0100<0e0101>"},
		{"a\ufe0fb\ufe01", "a<fe0f>b<fe01>"},
		{"1\ufe0f\u20e3 ©\ufe0f", "1\ufe0f\u20e3 ©\ufe0f"},
		// Joiners are kept where they join emoji.
		{"👨\u200d👩\u200d👧", "👨\u200d👩\u200d👧"},
		{"👨\u200d", "👨<200d>"},
		{"a\u200db", "a<200d>b"},
		{"🇯🇵 👍🏽", "🇯🇵 👍🏽"},
		{"\U0001f3f4\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f", "\U0001f3f4\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f"},
		// Accents are drawn on their letter, up to a number of them.
		{"e\u0301", "e\u0301"},
		{"\u0301", "<0301>"},
		{"e" + strings.Repeat("\u0301", maxMarks+1), "e" + strings.Repeat("\u0301", maxMarks) + "<0301>"},
		// Icons of a patched font are left as they are.
		{"\ue0b0", "\ue0b0"},
	} {
		b := literalStore(tc.in)
		if got := b.CutRow(0, ansi.GraphemeWidth, 0, math.MaxInt, nil); got != tc.want {
			t.Errorf("%q is drawn as %q, want %q", tc.in, got, tc.want)
		}
		if got := b.Text(0); got != tc.in {
			t.Errorf("the text of %q is %q", tc.in, got)
		}
		if got := b.CellText(0, ansi.GraphemeWidth, 0, math.MaxInt); got != tc.in {
			t.Errorf("the cells of %q hold the text %q", tc.in, got)
		}
	}
}

// literalParts are what the tests below make text from: what editors have to
// draw as a code, and what is drawn as itself.
var literalParts = []string{
	"word", "a", " ", "\t", "日本", "é", "e\u0301", "👍🏽", "🇯🇵", "👨\u200d👩", "\x1b[31m", "\x1b", "\x1b]8;;https://x.dev\x1b\\",
	"\r", "\x00", "\x7f", "\x07", "\xe9", "\xe2\x82", "\xff", "\u009b", "\u202e", "\u200b", "\u200d", "\ufe0f", "\ufe01",
	"\ufeff", "\u2028", "\u3164", "\U000e0068", "\U000e0101", "\u0301", "\ue0b0", "\x1b_Gx\x1b\\", "\x1bPq\x1b\\",
}

func randomLiteral(rng *rand.Rand, parts int) string {
	var s strings.Builder
	for range parts {
		s.WriteString(literalParts[rng.IntN(len(literalParts))])
	}
	return s.String()
}

// checkLiteral checks what a literal store makes of line, which it keeps in a
// line of its own.
func checkLiteral(t *testing.T, line string, method ansi.Method) {
	t.Helper()

	b := literalStore("first\n" + line + "\nlast")
	if got := b.Text(1); got != line {
		t.Fatalf("the text of %q is %q", line, got)
	}
	if got, want := b.String(), "first\n"+line+"\nlast"; got != want {
		t.Fatalf("the store holds %q, want %q", got, want)
	}

	// Nothing of the line reaches the terminal but characters to be seen.
	drawn := b.CutRow(1, method, 0, math.MaxInt, nil)
	if !utf8.ValidString(drawn) {
		t.Fatalf("%q is drawn as %q, which is not UTF-8", line, drawn)
	}
	for _, r := range drawn {
		if unicode.IsControl(r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			t.Fatalf("%q is drawn as %q, with %U in it", line, drawn, r)
		}
	}
	w, _ := lineWidth32(line, b.Method(method))
	if c := canvas.Parse(drawn, method); c.Width() != w {
		t.Fatalf("%q measures %d cells, and is drawn in %d as %q", line, w, c.Width(), drawn)
	}

	// Each character has cells of its own, and is where its cells say.
	for at := 0; at < len(line); {
		x := b.CellOf(1, method, at)
		if got := b.ByteAt(1, method, x); got != at {
			t.Fatalf("byte %d of %q is at cell %d, which is of byte %d", at, line, x, got)
		}
		next := b.Next(line, at)
		if p := b.Clamp(Pos{Line: 1, Col: next}); p.Col != next {
			t.Fatalf("the character after byte %d of %q is at %d, which is clamped to %d", at, line, next, p.Col)
		}
		if next > at+1 {
			if p := b.Clamp(Pos{Line: 1, Col: next - 1}); p.Col != at {
				t.Fatalf("byte %d of %q is clamped to %d, want %d", next-1, line, p.Col, at)
			}
		}
		if next < len(line) && b.CellOf(1, method, next) <= x {
			t.Fatalf("the character at byte %d of %q takes no cells", at, line)
		}
		at = next
	}

	// Its rows hold all of it, once.
	for _, mode := range []Mode{Words, Chars} {
		var scratch []int
		starts := b.RowStarts(1, method, 7, mode, &scratch)
		var rows strings.Builder
		for k, a := range starts {
			end := math.MaxInt
			if k+1 < len(starts) {
				end = starts[k+1]
			}
			rows.WriteString(b.CutRow(1, method, a, end, nil))
		}
		if rows.String() != drawn {
			t.Fatalf("the rows of %q are drawn as %q, want %q", line, rows.String(), drawn)
		}
	}
}

func TestLiteralLines(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(5, 6))
	for range 2000 {
		line := randomLiteral(rng, rng.IntN(12))
		checkLiteral(t, line, ansi.GraphemeWidth)
		checkLiteral(t, line, ansi.WcWidth)
	}
}

// TestLiteralLongLine checks a line that is long enough to be read from its
// checkpoints.
func TestLiteralLongLine(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(7, 8))
	line := randomLiteral(rng, LongLineBytes)
	b := literalStore(line)
	method := b.Method(ansi.GraphemeWidth)
	for range 200 {
		a := rng.IntN(len(line))
		want := cutRow(line, checkpoint{}, 0, method, a, a+30, nil)
		if got := b.CutRow(0, ansi.GraphemeWidth, a, a+30, nil); got != want {
			t.Fatalf("cells from %d are drawn as %q, want %q", a, got, want)
		}
		p := b.Clamp(Pos{Col: a})
		if x := b.CellOf(0, ansi.GraphemeWidth, p.Col); b.ByteAt(0, ansi.GraphemeWidth, x) != p.Col {
			t.Fatalf("byte %d is at cell %d, which is of byte %d", p.Col, x, b.ByteAt(0, ansi.GraphemeWidth, x))
		}
	}
}

// TestLiteralEdits checks edits of a literal store against the same edits of
// a string.
func TestLiteralEdits(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(9, 10))
	text := func(parts int) string {
		s := randomLiteral(rng, parts)
		if rng.IntN(3) == 0 {
			s += "\n" + randomLiteral(rng, 3)
		}
		return s
	}
	want := text(8)
	b := literalStore(want)
	var snaps []Snapshot
	var held []string
	for step := range 4000 {
		if len(want) > 4000 {
			want = text(8)
			b.Clear()
			b.AppendText(want)
		}
		pos := func() Pos {
			line := rng.IntN(b.Len())
			return b.Clamp(Pos{Line: line, Col: rng.IntN(len(b.Text(line)) + 1)})
		}
		p, q := pos(), pos()
		if q.Before(p) {
			p, q = q, p
		}
		if q.Line > p.Line+1 {
			q = p
		}
		ins := ""
		if rng.IntN(4) > 0 {
			ins = text(rng.IntN(4))
		}
		from, to := b.Offset(p), b.Offset(q)
		want = want[:from] + ins + want[to:]
		if strings.HasSuffix(ins, "\n") && to == len(want) {
			continue
		}
		b.Edit(TextEdit{From: p, To: q, Text: ins})
		if got := b.String(); got != want {
			t.Fatalf("step %d: replaced %v-%v with %q: got %q, want %q", step, p, q, ins, got, want)
		}
		if lines := strings.Split(want, "\n"); b.Len() != len(lines) || b.Text(b.Len()-1) != lines[len(lines)-1] {
			t.Fatalf("step %d: %d lines, want %d", step, b.Len(), len(lines))
		}
		if step%200 == 0 {
			snaps, held = append(snaps, b.Snapshot()), append(held, want)
		}
	}
	for i, s := range snaps {
		if s.String() != held[i] || s.Text(0) != strings.Split(held[i], "\n")[0] {
			t.Fatalf("snapshot %d changed", i)
		}
		var other Store
		other.Restore(s)
		if !other.Literal() || other.String() != held[i] {
			t.Fatalf("snapshot %d is restored as %q", i, other.String())
		}
	}
}

// TestLiteralMeasures checks that a store measures its lines again when it is
// made literal, and when a snapshot takes it back.
func TestLiteralMeasures(t *testing.T) {
	t.Parallel()

	b := newStore("\x1b[31mred\x1b[m\nplain")
	if w := b.Measure(ansi.GraphemeWidth).Widest; w != 5 {
		t.Fatalf("styled: widest is %d, want 5", w)
	}
	s := b.Snapshot()
	b.SetLiteral(true)
	if w := b.Measure(ansi.GraphemeWidth).Widest; w != len("^[[31mred^[[m") {
		t.Fatalf("literal: widest is %d, want %d", w, len("^[[31mred^[[m"))
	}
	if p := b.penOf(1); !p.zero() {
		t.Fatal("a literal line set a style for the next")
	}
	b.Restore(s)
	if b.Literal() || b.Measure(ansi.GraphemeWidth).Widest != 5 {
		t.Fatal("the snapshot was not restored as it was")
	}
}

func TestMarkTexts(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		line  string
		marks []Overlay
		a, b  int
		want  string
	}{
		{"\ta", []Overlay{{Start: 0, End: 1, Text: "→"}}, 0, 9, "→   a"},
		{"a  b", []Overlay{{Start: 1, End: 3, Text: "····"}}, 0, 9, "a··b"},
		{"a  b", []Overlay{{Start: 1, End: 3, Text: "日"}}, 0, 9, "a  b"},
		{"日本", []Overlay{{Start: 0, End: 6, Text: "abcd"}}, 0, 9, "abcd"},
		{"日本", []Overlay{{Start: 0, End: 6, Text: "a日d"}}, 0, 9, "a  d"},
		{"\ta", []Overlay{{Start: 0, End: 1, Text: "→..x"}}, 2, 9, ".xa"},
		{"a\x1bb", []Overlay{{Start: 1, End: 2, Text: "\x1b!\x07?"}}, 0, 9, "a!?b"},
		{"a\u202eb", []Overlay{{Start: 1, End: 4, SGR: "\x1b[4m"}}, 0, 9, "a\x1b[4m\x1b[2m<202e>\x1b[mb\x1b[m"},
	} {
		b := literalStore(tc.line)
		st := RowStyle{Marks: MarkCells(tc.line, b.Method(ansi.GraphemeWidth), tc.marks, nil), Special: "\x1b[2m"}
		if got := b.CutRow(0, ansi.GraphemeWidth, tc.a, tc.b, &st); got != tc.want {
			t.Errorf("%q with %+v is drawn as %q, want %q", tc.line, tc.marks, got, tc.want)
		}
	}
}

func FuzzLiteral(f *testing.F) {
	for _, s := range literalParts {
		f.Add(s)
	}
	f.Add(strings.Join(literalParts, ""))
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 1000 {
			t.Skip("the checks take time with the square of the length")
		}
		for line := range slices.Values(strings.Split(s, "\n")) {
			checkLiteral(t, line, ansi.GraphemeWidth)
			checkLiteral(t, line, ansi.WcWidth)
		}
	})
}

// TestLiteralChange checks that positions follow text with control characters.
func TestLiteralChange(t *testing.T) {
	t.Parallel()
	b := &Store{}
	b.SetLiteral(true)
	b.AppendText("abc")
	c, _ := b.Edit(TextEdit{From: Pos{Col: 1}, To: Pos{Col: 1}, Text: "\x1b[31m"})
	if c.End() != (Pos{Col: 6}) || c.Map(Pos{Col: 2}, false) != (Pos{Col: 7}) {
		t.Errorf("it ends at %v, and 0:2 is at %v", c.End(), c.Map(Pos{Col: 2}, false))
	}
}

// TestLiteralCheckpoints checks that a long line of only codes isn't drawn from its start.
func TestLiteralCheckpoints(t *testing.T) {
	t.Parallel()
	b := &Store{}
	b.SetLiteral(true)
	b.AppendText(strings.Repeat("\x00", 4*LongLineBytes))
	at := 6 * LongLineBytes
	if cp := b.cutFrom(0, ansi.GraphemeWidth, at); cp.x > at || cp.x < at-2*CheckpointEvery {
		t.Errorf("cell %d is reached from cell %d", at, cp.x)
	}
}
