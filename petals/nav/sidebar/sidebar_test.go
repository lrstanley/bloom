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
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// harness draws a sidebar beside a page with a root that has the model's focus, as a
// program does. Nothing moves, unless the test gives the sidebar other styles.
type harness struct {
	t     *testing.T
	r     *bloom.Root
	focus bloom.Focus
	s     *Sidebar[string]
	sent  []string
	w, h  int
	now   time.Time
	out   string
}

func still() Styles {
	st := StylesFor(depths()["nocolor"].Scope, Bar, Divided, style.Primary)
	st.Fold, st.Show, st.Hide, st.Edge.Glide = style.Transition{}, style.Transition{}, style.Transition{}, style.Transition{}
	return st
}

func newHarness(t *testing.T, s *Sidebar[string]) *harness {
	t.Helper()
	h := &harness{t: t, s: s, w: 80, h: 20, now: time.Unix(0, 0)}
	theme := style.New(style.Derive(style.Colors{}, style.DepthNone), style.WithMotion(anim.Off))
	h.r = bloom.New(bloom.WithTheme(theme), bloom.WithFocus(&h.focus), bloom.WithClickDelay(false))
	s.now = func() time.Time { return h.now }
	s.FocusFrom(&h.focus).Styles(still()).
		OnGo(func(m GoMsg[string]) tea.Cmd { h.sent = append(h.sent, m.Value); return nil }).
		OnResize(func(m ResizeMsg) tea.Cmd {
			h.sent = append(h.sent, fmt.Sprintf("%d %v %v", m.Width, m.Rail, m.Done))
			return nil
		})
	h.draw()
	return h
}

func (h *harness) draw() {
	page := bloom.Box(style.Default().Text(), bloom.Text("page")).ID("page").Focusable()
	// The second frame is drawn with what the first one laid out, as a program's next is.
	for range 2 {
		h.out = ansi.Strip(h.r.Render(h.w, h.h, h.s.Beside(page)))
	}
}

func (h *harness) resize(w, hh int) { h.w, h.h = w, hh; h.draw() }

// send gives msgs to the root, and reports whether the last key press was used.
func (h *harness) send(msgs ...tea.Msg) bool {
	used := false
	for _, msg := range msgs {
		if k, ok := msg.(tea.KeyPressMsg); ok {
			_, used = h.r.Key(k)
		} else {
			h.r.Update(msg)
		}
		h.s.Update(msg, h.r.Frame())
		h.draw()
	}
	return used
}

// click clicks the item with value v.
func (h *harness) click(v string) {
	h.t.Helper()
	r, ok := h.r.Frame().Rect(h.s.ItemID(v))
	if !ok {
		h.t.Fatalf("no item %q in\n%s", v, h.out)
	}
	h.clickAt(r.Min.X+2, r.Min.Y)
}

