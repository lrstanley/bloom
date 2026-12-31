// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"math/rand/v2"
	"strings"
	"testing"

	"bloomfx.dev/petals/content/code/lang"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

func TestKeysEdit(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text string
		set  func(e *Editor)
		keys []string
		want string
	}{
		"new line keeps the indent":    {"\ta‸b", nil, []string{"enter"}, "\ta\n\t‸b"},
		"new line in a block":          {"f() {‸}", nil, []string{"enter"}, "f() {\n\t‸\n}"},
		"new line after a block":       {"  a:\n    b\nif (‸", nil, []string{"enter"}, "  a:\n    b\nif (\n  ‸"},
		"new line drops spaces":        {"\ta\n\t‸", nil, []string{"enter"}, "\ta\n\n\t‸"},
		"new line without an indent":   {"\ta‸", func(e *Editor) { e.AutoIndent(false) }, []string{"enter"}, "\ta\n‸"},
		"closing bracket goes back":    {"{\n\t‸", nil, []string{"}"}, "{\n}‸"},
		"line below":                   {"\ta‸b\nc", nil, []string{"ctrl+enter"}, "\tab\n\t‸\nc"},
		"line above":                   {"\ta‸b\nc", nil, []string{"ctrl+shift+enter"}, "\t‸\n\tab\nc"},
		"backspace goes back a level":  {"a\n  b\n      ‸x", nil, []string{"backspace"}, "a\n  b\n    ‸x"},
		"backspace joins":              {"a\n‸b", nil, []string{"backspace"}, "a‸b"},
		"backspace takes a cluster":    {"a👩‍🚀‸b", nil, []string{"backspace"}, "a‸b"},
		"delete":                       {"a‸bc", nil, []string{"delete"}, "a‸c"},
		"delete moved lines":           {"one\ntwo\n‸three", nil, []string{"ctrl+l", "alt+up", "alt+down", "alt+down", "backspace"}, "one\ntwo\n‸"},
		"delete the selection":         {"a«bc\nd‸e", nil, []string{"delete"}, "a‸e"},
		"delete a word":                {"one two‸ three", nil, []string{"ctrl+w", "alt+d"}, "one ‸"},
		"delete to the end":            {"a‸bc\nd", nil, []string{"ctrl+k"}, "a‸\nd"},
		"delete the end":               {"a‸\nd", nil, []string{"ctrl+k"}, "a‸d"},
		"delete lines":                 {"a\nb«b\nc‸c\nd", nil, []string{"ctrl+shift+k"}, "a\nd‸"},
		"delete the last line":         {"a\nb‸", nil, []string{"ctrl+shift+k"}, "a‸"},
		"delete the only line":         {"a‸", nil, []string{"ctrl+shift+k"}, "‸"},
		"indent":                       {"a\n«b\n\nc‸", nil, []string{"tab"}, "a\n\t«b\n\n\tc‸"},
		"dedent":                       {"\t\ta‸", nil, []string{"shift+tab"}, "\ta‸"},
		"tab goes to the next level":   {"a\n  b\nc‸", nil, []string{"tab"}, "a\n  b\nc ‸"},
		"comment":                      {"\t«a\n\n\t\tb‸", goLike, []string{"ctrl+/"}, "\t// «a\n\n\t// \tb‸"},
		"uncomment":                    {"\t//a\n\t«// b‸", goLike, []string{"ctrl+/"}, "\t//a\n\t«b‸"},
		"move lines down":              {"a‸\nb\nc", nil, []string{"alt+down"}, "b\na‸\nc"},
		"move lines up":                {"a\nb\n«c\nd‸", nil, []string{"alt+up"}, "a\n«c\nd‸\nb"},
		"move lines past the end":      {"a\nb‸", nil, []string{"alt+down"}, "a\nb‸"},
		"copy lines":                   {"a‸\nb", nil, []string{"alt+shift+down"}, "a\na‸\nb"},
		"join":                         {"a‸  \n\t b\nc", nil, []string{"ctrl+j"}, "a  ‸b\nc"},
		"join a selection":             {"«a\n\n  b\nc‸", nil, []string{"ctrl+j"}, "a b‸ c"},
		"pairs":                        {"‸", pairing, []string{"(", `"`}, `("‸")`},
		"pairs type over":              {"‸", pairing, []string{"(", ")", "x"}, "()x‸"},
		"pairs go around":              {"«ab‸", pairing, []string{"["}, "[«ab‸]"},
		"pairs go together":            {"(‸)", pairing, []string{"backspace"}, "‸"},
		"no pair before a word":        {"‸ab", pairing, []string{"("}, "(‸ab"},
		"no quote pair in a word":      {"don‸", pairing, []string{"'"}, "don'‸"},
		"read-only":                    {"a‸b", func(e *Editor) { e.ReadOnly(true) }, []string{"x", "delete", "enter", "right"}, "ab‸"},
		"cut a line and paste it":      {"a\nb‸b\nc", nil, []string{"ctrl+x", "up", "ctrl+v"}, "bb\na‸\nc"},
		"copy and paste":               {"«ab‸c", nil, []string{"ctrl+c", "end", "ctrl+v"}, "abcab‸"},
		"home goes to the text first":  {"\tab‸", nil, []string{"home"}, "\t‸ab"},
		"home goes to the start then":  {"\tab‸", nil, []string{"home", "home"}, "‸\tab"},
		"select a line":                {"a\nb‸b\nc", nil, []string{"ctrl+l"}, "a\n«bb\n‸c"},
		"select a word":                {"a_b‸c d", nil, []string{"ctrl+d"}, "«a_bc‸ d"},
		"select all":                   {"a\nb‸", nil, []string{"ctrl+a"}, "«a\nb‸"},
		"left goes to the start":       {"a«bc‸", nil, []string{"left"}, "a‸bc"},
		"down keeps the column":        {"abc‸\na\nabcd", nil, []string{"down", "down"}, "abc\na\nabc‸d"},
		"matching bracket":             {"‸(a(b)c)", nil, []string{"alt+m"}, "(a(b)c‸)"},
		"select to the end of a line":  {"a‸bc", nil, []string{"shift+end"}, "a«bc‸"},
		"typing replaces what's there": {"a«bc‸d", nil, []string{"x"}, "ax‸d"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPage(t, 60, 10, tc.text)
			if tc.set != nil {
				tc.set(p.e)
			}
			before := p.e.Text()
			p.press(tc.keys...)
			p.want(tc.want)
			for p.e.Undo() {
			}
			if got := p.e.Text(); got != before {
				t.Errorf("after undoing it: %q, want %q", got, before)
			}
			if p.e.Modified() {
				t.Error("it's still modified after undoing it all")
			}
		})
	}
}

