// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package query

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
)

func searches() []Search {
	return []Search{
		{"my open bugs", "status:open label:bug", 42},
		{"needs triage", "status:open", 17},
	}
}

func names(ss []Search) string {
	var out []string
	for _, s := range ss {
		out = append(out, s.Name+"="+s.Query)
	}
	return strings.Join(out, "|")
}

func TestSavedPick(t *testing.T) {
	t.Parallel()

	a := newApp(t).saved(searches()...)
	a.focus.Set("side")
	a.press("down", "enter")
	a.is("picked", "status:open", "status:open")
	eq(t, "submits", len(a.submits), 1)
	eq(t, "marked", strings.Join(a.side.List().Selected(), ","), "needs triage")
	a.press("up", " ")
	eq(t, "marked after space", strings.Join(a.side.List().Selected(), ","), "needs triage")

	// The mark follows what's in the field, however it's written.
	a.focus.Set("q")
	a.press("Label:BUG ")
	eq(t, "marked after typing", strings.Join(a.side.List().Selected(), ","), "my open bugs")
	a.press("x")
	eq(t, "marked after more", len(a.side.List().Selected()), 0)
}

func TestSave(t *testing.T) {
	t.Parallel()

	a := newApp(t).saved(searches()...)
	a.q.Count(9, 318)
	a.press("ctrl+s")
	eq(t, "nothing to save", a.side.IsNaming(), false)
	a.press("author:ana", "ctrl+s")
	eq(t, "asks for a name", a.side.IsNaming(), true)
	a.is("while it asks", "author:ana", "author:ana")
	a.press("esc")
	eq(t, "canceled", a.side.IsNaming(), false)
	eq(t, "focus is back", a.q.Focused(), true)
	eq(t, "saves", len(a.saves), 0)

	a.press("ctrl+s", "enter")
	eq(t, "needs a name", a.side.IsNaming(), true)
	a.press("from ana", "enter")
	eq(t, "saved", names(a.saves[0]), "my open bugs=status:open label:bug|needs triage=status:open|from ana=author:ana")
	eq(t, "count", a.side.Searches()[2].Count, 9)
	eq(t, "focus is back again", a.q.Focused(), true)

	// The same name replaces it, and leaving saves nothing.
	a.press("esc", "status:closed ", "ctrl+s", "From Ana", "enter")
	eq(t, "replaced", names(a.saves[1]), "my open bugs=status:open label:bug|needs triage=status:open|From Ana=status:closed")
	a.press("ctrl+s", "zzz")
	a.focus.Set("other")
	a.send(nil)
	eq(t, "left", a.side.IsNaming(), false)
	eq(t, "saves after leaving", len(a.saves), 2)

	// So does moving to another row.
	a.focus.Set(a.q.ID())
	a.press("ctrl+s", "zzz", "up")
	eq(t, "moved away", a.side.IsNaming(), false)
	eq(t, "list focused", a.side.List().Focused(), true)
	eq(t, "saves after moving away", len(a.saves), 2)
}

// A search can be marked once the values it needs are loaded.
func TestSavedLoads(t *testing.T) {
	t.Parallel()

	a := newApp(t)
	a.q.SetFields(Field{Name: "status", Strict: true}).SetText("status:open")
	a.saved(searches()...)
	eq(t, "marked before loading", len(a.side.List().Selected()), 0)
	a.q.SetValues("status", Value{Text: "open"})
	eq(t, "marked", strings.Join(a.side.List().Selected(), ","), "needs triage")
}

func TestSavedRemove(t *testing.T) {
	t.Parallel()

	a := newApp(t).saved(searches()...)
	a.focus.Set("side")
	a.press("d")
	eq(t, "removed", names(a.saves[0]), "needs triage=status:open")
	a.click("×", 1)
	eq(t, "removed with the mouse", names(a.saves[1]), "")
	a.press("d")
	eq(t, "nothing to remove", len(a.saves), 2)
}

func TestSavedMouse(t *testing.T) {
	t.Parallel()

	a := newApp(t).saved(searches()...)
	a.click("my open", 1)
	a.is("picked", "status:open label:bug", "status:open label:bug")
	a.press("x")
	a.click("save this", 1)
	eq(t, "asks for a name", a.side.IsNaming(), true)
	a.press("mine", "enter")
	eq(t, "saves", len(a.saves), 1)
	eq(t, "focus is back in the list", a.side.List().Focused(), true)
}

// Without the model's focus, the list and the field take turns.
func TestSavedOwnFocus(t *testing.T) {
	t.Parallel()

	q := New(fields()...).SetText("status:open")
	s := NewSaved(q)
	q.HandleKey(keys["ctrl+s"], nil)
	eq(t, "asks for a name", s.Focused(), true)
	eq(t, "field focused meanwhile", q.Focused(), false)
	for _, r := range "all" {
		s.HandleKey(press(r), nil)
	}
	s.HandleKey(keys["enter"], nil)
	eq(t, "saved", names(s.Searches()), "all=status:open")
	eq(t, "field focused", q.Focused(), true)

	q.HandleKey(keys["ctrl+s"], nil)
	s.SetSearches(searches()...)
	bloom.Render(30, 6, s)
	s.HandleKey(keys["up"], nil)
	eq(t, "moved away", s.IsNaming(), false)
	eq(t, "list focused", s.List().Focused(), true)
}
