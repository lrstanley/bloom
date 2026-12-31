// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"strings"
	"testing"

	"bloomfx.dev/petals/input"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// chips returns the text of the chips in the field.
func (a *app) chips() string {
	var out []string
	for _, c := range a.q.ed.Chips() {
		out = append(out, c.Text)
	}
	return strings.Join(out, " ")
}

func (a *app) is(what, chips, asks string) {
	a.t.Helper()
	eq(a.t, what+", chips", a.chips(), chips)
	eq(a.t, what+", query", a.q.Value().String(), asks)
}

// A filter becomes a chip once the caret leaves it, and isn't part of the query before.
func TestTyping(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("status:open")
	a.is("typed", "", "")
	a.press(" ")
	a.is("after a space", "status:open", "status:open")
	a.press("login label:bug")
	a.is("with text", "status:open", "status:open login")
	a.press("home")
	a.is("once the caret is elsewhere", "status:open label:bug", "status:open label:bug login")
	eq(t, "text", a.q.Text(), "status:open login label:bug")

	// The program was told about each change once.
	var got []string
	for _, q := range a.changes {
		got = append(got, q.String())
	}
	eq(t, "changes", strings.Join(got, "|"), strings.Join([]string{
		"s", "st", "sta", "stat", "statu", "status", "", "status:open", "status:open l", "status:open lo", "status:open log", "status:open logi", "status:open login",
		"status:open login l", "status:open login la", "status:open login lab", "status:open login labe",
		"status:open login label", "status:open login", "status:open label:bug login",
	}, "|"))
}

func TestTypingInTheMiddle(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("login", "home", "status:open ", "label:bug ")
	a.is("before the text", "status:open label:bug", "status:open label:bug login")
	a.press("x")
	eq(t, "text", a.q.Text(), "status:open label:bug xlogin")
}

func TestPaste(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.send(tea.PasteMsg{Content: `label:"good first issue" status:open` + "\nlogin"})
	a.is("pasted", `label:"good first issue" status:open`, `label:"good first issue" status:open login`)
	want(t, a.draw(), `
╭──────────────────────────────────────────────────────────────────────╮
│ ⌕  label:good first issue   status:open  login_                    × │
╰──────────────────────────────────────────────────────────────────────╯










other`)
}

func TestSubmit(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("timeout author:sam", "enter")
	a.is("submitted", "author:sam", "author:sam timeout")
	eq(t, "submits", len(a.submits), 1)
	eq(t, "text", a.submits[0].Text, "timeout author:sam")

	// What's wrong keeps it from being submitted.
	a.press("age:soon", "enter")
	a.is("invalid", "author:sam age:soon", "author:sam timeout")
	eq(t, "submits with an error", len(a.submits), 1)
	eq(t, "error", message(a.q.Err()), "age: not a duration")
	if !strings.Contains(a.draw(), "age: not a duration") {
		t.Errorf("the error doesn't show:\n%s", a.draw())
	}
}

func TestUndo(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("status:open ", "ctrl+z")
	a.is("undone", "", "")
	eq(t, "text", a.q.Text(), "status:open")
	a.press(" ")
	a.is("typed on", "status:open", "status:open")
	a.press("backspace", "ctrl+w")
	a.is("word deleted", "", "")
	a.press("ctrl+z")
	a.is("word back", "status:open", "status:open")
}

// Backspace turns a filter back into text, and the menu then has all of the field's values.
func TestReopen(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("label:docs ", "backspace")
	a.is("beside it", "label:docs", "label:docs")
	a.press("backspace")
	a.is("reopened", "", "")
	want(t, a.draw(), `
╭──────────────────────────────────────────────────────────────────────╮
│ ⌕ label:docs_                                                      × │
╰──────────────────────────────────────────────────────────────────────╯
 ╭────────────────────────╮
 │  bug               128 │
 │  build              34 │
 │  breaking           11 │
 │▎ docs               96 │
 │  good first issue    7 │
 ╰─────────── tab accept ─╯



other`)
	a.press("down", "enter")
	a.is("another value", `label:"good first issue"`, `label:"good first issue"`)
	a.press("left", "ctrl+o")
	eq(t, "opened with its own key", a.q.ed.Value(), `label:"good first issue" `)
	a.is("opened with its own key", "", "")
}

