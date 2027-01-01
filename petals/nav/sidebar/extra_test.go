// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// many returns n items, named after prefix.
func many(prefix string, n int) []Item[string] {
	items := make([]Item[string], n)
	for i := range items {
		items[i] = Item[string]{Value: fmt.Sprintf("%s-%02d", prefix, i), Icon: "▤"}
	}
	return items
}

func wideOnly(text string) Draw {
	return func(in State) bloom.Child {
		if in.Rail {
			return nil
		}
		return bloom.Text(text)
	}
}

func (h *harness) rightClick(x, y int) {
	h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseRight})
}

// find returns where text is on screen.
func (h *harness) find(text string) (x, y int) {
	h.t.Helper()
	for y, line := range strings.Split(h.out, "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			return ansi.StringWidth(before), y
		}
	}
	h.t.Fatalf("no %q in\n%s", text, h.out)
	return 0, 0
}

// order checks that texts show from the top in that order.
func (h *harness) order(texts ...string) {
	h.t.Helper()
	last := -1
	for _, text := range texts {
		_, y := h.find(text)
		if y <= last {
			h.t.Fatalf("%q isn't under the one before it:\n%s", text, h.out)
		}
		last = y
	}
}

func TestCustom(t *testing.T) {
	t.Parallel()

	s := New(
		Section[string]{
			Title: "ONE", Above: wideOnly("  above one"), Below: wideOnly("  below one\n  on two lines"),
			Items: []Item[string]{{Value: "a"}, Block[string](wideOnly("  a block")), Note[string]("loading…"), {Value: "b"}},
		},
		Section[string]{Title: "GAUGE", Items: []Item[string]{Block[string](wideOnly("  61%"))}},
		Section[string]{Title: "EMPTY"},
	).Title("", "ops").Header(wideOnly("  header")).Footer(wideOnly("  footer"))
	h := newHarness(t, s)
	h.order("ops", "header", "above one", "ONE", "  a ", "a block", "loading…", "  b ", "below one", "on two lines", "GAUGE", "61%", "footer")
	h.shows("EMPTY", false)
	if _, y := h.find("footer"); y != h.h-1 {
		t.Fatalf("the footer is at %d:\n%s", y, h.out)
	}

	// The keys go over what isn't an item, and the numbers don't count it.
	s.Focus()
	h.draw()
	h.send(press("down"), press("enter"), press("1"), press("2"), press("3"))
	h.wantSent("b", "a", "b")
	h.send(press("alt+down"))
	h.wantSent("a")

	// Its own size has room for all of it.
	if got, want := bloom.Measure(80, 0, s).H, 15; got != want {
		t.Fatalf("it's %d rows tall, want %d", got, want)
	}

	// In a short one the title goes first, then the header, then the footer.
	for _, tt := range []struct {
		h                     int
		title, header, footer bool
	}{{8, true, true, true}, {7, false, true, true}, {5, false, false, true}, {4, false, false, false}} {
		h.resize(80, tt.h)
		for text, want := range map[string]bool{"ops": tt.title, "header": tt.header, "footer": tt.footer, "▌ a": true} {
			if strings.Contains(h.out, text) != want {
				t.Errorf("in %d rows, shows %q = %v:\n%s", tt.h, text, !want, h.out)
			}
		}
	}

	h.resize(80, 20)
	s.SetRail(true)
	h.draw()
	h.shows("block", false)
	h.shows("loading", false)
	h.shows("61%", false)
}

// What the program shows can have buttons, which take their own clicks, focus and keys.
func TestCustomFocus(t *testing.T) {
	t.Parallel()

	pressed := 0
	button := control.NewButton("Upgrade").SetID("upgrade").OnPress(func() tea.Cmd { pressed++; return nil })
	s := New(Section[string]{Items: []Item[string]{{Value: "a"}, Block[string](func(State) bloom.Child { return button }), {Value: "b"}}})
	h := newHarness(t, s)
	button.FocusFrom(&h.focus)
	h.draw()
	x, y := h.find("Upgrade")
	h.clickAt(x, y)
	if pressed != 1 || !h.focus.Is("upgrade") {
		t.Fatalf("pressed %d times, with the focus on %q", pressed, h.focus.Current())
	}
	h.send(press("enter"))
	if pressed != 2 {
		t.Fatal("enter didn't press it")
	}
	if h.send(press("down")) {
		t.Fatal("the sidebar took a key while the button had the focus")
	}
	h.wantSent()
}

