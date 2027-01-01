// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	tea "charm.land/bubbletea/v2"
)

// A small document can't take seconds or gigabytes. What's checked is how much memory all
// of it takes, which is the same on a busy machine. The limit is far from what each takes now.
func TestHostileSizes(t *testing.T) { //nolint:paralleltest // Other tests take memory too.
	wide := func(delim string) string {
		return "|" + strings.Repeat("a|", 2000) + "\n|" + delim + strings.Repeat("-|", 1999) + "\n" + strings.Repeat("|\n", 2000)
	}
	for name, doc := range map[string]string{
		"a table with far more cells than text": wide("-|"),
		"one with a return in it":               wide("-\r|"),
		"many such tables":                      strings.Repeat("|a|b|c|d|e|f|g|h|\n|-|-|-|-|-|-|-|-|\n"+strings.Repeat("a\n", 500)+"\n", 200),
		"many small tables":                     strings.Repeat("a|b\n-|-\n1|2\n\n", 6000),
		"many titles of tables":                 strings.Repeat("a|b\n-|-\n\n", 6000),
		"long titles in cards":                  strings.Repeat("|"+strings.Repeat("word ", 1000), 9) + "\n" + strings.Repeat("|-", 9) + "\n" + strings.Repeat("|a\n", 400),
		"a long paragraph":                      strings.Repeat("some words\n", 30_000),
		"brackets":                              strings.Repeat("[", 60_000),
		"a long paragraph of HTML":              "<div>" + strings.Repeat("a<br>", 30_000),
		"headings that say the same":            strings.Repeat("# a\n", 10_000),
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		bloom.Render(80, 30, New(doc))
		runtime.ReadMemStats(&after)
		if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 1500 {
			t.Errorf("%s took %d MB", name, mb)
		}
	}
}

// A table whose rows leave cells out is still one.
func TestShortRows(t *testing.T) {
	t.Parallel()
	v := New("|a|b|c|d|e|f|\n|-|-|-|-|-|-|\n" + strings.Repeat("|\n", 200))
	if len(v.blocks) != 1 || v.blocks[0].Kind != Table {
		t.Errorf("it's %d blocks, the first of kind %d", len(v.blocks), v.blocks[0].Kind)
	}
	v = New("|a|b|\n|-|-|\n" + strings.Repeat("|1|2|\n", 9000))
	if v.blocks[0].Kind != Table {
		t.Error("a long table isn't one")
	}
}

// The keys of the contents don't add up frame by frame.
func TestContentsKeys(t *testing.T) {
	t.Parallel()
	v := New(sections(9, 4)).Sidebar(Left)
	s := show(t, v, 80, 12)
	s.key("t", "t") // which closes them, and then goes there
	count := func() (n int) {
		s.draw()
		for _, scope := range s.r.Bindings() {
			n += len(scope.Bindings)
		}
		return n
	}
	before := count()
	for range 50 {
		s.draw()
	}
	if after := count(); after != before {
		t.Errorf("there are %d keys, and were %d", after, before)
	}
}

// What a refreshed view draws is what a new one does, also where only what's around a text
// changed.
func TestRefreshLooks(t *testing.T) {
	t.Parallel()
	docs := []string{"- hello", "> hello", "hello", "> Note", "> [!NOTE]", "> [!NOTE]\n> hello", "1. hello", "> - hello"}
	for _, from := range docs {
		for _, to := range docs {
			v := New(from)
			bloom.Render(40, 6, v)
			if got, want := bloom.Render(40, 6, v.Refresh(to)), bloom.Render(40, 6, New(to)); got != want {
				t.Errorf("%q after %q is\n%q\nwant\n%q", to, from, got, want)
			}
		}
	}
}

// Text that's added while the view isn't drawn leaves it where the user scrolled to.
func TestFollowUnseen(t *testing.T) {
	t.Parallel()
	v := New(sections(9, 4)).Follow(true)
	s := show(t, v, 40, 10)
	v.Append("more\n\n").Append("and more\n\n")
	s.draw()
	if at, _ := v.Section(); at.ID != "section-0" {
		t.Errorf("it went from the top to %q", at.ID)
	}
	v.ScrollToEnd()
	s.draw()
	v.Append("even\n\n").Append("The end.")
	if got := s.draw(); !strings.Contains(got, "The end.") {
		t.Errorf("it didn't stay at the end:\n%s", got)
	}
}

