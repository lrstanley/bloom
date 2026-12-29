// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// msgs runs cmd and any commands it batches, and returns their messages.
func msgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, msgs(c)...)
		}
		return out
	}
	if msg == nil {
		return nil
	}
	return []tea.Msg{msg}
}

// find returns the first message of type T in ms.
func find[T any](ms []tea.Msg) (T, bool) {
	for _, m := range ms {
		if v, ok := m.(T); ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

func press(s string) tea.KeyPressMsg {
	switch s {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "shift+down":
		return tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift}
	case "shift+up":
		return tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "ctrl+a":
		return tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}
	}
	if rest, ok := strings.CutPrefix(s, "alt+"); ok {
		k := press(rest)
		k.Mod |= tea.ModAlt
		k.Text = ""
		return k
	}
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

// keys presses each key in turn and returns the messages that result. It
// fails the test if the collection doesn't use a key.
func keys(t *testing.T, m *Model, ks ...string) []tea.Msg {
	t.Helper()
	var out []tea.Msg
	for _, k := range ks {
		cmd, used := m.HandleKey(press(k), nil)
		if !used {
			t.Fatalf("key %q wasn't used", k)
		}
		out = append(out, msgs(cmd)...)
	}
	return out
}

func cursorKey(m *Model) string {
	r, ok := m.Cursor()
	if !ok {
		return ""
	}
	return r.Key
}

func fruits() Items {
	return Items{
		{Text: "Fruit", Inert: true},
		{Text: "apple"},
		{Text: "banana", Disabled: true, Reason: "out of season"},
		{Text: "cherry"},
		{Inert: true},
		{Key: "d", Text: "durian", Danger: true},
	}
}

func TestCursorSkipsInert(t *testing.T) {
	t.Parallel()

	m := New(fruits())
	if got := cursorKey(m); got != "apple" {
		t.Fatalf("starts on %q, want the first item", got)
	}
	keys(t, m, "down", "down")
	if got := cursorKey(m); got != "cherry" {
		t.Fatalf("got %q, want the disabled item rested on, then cherry", got)
	}
	keys(t, m, "down")
	if got := cursorKey(m); got != "d" {
		t.Fatalf("got %q, want the separator passed over", got)
	}
	if _, used := m.HandleKey(press("down"), nil); !used {
		t.Fatal("down at the end isn't used")
	}
	if got := cursorKey(m); got != "d" {
		t.Fatalf("moved past the end to %q", got)
	}
	keys(t, m, "home")
	if got := cursorKey(m); got != "apple" {
		t.Fatalf("home went to %q, past the heading", got)
	}

	m.SkipDisabled(true)
	keys(t, m, "down")
	if got := cursorKey(m); got != "cherry" {
		t.Fatalf("skipping disabled items, went to %q", got)
	}
}

func TestSkipDisabledMovesTheCursor(t *testing.T) {
	t.Parallel()

	m := New(Items{{Text: "a", Disabled: true}, {Text: "b"}}).SkipDisabled(true)
	if got := cursorKey(m); got != "b" {
		t.Fatalf("the cursor stayed on %q, skipped since", got)
	}
}

func TestCursorWraps(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b", "c")).Wrap(true)
	keys(t, m, "up")
	if got := cursorKey(m); got != "c" {
		t.Fatalf("up from the first went to %q", got)
	}
	keys(t, m, "down")
	if got := cursorKey(m); got != "a" {
		t.Fatalf("down from the last went to %q", got)
	}
	m.Wrap(false)
	keys(t, m, "up")
	if got := cursorKey(m); got != "a" {
		t.Fatalf("up from the first went to %q, with wrapping off", got)
	}
}

func TestCursorWrapsPastInert(t *testing.T) {
	t.Parallel()

	m := New(Items{{Text: "Heading", Inert: true}, {Text: "a"}, {Text: "b"}, {Inert: true}}).Wrap(true)
	keys(t, m, "up")
	if got := cursorKey(m); got != "b" {
		t.Fatalf("up from the first, under a heading, went to %q", got)
	}
	keys(t, m, "down")
	if got := cursorKey(m); got != "a" {
		t.Fatalf("down from the last, over a separator, went to %q", got)
	}
}

func TestMoveSends(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b"))
	mv, ok := find[MoveMsg](keys(t, m, "down"))
	if !ok || mv.Key != "b" || mv.Index != 1 || mv.ID != m.ID() {
		t.Fatalf("got %+v %v", mv, ok)
	}

	var moved []string
	m.OnMove(func(e Event) tea.Cmd { moved = append(moved, e.Key); return nil })
	keys(t, m, "up")
	if !slices.Equal(moved, []string{"a"}) {
		t.Fatalf("OnMove got %v", moved)
	}
}

func TestReloadKeepsState(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b", "c", "d")).Selection(SelectMultiple)
	keys(t, m, "down", "down", "space", "up", "space") // c and b
	if got := m.Selected(); !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("selected %v", got)
	}

	// The new items are in another order, and b is gone.
	m.SetSource(Strings("x", "d", "c", "a"))
	if got := cursorKey(m); got != "d" {
		t.Fatalf("the cursor's item is gone: it stays where it was, on %q", got)
	}
	if got := m.Selected(); !slices.Equal(got, []string{"c"}) {
		t.Fatalf("selected %v, want what's left", got)
	}
	m.SetCursor("a")
	m.SetSource(Strings("a", "c"))
	if got := cursorKey(m); got != "a" {
		t.Fatalf("the cursor didn't follow its key: %q", got)
	}
}

