// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
)

const nested = "func a() {\n\tif b {\n\t\tc()\n\n\t\td()\n\t}\n\n\te()\n}\n\nfunc f() {\n\tg()\n}"

func foldPage(text string) *page {
	p := newPage(terminals()["nocolor"], 34, 14, text)
	p.v.HideScrollbar(true).Folding(true)
	p.draw()
	return p
}

func TestFolds(t *testing.T) {
	t.Parallel()
	p := foldPage(nested)
	want := func(name string, rows ...string) {
		t.Helper()
		got := p.rows()
		for len(got) > 0 && got[len(got)-1] == "" {
			got = got[:len(got)-1]
		}
		if !slices.Equal(got, rows) {
			t.Errorf("%s: got\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(rows, "\n"))
		}
	}
	p.v.Fold(3) // the blank line in the block of the if
	want("a block",
		" 1 ▾ func a() {",
		" 2 ▸     if b { ⋯ 3 lines",
		" 6       }",
		" 7",
		" 8       e()",
		" 9   }",
		"10",
		"11 ▾ func f() {",
		"12       g()",
		"13   }",
	)
	p.v.Fold(1)
	want("the one around it",
		" 1 ▸ func a() { ⋯ 7 lines",
		" 9   }",
		"10",
		"11 ▾ func f() {",
		"12       g()",
		"13   }",
	)
	if f, ok := p.v.FoldedAt(3); !ok || f != (bloom.Fold{From: 0, To: 7}) {
		t.Errorf("line 3 is in %v, %v", f, ok)
	}
	p.click(3, 0, 0)
	if f, ok := p.v.FoldedAt(3); !ok || f.From != 1 { // the one inside stays
		t.Errorf("after a click, line 3 is in %v, %v", f, ok)
	}
	p.click(3, 0, 0)
	p.press("-")
	want("all",
		" 1 ▸ func a() { ⋯ 7 lines",
		" 9   }",
		"10",
		"11 ▸ func f() { ⋯ 1 line",
		"13   }",
	)
	p.v.Search(mustMatch("d")).Next(bloom.Pos{}, p.ui.Frame())
	if _, ok := p.v.FoldedAt(4); ok {
		t.Error("going to a match left its fold closed")
	}
	p.press("+")
	if _, ok := p.v.FoldedAt(11); ok || len(p.rows()) != 13 {
		t.Error("unfolding all left a fold closed")
	}
	p.v.FoldAll().Folding(false)
	want("switched off", foldless(p)...)
	p.v.SetText("a\n b").Folding(true).FoldAll().SetText("a\n b")
	if _, ok := p.v.FoldedAt(0); ok {
		t.Error("a new text has the folds of the old")
	}
}

// foldless returns what's drawn, if nothing is folded.
func foldless(p *page) []string {
	rows := p.rows()
	if !strings.Contains(rows[4], "d()") || strings.Contains(strings.Join(rows, ""), "▾") {
		return nil
	}
	return slices.DeleteFunc(rows, func(s string) bool { return s == "" })
}

func TestFoldsFollowEdits(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		edit bloom.Edit
		want []bloom.Fold
	}{
		"before":          {bloom.Edit{Text: "x\ny\n"}, []bloom.Fold{{From: 3, To: 6}}},
		"typed in it":     {bloom.Edit{From: bloom.Pos{Line: 1, Col: 2}, To: bloom.Pos{Line: 1, Col: 2}, Text: "x"}, []bloom.Fold{{From: 1, To: 4}}},
		"a line in it":    {bloom.Edit{From: bloom.Pos{Line: 1, Col: 7}, To: bloom.Pos{Line: 1, Col: 7}, Text: "\n"}, []bloom.Fold{{From: 1, To: 5}}},
		"split before it": {bloom.Edit{From: bloom.Pos{Line: 1}, To: bloom.Pos{Line: 1}, Text: "\n"}, []bloom.Fold{{From: 2, To: 5}}},
		"some of it gone": {bloom.Edit{From: bloom.Pos{Line: 3}, To: bloom.Pos{Line: 5}}, []bloom.Fold{{From: 1, To: 3}}},
		"joined":          {bloom.Edit{From: bloom.Pos{Line: 0, Col: 10}, To: bloom.Pos{Line: 1, Col: 1}}, []bloom.Fold{{From: 0, To: 3}}},
		"first line gone": {bloom.Edit{From: bloom.Pos{Line: 1}, To: bloom.Pos{Line: 2}}, nil},
		"gone":            {bloom.Edit{From: bloom.Pos{Line: 0}, To: bloom.Pos{Line: 6}}, nil},
		"all but a line":  {bloom.Edit{From: bloom.Pos{Line: 1, Col: 7}, To: bloom.Pos{Line: 4, Col: 5}}, nil},
		"after":           {bloom.Edit{From: bloom.Pos{Line: 5}, To: bloom.Pos{Line: 9}}, []bloom.Fold{{From: 1, To: 4}}},
	} {
		v := New(nested).Folding(true)
		v.Fold(1)
		v.Buffer().Edit(tc.edit)
		v.FoldedAt(0)
		if !slices.Equal(v.folds, tc.want) {
			t.Errorf("%s: got %v, want %v", name, v.folds, tc.want)
		}
	}
}

