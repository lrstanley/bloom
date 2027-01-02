// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"slices"
	"strings"
	"testing"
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
	switch msg := cmd().(type) {
	case nil:
		return nil
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, msgs(c)...)
		}
		return out
	default:
		return []tea.Msg{msg}
	}
}

// find returns the first message of type T in ms.
func find[T any](t *testing.T, ms []tea.Msg) T {
	t.Helper()
	for _, m := range ms {
		if v, ok := m.(T); ok {
			return v
		}
	}
	var zero T
	t.Fatalf("no %T in %v", zero, ms)
	return zero
}

func press(s string) tea.KeyPressMsg {
	codes := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "end": tea.KeyEnd,
	}
	if c, ok := codes[s]; ok {
		return tea.KeyPressMsg{Code: c}
	}
	if s == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

// ui is a grid of cards on screen in a Root, which routes its keys.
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

func (u *ui) draw() string { return ansi.Strip(u.root.Render(80, 24, u.m)) }

// keys presses each key in turn, and draws the cards after each. It returns the
// messages that result.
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

func (u *ui) on(want string) {
	u.t.Helper()
	if got := cursorKey(u.m); got != want {
		u.t.Fatalf("the cursor is on %q, want %q", got, want)
	}
}

func cursorKey(m *Model) string {
	_, k, _ := m.Cursor()
	return k
}

// services are three to a line at 80 cells: gw, auth and billing, then mock on a
// line of its own, and two more in another group.
func services() Items {
	run := Badge{Text: "● running", Tone: style.Success}
	return Items{
		Heading("Production"),
		{Key: "gw", Title: "api-gateway", Meta: "eu-west · 3 pods", Badges: []Badge{run, {Text: "new", Tone: style.Info}}},
		{Key: "auth", Title: "auth-service", Meta: "eu-west · 2 pods", Badges: []Badge{run}},
		{Key: "billing", Title: "billing-worker-of-the-ledger", Meta: "us-east · 1 pod · restarted 4m ago, out of memory", Badges: []Badge{{Text: "▲ degraded", Tone: style.Warning}}},
		{Key: "mock", Title: "api-mock", Meta: "eu-west", Disabled: true, Reason: "read-only"},
		Heading("Staging"),
		{Key: "web", Title: "web-next", Meta: "eu-west · 2 pods"},
		{Key: "drop", Title: "drop-tables", Danger: true},
	}
}

// actionMsg says which action ran on which item.
type actionMsg struct{ action, key string }

func action(id, k string) Action {
	return Action{
		Key: key.New("test."+id, id, k),
		Run: func(e Event) tea.Cmd { return func() tea.Msg { return actionMsg{id, e.Key} } },
	}
}

func TestMoves(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(services()))
	u.on("gw") // past the heading
	e := find[MoveMsg](t, u.keys("right"))
	if e.Key != "auth" || e.ID != u.m.ID() || e.Index != 2 || e.Item.Title != "auth-service" {
		t.Errorf("moved with %+v", e)
	}
	u.keys("down")
	u.on("mock") // the only card on its line
	u.keys("down")
	u.on("drop") // back to the second column, past the heading
	u.keys("left", "left")
	u.on("mock")
	if e := find[ActivateMsg](t, u.keys("up", "enter")); e.Key != "gw" {
		// Left and right set the column to come back to.
		t.Errorf("activated %q", e.Key)
	}
}

func TestCardWidth(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ least, most, w, across int }{
		{24, 0, 80, 3},
		{24, 0, 30, 1},
		{40, 0, 80, 1},
		{0, 0, 80, 1},
		{10, 12, 80, 7},
	} {
		src := make(Items, 20)
		for i := range src {
			src[i].Title = string(rune('a' + i))
		}
		m := New(src).CardWidth(tt.least, tt.most)
		first, _, _ := strings.Cut(ansi.Strip(bloom.Render(tt.w, 12, m)), "\n")
		if got := strings.Count(first, "╭") + strings.Count(first, "┏"); got != tt.across {
			t.Errorf("CardWidth(%d, %d) has %d cards across %d cells, want %d", tt.least, tt.most, got, tt.w, tt.across)
		}
	}
}