func TestReloadSkipsDisabled(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b")).SkipDisabled(true)
	keys(t, m, "down")
	m.SetSource(Items{{Text: "a"}, {Text: "b", Disabled: true}})
	if got := cursorKey(m); got != "a" {
		t.Fatalf("the cursor stayed on %q, disabled by the reload", got)
	}
}

func TestActivate(t *testing.T) {
	t.Parallel()

	m := New(fruits())
	a, ok := find[ActivateMsg](keys(t, m, "enter"))
	if !ok || a.Key != "apple" || a.Index != 1 {
		t.Fatalf("got %+v %v", a, ok)
	}
	keys(t, m, "down")
	if _, used := m.HandleKey(press("enter"), nil); used {
		t.Fatal("enter on a disabled item was used")
	}
}

func TestSingleSelection(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b", "c")).Selection(SelectSingle)
	ms := keys(t, m, "down", "enter")
	if s, ok := find[SelectMsg](ms); !ok || !slices.Equal(s.Keys, []string{"b"}) {
		t.Fatalf("select %+v %v", s, ok)
	}
	if _, ok := find[ActivateMsg](ms); !ok {
		t.Fatal("enter didn't activate")
	}
	keys(t, m, "down", "space")
	if got := m.Selected(); !slices.Equal(got, []string{"c"}) {
		t.Fatalf("selected %v", got)
	}
}

func TestActivateAfterSelectReloads(t *testing.T) {
	t.Parallel()

	// Selecting replaces the items here, but the event must still be for the
	// item that was activated.
	m := New(Strings("a", "b")).Selection(SelectSingle)
	m.OnSelect(func(SelectMsg) tea.Cmd { m.SetSource(nil); return nil })
	a, ok := find[ActivateMsg](keys(t, m, "down", "enter"))
	if !ok || a.Key != "b" {
		t.Fatalf("activated %+v %v", a, ok)
	}
}

