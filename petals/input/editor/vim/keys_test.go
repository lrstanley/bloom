// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vim

import (
	"context"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/input/editor"
	tea "charm.land/bubbletea/v2"
)

func TestModes(t *testing.T) {
	t.Parallel()
	for keys, want := range map[string]editor.State{
		"":                    {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"2d":                  {Mode: "NORMAL", Pending: "2d", Cursor: tea.CursorUnderline},
		"i":                   {Mode: "INSERT", Cursor: tea.CursorBar},
		"R":                   {Mode: "REPLACE", Cursor: tea.CursorUnderline},
		"v":                   {Mode: "VISUAL", Cursor: tea.CursorBlock},
		"vV":                  {Mode: "V-LINE", Cursor: tea.CursorBlock},
		"<ctrl+v>":            {Mode: "V-BLOCK", Cursor: tea.CursorBlock},
		"vv":                  {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"i<esc>":              {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"2d<esc>":             {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"qa":                  {Mode: "NORMAL", Pending: "@a", Cursor: tea.CursorBlock},
		"qaq":                 {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"\"":                  {Mode: "NORMAL", Pending: "\"", Cursor: tea.CursorUnderline},
		"zq":                  {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"i<ctrl+r>x":          {Mode: "INSERT", Cursor: tea.CursorBar},
		"vjd":                 {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"vjc":                 {Mode: "INSERT", Cursor: tea.CursorBar},
		"<ctrl+v>jI":          {Mode: "INSERT", Cursor: tea.CursorBar},
		"/two<enter>":         {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"v/three<enter>":      {Mode: "VISUAL", Cursor: tea.CursorBlock},
		":set nu<enter>":      {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"v:<esc>":             {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"ix<left><left>y":     {Mode: "INSERT", Cursor: tea.CursorBar},
		"ix<ctrl+c>":          {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"i<ctrl+w><ctrl+u>":   {Mode: "INSERT", Cursor: tea.CursorBar},
		"dfx":                 {Mode: "NORMAL", Cursor: tea.CursorBlock},
		"100000000000000000j": {Mode: "NORMAL", Cursor: tea.CursorBlock},
	} {
		t.Run(keys, func(t *testing.T) {
			t.Parallel()
			p := newPage(t, "one\n‸two\nthree").press(keys)
			if got := p.k.State(); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestRegisters(t *testing.T) {
	t.Parallel()
	p := newPage(t, "‸one two\nthree").press(`"ayiwwyiw"Ayiwjdd`)
	for name, want := range map[rune]string{'a': "onetwo", '0': "two", '"': "three\n", 'b': ""} {
		if got := p.k.Register(name); got != want {
			t.Errorf("register %c has %q, want %q", name, got, want)
		}
	}
	p.press(`"_dd`)
	if got := p.k.Register('"'); got != "three\n" {
		t.Errorf("after deleting into nothing, it has %q", got)
	}
}

func TestClipboard(t *testing.T) {
	t.Parallel()
	copied := func(p *page) (out []string) {
		for _, m := range p.got {
			if s, ok := clip(m); ok {
				out = append(out, s)
			}
		}
		return out
	}
	p := newPage(t, "‸one two").press(`yiw"+yiwdiw`)
	if got := copied(p); !slices.Equal(got, []string{"one"}) {
		t.Errorf("it copied %q, want only what's for the register +", got)
	}
	p = newPage(t, "‸one two")
	p.k.Clipboard(true)
	p.press("yiwwdiw")
	if got := copied(p); !slices.Equal(got, []string{"one", "two"}) {
		t.Errorf("it copied %q, want everything", got)
	}
	p = newPage(t, "‸one two").press(`"+yiww"+P`)
	if got, want := p.content(), "one on‸etwo"; got != want {
		t.Errorf("pasting: got %q, want %q", got, want)
	}
}

// clip returns what a message copies. The type is Bubble Tea's own.
func clip(m tea.Msg) (string, bool) {
	want := tea.SetClipboard("x")()
	if typeName(m) != typeName(want) {
		return "", false
	}
	return stringOf(m), true
}

func TestCommandMsg(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]CommandMsg{
		"w":            {Name: "w"},
		"wq!":          {Name: "wq", Bang: true},
		"w  a file.go": {Name: "w", Args: "a file.go"},
		"e! b.go":      {Name: "e", Bang: true, Args: "b.go"},
	} {
		p := newPage(t, "‸one").press(":" + typed + "<enter>")
		want.ID = p.e.ID()
		if !slices.Contains(p.got, tea.Msg(want)) {
			t.Errorf(":%s sent %v, want %+v", typed, p.got, want)
		}
	}
	p := newPage(t, "‸one")
	var got CommandMsg
	p.k.OnCommand(func(m CommandMsg) tea.Cmd { got = m; return nil })
	p.press(":q<enter>")
	if got.Name != "q" {
		t.Errorf("OnCommand got %+v", got)
	}
}

func TestSet(t *testing.T) {
	t.Parallel()
	p := newPage(t, "‸one\ttwo\nthree\nfour").press("j:set rnu list<enter>")
	if got, want := strings.Split(p.screen(), "\n")[0], " 1 one→"; !strings.HasPrefix(got, want) {
		t.Errorf("the first line is %q, want it to start with %q", got, want)
	}
	p.press(":set ro<enter>dd")
	if p.e.Buffer().Len() != 3 {
		t.Error("a line of a read-only text was deleted")
	}
	p.press(":set noro nonu nolist<enter>dd")
	if p.e.Buffer().Len() != 2 {
		t.Error("the line wasn't deleted")
	}
	if got, _, _ := strings.Cut(p.screen(), "\n"); !strings.HasPrefix(got, "one ") {
		t.Errorf("the first line is %q, want no number", got)
	}
	p.press(":set what<enter>")
	if !strings.Contains(p.screen(), "no such option: what") {
		t.Errorf("it doesn't say what's wrong:\n%s", p.screen())
	}
}

func TestMacrosEnd(t *testing.T) {
	t.Parallel()
	// It runs itself, until it can't go on.
	p := newPage(t, "‸a\nb\nc").press("qaq").press("qaA!<esc>j@aq")
	p.press("gg100@a")
	if got := p.e.Text(); !strings.HasPrefix(got, "a!!") {
		t.Errorf("got %q", got)
	}
	n := 0
	for p.e.Undo() {
		n++
	}
	if got := p.e.Text(); got != "a\nb\nc" || n > 3 {
		t.Errorf("after undoing %d steps: %q", n, got)
	}
}

func TestLargeCounts(t *testing.T) {
	t.Parallel()
	p := newPage(t, "‸"+strings.Repeat("x", 4000)).press("yy99999p")
	if got := len(p.e.Text()); got < maxPut/2 || got > 2*maxPut {
		t.Errorf("the text has %d bytes", got)
	}
}

func TestJumps(t *testing.T) {
	t.Parallel()
	p := newPage(t, "‸a\nb\nc\nd").press("GggG")
	for _, step := range []struct {
		keys string
		line int
	}{{"<ctrl+o>", 0}, {"<ctrl+o>", 0}, {"<ctrl+i>", 3}, {"gg``", 3}} {
		p.press(step.keys)
		if p.e.Caret().Line != step.line {
			t.Errorf("after %s, it's on line %d, want %d", step.keys, p.e.Caret().Line, step.line)
		}
	}
}

func TestMouseSelects(t *testing.T) {
	t.Parallel()
	drag := func(xs ...int) *page {
		p := newPage(t, "‸one two three\nfour")
		p.take(tea.MouseClickMsg{X: xs[0], Y: 0, Button: tea.MouseLeft})
		p.draw()
		for _, x := range xs[1:] {
			p.take(tea.MouseMotionMsg{X: x, Y: 0, Button: tea.MouseLeft})
			p.draw()
		}
		p.take(tea.MouseReleaseMsg{X: xs[len(xs)-1], Y: 0, Button: tea.MouseLeft})
		p.draw()
		return p
	}
	// The line numbers are three columns wide.
	for want, p := range map[string]*page{
		"one ‸ three\nfour":    drag(7, 8, 10).press("d"),
		"one ‸ three\nfour ":   drag(10, 9, 7).press("d"),
		"one ‸o three\nfour":   drag(7, 8, 10).press("hd"),
		"one t‸wo three\nfour": drag(7, 8, 10).press("ho<esc>").press("l"),
	} {
		if got := p.content(); got != strings.TrimSuffix(want, " ") || p.k.Mode() != Normal {
			t.Errorf("got %q in the mode %v, want %q", got, p.k.Mode(), want)
		}
	}
	if got := drag(7, 8, 10).k.State().Mode; got != "VISUAL" {
		t.Errorf("it says the mode is %s", got)
	}
}

// A search again starts over, instead of adding to the last one.
func TestSearchAgain(t *testing.T) {
	t.Parallel()
	for _, again := range []string{"/", "zM/", "j/", "?"} {
		p := newPage(t, "‸one two\nthree one\nfour").press("/one<enter>" + again + "four")
		if got := p.e.View().Query().Text; got != "four" {
			t.Errorf("after %s it looks for %q", again, got)
		}
	}
}

// TestSignatures checks that what's said about a call is there while its arguments are
// typed, and goes with insert mode.
func TestSignatures(t *testing.T) {
	t.Parallel()
	p := newPage(t, "\n\n\n\nf‸")
	p.e.Assist(editor.Assist{
		SignatureTriggers: "(",
		Signatures: func(context.Context, editor.Doc, string) (editor.Signatures, error) {
			return editor.Signatures{All: []editor.Signature{{Label: "f(what int)"}}}, nil
		},
	})
	p.press("a(")
	if !strings.Contains(p.screen(), "f(what int)") {
		t.Errorf("it isn't said how f is called:\n%s", p.screen())
	}
	p.press("<esc>")
	if s := p.screen(); strings.Contains(s, "f(what int)") || strings.Contains(s, "INSERT") {
		t.Errorf("it's still in insert mode, or says how f is called:\n%s", s)
	}
	p.press("i<ctrl+k>")
	if !strings.Contains(p.screen(), "f(what int)") {
		t.Errorf("the key doesn't say how f is called:\n%s", p.screen())
	}
}

// TestRepeatsACompletion checks that what a completion adds elsewhere isn't repeated.
func TestRepeatsACompletion(t *testing.T) {
	t.Parallel()
	p := newPage(t, "package a\n‸\nb")
	p.e.Assist(editor.Assist{Complete: func(context.Context, editor.Doc, string) ([]editor.Completion, error) {
		return []editor.Completion{{Label: "Println", Also: []bloom.Edit{{Text: "import f\n"}}}}, nil
	}})
	p.press("iPr<tab><esc>j.")
	if got, want := p.content(), "import f\npackage a\nPrintln\nPrintl‸nb"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestRepeatsTheRestOfAWord checks that only what a completion added to a word is repeated.
func TestRepeatsTheRestOfAWord(t *testing.T) {
	t.Parallel()
	p := newPage(t, "f‸o\nzz")
	p.e.Assist(editor.Assist{Complete: func(context.Context, editor.Doc, string) ([]editor.Completion, error) {
		return []editor.Completion{{Label: "foobar"}}, nil
	}})
	p.press("A<ctrl+space><tab><esc>j.")
	if got, want := p.content(), "foobar\nzzoba‸r"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestColumnsOfCodes checks that up and down keep to the column that's on screen.
func TestColumnsOfCodes(t *testing.T) {
	t.Parallel()
	p := newPage(t, "abcdefgh‸i\na\u200bbc")
	p.press("j")
	if got := p.e.Caret(); got != (pos{Line: 1, Col: len("a\u200bb")}) {
		t.Errorf("went to %v", got)
	}
}