func goLike(e *Editor)  { e.Language(lang.Go) }
func pairing(e *Editor) { e.AutoPairs(true) }

func TestUndoGroups(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 10, "‸")
	p.write("one two")
	p.press("ctrl+z")
	p.want("one ‸")
	p.press("ctrl+z", "ctrl+z")
	p.want("‸")
	p.press("ctrl+y", "ctrl+y", "ctrl+y")
	p.want("one two‸")
	p.press("ctrl+y")
	p.press("backspace", "backspace")
	p.press("ctrl+z")
	p.want("one two‸")
	p.e.Saved()
	p.press("x")
	if !p.e.Modified() {
		t.Error("it's not modified after typing")
	}
	p.press("ctrl+z")
	if p.e.Modified() {
		t.Error("it's modified as it was saved")
	}
	p.e.Group(func() {
		p.e.Insert("a")
		p.e.Insert(" ")
		p.e.Edit(bloom.Edit{Text: ">"})
	})
	p.want(">one twoa ‸")
	p.press("ctrl+z")
	p.want("one two‸")
}

// TestUndoRandom checks that undoing and redoing edits gives the text back, whatever
// they were.
func TestUndoRandom(t *testing.T) {
	t.Parallel()
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // A test.
	texts := []string{"", "x", "\n", "a\nb", "é", "\n\n", "\t}", "\x1b[0m"}
	for range 300 {
		e := New("one\ntwo three\n\nfour\nfive")
		states := []string{e.Text()}
		pos := func() bloom.Pos { return e.buf.Clamp(bloom.Pos{Line: rnd.IntN(7), Col: rnd.IntN(10)}) }
		for range 8 {
			var edits []bloom.Edit
			for range 1 + rnd.IntN(4) {
				edits = append(edits, bloom.Edit{From: pos(), To: pos(), Text: texts[rnd.IntN(len(texts))]})
			}
			if e.Edit(edits...) {
				states = append(states, e.Text())
			}
		}
		for i := len(states) - 2; i >= 0; i-- {
			e.Undo()
			if e.Text() != states[i] {
				t.Fatalf("undo gives %q, want %q", e.Text(), states[i])
			}
		}
		for i := 1; i < len(states); i++ {
			e.Redo()
			if e.Text() != states[i] {
				t.Fatalf("redo gives %q, want %q", e.Text(), states[i])
			}
		}
	}
}