func TestMultipleSelectionRanges(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b", "c", "d", "e", "f")).Selection(SelectMultiple)
	keys(t, m, "space")                          // a
	keys(t, m, "down", "down", "down", "space")  // d, the range's start
	ms := keys(t, m, "shift+down", "shift+down") // d to f, on top of a
	if s, ok := find[SelectMsg](ms); !ok || len(s.Keys) == 0 {
		t.Fatalf("no SelectMsg: %v", ms)
	}
	if got := m.Selected(); !slices.Equal(got, []string{"a", "d", "e", "f"}) {
		t.Fatalf("selected %v", got)
	}
	keys(t, m, "shift+up", "shift+up", "shift+up") // back past the start: c to d
	if got := m.Selected(); !slices.Equal(got, []string{"a", "c", "d"}) {
		t.Fatalf("a range shrinks and turns at its start: %v", got)
	}
	keys(t, m, "esc")
	if got := m.Selected(); len(got) != 0 {
		t.Fatalf("esc left %v", got)
	}
	if _, used := m.HandleKey(press("esc"), nil); used {
		t.Fatal("esc with nothing to clear was used, rather than left to the owner")
	}
	keys(t, m, "ctrl+a")
	if got := m.Selected(); len(got) != 6 {
		t.Fatalf("ctrl+a selected %v", got)
	}

	// Disabled items aren't marked.
	m = New(fruits()).Selection(SelectMultiple)
	keys(t, m, "ctrl+a")
	if got := m.Selected(); !slices.Equal(got, []string{"apple", "cherry", "d"}) {
		t.Fatalf("selected %v", got)
	}
}

func TestRangeAfterReload(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b", "c", "d")).Selection(SelectMultiple)
	keys(t, m, "space", "down", "down", "space", "shift+down") // a, then c to d
	m.SetSource(Strings("b", "c", "d"))
	keys(t, m, "shift+up")
	if m.IsSelected("a") {
		t.Fatal("extending the range brought back a, which the reload removed")
	}
	if got := m.Selected(); !slices.Equal(got, []string{"c"}) {
		t.Fatalf("selected %v", got)
	}
}

func TestAnchorGoneWithItsItem(t *testing.T) {
	t.Parallel()

	// Marking and unmarking a makes it the start of the next range, until a
	// is gone.
	m := New(Strings("a", "b", "c")).Selection(SelectMultiple)
	keys(t, m, "space", "space")
	m.SetSource(nil)
	m.SetSource(Strings("a", "b", "c"))
	keys(t, m, "end", "shift+up")
	if got := m.Selected(); !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("selected %v, want the range from c", got)
	}
}

func TestSelectOnlyWhatsThere(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b")).Selection(SelectMultiple).SetSelected("missing", "b")
	var last SelectMsg
	m.OnSelect(func(msg SelectMsg) tea.Cmd { last = msg; return nil })
	keys(t, m, "down", "space")
	if len(last.Keys) != 0 || len(m.Selected()) != 0 {
		t.Fatalf("unmarking b reported %v, selected %v", last.Keys, m.Selected())
	}
}

func TestSelectionKeysOnlyWithSelection(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b"))
	for _, k := range []string{"space", "shift+down", "ctrl+a", "esc", "left", "right"} {
		if _, used := m.HandleKey(press(k), nil); used && k != "shift+down" {
			t.Errorf("%q was used by a flat list without a selection", k)
		}
	}
}

func tree() Items {
	return Items{
		{Key: "src", Text: "src", Children: Items{
			{Key: "src/main.go", Text: "main.go"},
			{Key: "src/util", Text: "util", Children: Items{
				{Key: "src/util/strings.go", Text: "strings.go"},
			}},
		}},
		{Key: "docs", Text: "docs", Branch: true},
		{Key: "go.mod", Text: "go.mod"},
	}
}

func shown(m *Model) []string {
	var out []string
	for j := range m.Len() {
		r := m.Row(j)
		out = append(out, strings.Repeat(".", r.Depth)+r.Key)
	}
	return out
}