func TestSuggest(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	eq(t, "open at first", a.q.IsOpen(), false)
	a.press("a")
	want(t, a.draw(), `
╭──────────────────────────────────────────────────────────────────────╮
│ ⌕ a_                                                               × │
╰──────────────────────────────────────────────────────────────────────╯
 ╭───────────────────────────────╮
 │▎ author:  who opened it       │
 │  age:     since it was opened │
 ╰────────────────── tab accept ─╯






other`)
	a.press("tab")
	eq(t, "field", a.q.ed.Value(), "author:")
	want(t, a.draw(), `
╭──────────────────────────────────────────────────────────────────────╮
│ ⌕ author:_                                                         × │
╰──────────────────────────────────────────────────────────────────────╯
 ╭─────────────────────╮
 │▎ ana                │
 │  bot                │
 │  ! not · ~ contains │
 ╰────── enter accept ─╯





other`)
	a.press("!b", "tab")
	a.is("value", "author:!bot", "author:!bot")
	eq(t, "open after a value", a.q.IsOpen(), false)

	// A value that's there already isn't suggested again.
	a.press("author:!")
	eq(t, "rows", len(a.q.rows), 1)
	a.press("esc")
	eq(t, "open after esc", a.q.IsOpen(), false)
	eq(t, "text after esc", a.q.ed.Empty(), false)
	a.press("esc")
	eq(t, "empty after the second esc", a.q.ed.Empty(), true)
}

// Enter submits what's typed, unless the user has moved to a suggestion or it's no value yet.
func TestEnter(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("lab", "enter")
	eq(t, "submits a word", len(a.submits), 1)
	eq(t, "text", a.submits[0].Text, "lab")

	a.press("esc", "author:an", "enter")
	eq(t, "submits a value that can be anything", a.submits[1].Text, "author:an")

	a.press("esc", "status:cl", "enter")
	a.is("completes one that can't", "status:closed", "status:closed")
	eq(t, "submits", len(a.submits), 2)

	a.press("esc", "la", "down", "up", "enter")
	eq(t, "submits after moving away", a.submits[2].Text, "la")
}

func TestStrictWithoutMatches(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("status:zz")
	if s := a.draw(); !strings.Contains(s, "no status matches") {
		t.Errorf("the menu doesn't say that nothing matches:\n%s", s)
	}
	a.press("enter")
	eq(t, "error", message(a.q.Err()), `status: there's no "zz"`)
}

func TestHistory(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	h := input.NewHistory("login", "status:open crash")
	a.q.History(h)
	a.press("la")
	eq(t, "open", a.q.IsOpen(), true)
	a.press("up")
	a.is("newest", "status:open", "status:open crash")
	eq(t, "open while going back", a.q.IsOpen(), false)
	a.press("up")
	eq(t, "oldest", a.q.Text(), "login")
	a.press("up")
	eq(t, "nothing older", a.q.Text(), "login")
	a.press(" x", "down")
	eq(t, "newer", a.q.Text(), "status:open crash")
	a.press("up")
	eq(t, "still edited", a.q.Text(), "login x")
	a.press("down", "down")
	eq(t, "draft", a.q.Text(), "la")
	a.press("esc", "esc", "up", "enter")
	eq(t, "submitted again", a.submits[0].Text, "status:open crash")
	eq(t, "history", strings.Join(h.Values(), "|"), "login|status:open crash")
	a.press("up")
	eq(t, "older than the one shown", a.q.Text(), "login")
	a.q.Run("status:nope")
	a.press("down")
	eq(t, "down after a run", a.q.Text(), "status:nope")
}

func TestMouse(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.q.SetText("status:open label:bug login")
	a.draw()
	a.click("open", 1)
	a.click("label", 1)
	eq(t, "quick clicks on two filters open neither", len(a.q.ed.Chips()), 2)
	eq(t, "a click selects", a.q.ed.CopyText(a.q.ed.Range().From(), a.q.ed.Range().To()), "label:bug")
	a.press("delete")
	a.is("deleted", "status:open", "status:open login")

	a.click("open", 2)
	eq(t, "a double click opens", a.q.ed.Value(), "status:open  login")
	eq(t, "with the menu", a.q.IsOpen(), true)
	a.click("closed", 1)
	a.is("a click accepts", "status:closed", "status:closed login")

	a.click("×", 1)
	eq(t, "cleared", a.q.ed.Empty(), true)
	eq(t, "open after clearing", a.q.IsOpen(), false)
	a.click("⌕", 1)
	eq(t, "open after a click on the field", a.q.IsOpen(), true)
	eq(t, "rows", len(a.q.rows), 4)
	a.click("other", 1)
	eq(t, "open after a click elsewhere", a.q.IsOpen(), false)
}

