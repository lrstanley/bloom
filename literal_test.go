// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"bloomfx.dev/bloom/canvas"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// literalBuffer returns a literal buffer holding s.
func literalBuffer(s string) *Buffer {
	b := &Buffer{}
	b.SetLiteral(true)
	b.SetContent(s)
	return b
}

func TestLiteralBuffer(t *testing.T) {
	t.Parallel()

	const file = "\x1b[31mred\r\ncaf\xe9\tx\r\n\x1b]0;title\x07"
	b := literalBuffer(file)
	if got := b.String(); got != file {
		t.Fatalf("String: got %q, want %q", got, file)
	}
	if got := b.Text(0); got != "\x1b[31mred\r" || got != b.Line(0) {
		t.Fatalf("Text: got %q", got)
	}
	want := "^[[31mred^M\ncaf<e9> x^M\n^[]0;title^G"
	if got := plainRows(Render(20, 3, Viewport(b))); got != want {
		t.Fatalf("drawn as %q, want %q", got, want)
	}

	// A code is one character to a caret.
	p := Pos{}
	for _, col := range []int{1, 2, 3} {
		if p = b.Next(p); p != (Pos{Col: col}) {
			t.Fatalf("Next: got %v, want 0:%d", p, col)
		}
	}
	if p = b.Prev(b.Clamp(Pos{Line: 0, Col: 99})); p != (Pos{Col: 8}) {
		t.Fatalf("Prev from the end: got %v, want the carriage return", p)
	}
	if m, ok := b.Find(regexp.MustCompile("\x1b\\]"), 0, 0); !ok || m != (Match{Line: 2, Start: 0, End: 2}) {
		t.Fatalf("Find: got %v, %v", m, ok)
	}

	// Edits keep carriage returns, and don't add styles.
	s := b.Snapshot()
	b.Replace(Pos{0, 0}, Pos{0, 5}, "x\r\ny")
	want = "x\r\nyred" + file[len("\x1b[31mred"):]
	if got := b.String(); got != want {
		t.Fatalf("Replace: got %q, want %q", got, want)
	}
	b.Restore(s)
	if b.String() != file || s.Text(1) != "caf\xe9\tx\r" {
		t.Fatal("the snapshot was not restored")
	}

	b.Clear()
	fmt.Fprint(b, "50%\r")
	fmt.Fprint(b, "100%\r\nend")
	want = "50%\r100%\r\nend"
	if got := b.String(); got != want {
		t.Fatalf("Write: got %q, want %q", got, want)
	}

	b.SetLiteral(false)
	if got := b.Text(1); b.Literal() || got != "end" {
		t.Fatalf("made to hold styles again: got %q", got)
	}
}