func TestTreeExpands(t *testing.T) {
	t.Parallel()

	m := New(tree())
	if got := shown(m); !slices.Equal(got, []string{"src", "docs", "go.mod"}) {
		t.Fatalf("shown %v", got)
	}
	ms := keys(t, m, "right")
	if e, ok := find[ExpandMsg](ms); !ok || e.Key != "src" || !e.Expanded {
		t.Fatalf("expand %+v %v", e, ok)
	}
	keys(t, m, "right", "down", "right", "right") // into src, down to util, expand util, into util
	want := []string{"src", ".src/main.go", ".src/util", "..src/util/strings.go", "docs", "go.mod"}
	if got := shown(m); !slices.Equal(got, want) {
		t.Fatalf("shown %v", got)
	}
	if got := cursorKey(m); got != "src/util/strings.go" {
		t.Fatalf("cursor on %q", got)
	}
	keys(t, m, "left") // to the parent
	if got := cursorKey(m); got != "src/util" {
		t.Fatalf("left on a leaf went to %q", got)
	}

	// Collapsing a branch with the cursor inside puts it on the branch.
	keys(t, m, "right")
	m.SetCursor("src/util/strings.go")
	m.SetExpanded("src", false)
	if got := cursorKey(m); got != "src" {
		t.Fatalf("cursor on %q", got)
	}
	m.SetExpanded("src", true)
	if e, ok := find[ExpandMsg](keys(t, m, "left")); !ok || e.Expanded {
		t.Fatalf("left on a collapsed branch: %+v %v", e, ok)
	}

	// What's expanded stays expanded with new items.
	m.SetExpanded("src", true)
	m.SetSource(tree())
	if !m.Expanded("src") || !m.Expanded("src/util") {
		t.Fatal("expansion didn't survive new data")
	}

	// A branch whose children aren't known can expand, so that the program
	// loads them.
	m.SetCursor("docs")
	if e, ok := find[ExpandMsg](keys(t, m, "enter")); !ok || e.Key != "docs" {
		t.Fatalf("enter on a lazy branch: %+v %v", e, ok)
	}
}

func TestExpandStaysInBranch(t *testing.T) {
	t.Parallel()

	// Right on an expanded branch with only a heading inside leaves the
	// cursor on the branch.
	m := New(Items{
		{Key: "a", Text: "a", Children: Items{{Text: "Heading", Inert: true}}},
		{Key: "b", Text: "b"},
	}).SetExpanded("a", true)
	keys(t, m, "right")
	if got := cursorKey(m); got != "a" {
		t.Fatalf("right went to %q", got)
	}
}

func TestExpandPastSkippedChild(t *testing.T) {
	t.Parallel()

	// The first child is expanded, but the cursor can't rest on it. The
	// cursor passes over it and its children, onto the next child.
	m := New(Items{{Key: "a", Text: "a", Children: Items{
		{Key: "a/b", Text: "b", Disabled: true, Children: Items{{Key: "a/b/c", Text: "c"}}},
		{Key: "a/d", Text: "d"},
	}}}).SkipDisabled(true).SetExpanded("a", true).SetExpanded("a/b", true)
	keys(t, m, "right")
	if got := cursorKey(m); got != "a/d" {
		t.Fatalf("right went to %q", got)
	}

	// Collapsing a branch moves the cursor out of it. This branch is one the
	// cursor can't rest on, so the cursor goes elsewhere.
	m.SetCursor("a/b/c")
	m.SetExpanded("a/b", false)
	if got := cursorKey(m); got == "a/b" {
		t.Fatal("the cursor went onto disabled b")
	}
}

