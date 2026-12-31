// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"context"
	"slices"
	"testing"

	"bloomfx.dev/bloom"
)

// shown returns the labels in the menu, in order, with the selected one marked.
func (p *page) shown() (out []string) {
	c := &p.e.complete
	for k, i := range c.shown {
		s := c.items[i].Label
		if k == c.at {
			s = ">" + s
		}
		out = append(out, s)
	}
	return out
}

func items(cs ...Completion) Assist {
	return Assist{Triggers: ".", Complete: func(context.Context, Doc, string) ([]Completion, error) { return cs, nil }}
}

// TestCompletionOrder checks that what starts with what's typed comes first, in the
// assistant's order, and then what only has its letters.
func TestCompletionOrder(t *testing.T) {
	t.Parallel()
	server := []Completion{
		{Label: "Sprint", Sort: "4"},
		{Label: "Println", Sort: "3"},
		{Label: "PrintErr", Sort: "1"},
		{Label: "Print", Sort: "2"},
		{Label: "private", Sort: "0"},
		{Label: "loadPrivate", Sort: "0"},
		{Label: "a_print", Sort: "0"},
		{Label: "expr", Sort: "0"},
		{Label: "Append", Sort: "0"},
	}
	for typed, want := range map[string][]string{
		"Pr":    {">PrintErr", "Print", "Println", "private", "a_print", "loadPrivate"},
		"pr":    {">private", "PrintErr", "Print", "Println", "a_print", "loadPrivate"},
		"prt":   {">PrintErr", "Print", "Println", "private", "a_print", "loadPrivate"},
		"Print": {">Print", "PrintErr", "Println", "a_print"}, // it's typed in full
		"p":     {">private", "PrintErr", "Print", "Println", "a_print", "loadPrivate"},
	} {
		p := newPage(t, 60, 16, "‸")
		p.e.Assist(items(server...))
		p.write(typed)
		got := p.shown()
		slices.Sort(got[len(got)-min(len(got), 2):]) // these are about as good
		sorted := slices.Clone(want)
		slices.Sort(sorted[len(sorted)-min(len(sorted), 2):])
		if !slices.Equal(got, sorted) {
			t.Errorf("%q: got %q, want %q", typed, got, sorted)
		}
	}
}

func TestCompletionPreselectAndFilter(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "x‸")
	p.e.Assist(items(
		Completion{Label: "alpha"}, Completion{Label: "beta", Preselect: true}, Completion{Label: "bravo"},
		Completion{Label: "• call()", Filter: "bcall"},
	))
	p.write(".")
	if got, want := p.shown(), []string{"alpha", ">beta", "bravo", "• call()"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	p.write("b")
	if got, want := p.shown(), []string{">beta", "bravo", "• call()"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	// What the user chose stays chosen when a new answer comes.
	p.press("down")
	p.e.offer(p.e.complete.items, p.e.Caret(), true, true)
	if got, want := p.shown(), []string{"beta", ">bravo", "• call()"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestCompletionSources checks that the first assistant comes first, and that words are
// only offered where nothing else fits.
func TestCompletionSources(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "print\nprimary\nzebra\n‸\n")
	p.e.Assist(Join(
		items(Completion{Label: "prune", Sort: "z"}, Completion{Label: "print", Insert: "print()", Sort: "y"}),
		items(Completion{Label: "prefix", Sort: "a"}),
		Assist{Complete: CompleteWords},
	))
	p.write("pr")
	if got, want := p.shown(), []string{">print", "prune", "prefix"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	p.press("backspace")
	p.press("backspace")
	if p.e.Completing() {
		t.Error("it's still open without a word")
	}
	p.write("ze")
	if got, want := p.shown(), []string{">zebra"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestEnterAfterAWholeWord checks that enter doesn't turn a name that's typed in full into
// a longer one, or need to be pressed twice.
func TestEnterAfterAWholeWord(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "‸")
	p.e.Assist(items(Completion{Label: "Println"}, Completion{Label: "Print"}))
	p.write("Print")
	if got, want := p.shown(), []string{">Print", "Println"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	p.press("enter")
	p.want("Print\n‸")
	p.write("Print")
	p.press("down", "enter")
	p.want("Print\nPrintln‸")
	p = newPage(t, 60, 12, "‸")
	p.e.Assist(items(Completion{Label: "Print"}))
	p.write("Print")
	if p.e.Completing() {
		t.Error("it offers what's there already")
	}
}

// TestAsksAgain checks that a server that only sends its best is asked again for more.
func TestAsksAgain(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "‸")
	var asked []string
	p.e.Assist(Assist{Complete: func(_ context.Context, d Doc, _ string) ([]Completion, error) {
		before, _ := d.Line()
		asked = append(asked, before)
		if before == "pr" {
			return []Completion{{Label: "print"}, {Label: "printed"}}, nil
		}
		return []Completion{{Label: "primary", Sort: "1"}, {Label: "print", Sort: "2"}}, nil
	}})
	p.write("pri")
	if want := []string{"p", "pr", "pri"}; !slices.Equal(asked, want) {
		t.Errorf("asked for %q, want %q", asked, want)
	}
	if got, want := p.shown(), []string{">primary", "print"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestReplacesTextAfterTheCaret(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 12, "a.‸old()")
	p.e.Assist(items(Completion{Label: "newer", From: bloom.Pos{Col: 2}, To: bloom.Pos{Col: 5}}))
	p.e.Select(caretAt(bloom.Pos{Col: 2}))
	p.press("ctrl+space")
	p.press("enter")
	p.want("a.newer‸()")
}

// TestCompletionAlso checks where the caret goes after a completion that changes the text
// elsewhere too.
func TestCompletionAlso(t *testing.T) {
	t.Parallel()
	add := func(line, col int, text string) bloom.Edit {
		p := bloom.Pos{Line: line, Col: col}
		return bloom.Edit{From: p, To: p, Text: text}
	}
	for _, tc := range []struct {
		text string
		also []bloom.Edit
		want string
	}{
		{"‸", []bloom.Edit{add(0, 0, "import os\n")}, "import os\npath(‸"},
		{"a\nb\n‸ c", []bloom.Edit{add(0, 0, "x\ny\n"), add(1, 0, "z\n"), add(2, 1, "!")}, "x\ny\na\nz\nb\npath(‸ !c"},
	} {
		p := newPage(t, 60, 12, tc.text)
		before := p.e.Text()
		p.e.Assist(items(Completion{Label: "path", Also: tc.also}))
		p.press("ctrl+space", "enter")
		p.write("(")
		p.want(tc.want)
		p.press("ctrl+z", "ctrl+z")
		if got := p.e.Text(); got != before {
			t.Errorf("after undoing it: %q, want %q", got, before)
		}
	}
}