func TestFoldBy(t *testing.T) {
	t.Parallel()
	p := foldPage("# a\ntext\n# b\ntext\nmore")
	p.v.FoldBy(func(line int) (int, bool) { return map[int]int{0: 1, 2: 40}[line], line%2 == 0 })
	p.v.FoldAll()
	if got := p.rows(); got[0] != " 1 ▸ # a ⋯ 1 line" || got[1] != " 3 ▸ # b ⋯ 2 lines" {
		t.Errorf("got %q", got)
	}
}

func TestFoldShowsProblems(t *testing.T) {
	t.Parallel()
	p := foldPage(nested)
	p.v.Diagnostics(
		Diagnostic{From: bloom.Pos{Line: 2, Col: 2}, To: bloom.Pos{Line: 2, Col: 3}, Tone: style.Warning, Message: "hm"},
		Diagnostic{From: bloom.Pos{Line: 4, Col: 2}, To: bloom.Pos{Line: 4, Col: 3}, Tone: style.Danger, Message: "bad"},
	)
	bad := strings.Fields(p.rows()[4])[0]
	p.v.Fold(1)
	if got := p.rows()[1]; !strings.HasPrefix(got, bad) || strings.Contains(got, "bad") {
		t.Errorf("the fold is drawn as %q, without the sign %q", got, bad)
	}
}

// A minimap shows where the view is in a text with folds.
func TestMinimapWithFolds(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["nocolor"], 60, 10, strings.Repeat(nested+"\n\n", 40))
	p.v.Folding(true).Minimap(MinimapBeside).FoldAll()
	p.draw()
	first := p.v.Pos()
	p.click(55, 9, 0)
	p.draw()
	if p.v.Pos() == first {
		t.Error("a click at the end of the map didn't scroll")
	}
	vp, _ := p.v.Viewport(p.ui.Frame())
	if vp.TotalRows >= p.v.Buffer().Len() || vp.Row == 0 || vp.Row > vp.TotalRows {
		t.Errorf("it's at row %d of %d", vp.Row, vp.TotalRows)
	}
}

func BenchmarkFolded(b *testing.B) {
	v := New(strings.Repeat(nested+"\n", 15_000)).Highlighter(&words{}).Folding(true)
	v.FoldAll().ScrollTo(bloom.ViewportPos{Line: 100_000})
	r := bloom.New()
	for range 5 {
		r.Render(100, 50, v)
	}
	b.ReportAllocs()
	for b.Loop() {
		r.Render(100, 50, v)
	}
}