func TestFilter(t *testing.T) {
	t.Parallel()

	m := New(Strings("config/fig.go", "config/cfg.go", "main.go", "readme"))
	m.Filter("cfg")
	if got := shown(m); !slices.Equal(got, []string{"config/cfg.go", "config/fig.go"}) {
		t.Fatalf("shown %v, want the best match first", got)
	}
	if got := cursorKey(m); got != "config/cfg.go" {
		t.Fatalf("cursor on %q, want the best match", got)
	}
	if got := m.Row(0).Matches; !slices.Equal(got, []int{7, 8, 9}) {
		t.Fatalf("matches %v", got)
	}
	// Changing KeepOrder reorders the rows of the current filter.
	m.KeepOrder(true)
	if got := shown(m); !slices.Equal(got, []string{"config/fig.go", "config/cfg.go"}) {
		t.Fatalf("shown %v, want the source's order", got)
	}
	m.KeepOrder(false)
	if got := shown(m); !slices.Equal(got, []string{"config/cfg.go", "config/fig.go"}) {
		t.Fatalf("shown %v, want the best match first again", got)
	}
	m.Matcher(Contains)
	if got := shown(m); !slices.Equal(got, []string{"config/cfg.go"}) {
		t.Fatalf("shown %v, with Contains", got)
	}

	// A heading stays above the matches of its group. A separator doesn't
	// stay, nor does a heading with no matches.
	m = New(fruits()).Filter("an")
	if got := shown(m); !slices.Equal(got, []string{"Fruit", "banana", "d"}) {
		t.Fatalf("shown %v", got)
	}
	m.FilterHeadings(false)
	if !slices.Equal(shown(m), []string{"banana", "d"}) {
		t.Fatalf("shown %v, without headings", shown(m))
	}
	if got := m.Matches(); got != 2 {
		t.Fatalf("%d matches, want 2", got)
	}
	m = New(fruits()).Filter("zz")
	if got := shown(m); len(got) != 0 {
		t.Fatalf("shown %v, with no matches", got)
	}
}

func TestFilterGroups(t *testing.T) {
	t.Parallel()

	src := Items{
		{Text: "Deployed", Inert: true},
		{Text: "web-api"},
		{Text: "api-gateway"},
		{Text: "worker"},
		{Text: "Staging", Inert: true},
		{Text: "api-mock"},
		{Text: "cron"},
		{Text: "Archived", Inert: true},
		{Text: "legacy"},
	}
	// The best matches go first within each group, and the groups keep their
	// order.
	m := New(src).Filter("api")
	want := []string{"Deployed", "api-gateway", "web-api", "Staging", "api-mock"}
	if got := shown(m); !slices.Equal(got, want) {
		t.Fatalf("shown %v, want %v", got, want)
	}
	if got := cursorKey(m); got != "api-gateway" {
		t.Fatalf("cursor on %q, want the first match, past its heading", got)
	}
	keys(t, m, "down", "down")
	if got := cursorKey(m); got != "api-mock" {
		t.Fatalf("cursor on %q, want it past the heading", got)
	}
	m.KeepOrder(true)
	if got := shown(m); !slices.Equal(got, []string{"Deployed", "web-api", "api-gateway", "Staging", "api-mock"}) {
		t.Fatalf("shown %v, keeping the order", got)
	}
	// Without headings, the best match goes first across the groups.
	m.KeepOrder(false).FilterHeadings(false)
	if got := shown(m); !slices.Equal(got, []string{"api-gateway", "api-mock", "web-api"}) {
		t.Fatalf("shown %v, without headings", got)
	}
}

func TestFilterTree(t *testing.T) {
	t.Parallel()

	m := New(tree()).Filter("strings")
	want := []string{"src", ".src/util", "..src/util/strings.go"}
	if got := shown(m); !slices.Equal(got, want) {
		t.Fatalf("shown %v, want the match with its ancestors", got)
	}
	if got := cursorKey(m); got != "src/util/strings.go" {
		t.Fatalf("cursor on %q, want the match, not its ancestors", got)
	}
	m.Filter("")
	if got := shown(m); !slices.Equal(got, []string{"src", "docs", "go.mod"}) {
		t.Fatalf("clearing the filter left %v expanded", got)
	}
}

