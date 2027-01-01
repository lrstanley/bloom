// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package textedit

import (
	"regexp"
	"testing"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom/key"

	tea "charm.land/bubbletea/v2"
)

// show returns the text with | at the caret. If something is selected, ^
// marks the anchor.
func show(m *Model) string {
	var out []rune
	for i := range m.Len() {
		line := m.Line(i)
		if i > 0 {
			out = append(out, '\n')
		}
		for j := 0; j <= len(line); j++ {
			if (Pos{Line: i, Col: j}) == m.Range().Anchor && m.Range().Anchor != m.Cursor() {
				out = append(out, '^')
			}
			if (Pos{Line: i, Col: j}) == m.Cursor() {
				out = append(out, '|')
			}
			if j < len(line) {
				r, size := utf8.DecodeRuneInString(line[j:])
				out = append(out, r)
				j += size - 1
			}
		}
	}
	return string(out)
}

func keyMsg(s string) tea.KeyPressMsg {
	codes := map[string]tea.Key{
		"left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
		"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
		"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd},
		"backspace": {Code: tea.KeyBackspace}, "delete": {Code: tea.KeyDelete},
		"enter":       {Code: tea.KeyEnter},
		"shift+left":  {Code: tea.KeyLeft, Mod: tea.ModShift},
		"shift+right": {Code: tea.KeyRight, Mod: tea.ModShift},
		"shift+home":  {Code: tea.KeyHome, Mod: tea.ModShift},
		"alt+left":    {Code: tea.KeyLeft, Mod: tea.ModAlt},
		"alt+right":   {Code: tea.KeyRight, Mod: tea.ModAlt},
		"ctrl+w":      {Code: 'w', Mod: tea.ModCtrl},
		"ctrl+u":      {Code: 'u', Mod: tea.ModCtrl},
		"ctrl+k":      {Code: 'k', Mod: tea.ModCtrl},
		"ctrl+z":      {Code: 'z', Mod: tea.ModCtrl},
		"ctrl+y":      {Code: 'y', Mod: tea.ModCtrl},
		"ctrl+c":      {Code: 'c', Mod: tea.ModCtrl},
		"ctrl+x":      {Code: 'x', Mod: tea.ModCtrl},
		"alt+a":       {Code: 'a', Mod: tea.ModAlt},
	}
	k, ok := codes[s]
	if !ok {
		r := []rune(s)
		if len(r) != 1 {
			panic("no key " + s)
		}
		k = tea.Key{Code: r[0], Text: s}
	}
	return tea.KeyPressMsg(k)
}

func press(t *testing.T, m *Model, keys ...string) {
	t.Helper()
	for _, k := range keys {
		m.HandleKey(keyMsg(k))
	}
}

func typed(m *Model, s string) {
	for _, r := range s {
		m.HandleKey(keyMsg(string(r)))
	}
}

// TestEmptyIsALine checks that empty text is one empty line, both before any
// edit and after one, because that's how a viewport shows it.
func TestEmptyIsALine(t *testing.T) {
	m := New().Multiline(true)
	if n := m.Buffer().Len(); n != 1 {
		t.Fatalf("a new model's buffer has %d lines, want 1", n)
	}
	m.Reset("a").Reset("")
	if n := m.Buffer().Len(); n != 1 {
		t.Fatalf("reset to empty, the buffer has %d lines, want 1", n)
	}
}