func (h *harness) clickAt(x, y int) {
	h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// drag drags the edge from column x through to each of to.
func (h *harness) drag(x int, to ...int) {
	h.send(tea.MouseClickMsg{X: x, Y: 1, Button: tea.MouseLeft})
	for _, x = range to {
		h.send(tea.MouseMotionMsg{X: x, Y: 1, Button: tea.MouseLeft})
	}
	h.send(tea.MouseReleaseMsg{X: x, Y: 1, Button: tea.MouseLeft})
}

// wantEdge checks how many cells are before the edge.
func (h *harness) wantEdge(at int) {
	h.t.Helper()
	r, _ := h.r.Frame().Rect(h.s.id.Sub("edge"))
	if r.Min.X != at {
		h.t.Fatalf("the edge is at %d, want %d:\n%s", r.Min.X, at, h.out)
	}
}

func (h *harness) wantSent(sent ...string) {
	h.t.Helper()
	if !slices.Equal(h.sent, sent) {
		h.t.Fatalf("sent %q, want %q", h.sent, sent)
	}
	h.sent = nil
}

// wantOn checks which item the keys are on.
func (h *harness) wantOn(v string) {
	h.t.Helper()
	if r, ok := h.s.current(); !ok || r.item == nil || r.item.Value != v {
		h.t.Fatalf("the keys are on %v, want %q", r.item, v)
	}
}

func (h *harness) shows(text string, want bool) {
	h.t.Helper()
	if strings.Contains(h.out, text) != want {
		h.t.Fatalf("shows %q = %v, want %v:\n%s", text, !want, want, h.out)
	}
}

func press(name string) tea.KeyPressMsg {
	if r := []rune(name); len(r) == 1 {
		return tea.KeyPressMsg{Code: r[0], Text: name}
	}
	return map[string]tea.KeyPressMsg{
		"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
		"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd}, "enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
		"ctrl+b": {Code: 'b', Mod: tea.ModCtrl}, "alt+up": {Code: tea.KeyUp, Mod: tea.ModAlt}, "alt+down": {Code: tea.KeyDown, Mod: tea.ModAlt},
		"shift+left": {Code: tea.KeyLeft, Mod: tea.ModShift}, "shift+right": {Code: tea.KeyRight, Mod: tea.ModShift},
	}[name]
}

func TestMoveAndGo(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	if h.send(press("down")) {
		t.Fatal("moved without focus")
	}
	h.s.Focus()
	h.draw()
	h.wantOn("overview")
	if h.send(press("up")) {
		t.Fatal("used up at the first item")
	}
	h.send(press("down"), press("down"), press("down"))
	h.wantOn("api")
	h.wantSent()
	h.send(press("enter"))
	h.wantSent("api")
	if h.s.Value() != "api" {
		t.Fatalf("value = %q", h.s.Value())
	}
	h.send(press("enter"))
	h.wantSent() // it's the current page already

	// The disabled item is skipped, and the section at the bottom comes last.
	h.send(press("down"), press("down"), press("down"))
	h.wantOn("settings")
	h.send(press("end"))
	h.wantOn("help")
	if h.send(press("down")) {
		t.Fatal("used down at the last item")
	}
	h.send(press("home"))
	h.wantOn("overview")
}

func TestBranch(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	h.s.SetValue("api")
	h.s.Focus()
	h.draw()
	h.wantOn("api")
	h.send(press("left"))
	h.wantOn("services")
	h.send(press("left"))
	h.shows("worker", false)
	if h.send(press("left")) {
		t.Fatal("used left on a closed branch at the top")
	}
	// The page is in the closed branch, so that's marked.
	h.shows("▌ ◇ Services ▸", true)

	h.send(press("right"))
	h.shows("worker", true)
	h.wantOn("services")
	h.send(press("right"))
	h.wantOn("api")
	if h.send(press("right")) {
		t.Fatal("used right on a page")
	}

	h.click("services")
	h.shows("worker", false)
	h.wantSent()
	h.s.SetValue("api") // as it was, so the branch stays closed
	h.draw()
	h.shows("worker", false)
	h.s.SetValue("worker")
	h.draw()
	h.shows("worker", true)
}

func TestBranchPage(t *testing.T) {
	t.Parallel()

	s := New(Section[string]{Items: []Item[string]{
		{Value: "docs", Page: true, Items: []Item[string]{{Value: "intro"}}},
		{Value: "home"},
	}})
	h := newHarness(t, s)
	h.click("docs")
	h.wantSent("docs")
	h.shows("intro", true)
	h.click("docs")
	h.wantSent()
	h.shows("intro", false)

	// The mark only opens it.
	s.SetValue("home")
	h.draw()
	r, _ := h.r.Frame().Rect(s.ItemID("docs"))
	h.clickAt(r.Min.X+2+len("docs "), r.Min.Y)
	h.wantSent()
	h.shows("intro", true)

	// In the rail it's first in its own menu.
	s.SetRail(true).Focus()
	h.draw()
	h.click("docs")
	h.shows("intro", true)
	h.send(press("enter"))
	h.wantSent("docs")
	h.shows("intro", false)
}

func TestAnywhereKeys(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	h.focus.Set("page")
	h.draw()
	h.send(press("2"))
	h.wantSent("deploys")
	h.send(press("s"))
	h.wantSent("settings")
	h.send(press("5"))
	h.wantSent("help")
	h.send(press("4")) // disabled
	h.wantSent()
	if h.send(press("6")) {
		t.Fatal("used 6, with five pages")
	}
	h.send(press("alt+down"))
	h.wantSent("overview")
	h.send(press("alt+up"), press("alt+up"))
	h.wantSent("help", "settings")

	h.s.Collapse("services")
	h.s.SetValue("deploys")
	h.send(press("alt+down"))
	h.wantSent("api")
	h.shows("worker", true) // its branch opened
}

// Without its key, a page doesn't show one.
func TestHints(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	h.shows("Overview           1", true)
	km := DefaultKeyMap()
	for i := range km.Jump {
		km.Jump[i].Disabled = true
	}
	h.s.KeyMap(km)
	h.draw()
	h.shows("Overview           1", false)
	h.shows("Settings           s", true)
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"sidebar.jump-1": {"x"}, "app.settings": {"z"}, "sidebar.rail": {"y"}})
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, New(sections()...).Rebind(km))
	h.shows("Overview           x", true)
	h.shows("Settings           z", true)
	h.send(press("x"), press("z"))
	h.wantSent("overview", "settings")
	h.send(press("y"))
	h.wantEdge(5)
}