func TestTypeahead(t *testing.T) {
	t.Parallel()

	// synctest gives the test a fake clock, so its pauses take no time.
	synctest.Test(t, func(t *testing.T) {
		m := New(Strings("apple", "apricot", "banana", "blueberry", "cherry")).Typeahead(true)
		if _, used := m.HandleKey(press("j"), nil); !used {
			t.Fatal("j, a key binding, wasn't used")
		}
		m.Home()

		keys(t, m, "b", "l")
		if got := cursorKey(m); got != "blueberry" {
			t.Fatalf("typing bl went to %q", got)
		}
		time.Sleep(2 * time.Second)
		keys(t, m, "a")
		if got := cursorKey(m); got != "apple" {
			t.Fatalf("after a pause, a went to %q", got)
		}
		keys(t, m, "a")
		if got := cursorKey(m); got != "apricot" {
			t.Fatalf("a again went to %q", got)
		}
		keys(t, m, "a")
		if got := cursorKey(m); got != "apple" {
			t.Fatalf("a a third time went around to %q", got)
		}

		m = New(Strings("a"))
		if _, used := m.HandleKey(press("x"), nil); used {
			t.Fatal("without typeahead, a letter was used")
		}
	})
}

func TestTypeaheadAfterBindings(t *testing.T) {
	t.Parallel()

	deleted := false
	m := New(Strings("apple", "date")).Typeahead(true).
		Keys(key.Do(key.New("test.delete", "delete", "d"), func() tea.Cmd { deleted = true; return nil }))
	keys(t, m, "d")
	if !deleted || cursorKey(m) != "apple" {
		t.Fatalf("d deleted %v, cursor on %q", deleted, cursorKey(m))
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"collection.down": {"x"}})
	if err != nil {
		t.Fatal(err)
	}
	m := New(Strings("a", "b")).Rebind(km)
	keys(t, m, "x")
	if got := cursorKey(m); got != "b" {
		t.Fatalf("rebound key went to %q", got)
	}
	if _, used := m.HandleKey(press("down"), nil); used {
		t.Fatal("the old key still works")
	}
}

func TestFocus(t *testing.T) {
	t.Parallel()

	m := New(Strings("a"))
	if !m.Focused() {
		t.Fatal("a new collection isn't focused")
	}
	m.Blur()
	if m.Focused() {
		t.Fatal("blurred, it's focused")
	}

	var f bloom.Focus
	m = New(Strings("a")).FocusFrom(&f)
	if m.Focused() {
		t.Fatal("focused, while the model's focus is elsewhere")
	}
	m.Focus()
	if !f.Is(m.ID()) || !m.Focused() {
		t.Fatal("Focus didn't move the model's focus")
	}
}

// root draws m in a w×h Root. It returns a function that draws m again and
// returns the text without styles.
func root(m bloom.Child, w, h int) (draw func() string) {
	r := bloom.New()
	draw = func() string { return ansi.Strip(r.Render(w, h, m)) }
	draw()
	return draw
}

// counting is a source that counts how many times an item is asked for.
type counting struct {
	n     int
	calls *int
}

func (c counting) Len() int { return c.n }

func (c counting) Item(i int) Item {
	*c.calls++
	return Item{Key: strconv.Itoa(i), Text: "item " + strconv.Itoa(i)}
}

func TestLaysOutOnlyInSight(t *testing.T) {
	t.Parallel()

	var calls int
	m := New(counting{n: 1_000_000, calls: &calls})
	calls = 0
	draw := root(m, 20, 5)
	if calls > 50 {
		t.Fatalf("a frame read %d items of a million to show 5", calls)
	}
	m.End()
	calls = 0
	if got := draw(); !strings.Contains(got, "item 999999") {
		t.Fatalf("end showed:\n%s", got)
	}
	if calls > 50 {
		t.Fatalf("a frame read %d items", calls)
	}
}

func TestVariableHeights(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b", "c", "d", "e")).Render(func(r Row) bloom.Child {
		if r.Key == "b" {
			return bloom.Text("b\nb\nb")
		}
		return bloom.Text(r.Item.Text)
	})
	draw := root(m, 6, 4)
	keys(t, m, "down", "down", "down")
	got := draw()
	if !strings.Contains(got, "d") || strings.Contains(got, "a") {
		t.Fatalf("a row three lines tall scrolled as little as it could:\n%s", got)
	}
}

