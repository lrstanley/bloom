// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package list

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback/blank"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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

// last returns the last message of type T in ms.
func last[T any](ms []tea.Msg) (T, bool) {
	slices.Reverse(ms)
	return find[T](ms)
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
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

// ui is a list drawn on screen in a Root, which routes its keys.
type ui struct {
	t    *testing.T
	root *bloom.Root
	m    *Model
}

func newUI(t *testing.T, m *Model, opts ...bloom.Option) *ui {
	t.Helper()
	u := &ui{t: t, root: bloom.New(opts...), m: m}
	u.draw()
	return u
}

func (u *ui) draw() string { return u.root.Render(40, 10, u.m) }

// keys presses each key in turn through the Root, and draws the list after
// each. It returns the messages that result.
func (u *ui) keys(ks ...string) []tea.Msg {
	u.t.Helper()
	var out []tea.Msg
	for _, k := range ks {
		cmd, _ := u.root.Key(press(k))
		out = append(out, msgs(cmd)...)
		u.draw()
	}
	return out
}

func services() Items {
	return Items{
		Heading("Deployed"),
		{Key: "gw", Title: "api-gateway", Detail: "ok · 12 replicas", Hint: "v2.4.1"},
		{Key: "router", Title: "apps-router", Hint: "v1.9.0", Badge: "new", Tone: style.Info},
		{Key: "ledger", Title: "ledger-sync", Detail: "degraded · 3/5 ready"},
		Separator(),
		Heading("Staging"),
		{Key: "mock", Title: "api-mock", Disabled: true, Reason: "read-only"},
		{Key: "drop", Title: "drop-tables", Danger: true, Hint: "d"},
	}
}

func cursorKey(m *Model) string {
	_, k, _ := m.Cursor()
	return k
}

func TestFilterTyping(t *testing.T) {
	t.Parallel()

	u := newUI(t, New(services()))
	if got := cursorKey(u.m); got != "gw" {
		t.Fatalf("starts on %q, want the first item, past the heading", got)
	}
	// / opens the filter. Keys that type text then go to it, even those the
	// rows bind, such as j and space. The arrows still move the cursor.
	u.keys("/", "a", "p", "j")
	if !u.m.Filtering() || u.m.Query() != "apj" {
		t.Fatalf("filtering %v, query %q", u.m.Filtering(), u.m.Query())
	}
	u.keys("backspace")
	if shown, total := u.m.Matched(); shown != 3 || total != 5 {
		t.Fatalf("matched %d of %d, want 3 of 5", shown, total)
	}
	if got := cursorKey(u.m); got != "gw" {
		t.Fatalf("cursor on %q, want the first match", got)
	}
	u.keys("down")
	if got := cursorKey(u.m); got != "router" || u.m.Query() != "ap" {
		t.Fatalf("down: cursor on %q, query %q", got, u.m.Query())
	}

	// Enter applies the filter. The filter stays, and the keys move through
	// the rows again.
	if ms := u.keys("enter"); len(ms) != 0 || u.m.Filtering() || u.m.Query() != "ap" {
		t.Fatalf("enter: filtering %v, query %q, sent %v", u.m.Filtering(), u.m.Query(), ms)
	}
	u.keys("k")
	if got := cursorKey(u.m); got != "gw" {
		t.Fatalf("k, with the filter applied, left the cursor on %q", got)
	}
	// Enter activates now, and esc clears the filter.
	if msg, ok := find[ActivateMsg](u.keys("enter")); !ok || msg.Key != "gw" || msg.ID != u.m.ID() || msg.Item.Hint != "v2.4.1" {
		t.Fatalf("enter, on the rows: %+v %v", msg, ok)
	}
	u.keys("esc")
	if u.m.Query() != "" || u.m.Len() != len(services()) {
		t.Fatalf("esc: query %q, %d rows", u.m.Query(), u.m.Len())
	}
}

func TestFilterEscWhileTyping(t *testing.T) {
	t.Parallel()

	u := newUI(t, New(services()))
	u.keys("/", "l", "e", "esc")
	if u.m.Filtering() || u.m.Query() != "" {
		t.Fatalf("esc while typing: filtering %v, query %q", u.m.Filtering(), u.m.Query())
	}
	// Home moves the caret while typing, and the cursor afterwards.
	u.keys("down", "down")
	u.keys("/", "home")
	if got := cursorKey(u.m); got != "ledger" {
		t.Fatalf("home, typing, moved the cursor to %q", got)
	}
}

func TestFilterKeepsGroups(t *testing.T) {
	t.Parallel()

	m := New(services()).Filter("a")
	var got []string
	for j := range m.Len() {
		got = append(got, m.Collection().Row(j).Key)
	}
	// The best matches go first in each group, under its heading.
	if !slices.Contains(got, "Deployed") || !slices.Contains(got, "Staging") || slices.Contains(got, "") {
		t.Fatalf("shown %v, want both headings, and no separator", got)
	}
	m.FilterHeadings(false)
	if m.Collection().Row(0).Item.Inert {
		t.Fatal("a heading shows with FilterHeadings off")
	}
}

func TestNotFilterable(t *testing.T) {
	t.Parallel()

	m := New(services()).Filterable(false)
	u := newUI(t, m)
	u.keys("/")
	if m.Filtering() {
		t.Fatal("/ opened the filter, with Filterable off")
	}
	m.Typeahead(true)
	u.draw()
	u.keys("l")
	if got := cursorKey(m); got != "ledger" {
		t.Fatalf("typing ahead to l: on %q", got)
	}
}

func TestSelection(t *testing.T) {
	t.Parallel()

	m := New(services()).Selection(SelectMultiple)
	u := newUI(t, m)
	msg, ok := last[SelectMsg](u.keys("space", "down", "space"))
	if !ok || !slices.Equal(msg.Keys, []string{"gw", "router"}) || msg.ID != m.ID() {
		t.Fatalf("select: %+v %v", msg, ok)
	}
	if got := m.sh.Count(); got != "2 selected" {
		t.Fatalf("count %q", got)
	}
	// Marks and their count stay while there's a filter.
	u.keys("/", "l", "e", "enter")
	if got := m.sh.Count(); got != "2 selected" || !m.IsSelected("gw") {
		t.Fatalf("count %q, filtered", got)
	}
	m.SetSource(services()[:2])
	if got := m.sh.Count(); got != "1 selected" {
		t.Fatalf("count %q, once router is gone", got)
	}
	// The counts are of the new source.
	if shown, total := m.Matched(); shown != 0 || total != 1 {
		t.Fatalf("matched %d of %d, filtered, in the new source", shown, total)
	}
	m.ClearFilter()
	if m.Len() != 2 {
		t.Fatalf("%d rows unfiltered", m.Len())
	}
	if shown, total := m.Matched(); shown != 1 || total != 1 {
		t.Fatalf("matched %d of %d, unfiltered, in the new source", shown, total)
	}
	m.Selection(SelectSingle)
	if got := m.sh.Count(); got != "" {
		t.Fatalf("count %q, in a single selection", got)
	}
}

func TestInfo(t *testing.T) {
	t.Parallel()

	m := New(services()).Title("Services").Info("3 of 9")
	top := func() string {
		line, _, _ := strings.Cut(ansi.Strip(bloom.Render(30, 8, m)), "\n")
		return strings.TrimRight(line, " ")
	}
	if got := top(); !strings.HasPrefix(got, "Services") || !strings.HasSuffix(got, "3 of 9") {
		t.Errorf("the title's line is %q, without the info", got)
	}
	m.Selection(SelectMultiple).SetSelected("gw")
	if got := top(); !strings.HasSuffix(got, "1 selected") {
		t.Errorf("the title's line is %q, without the count", got)
	}
	m.HideCount(true)
	if got := top(); !strings.HasSuffix(got, "3 of 9") {
		t.Errorf("the title's line is %q, without the info", got)
	}
	// With nothing to show, the line is left out.
	m.Title("").Info("")
	if got := top(); got != "  Deployed" {
		t.Errorf("the first line is %q, want the first heading", got)
	}
}

func TestInert(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		item Item
		want bool
	}{
		"heading":       {Heading("Staging"), true},
		"separator":     {Separator(), true},
		"item":          {Item{Title: "api"}, false},
		"disabled item": {Item{Title: "api", Disabled: true}, false},
	} {
		if got := tt.item.Inert(); got != tt.want {
			t.Errorf("%s: Inert() = %v, want %v", name, got, tt.want)
		}
	}
}