// The text stays where it's scrolled to while the caret is in sight, so a click lands where
// it was made.
func TestScroll(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.w = 30
	a.ui.Update(tea.WindowSizeMsg{Width: a.w, Height: a.h})
	a.q.SetText("one two three four five six seven")
	a.draw()
	line := strings.Split(a.draw(), "\n")[1]
	a.press("left", "left")
	eq(t, "scrolled after moving left", strings.ReplaceAll(strings.Split(a.draw(), "\n")[1], "_", "e"), strings.ReplaceAll(line, "_", " "))
	a.click("four", 1)
	eq(t, "caret after a click", a.q.ed.Cursor().Col, strings.Index(a.q.Text(), "four"))
}

// The rest of the text becomes chips once the focus leaves.
func TestLeave(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("status:open")
	eq(t, "open", a.q.IsOpen(), true)
	a.focus.Set("other")
	a.send(nil)
	a.is("left", "status:open", "status:open")
	eq(t, "open after leaving", a.q.IsOpen(), false)

	a.focus.Set("q")
	a.press("label:bug")
	a.q.Blur()
	a.is("blurred", "status:open label:bug", "status:open label:bug")
	a.q.Disabled(true).Focus()
	eq(t, "focused while disabled", a.q.Focused(), false)
}

func TestSetFields(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.q.SetText("team:core status:open")
	a.is("before", "status:open", "status:open team:core")
	a.q.SetFields(Field{Name: "team"})
	a.is("after", "status:open", "team:core status:open")
	eq(t, "what isn't a field now", a.q.Value().Text, "status:open")
	a.send(nil) // it can still be drawn
}

// The menu keeps its cursor when the counts change under it.
func TestSetValues(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.press("label:", "down", "down")
	a.q.SetValues("LABEL", Value{Text: "docs", Count: 1}, Value{Text: "breaking", Count: 2})
	eq(t, "open", a.q.IsOpen(), true)
	a.press("enter")
	a.is("accepted", "label:breaking", "label:breaking")
}

// Suggest gets the rest of the query.
func TestSuggestQuery(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	var got string
	a.q.SetFields(append(fields(), Field{Name: "team", Suggest: func(q Query) []Value {
		if s := q.String(); s != "" {
			got = s
		}
		return []Value{{Text: "core"}}
	}})...)
	a.press("status:open x team:")
	eq(t, "query", got, "status:open x")
}

func TestRun(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.q.Run("label:bug")
	a.is("run", "label:bug", "label:bug")
	eq(t, "changes", len(a.changes), 1)
	eq(t, "submits", len(a.submits), 1)
	a.q.Clear()
	eq(t, "changes the program made", len(a.changes), 1)
	eq(t, "cleared", a.q.Value().IsZero(), true)
}

// Without the model's focus, the program gives the field its keys.
func TestHandleKey(t *testing.T) {
	t.Parallel()

	q := New(fields()...)
	for _, r := range "status:open" {
		if _, used := q.HandleKey(press(r), nil); !used {
			t.Fatalf("%q wasn't used", r)
		}
	}
	cmd, used := q.HandleKey(keys["enter"], nil)
	eq(t, "enter", used, true)
	var got []string
	for _, msg := range messages(cmd) {
		switch msg := msg.(type) {
		case ChangeMsg:
			got = append(got, "change "+msg.Query.String())
		case SubmitMsg:
			got = append(got, "submit "+msg.Text)
		}
	}
	eq(t, "messages", strings.Join(got, "|"), "change status:open|submit status:open")
	q.Blur()
	_, used = q.HandleKey(keys["enter"], nil)
	eq(t, "enter without the focus", used, false)
}

// messages runs cmd, and the commands in any batch, and returns what they return.
func messages(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, messages(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

// The least useful parts go first where there's little room, and the menu stays on screen.
func TestNarrow(t *testing.T) {
	t.Parallel()

	q := New(fields()...).Look(Boxed).Count(42, 318).Label("Issues")
	q.SetText("status:open login")
	for _, w := range []int{40, 24, 12, 5, 1} {
		ui := bloom.New(bloom.WithTheme(terminals()["nocolor"].theme))
		for i, l := range strings.Split(ui.Render(w, 6, q), "\n") {
			if n := ansi.StringWidth(l); n > w {
				t.Errorf("line %d is %d cells wide in %d: %s", i, n, w, l)
			}
		}
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"query.accept": {"ctrl+j"}})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t)
	a.q.Rebind(km)
	a.press("sta")
	if s := a.draw(); !strings.Contains(s, "ctrl+j accept") {
		t.Errorf("the menu names another key:\n%s", s)
	}
}

func BenchmarkLayout(b *testing.B) {
	q := New(fields()...).Look(Boxed).Count(42, 318)
	q.SetText("status:open label:bug author:!bot age:>7d login timeout")
	ui := bloom.New()
	b.ReportAllocs()
	for b.Loop() {
		ui.Render(80, 3, q)
	}
}