func TestResize(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	h.wantEdge(26)
	h.drag(26, 28, 30)
	h.wantEdge(30)
	h.wantSent("28 false false", "30 false false", "30 false true")

	// It stops at its narrowest, and then folds. Back out, it unfolds.
	h.drag(30, 12)
	h.wantEdge(16)
	h.wantSent("16 false false", "16 false true")
	h.drag(16, 4, 14, 3)
	h.wantEdge(5)
	h.wantSent("16 true false", "16 false false", "16 true false", "16 true true")
	h.clickAt(5, 1)
	h.wantEdge(16)
	h.wantSent("16 false true")

	// A wide page keeps its room.
	h.drag(16, 70)
	h.wantEdge(80 - 1 - 48)
	h.sent = nil
	h.s.Reset()
	h.draw()
	h.wantEdge(26)
	h.wantSent("26 false true")
}

func TestResizeKeys(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...).Limits(16, 29).Start(18))
	h.s.Focus()
	h.draw()
	h.send(press("shift+left"))
	h.wantEdge(16)
	h.send(press("shift+left"))
	h.wantEdge(5)
	if h.send(press("shift+left")) {
		t.Fatal("made the rail narrower")
	}
	h.send(press("shift+right"))
	h.wantEdge(16)
	h.s.SetWidth(28)
	h.draw()
	h.send(press("shift+right"))
	h.wantEdge(29)
	if h.send(press("shift+right")) {
		t.Fatal("made it wider than the most")
	}
	h.send(press("ctrl+b"))
	h.wantEdge(5)
	if !h.s.IsRail() || h.s.Width() != 29 {
		t.Fatalf("rail = %v, width = %d", h.s.IsRail(), h.s.Width())
	}
	h.send(press("ctrl+b"))
	h.wantEdge(29)
}

func TestRail(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...).SetRail(true))
	h.s.SetValue("api")
	h.s.Focus()
	h.draw()
	h.shows("▌ ◇", true) // the branch that the page is in
	h.shows("▲³", true)
	h.shows("≡•", true)
	h.shows("Overview", false)
	h.wantOn("services")

	h.send(press("right"))
	h.shows("worker", true)
	h.send(press("down"), press("enter"))
	h.wantSent("worker")
	h.shows("worker", false)

	h.click("services")
	h.shows("worker", true)
	h.send(press("esc"))
	h.shows("worker", false)
	h.click("deploys")
	h.wantSent("deploys")
}