func TestTyping(t *testing.T) {
	m := New()
	typed(m, "hello world")
	press(t, m, "left", "left", "backspace")
	if got, want := show(m), "hello wo|ld"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	press(t, m, "delete", "home")
	typed(m, ">")
	if got, want := show(m), ">|hello wod"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestGraphemes(t *testing.T) {
	m := New().Reset("a👍🏽b日c")
	press(t, m, "left", "left")
	if got, want := show(m), "a👍🏽b|日c"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	press(t, m, "left", "backspace")
	if got, want := show(m), "a|b日c"; got != want {
		t.Fatalf("emoji with a skin tone should go in one backspace: got %q, want %q", got, want)
	}
	if got := m.Column(Pos{Line: 0, Col: len("ab日")}); got != 4 {
		t.Fatalf("column after a wide rune: got %d, want 4", got)
	}
}

func TestWords(t *testing.T) {
	m := New().Reset("vault kv/payments/api-key  done")
	tests := []struct{ key, want string }{
		{"alt+left", "vault kv/payments/api-key  |done"},
		{"alt+left", "vault |kv/payments/api-key  done"},
		{"alt+left", "|vault kv/payments/api-key  done"},
		{"alt+right", "vault| kv/payments/api-key  done"},
		{"alt+right", "vault kv/payments/api-key|  done"},
		{"alt+right", "vault kv/payments/api-key  done|"},
	}
	for _, tt := range tests {
		press(t, m, tt.key)
		if got := show(m); got != tt.want {
			t.Fatalf("after %s: got %q, want %q", tt.key, got, tt.want)
		}
	}
	press(t, m, "ctrl+w")
	if got, want := show(m), "vault kv/payments/api-key  |"; got != want {
		t.Fatalf("ctrl+w: got %q, want %q", got, want)
	}
}

func TestSelection(t *testing.T) {
	m := New().Reset("secret/team-a")
	press(t, m, "shift+left", "shift+left", "shift+left", "shift+left", "shift+left", "shift+left")
	if got, want := m.SelectedText(), "team-a"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	typed(m, "x")
	if got, want := show(m), "secret/x|"; got != want {
		t.Fatalf("typing replaces the selection: got %q, want %q", got, want)
	}
	press(t, m, "shift+home", "left")
	if got, want := show(m), "|secret/x"; got != want {
		t.Fatalf("left collapses to the start: got %q, want %q", got, want)
	}
	press(t, m, "alt+a")
	if got, want := show(m), "^secret/x|"; got != want {
		t.Fatalf("select all: got %q, want %q", got, want)
	}
}

func TestUndo(t *testing.T) {
	m := New()
	typed(m, "one two")
	press(t, m, "backspace", "backspace")
	if got, want := m.Value(), "one t"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	press(t, m, "ctrl+z")
	if got, want := m.Value(), "one two"; got != want {
		t.Fatalf("backspaces undo together: got %q, want %q", got, want)
	}
	press(t, m, "ctrl+z")
	if got, want := m.Value(), "one "; got != want {
		t.Fatalf("a word undoes on its own: got %q, want %q", got, want)
	}
	press(t, m, "ctrl+y", "ctrl+y")
	if got, want := m.Value(), "one t"; got != want {
		t.Fatalf("redo: got %q, want %q", got, want)
	}
	press(t, m, "left")
	typed(m, "a")
	press(t, m, "ctrl+y")
	if got, want := m.Value(), "one at"; got != want {
		t.Fatalf("an edit drops what was undone: got %q, want %q", got, want)
	}
}

func TestLimitAndSingleLine(t *testing.T) {
	m := New().Limit(5)
	m.Update(tea.PasteMsg{Content: "ab\ncdefgh"})
	if got, want := m.Value(), "ab cd"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	press(t, m, "enter")
	if got, want := m.Value(), "ab cd"; got != want {
		t.Fatalf("enter must not add a line: got %q", got)
	}
	if _, used := m.HandleKey(keyMsg("enter")); used {
		t.Fatal("a single-line model must leave enter to its owner")
	}
}

func TestMultiline(t *testing.T) {
	m := New().Multiline(true).Reset("first line\nab\nthird line")
	m.SetCursor(Pos{Line: 0, Col: 8}, false)
	press(t, m, "down")
	if got, want := m.Cursor(), (Pos{Line: 1, Col: 2}); got != want {
		t.Fatalf("down to a short line: got %v, want %v", got, want)
	}
	press(t, m, "down")
	if got, want := m.Cursor(), (Pos{Line: 2, Col: 8}); got != want {
		t.Fatalf("down keeps the column: got %v, want %v", got, want)
	}
	press(t, m, "home", "backspace")
	if got, want := m.Value(), "first line\nabthird line"; got != want {
		t.Fatalf("backspace joins lines: got %q, want %q", got, want)
	}
	press(t, m, "enter")
	if got, want := m.Value(), "first line\nab\nthird line"; got != want {
		t.Fatalf("enter splits: got %q, want %q", got, want)
	}
	m.Select(Pos{Line: 0, Col: 6}, Pos{Line: 2, Col: 5})
	if got, want := m.SelectedText(), "line\nab\nthird"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	press(t, m, "ctrl+k")
	if got, want := m.Value(), "first  line"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestCut(t *testing.T) {
	var cut string
	m := New().Reset("token").OnCut(func(s string) tea.Cmd {
		cut = s
		return func() tea.Msg { return nil }
	})
	if _, used := m.HandleKey(keyMsg("ctrl+x")); used {
		t.Fatal("ctrl+x with nothing selected must reach the program")
	}
	press(t, m, "shift+left", "shift+left", "ctrl+x")
	if cut != "en" || m.Value() != "tok" {
		t.Fatalf("cut: took %q, left %q", cut, m.Value())
	}
}

// TestClean checks that text put in is cleaned. Escape sequences and control
// characters are dropped. A single-line model also joins lines with spaces,
// turns tabs into spaces, and drops line breaks at either end.
func TestClean(t *testing.T) {
	for _, tt := range []struct{ in, single, multi string }{
		{"plain", "plain", "plain"},
		{"a\tb", "a b", "a\tb"},
		{"token\n", "token", "token\n"},
		{"\r\none\r\n\r\ntwo\n", "one two", "\none\n\ntwo\n"},
		{"\x1b[31mred\x1b[0m", "red", "red"},
		{"bell\a and nul\x00 and del\x7f", "bell and nul and del", "bell and nul and del"},
		{"sep\u2028arated", "separated", "separated"},
	} {
		if got := New().Reset(tt.in).Value(); got != tt.single {
			t.Errorf("single line: %q became %q, want %q", tt.in, got, tt.single)
		}
		if got := New().Multiline(true).Reset(tt.in).Value(); got != tt.multi {
			t.Errorf("multiline: %q became %q, want %q", tt.in, got, tt.multi)
		}
	}
}

func TestRestrict(t *testing.T) {
	m := New().Restrict(unicode.IsDigit)
	typed(m, "1a2")
	m.Update(tea.PasteMsg{Content: "-34 5"})
	if got, want := m.Value(), "12345"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	steps := len(m.undo)
	if _, used := m.HandleKey(keyMsg("x")); !used {
		t.Fatal("text that isn't let in is still taken, rather than reaching a binding around it")
	}
	if len(m.undo) != steps {
		t.Fatalf("typing let in nothing, so it must not add an undo step: %d steps, from %d", len(m.undo), steps)
	}
	// A rejected letter also doesn't delete the selection.
	m.SelectAll()
	typed(m, "x")
	if got, want := m.Value(), "12345"; got != want {
		t.Fatalf("a letter turned away deleted the selection: got %q", got)
	}
}

func TestAccept(t *testing.T) {
	m := New().Accept(regexp.MustCompile(`^\d{0,3}(\.\d{0,2})?$`).MatchString)
	typed(m, "12.345")
	if got, want := m.Value(), "12.34"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	press(t, m, "home")
	typed(m, "9")
	if got, want := m.Value(), "912.34"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	typed(m, "9")
	if got, want := m.Value(), "912.34"; got != want {
		t.Fatalf("a fourth digit must be turned away: got %q", got)
	}
	// Deleting the point would leave "91234", which isn't accepted.
	press(t, m, "end", "left", "left", "backspace")
	if got, want := m.Value(), "912.34"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	press(t, m, "ctrl+z")
	if got, want := m.Value(), "12.34"; got != want {
		t.Fatalf("undo: got %q, want %q", got, want)
	}
	// Ctrl+k deletes the selected point, which is rejected. It must not delete
	// from the caret to the end of the line instead.
	press(t, m, "home", "right", "right", "shift+right", "ctrl+k")
	if got, want := m.Value(), "12.34"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestHandlersDontConflict checks that no two default bindings take the same
// key, unless they have a When. They're all on one node.
func TestHandlersDontConflict(t *testing.T) {
	for _, multi := range []bool{false, true} {
		if cs := key.HandlerConflicts(New().Multiline(multi).Handlers(nil)...); len(cs) > 0 {
			t.Errorf("multiline %v: %v", multi, cs)
		}
	}
}

// TestValueRoundTrips checks that the text is kept exactly as given,
// including a newline at its end.
func TestValueRoundTrips(t *testing.T) {
	for _, s := range []string{"", "\n", "a\n", "a\n\n", "a\nb"} {
		if got := New().Multiline(true).Reset(s).Value(); got != s {
			t.Errorf("Reset(%q).Value() = %q", s, got)
		}
	}
}

func TestDropHidden(t *testing.T) {
	m := New().Multiline(true).DropHidden(true).FoldPastes(2, 0)
	paste := func(s string) { m.Update(tea.PasteMsg{Content: s}) }
	paste("fix\u200b it\U000e0041\U000e0042 \U0001f468\u200d\U0001f469")
	if got, want := m.Value(), "fix it \U0001f468\u200d\U0001f469"; got != want || m.Hidden() != 3 {
		t.Fatalf("got %q without %d, want %q without 3", got, m.Hidden(), want)
	}
	// In a chip, they'd be hidden twice.
	m.Reset("")
	paste("a\u202e\nb\u2066\nc")
	if got, want := m.Value(), "a\nb\nc"; got != want || m.Hidden() != 5 {
		t.Fatalf("got %q without %d, want %q without 5", got, m.Hidden(), want)
	}
	// A joiner that's typed goes by the letter before it.
	m.Reset("\u0645\u06cc")
	m.Insert("\u200c")
	m.Insert("\u200c")
	if got, want := m.Value(), "\u0645\u06cc\u200c"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	// A file can have them on purpose, so they stay unless they're dropped.
	if got := New().Reset("a\u200bb").Value(); got != "a\u200bb" {
		t.Fatalf("dropped from %q without being asked to", got)
	}
}