// plainRows returns the rows of a frame without styles, and without the spaces
// at their ends.
func plainRows(frame string) string {
	rows := strings.Split(ansi.Strip(frame), "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return strings.Join(rows, "\n")
}

func TestViewportUnprintable(t *testing.T) {
	t.Parallel()

	b := literalBuffer("a\x1bb")
	if got := Render(6, 1, Viewport(b)); !strings.Contains(got, "a\x1b[2m^[\x1b[mb") {
		t.Fatalf("the code is not faint: %q", got)
	}
	bold := lipgloss.NewStyle().Bold(true)
	if got := Render(6, 1, Viewport(b).Unprintable(bold)); !strings.Contains(got, "a\x1b[1m^[\x1b[mb") {
		t.Fatalf("the code is not bold: %q", got)
	}
	if got := Render(6, 1, Viewport(b).Unprintable(lipgloss.Style{})); !strings.Contains(got, "a^[b") {
		t.Fatalf("the code is styled: %q", got)
	}
}

func TestViewportMarkText(t *testing.T) {
	t.Parallel()

	b := NewBuffer("\tif x {\n  \x1b[31mred\x1b[m")
	n := Viewport(b).Marks(func(_ int, text string) []Mark {
		if text[0] == '\t' {
			return []Mark{{Start: 0, End: 1, Text: "→"}}
		}
		return []Mark{{Start: 0, End: 2, Text: "··"}}
	})
	if got, want := plainRows(Render(12, 2, n)), "→   if x {\n··red"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestViewportLineEnd(t *testing.T) {
	t.Parallel()

	b := NewBuffer("one\n\ntwo words here\nlast")
	var widths []string
	end := func(line, width int) string {
		widths = append(widths, fmt.Sprintf("%d:%d", line, width))
		return []string{"¶", "\x1b[31m¶\x1b[m empty", "¶", "this is cut off"}[line]
	}
	for _, tc := range []struct {
		name string
		n    ViewportNode
		h    int
		want string
		at   string
	}{
		{"unwrapped", Viewport(b), 4, "one¶\n¶ empty\ntwo words\nlastthis i", "0:7 1:10 3:6"},
		{"wrapped", Viewport(b).Wrap(WrapWords), 5, "one¶\n¶ empty\ntwo words\nhere¶\nlastthis i", "0:7 1:10 2:6 3:6"},
		{"scrolled sideways", Viewport(b).At(ViewportPos{X: 2}), 4, "e¶\nempty\no words he\nstthis is", "0:9 1:12 3:8"},
		{"scrolled down", Viewport(b).At(ViewportPos{Line: 1}).Wrap(WrapWords), 2, "¶ empty\ntwo words", "1:10"},
	} {
		widths = nil
		if got := plainRows(Render(10, tc.h, tc.n.LineEnd(end))); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
		if got := strings.Join(widths, " "); got != tc.at {
			t.Errorf("%s: called with %s, want %s", tc.name, got, tc.at)
		}
	}

	// The line's style is under the text, also after a reset in it.
	blue := lipgloss.NewStyle().Background(lipgloss.Color("4"))
	got := Render(10, 1, Viewport(NewBuffer("x")).LineStyle(func(int) lipgloss.Style { return blue }).
		LineEnd(func(int, int) string { return "\x1b[31ma\x1b[mb" }))
	c := canvas.Parse(got, ansi.GraphemeWidth)
	for x := range 10 {
		if bg := c.CellAt(x, 0).Style.Bg; bg != ansi.Blue {
			t.Errorf("cell %d of %q has the background %v", x, got, bg)
		}
	}
}

func TestBufferChanges(t *testing.T) {
	t.Parallel()

	b := NewBuffer("one\ntwo\nthree\nfour")
	rev := b.Rev()
	if cs, ok := b.Changes(rev); !ok || cs != nil {
		t.Fatalf("no changes: got %v, %v", cs, ok)
	}
	b.Replace(Pos{1, 1}, Pos{2, 2}, "x\ny\nzz")
	b.Edit(Edit{From: Pos{0, 0}, To: Pos{0, 1}}, Edit{From: Pos{4, 1}, To: Pos{4, 2}, Text: "\n"})
	cs, ok := b.Changes(rev)
	if !ok || len(cs) != 2 {
		t.Fatalf("got %d changes, %v", len(cs), ok)
	}
	for i, want := range [][3]Pos{{{1, 1}, {2, 2}, {3, 2}}, {{0, 0}, {4, 2}, {5, 0}}} {
		if from, to, end := cs[i].Span(); [3]Pos{from, to, end} != want {
			t.Errorf("change %d: got %v-%v to %v, want %v", i, from, to, end, want)
		}
	}
	b.SetContent("new")
	if _, ok = b.Changes(rev); ok {
		t.Error("changes followed through SetContent")
	}
}

func TestBufferColumn(t *testing.T) {
	t.Parallel()
	b := literalBuffer("a\t漢\x1b\u200bz")
	for _, tc := range []struct{ byte, column int }{{0, 0}, {1, 1}, {2, 4}, {5, 6}, {6, 8}, {9, 14}, {10, 15}} {
		if got := b.Column(Pos{Col: tc.byte}); got != tc.column {
			t.Errorf("byte %d is at column %d, want %d", tc.byte, got, tc.column)
		}
		if got := b.AtColumn(0, tc.column); got != (Pos{Col: tc.byte}) {
			t.Errorf("column %d is at %v, want byte %d", tc.column, got, tc.byte)
		}
	}
	if got := b.AtColumn(0, 9); got != (Pos{Col: 6}) {
		t.Errorf("the middle of a code is at %v", got)
	}
	b = &Buffer{}
	if b.Column(Pos{}) != 0 || b.AtColumn(3, 9) != (Pos{}) {
		t.Error("an empty buffer has columns")
	}
}