// Where there's no room, the sidebar folds, and shows over the page for its key.
func TestPeek(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	h.focus.Set("page")
	h.resize(72, 20)
	h.wantEdge(23) // narrower than it was made
	h.resize(60, 20)
	h.wantEdge(5)
	if h.s.IsRail() {
		t.Fatal("it was folded by the user")
	}
	if h.send(press("esc")) {
		t.Fatal("used esc with nothing to close")
	}
	h.send(press("ctrl+b"))
	h.shows("WORKSPACE", true)
	h.wantEdge(5)
	if !h.s.Focused() {
		t.Fatal("it has no focus over the page")
	}
	h.send(press("esc"))
	h.shows("WORKSPACE", false)
	if !h.focus.Is("page") {
		t.Fatalf("the focus is on %q", h.focus.Current())
	}

	h.send(press("ctrl+b"))
	h.click("logs")
	h.wantSent("logs")
	h.shows("WORKSPACE", false)
	h.send(press("ctrl+b"))
	h.clickAt(50, 10)
	h.shows("WORKSPACE", false)
	h.send(press("ctrl+b"), press("ctrl+b"))
	h.shows("WORKSPACE", false)
	h.wantSent()

	// It's beside the page again once there's room.
	h.send(press("ctrl+b"))
	h.resize(80, 20)
	h.wantEdge(26)
	h.resize(60, 20)
	h.shows("WORKSPACE", false)
}

func TestScroll(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...).Title("", "bloom ops"))
	h.shows("bloom ops", true)
	h.resize(80, 7)
	h.shows("bloom ops", false)
	h.shows("Help", true) // it stays at the bottom
	h.shows("Settings", false)
	h.s.SetValue("settings")
	h.draw()
	h.shows("Settings", true)
	h.send(tea.MouseWheelMsg{X: 4, Y: 2, Button: tea.MouseWheelUp}, tea.MouseWheelMsg{X: 4, Y: 2, Button: tea.MouseWheelUp},
		tea.MouseWheelMsg{X: 4, Y: 2, Button: tea.MouseWheelUp})
	h.shows("Settings", false)
	h.shows("WORKSPACE", true)

	h.s.Focus()
	h.draw()
	h.send(press("down"), press("home"))
	h.shows("WORKSPACE", true) // with its first item

	// With no room for the bottom, all of it scrolls.
	h.resize(80, 4)
	h.shows("Help", false)
	h.send(press("end"))
	h.shows("Help", true)
}

// A click on a branch doesn't scroll back to the current page.
func TestScrollStays(t *testing.T) {
	t.Parallel()

	given := sections()
	for i := range 20 {
		given[0].Items = append(given[0].Items, Item[string]{Value: fmt.Sprint("more ", i)})
	}
	given[0].Items = append(given[0].Items, Item[string]{Value: "last", Items: []Item[string]{{Value: "in it"}}})
	h := newHarness(t, New(given...))
	h.s.SetValue("overview")
	h.draw()
	for range 30 {
		h.send(tea.MouseWheelMsg{X: 4, Y: 2, Button: tea.MouseWheelDown})
	}
	h.shows("Overview", false)
	h.click("last")
	h.shows("last ▾", true)
	h.shows("Overview", false)
}

func TestGlide(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	st := still()
	tr := style.Transition{Duration: 100 * time.Millisecond, Move: true}
	st.Edge.Glide, st.Fold = tr, tr
	h.s.Styles(st)
	if h.s.ToggleRail() == nil {
		t.Fatal("no frames to draw")
	}
	h.now = h.now.Add(50 * time.Millisecond)
	h.draw()
	h.wantEdge(16) // halfway from 26 to 5
	h.shows("WORKSPACE", true)
	h.now = h.now.Add(50 * time.Millisecond)
	h.draw()
	h.wantEdge(5)
	h.shows("WOR", false)

	h.s.SetRail(false)
	h.s.Collapse("services")
	h.now = h.now.Add(50 * time.Millisecond)
	h.draw()
	h.shows("api", true)
	h.shows("worker", false)
	h.now = h.now.Add(50 * time.Millisecond)
	h.draw()
	h.shows("api", false)
}