func TestDraw(t *testing.T) {
	t.Parallel()

	var got State
	s := New(Section[string]{Items: []Item[string]{
		{Value: "a"},
		{Value: "me", Label: "Alice", Icon: "◷", Draw: func(in State) bloom.Child {
			got = in
			if in.Rail {
				return nil
			}
			return bloom.Text("alice\n4h left").Style(in.Row.Label)
		}},
		{Value: "b"},
	}})
	h := newHarness(t, s)
	h.order("  a ", "alice", "4h left", "  b ")
	_, y := h.find("4h left")
	h.clickAt(20, y) // any part of it
	h.wantSent("me")
	h.shows("▌ alice", true)
	h.shows("▌ 4h left", true)
	if !got.Active || !got.Hovered || got.Width != 26 || got.Height != h.h {
		t.Fatalf("state = %+v", got)
	}
	s.Focus()
	h.send(press("down"))
	h.wantOn("b")
	s.SetRail(true)
	h.draw()
	h.shows("◷", true)
}

func TestRun(t *testing.T) {
	t.Parallel()

	ran := 0
	run := func() tea.Cmd { ran++; return nil }
	s := New(Section[string]{Items: []Item[string]{
		{Value: "a"},
		{Value: "new", Label: "New…", Run: run, Key: key.New("app.new", "new", "n")},
		{Value: "b"},
	}})
	s.SetValue("a")
	h := newHarness(t, s)
	h.click("new")
	h.send(press("n"), press("2"))
	h.wantSent("b") // the numbers skip it
	h.send(press("alt+up"))
	h.wantSent("a")
	s.Go("new")
	s.Focus()
	h.draw()
	h.send(press("down"), press("enter"))
	if ran != 4 || s.Value() != "a" {
		t.Fatalf("ran %d times, on page %q", ran, s.Value())
	}
}

func TestActions(t *testing.T) {
	t.Parallel()

	var did []string
	do := func(what string) func() tea.Cmd { return func() tea.Cmd { did = append(did, what); return nil } }
	s := New(Section[string]{
		Title:   "ONE",
		Actions: []Action{{Icon: "+", Label: "new", Always: true, Run: do("new"), Key: key.New("app.new", "", "n")}},
		Items: []Item[string]{
			{Value: "a", Actions: []Action{{Icon: "☆", Label: "star", Run: do("star a"), Key: key.New("app.star", "", "f")}}},
			{Value: "b", Actions: []Action{{Icon: "★", Always: true, Run: do("star b")}}},
		},
	})
	h := newHarness(t, s)
	h.shows("☆", false)
	x, y := h.find("★")
	h.clickAt(x, y)
	x, y = h.find("+")
	h.clickAt(x, y)

	// The others show while the pointer is on the row, in place of its key.
	_, y = h.find("  a ")
	h.send(tea.MouseMotionMsg{X: 5, Y: y})
	x, y = h.find("☆")
	h.send(tea.MouseMotionMsg{X: x, Y: y})
	h.shows("☆", true)
	h.clickAt(x, y)
	h.wantSent() // none of them went to the page

	s.Focus()
	h.draw()
	h.wantOn("a")
	h.send(press("f"), press("n"), press("down"), press("f"))
	if want := []string{"star b", "new", "star a", "star a", "new"}; !slices.Equal(did, want) {
		t.Fatalf("did %q, want %q", did, want)
	}
}