func TestRowState(t *testing.T) {
	t.Parallel()

	m := New(fruits())
	keys(t, m, "down")
	r, _ := m.Cursor()
	if want := style.Selected | style.Focus | style.Disabled; r.State() != want {
		t.Fatalf("state %v, want %v", r.State(), want)
	}
	m.Blur()
	if r = m.Row(1); r.State() != 0 {
		t.Fatalf("state %v of a row without the cursor", r.State())
	}
}

func TestFilterExpandsMatchedBranch(t *testing.T) {
	t.Parallel()

	m := New(tree()).Filter("src")
	if got := shown(m); !slices.Equal(got, []string{"src"}) {
		t.Fatalf("shown %v", got)
	}
	keys(t, m, "right")
	want := []string{"src", ".src/main.go", ".src/util"}
	if got := shown(m); !slices.Equal(got, want) {
		t.Fatalf("expanded while filtering, shown %v", got)
	}
	keys(t, m, "left")
	if got := shown(m); !slices.Equal(got, []string{"src"}) {
		t.Fatalf("collapsed while filtering, shown %v", got)
	}
}

func TestFilterMatchesUnderExpandedMatch(t *testing.T) {
	t.Parallel()

	// src matches and is expanded, so all its children show. util is one of
	// them and is collapsed, but it still shows the match under it.
	m := New(tree()).SetExpanded("src", true).Filter("s")
	want := []string{"src", ".src/main.go", ".src/util", "..src/util/strings.go", "docs"}
	if got := shown(m); !slices.Equal(got, want) {
		t.Fatalf("shown %v, want %v", got, want)
	}
	if r := m.Row(3); len(r.Matches) == 0 || r.Ancestor {
		t.Fatalf("strings.go: matches %v, ancestor %v", r.Matches, r.Ancestor)
	}
	if m.Row(1).Ancestor || m.Row(2).Ancestor {
		t.Fatal("children of an expanded match are drawn as ancestors")
	}
	// util is now shown only for the match under it, so it's an ancestor.
	m.SetExpanded("src", false).Filter("strings")
	if !m.Row(1).Ancestor {
		t.Fatalf("util, shown for strings.go, isn't drawn as an ancestor: %v", shown(m))
	}
}

func TestFilterCollapsesUnderExpandedMatch(t *testing.T) {
	t.Parallel()

	m := New(tree()).SetExpanded("src", true).SetExpanded("src/util", true).Filter("src")
	m.SetCursor("src/util")
	keys(t, m, "left")
	if got := shown(m); !slices.Equal(got, []string{"src", ".src/main.go", ".src/util"}) {
		t.Fatalf("left on util, expanded under a match, left %v", got)
	}

	// A heading inside an expanded match also stays above the items after
	// it. A separator doesn't stay.
	m = New(Items{{Key: "a", Text: "a", Children: Items{{Text: "Heading", Inert: true}, {Key: "a/b", Text: "b"}, {Inert: true}}}})
	m.SetExpanded("a", true).Filter("a")
	if got := shown(m); !slices.Equal(got, []string{"a", ".Heading", ".a/b"}) {
		t.Fatalf("shown %v", got)
	}
	m.FilterHeadings(false)
	if !slices.Equal(shown(m), []string{"a", ".a/b"}) {
		t.Fatalf("shown %v, without headings", shown(m))
	}
}

func TestFilterKeepsMatchesOpen(t *testing.T) {
	t.Parallel()

	// The filter opened util to show strings.go. Enter can't collapse it,
	// and sends no message that it did.
	m := New(tree()).Filter("strings")
	m.SetCursor("src/util")
	if _, ok := find[ExpandMsg](keys(t, m, "enter")); ok || !m.Row(1).Expanded {
		t.Fatalf("enter on util, open for a match: shown %v", shown(m))
	}
}