func TestPaste(t *testing.T) {
	t.Parallel()
	p := newPage(t, 60, 10, "a‸b")
	p.take(tea.PasteMsg{Content: "1\r\n\x1b[31m2"})
	p.want("a1\n\x1b[31m2‸b")
	if s := p.draw(); strings.Contains(s, "\x1b[31m2") || !strings.Contains(p.screen(), "^[[31m2b") {
		t.Errorf("an escape sequence isn't shown as it is:\n%s", p.screen())
	}
	p.press("ctrl+z")
	p.want("a‸b")
	p.take(tea.ClipboardMsg{Content: "no one asked"})
	p.want("a‸b")
	p.e.OnPaste(func() tea.Cmd { return func() tea.Msg { return tea.ClipboardMsg{Content: "it"} } })
	p.press("ctrl+v")
	p.want("ait‸b") // and what was copied isn't pasted after it
}

func TestFindAndReplace(t *testing.T) {
	t.Parallel()
	p := newPage(t, 70, 8, "‸foo bar\nfoo(foo)\nfood")
	p.press("ctrl+f")
	p.write("foo")
	p.want("«foo‸ bar\nfoo(foo)\nfood")
	p.press("enter")
	p.want("foo bar\n«foo‸(foo)\nfood")
	p.press("esc", "right", "ctrl+r", "tab")
	p.write("x")
	p.press("enter") // which first goes to a match
	p.want("foo bar\nfoo(«foo‸)\nfood")
	p.press("up", "enter")
	p.want("foo bar\nx(«foo‸)\nfood")
	p.press("tab", "alt+r", "backspace", "backspace", "backspace")
	p.write("(o+)")
	p.press("tab", "backspace")
	p.write("<$1>")
	p.press("alt+enter")
	if got, want := p.e.Text(), "f<oo> bar\nx(f<oo>)\nf<oo>d"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !strings.Contains(p.screen(), "3 replacements") {
		t.Errorf("it doesn't say how many:\n%s", p.screen())
	}
	p.press("esc", "ctrl+z")
	if got, want := p.e.Text(), "foo bar\nx(foo)\nfood"; got != want {
		t.Errorf("undo gives %q, want %q", got, want)
	}
}

func TestGoToLine(t *testing.T) {
	t.Parallel()
	p := newPage(t, 40, 6, strings.Repeat("\tx\n", 50))
	p.press("ctrl+g")
	p.write("30")
	if !strings.Contains(p.screen(), "line 30") {
		t.Errorf("it doesn't ask:\n%s", p.screen())
	}
	p.press("enter")
	if at := p.e.Caret(); at != (bloom.Pos{Line: 29, Col: 1}) {
		t.Errorf("went to %v", at)
	}
	if !strings.Contains(p.screen(), "\n30") {
		t.Errorf("line 30 isn't in sight:\n%s", p.screen())
	}
	p.press("ctrl+g", "x", "enter")
	if !strings.Contains(p.screen(), "not a line: x") {
		t.Errorf("it doesn't say what's wrong:\n%s", p.screen())
	}
	p.press("ctrl+g", "esc", "a")
	if p.e.Asking() || p.e.Buffer().Text(29) != "\tax" {
		t.Error("esc didn't close it")
	}
}

func TestChangeMsg(t *testing.T) {
	t.Parallel()
	p := newPage(t, 40, 6, "‸")
	count := func() (n int) {
		for _, m := range p.got {
			if c, ok := m.(ChangeMsg); ok && c.ID == p.e.ID() {
				n++
			}
		}
		return n
	}
	p.press("a", "left", "b")
	if n := count(); n != 2 {
		t.Errorf("told of %d changes, want 2", n)
	}
	p.press("ctrl+z")
	if n := count(); n != 3 {
		t.Errorf("told of %d changes, want 3", n)
	}
}