func TestContext(t *testing.T) {
	t.Parallel()

	var got ContextMsg[string]
	s := New(Section[string]{Title: "ONE", Foldable: true, Items: []Item[string]{{Value: "a"}, {Value: "b"}}})
	h := newHarness(t, s)
	h.rightClick(4, 1) // nothing happens
	s.OnContext(func(m ContextMsg[string]) tea.Cmd { got = m; return nil })
	h.draw()
	h.rightClick(4, 2)
	h.wantOn("b")
	h.wantSent()
	if want := (ContextMsg[string]{ID: s.ID(), Value: "b", X: 4, Y: 2}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	h.rightClick(4, 0)
	if want := (ContextMsg[string]{ID: s.ID(), Section: "ONE", Header: true, X: 4, Y: 0}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	s.Focus()
	h.draw()
	h.send(press("down"), tea.KeyPressMsg{Code: tea.KeyF10, Mod: tea.ModShift})
	if want := (ContextMsg[string]{ID: s.ID(), Value: "a", X: 2, Y: 2}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestFoldSection(t *testing.T) {
	t.Parallel()

	two := many("two", 3)
	two[1].Badge, two[1].Tone = "down", style.Danger
	s := New(
		Section[string]{Title: "ONE", Foldable: true, Items: many("one", 2)},
		Section[string]{Title: "TWO", Foldable: true, Closed: true, Items: two},
		Section[string]{Title: "THREE", Items: many("three", 1)},
	)
	h := newHarness(t, s)
	h.shows("two-00", false)
	h.shows("TWO ▸", true)
	h.shows("• 3", true) // what it hides, and that one of them is loud
	x, y := h.find("TWO")
	h.clickAt(x, y)
	h.shows("two-00", true)
	h.shows("• 3", false)

	// The header is a stop for the keys.
	s.Focus()
	h.draw()
	h.send(press("home"), press("enter"))
	h.shows("one-00", false)
	h.send(press("right"))
	h.shows("one-00", true)
	h.send(press("right"))
	h.wantOn("one-00")
	h.send(press("left"), press("left"))
	h.shows("one-00", false)
	if h.send(press("left")) {
		t.Fatal("used left on a closed section")
	}

	// Going to a page in it opens it, and new sections keep it as it is.
	h.send(press("alt+down"))
	h.wantSent("one-00")
	h.shows("one-00", true)
	s.OpenSection("ONE", false)
	s.SetSections(s.Sections()...)
	h.draw()
	h.shows("one-00", false)
	s.SetValue("one-01")
	h.draw()
	h.shows("one-01", true)
	if s.OpenSection("THREE", false) != nil || !s.IsSectionOpen("THREE") || s.IsSectionOpen("gone") {
		t.Fatal("closed a section that doesn't fold")
	}

	// In the rail it's a menu.
	s.OpenSection("TWO", false)
	s.SetRail(true)
	h.draw()
	h.shows("⋯•", true)
	x, y = h.find("⋯")
	h.clickAt(x, y)
	h.shows("TWO", true)
	h.send(press("down"), press("enter"))
	h.wantSent("two-01")
}

func TestSingle(t *testing.T) {
	t.Parallel()

	s := New(
		Section[string]{Title: "ONE", Foldable: true, Items: []Item[string]{
			{Value: "a", Open: true, Items: many("a", 1)}, {Value: "b", Items: many("b", 1)},
		}},
		Section[string]{Title: "TWO", Foldable: true, Closed: true, Items: many("two", 1)},
	).Single(true)
	h := newHarness(t, s)
	h.click("b")
	h.shows("b-00", true)
	h.shows("a-00", false)
	s.OpenSection("TWO", true)
	h.draw()
	h.shows("two-00", true)
	h.shows("b-00", false)
	if s.IsSectionOpen("ONE") || !s.IsOpen("b") {
		t.Fatal("it closed more or less than the section")
	}
}

func TestSectionPeek(t *testing.T) {
	t.Parallel()

	items := many("kv", 9)
	items[7].Badge, items[7].Tone = "sealed", style.Warning
	s := New(Section[string]{Title: "ENGINES", Peek: 3, Items: items}, Section[string]{Title: "FEW", Peek: 1, Items: many("few", 2)})
	h := newHarness(t, s)
	h.order("kv-02", "▾ 6 more", "few-01")
	h.shows("kv-03", false)
	h.shows("•", true)

	// The current page always shows.
	h.send(press("6"))
	h.wantSent("kv-05")
	h.order("kv-02", "kv-05", "▾ 5 more")
	s.SetValue("kv-00")
	h.draw()

	// The keys go on from where the row was.
	s.Focus()
	h.draw()
	h.send(press("down"), press("down"), press("down"), press("enter"))
	h.order("kv-03", "kv-08", "▴ fewer")
	h.wantOn("kv-03")
	x, y := h.find("fewer")
	h.clickAt(x, y)
	h.shows("kv-03", false)
	h.send(press("up"))
	h.wantOn("kv-02")
	s.ShowAll("ENGINES", true)
	h.draw()
	h.shows("kv-08", true)

	s.ShowAll("ENGINES", false).SetRail(true)
	h.draw()
	x, y = h.find("⋯")
	h.clickAt(x, y)
	h.shows("kv-08", true)
	h.shows("kv-02", false)
	h.send(press("enter"))
	h.wantSent("kv-03")
}

// What's hidden in a closed branch shows that it's there.
func TestHiddenBadge(t *testing.T) {
	t.Parallel()

	in := []Item[string]{{Value: "a", Badge: "9"}, {Value: "b", Badge: "1", Tone: style.Info}, {Value: "c", Items: []Item[string]{{Value: "d", Badge: "!", Tone: style.Danger}}}}
	if it := loudest(refs(in)); it == nil || it.Value != "d" {
		t.Fatalf("the loudest is %v", it)
	}
	h := newHarness(t, New(Section[string]{Items: []Item[string]{{Value: "top", Items: in}, {Value: "quiet", Items: in[:1]}}}))
	_, y := h.find("top")
	if line := strings.Split(h.out, "\n")[y]; !strings.Contains(line, "•") {
		t.Fatalf("no mark:\n%s", h.out)
	}
	_, y = h.find("quiet")
	if line := strings.Split(h.out, "\n")[y]; strings.Contains(line, "•") {
		t.Fatalf("a count is marked:\n%s", h.out)
	}
	h.click("top")
	_, y = h.find("top")
	if line := strings.Split(h.out, "\n")[y]; strings.Contains(line, "•") {
		t.Fatalf("still marked while it's open:\n%s", h.out)
	}
}

func TestStickyAndFar(t *testing.T) {
	t.Parallel()

	items := many("kv", 30)
	items[25].Badge, items[25].Tone = "sealed", style.Danger
	s := New(Section[string]{Title: "ENGINES", Items: items})
	h := newHarness(t, s)
	h.resize(80, 10)
	x, y := h.find("↓")
	if x != 25 || y != 9 {
		t.Fatalf("the arrow is at %d,%d:\n%s", x, y, h.out)
	}
	h.clickAt(x, y)
	h.shows("sealed", true)
	h.shows("↓", false)
	h.wantSent()
	if !strings.HasPrefix(h.out, "  ENGINES") {
		t.Fatalf("the header is gone:\n%s", h.out)
	}
	// The one that the keys go to is never under the header.
	s.Focus()
	s.SetValue("kv-29")
	h.draw()
	for i := 28; i >= 0; i-- {
		h.send(press("up"))
		v := fmt.Sprintf("kv-%02d", i)
		h.wantOn(v)
		h.shows(v, true)
	}
	h.shows("↓", true)

	s.Sticky(false).SetValue("kv-20")
	h.draw()
	h.shows("ENGINES", false)
	h.send(tea.MouseWheelMsg{X: 4, Y: 2, Button: tea.MouseWheelUp})
	for range 9 {
		h.send(tea.MouseWheelMsg{X: 4, Y: 2, Button: tea.MouseWheelUp})
	}
	h.shows("ENGINES", true)
	h.shows("kv-20", false)
	h.shows("↓", true) // the current page is there
}

// A badge that's too long for the row is a dot, and the label stays.
func TestLongBadge(t *testing.T) {
	t.Parallel()

	s := New(Section[string]{Items: []Item[string]{{Value: "billing", Badge: "restarting", Tone: style.Warning}}}).Limits(10, 0)
	h := newHarness(t, s.SetWidth(24))
	h.shows("billing restarting", true)
	s.SetWidth(16)
	h.draw()
	h.shows("billing", true)
	h.shows("restart", false)
	h.shows("•", true)
}

// The wheel can turn more than once before the next frame. Every step counts.
func TestWheelBetweenFrames(t *testing.T) {
	t.Parallel()

	s := New(Section[string]{Items: many("kv", 30)})
	h := newHarness(t, s)
	h.resize(80, 10)
	wheel := func(b tea.MouseButton, n int) {
		for range n {
			h.r.Update(tea.MouseWheelMsg{X: 4, Y: 2, Button: b})
		}
		h.draw()
	}
	wheel(tea.MouseWheelDown, 4)
	h.shows("kv-11", false)
	h.shows("kv-12", true)
	h.shows("kv-21", true)
	wheel(tea.MouseWheelDown, 20)
	h.shows("kv-29", true)
	wheel(tea.MouseWheelUp, 1) // from the end, not from past it
	h.shows("kv-17", true)
	h.shows("kv-16", false)
}

// The wheel goes to the end of what's below a section, however tall.
func TestWheelToTall(t *testing.T) {
	t.Parallel()

	for _, tall := range []int{1, 2, 3, 5} {
		below := func(State) bloom.Child { return bloom.Text(strings.Repeat("meter\n", tall-1) + "the end") }
		s := New(Section[string]{Title: "ENGINES", Items: many("kv", 30), Below: below})
		h := newHarness(t, s)
		h.resize(80, 10)
		for range 20 {
			h.r.Update(tea.MouseWheelMsg{X: 4, Y: 2, Button: tea.MouseWheelDown})
		}
		h.draw()
		h.shows("the end", true)
	}
}

// What the sidebar works out to be in sight is what the list shows.
func TestWindow(t *testing.T) {
	t.Parallel()

	r := bloom.New()
	heights := []int{1, 1, 3, 1, 1, 1, 2, 1, 1, 1, 4, 1}
	head := func(i int) int {
		switch {
		case i == 0 || i == 5:
			return -1
		case i < 5:
			return 0
		}
		return 5
	}
	for h := 1; h <= 20; h++ {
		for first := range heights {
			for keep := -1; keep < len(heights); keep++ {
				w := look(heights, h, first, keep, head)
				list := bloom.List(len(heights), func(i int) bloom.Child {
					return bloom.Text(strings.TrimSuffix(strings.Repeat("x\n", heights[i]), "\n"))
				}).ID("list").Offset(w.first).Sticky(head, nil)
				r.Render(10, h, list)
				v, _ := r.Frame().List("list")
				if v.First != w.first || v.Covered != w.covered || w.end > w.first && v.Visible != w.end-w.first {
					t.Fatalf("h=%d first=%d keep=%d: %+v, and the list shows %+v", h, first, keep, w, v)
				}
				if keep >= 0 && h > 5 && heights[keep]+w.covered <= h && (keep < w.first+w.covered || keep >= w.end) {
					t.Fatalf("h=%d first=%d: %d isn't in sight: %+v", h, first, keep, w)
				}
			}
		}
	}
}

func TestFilter(t *testing.T) {
	t.Parallel()

	given := sections()
	given[0].Peek = 1
	given[0].Items[3].Terms = "journal"
	given[0].Below = wideOnly("  below")
	given[1].Foldable, given[1].Closed = true, true
	s := New(given...).Filterable(true)
	h := newHarness(t, s)
	h.shows("/ filter", false)
	h.find("WORKSPACE            /") // it takes no room until it's open
	s.Collapse("services")
	s.SetValue("overview")
	s.Focus()
	h.draw()

	// It finds what's in a closed branch or section, and the rest of one. Letters are typed,
	// also those that are keys.
	h.send(press("/"), press("w"), press("o"), press("r"), press("k"))
	if s.Query() != "work" {
		t.Fatalf("query = %q:\n%s", s.Query(), h.out)
	}
	h.order("WORKSPACE", "Services", "worker")
	h.shows("Overview", false)
	h.shows("below", false)
	h.shows("ACCOUNT", false)
	h.wantOn("worker")
	h.send(press("enter"))
	h.wantSent("worker")
	h.shows("/ filter", false)
	h.shows("Overview", true)
	if s.Filtered() {
		t.Fatal("it's still filtered")
	}

	// A branch that matches shows what's in it. Esc clears the filter.
	s.Collapse("services")
	s.Filter("serv")
	h.draw()
	h.order("Services ▾", "api", "worker")
	h.wantOn("services")
	h.send(press("down"))
	h.wantOn("api")
	h.send(press("esc"))
	h.shows("Overview", true)
	h.send(press("home")) // the keys work again

	s.Filter("settin")
	h.draw()
	h.order("ACCOUNT", "Settings")
	h.send(press("enter"))
	h.wantSent("settings")
	s.Filter("journal")
	h.draw()
	h.shows("Logs", true)
	s.Filter("zzz")
	h.draw()
	h.shows("nothing matches", true)
	h.send(press("enter"), press("down"))
	h.wantSent()

	// A click opens it too.
	s.ClearFilter()
	h.focus.Set("page")
	h.draw()
	x, y := h.find("/")
	h.clickAt(x, y)
	h.shows("/ filter", true)
	h.send(press("2"))
	if s.Query() != "2" || !s.Focused() {
		t.Fatalf("query = %q", s.Query())
	}
	s.Filterable(false)
	h.draw()
	h.shows("/ 2", false)
	h.shows("Overview", true)
	if h.send(press("/")) {
		t.Fatal("used / without a filter")
	}
}

// Without a header for its button, the filter keeps its line, if there's room.
func TestFilterNoHeader(t *testing.T) {
	t.Parallel()

	s := New(Section[string]{Items: many("kv", 12)}).Filterable(true)
	h := newHarness(t, s)
	h.resize(80, 10)
	h.order("/ filter", "kv-00")
	h.clickAt(4, 0)
	h.send(press("1"), press("1"))
	h.shows("kv-11", true)
	h.shows("kv-00", false)
	s.ClearFilter()
	h.resize(80, 6)
	h.shows("/", false)
}

// Of those that match, the keys go to the best.
func TestFilterBest(t *testing.T) {
	t.Parallel()

	s := New(Section[string]{Items: []Item[string]{{Value: "dashboard"}, {Value: "db"}}})
	s.Filter("db")
	if r, ok := s.current(); !ok || r.item.Value != "db" {
		t.Fatalf("on %v", r.item)
	}
}

// The rail has no room for the filter, so the sidebar shows over the page.
func TestFilterRail(t *testing.T) {
	t.Parallel()

	s := New(sections()...).Filterable(true).SetRail(true)
	h := newHarness(t, s)
	h.shows("/", false)
	s.Focus()
	h.draw()
	h.send(press("/"), press("l"), press("o"), press("g"))
	h.shows("/ log", true)
	h.shows("Logs", true)
	h.wantEdge(5)
	h.send(press("enter"))
	h.wantSent("logs")
	h.shows("Logs", false)

	h.send(press("/"), press("a"))
	h.shows("/ a", true)
	h.send(press("esc"))
	h.shows("/", false)
	if s.Filtered() || !s.IsRail() {
		t.Fatal("it isn't as it was")
	}
}

// Without the model's focus, the sidebar types into its own filter.
func TestFilterHandleKey(t *testing.T) {
	t.Parallel()

	s := New(sections()...).Styles(still()).Filterable(true)
	s.Focus()
	r := bloom.New()
	draw := func() { r.Render(80, 20, s.Beside(bloom.Text("page"))) }
	draw()
	for _, k := range []string{"/", "h", "e", "l"} {
		s.HandleKey(press(k), r.Frame())
		draw()
	}
	s.HandleKey(press("enter"), r.Frame())
	if s.Value() != "help" {
		t.Fatalf("value = %q", s.Value())
	}
}

// The rail's menu opens at an item that the program draws too.
func TestDrawnFlyout(t *testing.T) {
	t.Parallel()

	s := New(Section[string]{Items: []Item[string]{{
		Value: "services", Label: "Services", Items: []Item[string]{{Value: "api"}},
		Draw: func(State) bloom.Child { return bloom.Text("◇") },
	}}}).SetRail(true)
	h := newHarness(t, s)
	h.click("services")
	h.shows("api", true)
}

// A glide that goes past the rail and back shows the rail all the while.
func TestGlidePast(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	st := still()
	st.Edge.Glide = style.Transition{Duration: 100 * time.Millisecond, Move: true, Ease: func(float64) float64 { return 1.1 }}
	h.s.Styles(st).ToggleRail()
	h.now = h.now.Add(50 * time.Millisecond)
	h.draw()
	h.wantEdge(3) // the rail is 5
	h.shows("⌂", true)
	h.shows("W", false)
}

// The header of a section that the filter shows has nothing to close.
func TestFilterHeader(t *testing.T) {
	t.Parallel()

	s := New(Section[string]{Title: "ONE", Foldable: true, Items: []Item[string]{{Value: "api"}, {Value: "app"}}}).Filterable(true)
	h := newHarness(t, s)
	s.Focus()
	s.Filter("ap")
	h.draw()
	h.clickAt(4, 1)
	h.wantOn("api")
	h.send(press("up"), press("left"))
	if !s.IsSectionOpen("ONE") {
		t.Fatal("closed it")
	}
}

// A branch that was found from the rail opens, over the page.
func TestFilterRailBranch(t *testing.T) {
	t.Parallel()

	s := New(sections()...).Filterable(true).SetRail(true)
	s.Collapse("services")
	h := newHarness(t, s)
	s.Focus()
	h.draw()
	h.send(press("/"), press("s"), press("e"), press("r"), press("v"), press("enter"))
	h.shows("worker", true)
	h.shows("Overview", true) // it isn't filtered anymore
	h.click("worker")
	h.wantSent("worker")
	h.shows("Overview", false)
}

func TestSetValueSingle(t *testing.T) {
	t.Parallel()

	in := func(v string) []Item[string] {
		return []Item[string]{{Value: v, Items: []Item[string]{{Value: v + "1"}}}}
	}
	s := New(
		Section[string]{Title: "ONE", Foldable: true, Items: in("a")},
		Section[string]{Title: "TWO", Foldable: true, Closed: true, Items: in("b")},
	).Single(true)
	s.SetValue("a1")
	s.SetValue("b1")
	if s.IsOpen("a") || !s.IsOpen("b") || s.IsSectionOpen("ONE") || !s.IsSectionOpen("TWO") {
		t.Fatal("the others are open too")
	}
}

// A section without items still has the button that makes the first.
func TestEmptySection(t *testing.T) {
	t.Parallel()

	n := 0
	add := Action{Icon: "+", Always: true, Key: key.New("app.new", "new", "n"), Run: func() tea.Cmd { n++; return nil }}
	s := New(Section[string]{Title: "PROJECTS", Actions: []Action{add}}, Section[string]{Title: "EMPTY"})
	h := newHarness(t, s)
	h.shows("EMPTY", false)
	h.clickAt(h.find("+"))
	s.Focus()
	h.draw()
	h.send(press("n"), press("enter"))
	if n != 2 {
		t.Fatalf("ran %d times", n)
	}
}

// TestFilterReveal opens a branch that the filter found in a closed branch of a closed
// section, and one in the rest of a section.
func TestFilterReveal(t *testing.T) {
	t.Parallel()

	deep := []Item[string]{{Value: "outer", Items: []Item[string]{
		{Value: "inner", Items: []Item[string]{{Value: "leaf"}}},
	}}}
	rest := append(many("kv", 5), Item[string]{Value: "deeper", Items: []Item[string]{{Value: "twig"}}})
	s := New(
		Section[string]{Title: "ONE", Foldable: true, Closed: true, Items: deep},
		Section[string]{Title: "TWO", Peek: 2, Items: rest},
	).Filterable(true)
	s.Collapse("outer")
	s.Collapse("inner")
	s.Collapse("deeper")
	h := newHarness(t, s)
	s.Focus()
	h.draw()
	for _, c := range []struct{ branch, leaf string }{{"inner", "leaf"}, {"deeper", "twig"}} {
		s.Filter(c.branch)
		h.draw()
		h.click(c.branch)
		h.shows(c.leaf, true)
		if s.Filtered() {
			t.Fatal("still filtered")
		}
	}
}

// TestNoteSection runs the action of a section that only says that it's empty.
func TestNoteSection(t *testing.T) {
	t.Parallel()

	n := 0
	add := Action{Icon: "+", Key: key.New("app.new", "new", "n"), Run: func() tea.Cmd { n++; return nil }}
	s := New(
		Section[string]{Items: []Item[string]{{Value: "home"}}},
		Section[string]{Title: "PROJECTS", Actions: []Action{add}, Items: []Item[string]{Note[string]("none yet")}},
	)
	h := newHarness(t, s)
	s.Focus()
	h.draw()
	h.send(press("down"), press("n"))
	if n != 1 {
		t.Fatalf("ran %d times", n)
	}
	for _, k := range []string{"left", "right"} {
		if _, used := s.HandleKey(press(k), nil); used {
			t.Errorf("%s does nothing there, but was used", k)
		}
	}
}

func BenchmarkMany(b *testing.B) {
	s := New(Section[string]{Title: "ONE", Items: many("kv", 5000)}).Filterable(true)
	s.SetValue("kv-2500")
	r := bloom.New()
	page := bloom.Box(style.Default().Text(), bloom.Text("page")).On(on.Click(func() tea.Cmd { return nil }))
	b.ReportAllocs()
	for b.Loop() {
		r.Render(100, 40, s.Beside(page))
	}
}