func TestBlurredTakesNoKeys(t *testing.T) {
	t.Parallel()

	// A collection that keeps its own focus takes the keys the Root routes
	// to it only while it's focused.
	m := New(Strings("alpha", "bravo"))
	r := bloom.New()
	r.Render(20, 2, m)
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	r.Key(down)
	if row, _ := m.Cursor(); row.Key != "bravo" {
		t.Fatalf("focused, the cursor is on %q, want bravo", row.Key)
	}
	m.Blur()
	r.Render(20, 2, m)
	m.Home()
	r.Render(20, 2, m)
	r.Key(down)
	if row, _ := m.Cursor(); row.Key != "alpha" {
		t.Fatalf("blurred, a key moved the cursor to %q", row.Key)
	}
}

// TestRenderUnder checks that what's drawn under a row lines up with the
// row's content, with a tree's guides carried on beside it.
func TestRenderUnder(t *testing.T) {
	t.Parallel()

	src := Items{
		{Text: "src", Children: Items{{Text: "a.go"}, {Text: "b.go"}}},
		{Text: "docs"},
	}
	st := DefaultStyles(style.Default().Scope)
	st.Guide = GuideLines
	m := New(src).Styles(st).HideScrollbar(true).RenderUnder(func(r Row) bloom.Child {
		if r.Item.Text == "docs" {
			return nil
		}
		return bloom.Text("under " + r.Item.Text)
	})
	m.SetExpanded("src", true)
	var got []string
	for line := range strings.SplitSeq(ansi.Strip(bloom.Render(24, 8, m)), "\n") {
		if line = strings.TrimRight(line, " "); line != "" {
			got = append(got, line)
		}
	}
	want := []string{
		"▎ ▾ src",
		"  │ under src",
		"  ├── a.go",
		"  │   under a.go",
		"  └── b.go",
		"      under b.go",
		"    docs",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestRenderInert checks that a program can draw the headings, from the edge of
// the row, and leave the separators to the collection.
func TestRenderInert(t *testing.T) {
	t.Parallel()

	m := New(Items{{Text: "one", Inert: true}, {Text: "a"}, {Key: "line", Inert: true}, {Text: "b"}}).
		HideScrollbar(true).
		RenderInert(func(r Row) bloom.Child {
			if r.Item.Text == "" {
				return nil
			}
			return bloom.Text("# " + r.Item.Text + "\n#")
		})
	got := strings.Split(ansi.Strip(bloom.Render(6, 5, m)), "\n")
	for i := range got {
		got[i] = strings.TrimRight(got[i], " ")
	}
	if want := []string{"# one", "#", "▎ a", "──────", "  b"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestCursorRect checks where the cursor's row is said to be, with a gap
// between rows, and that it's nowhere once it's scrolled out of sight.
func TestCursorRect(t *testing.T) {
	t.Parallel()

	m := New(Strings("a", "b", "c", "d", "e", "f", "g", "h")).Free(true)
	m.StylesFunc(func(sc style.Scope) Styles { return StylesFor(sc, Bar, Comfortable) })
	if _, ok := m.CursorRect(nil); ok {
		t.Error("it has a place before it's drawn")
	}
	m.SetCursor("b")
	ui := bloom.New()
	ui.Render(20, 6, bloom.Column(bloom.Fixed(1, nil), bloom.Fill(m)))
	if r, ok := m.CursorRect(ui.Frame()); !ok || r.Min.Y != 3 || r.Dy() != 1 || r.Min.X != 0 {
		t.Errorf("got %v, %v, want the row on line 3", r, ok)
	}
	m.ScrollTo(3, ui.Frame())
	ui.Render(20, 6, bloom.Column(bloom.Fixed(1, nil), bloom.Fill(m)))
	if r, ok := m.CursorRect(ui.Frame()); ok {
		t.Errorf("got %v for a row out of sight", r)
	}
}