func TestActions(t *testing.T) {
	t.Parallel()
	edit, logs := action("edit", "e"), action("logs", "o")
	logs.When = func(e Event) bool { return e.Key != "auth" }
	u := newUI(t, New(services()).Actions(edit, logs))

	if got := u.draw(); !strings.Contains(got, "enter open  e edit") || strings.Contains(got, "o logs") {
		t.Errorf("want the actions that fit on the card, got\n%s", got)
	}
	if got := find[actionMsg](t, u.keys("o")); got != (actionMsg{"logs", "gw"}) {
		t.Errorf("o ran %v", got)
	}
	// An action that an item doesn't have does nothing, and isn't listed.
	if got := u.keys("right", "o"); len(got) != 1 {
		t.Errorf("only the move sends a message, got %v", got)
	}
	listed := func(id string) bool {
		for _, sc := range u.root.Bindings() {
			for _, b := range sc.Bindings {
				if b.Binding.ID == id && b.Active {
					return true
				}
			}
		}
		return false
	}
	if listed("test.logs") || !listed("test.edit") {
		t.Errorf("help lists logs: %v, and edit: %v", listed("test.logs"), listed("test.edit"))
	}
	// A disabled item has none.
	u.keys("down")
	u.on("mock")
	if got := u.keys("e"); len(got) != 0 {
		t.Errorf("e ran %v on a disabled item", got)
	}
	if got := u.draw(); strings.Contains(got, "e edit") {
		t.Errorf("a disabled card shows actions:\n%s", got)
	}
}

// The letters of actions are typed into the open filter, and the card doesn't
// offer their keys then.
func TestActionsWhileFiltering(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(services()).Actions(action("edit", "e")))
	ran := func(m tea.Msg) bool { _, ok := m.(actionMsg); return ok }
	if got := u.keys("/", "e"); slices.ContainsFunc(got, ran) || u.m.Query() != "e" {
		t.Fatalf("typed e, and got %v, with the query %q", got, u.m.Query())
	}
	if got := u.draw(); strings.Contains(got, "e edit") {
		t.Errorf("the card shows keys that are typed instead:\n%s", got)
	}
	u.keys("enter")
	if got := find[actionMsg](t, u.keys("e")); got.action != "edit" {
		t.Errorf("e ran %v once the filter was applied", got)
	}
}

// A grid keeps its place while the cursor moves over it: no line changes its
// height for the actions.
func TestActionsKeepTheirLine(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(services()).Actions(action("edit", "e")))
	at := func() []int {
		var ys []int
		for y, l := range strings.Split(u.draw(), "\n") {
			if strings.ContainsAny(l, "╭┏") {
				ys = append(ys, y)
			}
		}
		return ys
	}
	want := at()
	for _, k := range []string{"right", "right", "down", "down", "right"} {
		u.keys(k)
		if got := at(); !slices.Equal(got, want) {
			t.Fatalf("after %s, the cards are at %v, not %v", k, got, want)
		}
	}
}

func TestSelection(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(services()).Selection(SelectMultiple).Title("Services"))
	if got := find[SelectMsg](t, u.keys("space")); !slices.Equal(got.Keys, []string{"gw"}) {
		t.Errorf("selected %v", got.Keys)
	}
	u.keys("right", "space")
	if got := u.draw(); strings.Count(got, "[x]") != 2 || !strings.Contains(got, "2 selected") {
		t.Errorf("want two checks and a count, got\n%s", got)
	}
	u.m.Selection(SelectSingle)
	u.keys("enter")
	if got := u.draw(); strings.Count(got, "✓") != 1 || strings.Contains(got, "[ ]") {
		t.Errorf("want one check, got\n%s", got)
	}
}