func TestSelectSpaceTypesInFilter(t *testing.T) {
	t.Parallel()

	m := New(services()).Selection(SelectMultiple)
	u := newUI(t, m)
	u.keys("/", "a", "space")
	if len(m.Selected()) != 0 || m.sh.Filter.Value() != "a " {
		t.Fatalf("space while typing: selected %v, value %q", m.Selected(), m.sh.Filter.Value())
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()

	var moved, activated []string
	m := New(services()).
		OnMove(func(e Event) tea.Cmd { moved = append(moved, e.Item.Title); return nil }).
		OnActivate(func(e Event) tea.Cmd { activated = append(activated, e.Key); return nil })
	u := newUI(t, m)
	u.keys("down", "enter")
	if !slices.Equal(moved, []string{"apps-router"}) || !slices.Equal(activated, []string{"router"}) {
		t.Fatalf("moved %v, activated %v", moved, activated)
	}
	// A disabled item isn't activated.
	m.SetCursor("mock")
	u.keys("enter")
	if len(activated) != 1 {
		t.Fatalf("activated %v", activated)
	}
}

func TestSharedFocus(t *testing.T) {
	t.Parallel()

	// With the model's focus, the list must look like a list that keeps its
	// own focus. It looks focused or blurred as the model's focus reaches
	// it, without the program doing anything.
	like := func(focused, filtering bool) string {
		ref := New(services())
		if filtering {
			ref.OpenFilter().Filter("x")
		}
		if !focused {
			ref.Blur()
		}
		return bloom.New().Render(40, 10, ref)
	}

	var focus bloom.Focus
	m := New(services()).SetID("svc").FocusFrom(&focus)
	u := newUI(t, m, bloom.WithFocus(&focus))
	if m.Focused() || u.draw() != like(false, false) {
		t.Fatal("drawn focused before the focus is on it")
	}
	u.keys("down")
	if got := cursorKey(m); got != "gw" {
		t.Fatalf("down, unfocused, moved to %q", got)
	}
	focus.Set("svc")
	if u.draw() != like(true, false) {
		t.Fatal("the rows don't look focused with the list")
	}
	u.keys("down")
	if got := cursorKey(m); got != "router" {
		t.Fatalf("down, focused: on %q", got)
	}
	u.keys("/", "x")
	if m.Query() != "x" {
		t.Fatalf("query %q", m.Query())
	}
	m.SetCursor("gw")
	if v := u.root.ViewSize(40, 10, m); v.Cursor == nil {
		t.Fatal("no caret in the open filter")
	}

	// When the focus leaves, the open filter and the rows stop looking
	// focused, and the caret goes away. Pasted text no longer goes to the
	// filter.
	focus.Clear()
	if u.draw() != like(false, true) {
		t.Fatal("the filter or the rows look focused once the list lost it")
	}
	if v := u.root.ViewSize(40, 10, m); v.Cursor != nil {
		t.Fatal("the caret shows in the filter of a list without focus")
	}
	if _, used := m.Update(tea.PasteMsg{Content: "y"}, nil); used || m.Query() != "x" {
		t.Fatalf("a paste reached the filter of a list without focus: %q", m.Query())
	}
	focus.Set("svc")
	if u.draw() != like(true, true) {
		t.Fatal("the filter doesn't look focused again with the list")
	}
}

func TestOwnRouting(t *testing.T) {
	t.Parallel()

	// A program that routes keys itself gives them to HandleKey.
	m := New(services())
	for _, k := range []string{"/", "l", "e", "enter", "enter"} {
		m.HandleKey(press(k), nil)
	}
	if m.Query() != "le" || m.Filtering() {
		t.Fatalf("query %q, filtering %v", m.Query(), m.Filtering())
	}
	cmd, used := m.HandleKey(press("enter"), nil)
	if msg, ok := find[ActivateMsg](msgs(cmd)); !used || !ok || msg.Key != "ledger" {
		t.Fatalf("enter: %+v %v", msg, ok)
	}
	if _, pasted := m.Update(tea.PasteMsg{Content: "x"}, nil); pasted {
		t.Fatal("a paste was used without the filter open")
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	var km key.Map
	if err := km.Set(map[string][]string{"list.filter": {"f"}, "collection.down": {"n"}}); err != nil {
		t.Fatal(err)
	}
	m := New(services()).Rebind(&km)
	u := newUI(t, m)
	u.keys("n")
	if got := cursorKey(m); got != "router" {
		t.Fatalf("n: on %q", got)
	}
	u.keys("/")
	if m.Filtering() {
		t.Fatal("/ opened the filter, rebound to f")
	}
	u.keys("f", "n")
	if !m.Filtering() || m.Query() != "n" {
		t.Fatalf("f n: filtering %v, query %q", m.Filtering(), m.Query())
	}

	// A keymap that's changed later, for example from a settings screen,
	// rebinds the rows' keys too.
	u.keys("esc")
	if err := km.Set(map[string][]string{"list.filter": {"f"}, "collection.down": {"m"}}); err != nil {
		t.Fatal(err)
	}
	u.draw()
	m.SetCursor("gw")
	u.keys("m")
	if got := cursorKey(m); got != "router" {
		t.Fatalf("m, rebound later: on %q", got)
	}
}

func TestDetailLines(t *testing.T) {
	t.Parallel()

	long := Items{{Key: "n", Title: "notifier", Detail: "degraded: three of five replicas ready, two crash looping"}}
	for _, c := range []struct{ n, lines int }{{0, 1}, {1, 2}, {2, 3}, {9, 4}} {
		m := New(long).DetailLines(c.n)
		got := strings.Count(strings.TrimRight(ansi.Strip(bloom.Render(24, 8, m)), " \n"), "\n") + 1
		if got != c.lines {
			t.Fatalf("DetailLines(%d): %d lines, want %d:\n%s", c.n, got, c.lines, ansi.Strip(bloom.Render(24, 8, m)))
		}
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	var seen []Row
	m := New(services()).Filter("ap").Render(func(r Row) bloom.Child {
		seen = append(seen, r)
		return bloom.Text(r.Item.Hint)
	})
	bloom.Render(40, 10, m)
	if len(seen) == 0 || seen[0].Item.Key != "gw" || !seen[0].Cursor || len(seen[0].Matches) != 2 {
		t.Fatalf("rows drawn: %+v", seen)
	}
	if got := ansi.Strip(bloom.Render(40, 10, m)); !strings.Contains(got, "v2.4.1") || strings.Contains(got, "api-gateway") {
		t.Fatalf("drawn:\n%s", got)
	}
}

func TestScrollbarOnBorder(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope
	var many Items
	for i := range 30 {
		many = append(many, Item{Title: "item " + strconv.Itoa(i)})
	}
	lastCol := func(m *Model) string {
		var out strings.Builder
		for line := range strings.SplitSeq(ansi.Strip(bloom.Render(20, 8, m)), "\n") {
			r := []rune(line)
			out.WriteRune(r[len(r)-1])
		}
		return out.String()
	}
	// In a box, the thumb is on the right border.
	if got := lastCol(New(many).Styles(DefaultStyles(sc)).Boxed(true)); !strings.HasPrefix(got, "╮┃") || !strings.HasSuffix(got, "│╯") {
		t.Fatalf("the border, down: %q", got)
	}
	// With the filter open, the thumb is beside the items, below the
	// filter's line.
	if got := lastCol(New(many).Styles(DefaultStyles(sc)).Boxed(true).OpenFilter()); !strings.HasPrefix(got, "╮│┃") {
		t.Fatalf("the border by the filter, down: %q", got)
	}
	// Without a box, the thumb is in the last column. When hidden, it is in
	// neither place.
	if got := lastCol(New(many).Styles(DefaultStyles(sc))); !strings.HasPrefix(got, "┃") {
		t.Fatalf("the last column, down: %q", got)
	}
	if got := lastCol(New(many).Styles(DefaultStyles(sc)).Boxed(true).HideScrollbar(true)); strings.Contains(got, "┃") {
		t.Fatalf("the border, hidden: %q", got)
	}
}

func TestOwnFocusInPane(t *testing.T) {
	t.Parallel()

	// A list that keeps its own focus looks focused only while the pane it's
	// in has the model's focus. That goes for both its frame and its rows.
	sc := style.Default().Scope
	inPane := func(m *Model, focused bool) string {
		var f bloom.Focus
		if focused {
			f.Set("pane")
		}
		r := bloom.New(bloom.WithFocus(&f))
		return r.Render(40, 10, bloom.Box(lipgloss.NewStyle(), m).ID("pane").Focusable())
	}
	focused := New(services()).Styles(DefaultStyles(sc)).Boxed(true)
	blurred := New(services()).Styles(DefaultStyles(sc)).Boxed(true)
	blurred.Blur()
	if inPane(focused, true) == inPane(blurred, true) {
		t.Fatal("focused and blurred look the same")
	}
	if inPane(focused, false) != inPane(blurred, true) {
		t.Fatal("drawn focused in a pane without the focus")
	}
}

// TestEmptyView checks a view with a button in place of the rows. Its key works
// while the list has the focus, but not while the filter is typed in, and the
// focus is still on the list once the rows are back.
func TestEmptyView(t *testing.T) {
	t.Parallel()

	var focus bloom.Focus
	m := New(nil).FocusFrom(&focus).Empty("Nothing yet", "")
	opened := 0
	none := blank.New(blank.Empty, "No services").
		Action("New", key.New("t.new", "new", "n"), func() tea.Cmd { opened++; return nil })
	noMatch := blank.New(blank.NoResults, "").
		Action("Clear", key.New("t.clear", "clear", "x"), func() tea.Cmd { m.ClearFilter(); return nil })
	m.EmptyView(func(query string) bloom.Child {
		switch query {
		case "":
			return none
		case "plain":
			return nil
		}
		return noMatch.Title("No " + query)
	})
	m.Focus()
	u := newUI(t, m, bloom.WithFocus(&focus))

	if got := ansi.Strip(u.draw()); !strings.Contains(got, "No services") || strings.Contains(got, "Nothing yet") {
		t.Errorf("without items, it shows:\n%s", got)
	}
	u.keys("n")
	focus.Clear()
	u.draw()
	u.keys("n")
	if opened != 1 {
		t.Errorf("the view's key ran %d times, want once, with the list focused", opened)
	}

	m.SetSource(services()).Focus()
	u.draw()
	u.keys("/", "z", "x")
	if got := ansi.Strip(u.draw()); m.Query() != "zx" || !strings.Contains(got, "No zx") {
		t.Errorf("typed zx, and the query is %q in:\n%s", m.Query(), got)
	}
	u.keys("enter", "x", "down")
	if m.Query() != "" || !m.Focused() || cursorKey(m) != "router" {
		t.Errorf("cleared by its key: query %q, focused %v, cursor on %q", m.Query(), m.Focused(), cursorKey(m))
	}

	m.Filter("plain")
	if got := ansi.Strip(u.draw()); !strings.Contains(got, "Nothing matches plain") {
		t.Errorf("a nil view doesn't leave the text:\n%s", got)
	}
}

func TestSticky(t *testing.T) {
	t.Parallel()

	src := Items{Heading("ONE")}
	for i := range 8 {
		src = append(src, Item{Key: "a" + strconv.Itoa(i), Title: "a" + strconv.Itoa(i)})
	}
	src = append(src, Heading("TWO"))
	for i := range 12 {
		src = append(src, Item{Key: "b" + strconv.Itoa(i), Title: "b" + strconv.Itoa(i)})
	}
	top := func(u *ui) string {
		line, _, _ := strings.Cut(ansi.Strip(u.draw()), "\n")
		return strings.TrimSpace(strings.TrimRight(line, " █│┃"))
	}
	for _, on := range []bool{false, true} {
		m := New(src).Sticky(on)
		u := newUI(t, m)
		u.keys("end")
		if got := top(u) == "TWO"; got != on {
			t.Errorf("Sticky(%v): TWO on the first row is %v:\n%s", on, got, ansi.Strip(u.draw()))
		}
		// Moving up never leaves the cursor beneath the heading.
		for range 19 {
			u.keys("up")
			if !strings.Contains(ansi.Strip(u.draw()), cursorKey(m)) {
				t.Fatalf("Sticky(%v): the cursor, on %s, is out of sight:\n%s", on, cursorKey(m), ansi.Strip(u.draw()))
			}
		}
	}
}