func TestSetSections(t *testing.T) {
	t.Parallel()

	given := sections()
	h := newHarness(t, New(given...))
	h.s.SetValue("api")
	h.s.Item("logs").Badge = "99+"
	if given[0].Items[3].Badge != "12" {
		t.Fatal("changed the program's own items")
	}
	h.draw()
	h.shows("99+", true)
	h.s.Collapse("services")
	h.s.SetSections(sections()...)
	if h.s.IsOpen("services") || h.s.Value() != "api" {
		t.Fatal("new sections opened a branch, or changed the page")
	}
	if h.s.SetValue("gone") || h.s.Item("gone") != nil {
		t.Fatal("found an item that isn't there")
	}
	// A program can set them for each frame, also while the menu of the rail is open.
	h.s.SetRail(true).Focus()
	h.draw()
	h.click("services")
	h.s.SetSections(sections()...)
	h.draw()
	h.shows("worker", true)
	h.s.SetSections()
	h.draw()
	h.shows("worker", false)
	h.s.SetRail(false).Focus()
	h.draw()
	h.send(press("down"), press("enter"), press("right"), press("left"), press("end"), press("alt+down"))
	h.wantSent()
}

// On its own, the sidebar fits the width it's given, or takes its own in an Auto slot.
func TestAlone(t *testing.T) {
	t.Parallel()

	var focus bloom.Focus
	s := New(sections()...).FocusFrom(&focus).Styles(still())
	r := bloom.New(bloom.WithFocus(&focus))
	draw := func(w int, c bloom.Child) string { return ansi.Strip(r.Render(w, 18, c)) }
	if out := draw(26, s); !strings.Contains(out, "Overview") || strings.Contains(out, " │\n") {
		t.Fatalf("wide:\n%s", out)
	}
	if out := draw(6, s); strings.Contains(out, "Over") || !strings.Contains(out, "▲³") {
		t.Fatalf("narrow:\n%s", out)
	}
	row := bloom.Row(bloom.Auto(s), bloom.Fill(bloom.Text("page")).ID("page"))
	for _, want := range []int{26, 5} {
		out := draw(60, row)
		if at, _ := r.Frame().Rect("page"); at.Min.X != want {
			t.Fatalf("in a row, the page is at %d, want %d:\n%s", at.Min.X, want, out)
		}
		s.ToggleRail()
	}
}

// A program can route the keys itself, and keep the focus itself.
func TestHandleKey(t *testing.T) {
	t.Parallel()

	var sent []string
	s := New(sections()...).Styles(still()).
		OnGo(func(m GoMsg[string]) tea.Cmd { sent = append(sent, m.Value); return nil })
	r := bloom.New()
	draw := func() { r.Render(60, 20, s.Beside(bloom.Text("page"))) }
	draw()
	if _, used := s.HandleKey(press("down"), r.Frame()); used {
		t.Fatal("moved without focus")
	}
	s.HandleKey(press("2"), r.Frame())
	s.HandleKey(press("ctrl+b"), r.Frame()) // over the page, with the focus
	draw()
	if !s.Focused() {
		t.Fatal("no focus over the page")
	}
	s.HandleKey(press("up"), r.Frame())
	s.HandleKey(press("enter"), r.Frame())
	if s.Focused() {
		t.Fatal("it kept the focus")
	}
	if want := []string{"deploys", "overview"}; !slices.Equal(sent, want) {
		t.Fatalf("sent %q, want %q", sent, want)
	}
}