func TestFilter(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(services()).NoMatch("No services match"))
	u.keys("/", "w", "e", "b")
	u.on("web")
	if got := u.draw(); !strings.Contains(got, "1 of 6") || strings.Contains(got, "auth-service") {
		t.Errorf("filtered to\n%s", got)
	}
	u.keys("z", "z")
	if got := u.draw(); !strings.Contains(got, "No services match webzz") {
		t.Errorf("without a match, got\n%s", got)
	}
	u.keys("esc")
	if u.m.Filtering() || u.m.Query() != "" {
		t.Error("esc didn't clear the filter")
	}
}

func TestMetaLines(t *testing.T) {
	t.Parallel()
	m := New(Items{{Title: "a", Meta: "one two three four five six seven eight"}}).CardWidth(16, 16)
	for n, want := range map[int][]string{1: {"one two thr…"}, 2: {"one two", "three four …"}, 9: {"one two", "three four", "five six", "seven eight"}} {
		got := ansi.Strip(bloom.Render(20, 9, m.MetaLines(n)))
		for _, l := range want {
			if !strings.Contains(got, "┃ "+l) {
				t.Errorf("%d lines: want %q in\n%s", n, l, got)
			}
		}
		if h := strings.Count(got, "┃") / 2; h != len(want)+1 {
			t.Errorf("%d lines: the card has %d lines", n, h)
		}
	}
}

// Cards side by side are as tall as the tallest.
func TestEvenLines(t *testing.T) {
	t.Parallel()
	got := ansi.Strip(bloom.Render(30, 6, New(Items{{Title: "a"}, {Title: "b", Meta: "x"}}).CardWidth(10, 10)))
	lines := strings.Split(got, "\n")
	if !strings.Contains(lines[3], "┗") || !strings.Contains(lines[3], "╰") {
		t.Errorf("the cards don't end on one line:\n%s", got)
	}
}

func TestSetSource(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(services()).Selection(SelectMultiple).SetSelected("web", "gw"))
	u.m.SetCursor("web")
	u.m.SetSource(services()[5:])
	u.draw()
	u.on("web")
	if got := u.m.Selected(); !slices.Equal(got, []string{"web"}) {
		t.Errorf("selected %v", got)
	}
	if shown, total := u.m.Matched(); shown != 2 || total != 2 {
		t.Errorf("matched %d of %d", shown, total)
	}
	u.m.SetSource(nil)
	if got := u.draw(); !strings.Contains(got, "Nothing here") {
		t.Errorf("without items, got\n%s", got)
	}
}

// Every box of a look is as large as the others, so that nothing moves as the
// cursor does.
func TestBoxesAreEven(t *testing.T) {
	t.Parallel()
	for _, d := range []style.Depth{style.DepthTrue, style.Depth16, style.DepthNone} {
		th := style.New(style.Derive(style.Colors{}, d))
		for _, l := range []Look{Outlined, Filled, Compact} {
			for _, layer := range style.Layers() {
				s := StylesFor(th.On(layer), l)
				w, h := s.Card.GetHorizontalFrameSize(), s.Card.GetVerticalFrameSize()
				for name, b := range map[string]interface {
					GetHorizontalFrameSize() int
					GetVerticalFrameSize() int
				}{"hover": s.Hover, "marked": s.Marked, "cursor": s.Cursor, "blurred": s.CursorBlurred} {
					if b.GetHorizontalFrameSize() != w || b.GetVerticalFrameSize() != h {
						t.Errorf("%s %s on %s: the %s box isn't as large", d, l, layer, name)
					}
				}
			}
		}
	}
}

// It draws at any size, down to none, without a panic.
func TestTinySizes(t *testing.T) {
	t.Parallel()
	m := New(services()).Actions(action("edit", "e")).Selection(SelectMultiple).Boxed(true).Title("Services")
	for _, l := range []Look{Outlined, Filled, Compact} {
		m.Look(l)
		for w := range 12 {
			for h := range 8 {
				bloom.Render(w, h, m)
			}
		}
	}
}

func TestLookString(t *testing.T) {
	t.Parallel()
	for l, want := range map[Look]string{Outlined: "outlined", Filled: "filled", Compact: "compact", 9: "look(9)"} {
		if got := l.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