// The contents stay in sight while they have the focus, and a pick in them doesn't close
// the sidebar for when there's room.
func TestSidebarResize(t *testing.T) {
	t.Parallel()
	v := New(sections(9, 4)).Sidebar(Left)
	s := show(t, v, 80, 12)
	open := func() bool { return strings.Contains(s.draw(), "Contents") }
	s.key("t", "t") // which closes it, and then goes there
	s.w = 40
	if !open() || !v.SidebarOpen() || !v.Contents().Focused() {
		t.Fatalf("the contents left with the focus:\n%s", s.draw())
	}
	s.key("down", "enter")
	if open() || !v.Focused() {
		t.Errorf("the pick didn't go to the text:\n%s", s.draw())
	}
	s.w = 80
	if !open() {
		t.Errorf("the sidebar didn't come back:\n%s", s.draw())
	}
	s.key("t", "t")
	v.SetText("no headings")
	s.draw()
	if !v.Focused() {
		t.Error("the focus stayed in contents that aren't there")
	}
}

// Keys that come before the document is laid out again don't fail.
func TestKeysBeforeLayout(t *testing.T) {
	t.Parallel()
	for _, k := range "][}{nNjkG" {
		v := New("[a](b) text")
		bloom.Render(40, 5, v)
		v.SetText("# a\n\n[a](b)\n\n```\nx\n```").ScrollToEnd()
		v.HandleKey(tea.KeyPressMsg{Code: k, Text: string(k)}, nil)
		bloom.Render(40, 5, v)
	}
}

// A table is as tall as it was taken for, whether its cells wrap or not, in each look.
func TestTableHeights(t *testing.T) {
	t.Parallel()
	cells := []string{"", "a", "two words", "`code`", "**bold** and `code` here", "![alt](u)", "日本語", "a<br>b", "a rather long cell with many words", "[link](u)", "ก*ำ*", "👨&#x200d;*👩*", "&#x200d;"}
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // The tables only have to differ.
	for range 150 {
		var doc strings.Builder
		cols := 1 + rnd.IntN(5)
		for r := range 1 + rnd.IntN(5) {
			for range cols {
				doc.WriteString("|" + cells[rnd.IntN(len(cells))])
			}
			doc.WriteString("|\n")
			if r == 0 {
				doc.WriteString(strings.Repeat("|-", cols) + "|\n")
			}
		}
		v := New(doc.String()).Look(Look(rnd.IntN(2)))
		if rnd.IntN(2) == 0 {
			st := StylesFor(style.Default().Scope, Plain)
			st.CodeMark, st.Table.Separator = "`", "│"
			v.Styles(st)
		}
		for w := 1; w < 90; w += 1 + rnd.IntN(12) {
			bloom.Render(w, 0, v)
			for i, b := range v.blocks {
				bw := v.widthOf(b, v.laid.w)
				if got, want := v.laid.tall[i]-b.gap, bloom.Measure(bw, 0, v.content(i, bw)).H; got != want {
					t.Fatalf("at %d cells it's %d lines, and was taken for %d:\n%s", w, want, got, doc.String())
				}
			}
		}
	}
}

// A match in code is found on the line that it's drawn on.
func TestMatchRow(t *testing.T) {
	t.Parallel()
	for _, before := range []string{"short", "", "\n\n"} {
		testMatchRow(t, before)
	}
}

func testMatchRow(t *testing.T, before string) {
	t.Helper()
	for _, lang := range []string{"", "go"} {
		v := New("```" + lang + "\n\n" + strings.Repeat("a\tlong line that wraps around at the end\n", 9) + before + "\nlong before the\tneedle is here\n```")
		for _, w := range []int{9, 20, 40, 90} {
			bloom.Render(w, 9, v)
			if err := v.Find(code.Query{Text: "needle"}); err != nil {
				t.Fatal(err)
			}
			m := v.search.found[0]
			bw := v.widthOf(v.blocks[0], v.laid.w)
			want := rowOf(v.probing(0, bw, []mark{{from: m.from, to: m.to}}), probeMatch)
			if got := v.rowOf(m); got != want {
				t.Errorf("%q at %d cells: it's on line %d, and was taken for %d", lang, w, want, got)
			}
		}
	}
}

// The program draws its blocks only while they're in sight, and their height can change.
func TestRenderInSight(t *testing.T) {
	t.Parallel()
	calls, tall := 0, 1
	v := New(strings.Repeat("```x\na\n```\n\ntext\n\n", 300)).Render(func(b Block) bloom.Child {
		if b.Kind != Code || tall == 0 {
			return nil
		}
		calls++
		return bloom.Text(strings.TrimSuffix(strings.Repeat("mine\n", tall), "\n"))
	})
	s := show(t, v, 40, 10)
	calls = 0
	s.draw()
	if calls > 20 {
		t.Errorf("it drew %d blocks for a frame", calls)
	}
	tall = 0
	if got := s.draw(); !strings.Contains(got, "a  ") || strings.Contains(got, "mine") {
		t.Errorf("the view doesn't draw what the program leaves to it:\n%s", got)
	}
	tall = 3
	s.draw()
	if got := s.draw(); !strings.Contains(got, "mine                                    \nmine                                    \nmine") {
		t.Errorf("they aren't taller:\n%s", got)
	}
}