// Every frame can be dragged, folded and shown over the page, and takes its room from the
// sidebar rather than from the page.
func TestFrame(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		frame      Frame
		edge, over string // the edge at rest, and while the sidebar is over the page
		rail       int
	}{
		{Divided, "│", "│", 5},
		{Panel, " ", " ", 5},
		{Boxed, "│", "│", 6},
		{Bare, " ", "│", 5},
	} {
		t.Run(tt.frame.String(), func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, New(sections()...).Title("✿", "bloom ops"))
			st := StylesFor(depths()["truecolor"].Scope, Bar, tt.frame, style.Primary)
			st.Fold, st.Show, st.Hide, st.Edge.Glide = style.Transition{}, style.Transition{}, style.Transition{}, style.Transition{}
			h.s.Styles(st)
			h.draw()
			at := func(x int) string {
				return ansi.Cut(strings.Split(h.out, "\n")[2], x, x+1)
			}
			h.wantEdge(26)
			h.shows("✿ bloom ops", true)
			if got := at(26); got != tt.edge {
				t.Fatalf("the edge is %q, want %q:\n%s", got, tt.edge, h.out)
			}
			h.send(tea.MouseMotionMsg{X: 26, Y: 2})
			if got := at(26); got != "│" {
				t.Fatalf("the edge is %q under the pointer:\n%s", got, h.out)
			}
			h.drag(26, 30)
			h.wantEdge(30)
			h.click("logs")
			h.wantSent("30 false false", "30 false true", "logs")
			h.drag(30, 6)
			h.wantEdge(tt.rail)
			h.shows("✿", true)
			h.shows("bloom ops", false)
			h.clickAt(tt.rail, 3)
			h.wantEdge(30)

			h.send(tea.MouseMotionMsg{X: 70, Y: 2})
			h.resize(60, 20)
			h.send(press("ctrl+b"))
			h.shows("bloom ops", true)
			if got := at(30); got != tt.over {
				t.Fatalf("the edge over the page is %q, want %q:\n%s", got, tt.over, h.out)
			}
		})
	}
}

// Without an edge, all of the box is the sidebar's own.
func TestFrameAlone(t *testing.T) {
	t.Parallel()

	r := bloom.New()
	s := New(Section[string]{Items: []Item[string]{{Value: "one"}, {Value: "two"}}}).Title("", "ops").Frame(Boxed)
	page := bloom.Fill(bloom.Text("page")).ID("page")
	side := bloom.Row(bloom.Auto(bloom.Column(bloom.Auto(s), bloom.Fill(nil).ID("under"))), page)
	for _, want := range []int{27, 7} {
		out := ansi.Strip(r.Render(60, 18, side))
		if at, _ := r.Frame().Rect("page"); at.Min.X != want || strings.Count(out, "╮") != 1 || strings.Count(out, "╯") != 1 {
			t.Fatalf("the page is at %d, want %d:\n%s", at.Min.X, want, out)
		}
		s.ToggleRail()
	}
}

func TestNames(t *testing.T) {
	t.Parallel()

	var got []string
	for _, l := range append(Looks(), 9) {
		got = append(got, l.String())
	}
	for _, f := range append(Frames(), 9) {
		got = append(got, f.String())
	}
	if want := "bar filled soft plain look(9) divided panel boxed bare frame(9)"; strings.Join(got, " ") != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDragCanceled(t *testing.T) {
	t.Parallel()

	h := newHarness(t, New(sections()...))
	r, _ := h.r.Frame().Rect(h.s.id.Sub("edge"))
	at := r.Min.X
	for _, to := range []int{at + 6, 2} { // wider, and folded
		h.sent = nil
		h.send(
			tea.MouseClickMsg{X: at, Y: 1, Button: tea.MouseLeft},
			tea.MouseMotionMsg{X: to, Y: 1, Button: tea.MouseLeft},
		)
		if len(h.sent) != 1 {
			t.Fatalf("sent %q as the drag went to %d", h.sent, to)
		}
		h.send(tea.KeyPressMsg{Code: tea.KeyEscape}, tea.MouseReleaseMsg{X: to, Y: 1, Button: tea.MouseLeft})
		h.wantEdge(at)
		if want := fmt.Sprintf("%d false true", h.s.Width()); len(h.sent) != 2 || h.sent[1] != want {
			t.Fatalf("sent %q, want %q last", h.sent, want)
		}
	}
}
