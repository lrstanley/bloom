// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func down(x, y int) tea.MouseMsg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }

func release(x, y int) tea.MouseMsg {
	return tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}
}

func move(x, y int) tea.MouseMsg { return tea.MouseMotionMsg{X: x, Y: y} }

func dragTo(x, y int) tea.MouseMsg {
	return tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft}
}

// log records which handlers ran, in order.
type log []string

func (l *log) add(s string) func() tea.Cmd {
	return func() tea.Cmd { *l = append(*l, s); return nil }
}

func (l *log) take() []string {
	got := *l
	*l = nil
	return got
}

func expect(t *testing.T, l *log, want ...string) {
	t.Helper()
	if got := l.take(); !slices.Equal(got, want) {
		t.Fatalf("ran %q, want %q", got, want)
	}
}

func TestClickRunsOnRelease(t *testing.T) {
	t.Parallel()

	var l log
	tree := Row(
		Fixed(5, Text("a").On(on.Click(l.add("a")))),
		Fixed(5, Text("b").On(on.Click(l.add("b")), on.RightClick(l.add("b right")), on.MiddleClick(l.add("b middle")))),
	)
	r := New()
	r.Render(10, 1, tree)

	r.Update(down(1, 0))
	expect(t, &l)
	r.Update(release(1, 0))
	expect(t, &l, "a")

	// When the button is released over another node, neither node
	// is clicked.
	r.Update(down(1, 0))
	r.Update(release(6, 0))
	expect(t, &l)

	// Motion with no button down means that the release was lost, for
	// example outside the window. A late release then doesn't click.
	r.Update(down(1, 0))
	r.Update(move(1, 0))
	r.Update(release(1, 0))
	expect(t, &l)

	r.Update(tea.MouseClickMsg{X: 6, Y: 0, Button: tea.MouseRight})
	r.Update(tea.MouseReleaseMsg{X: 6, Y: 0, Button: tea.MouseRight})
	r.Update(tea.MouseClickMsg{X: 6, Y: 0, Button: tea.MouseMiddle})
	r.Update(tea.MouseReleaseMsg{X: 6, Y: 0}) // some terminals don't say which button was released
	expect(t, &l, "b right", "b middle")
}

func TestInnermostOfEachKind(t *testing.T) {
	t.Parallel()

	var l log
	var scrolled []int
	row := func(name string) Child { return Text(name).On(on.Click(l.add(name))) }
	pane := Column(row("one"), row("two"), Text("no handlers")).
		On(on.Click(l.add("pane")), on.Scroll(func(_, dy int) tea.Cmd { scrolled = append(scrolled, dy); return nil }))
	r := New()
	r.Render(20, 4, pane)

	r.ClickAt(0, 1)
	expect(t, &l, "two")
	r.ClickAt(0, 2)
	expect(t, &l, "pane")

	r.Update(tea.MouseWheelMsg{X: 0, Y: 0, Button: tea.MouseWheelDown})
	r.Update(tea.MouseWheelMsg{X: 0, Y: 0, Button: tea.MouseWheelUp})
	if !slices.Equal(scrolled, []int{1, -1}) {
		t.Fatalf("scrolled %v over a row inside the pane", scrolled)
	}
	expect(t, &l)
}

// passer makes handlers that log their name when they run. A handler passes
// its event on with [on.Pass] unless take has its name.
type passer struct {
	l    log
	take map[string]bool
}

func (p *passer) fn(name string) func() tea.Cmd {
	return func() tea.Cmd {
		p.l = append(p.l, name)
		if p.take[name] {
			return nil
		}
		return on.Pass
	}
}

func TestScrollPassesOutward(t *testing.T) {
	t.Parallel()

	p := &passer{take: map[string]bool{}}
	scroll := func(name string) on.Handler {
		return on.Scroll(func(_, dy int) tea.Cmd { return p.fn(name + " " + strconv.Itoa(dy))() })
	}
	mouse := func(name string) on.Handler { return on.Mouse(func(on.Event) tea.Cmd { return p.fn(name)() }) }
	// The Column between them has no wheel handler of its own, so it
	// is skipped.
	tree := Column(
		Column(Text("x").On(scroll("inner"), mouse("inner mouse"))).On(on.Click(p.l.add("click"))),
		Text("y"),
	).On(scroll("middle"), scroll("middle too"))
	r := New()
	r.Render(10, 3, Column(tree).On(scroll("outer"), mouse("outer mouse")))
	wheel := func() { r.Update(tea.MouseWheelMsg{X: 0, Y: 0, Button: tea.MouseWheelDown}) }

	// The first node with a handler that takes the step ends it, and the
	// handlers of the nodes around it don't run. on.Mouse is passed on the
	// same way.
	p.take["outer 1"], p.take["outer mouse"] = true, true
	wheel()
	expect(t, &p.l, "inner 1", "middle 1", "middle too 1", "outer 1", "inner mouse", "outer mouse")
	p.take["middle too 1"], p.take["inner mouse"] = true, true
	wheel()
	expect(t, &p.l, "inner 1", "middle 1", "middle too 1", "inner mouse")
	p.take["inner 1"] = true
	wheel()
	expect(t, &p.l, "inner 1", "inner mouse")

	// When no handler takes the step, every handler runs once and nothing
	// else happens.
	clear(p.take)
	wheel()
	expect(t, &p.l, "inner 1", "middle 1", "middle too 1", "outer 1", "inner mouse", "outer mouse")

	// A wheel step away from the inner node starts at a node further out.
	p.take["outer -1"] = true
	r.Update(tea.MouseWheelMsg{X: 0, Y: 1, Button: tea.MouseWheelUp})
	expect(t, &p.l, "middle -1", "middle too -1", "outer -1", "outer mouse")
}

func TestClickPassesOutward(t *testing.T) {
	t.Parallel()

	p := &passer{take: map[string]bool{}}
	var at on.Event
	cell := Text("cell").On(
		on.Click(p.fn("cell")),
		on.RightClick(p.fn("cell right")),
		on.DoubleClick(p.fn("cell double")),
		on.MiddleClick(func() tea.Cmd { p.l = append(p.l, "cell middle"); return tea.Batch(nil, on.Pass) }),
	)
	row := Row(Fixed(1, nil), Fill(cell)).On(on.Press(p.fn("row")))
	pane := Box(lipgloss.NewStyle().Border(lipgloss.NormalBorder()), row).On(
		on.ClickAt(func(e on.Event) tea.Cmd { at = e; return p.fn("pane")() }),
		on.RightClickAt(func(on.Event) tea.Cmd { return p.fn("pane right")() }),
		on.MiddleClick(p.fn("pane middle")),
		on.DoubleClick(p.fn("pane double")),
	)
	r := New(WithClock(func() time.Time { return time.Unix(1, 0) }))
	r.Render(10, 3, pane)
	click := func(b tea.MouseButton) {
		r.Update(tea.MouseClickMsg{X: 3, Y: 1, Button: b})
		r.Update(tea.MouseReleaseMsg{X: 3, Y: 1, Button: b})
	}

	// A click passed on by the cell and the row reaches the pane. The event
	// gives the click's position in the pane.
	p.take["pane"] = true
	click(tea.MouseLeft)
	expect(t, &p.l, "cell", "row", "pane")
	if at.X != 3 || at.Y != 1 || at.W != 10 {
		t.Fatalf("the pane got the click at %d,%d of %d, want 3,1 of 10", at.X, at.Y, at.W)
	}
	// The second click of a double click also runs the click handlers. The
	// cell's double click handler then passes it on to the pane's.
	p.take["pane double"] = true
	click(tea.MouseLeft)
	expect(t, &p.l, "cell", "row", "pane", "cell double", "pane double")

	p.take["row"] = true
	click(tea.MouseRight)
	expect(t, &p.l, "cell right", "pane right")
	click(tea.MouseLeft)
	expect(t, &p.l, "cell", "row")

	// Pass still works when it is batched with a nil command.
	p.take["pane middle"] = true
	click(tea.MouseMiddle)
	expect(t, &p.l, "cell middle", "pane middle")

	// When no handler takes the click, nothing else happens.
	clear(p.take)
	click(tea.MouseRight)
	expect(t, &p.l, "cell right", "pane right")
}

// TestHeldClickPassesOutward checks a click on selectable text, which is
// held back until it can no longer become a double click. The click is still
// passed on when its handlers run.
func TestHeldClickPassesOutward(t *testing.T) {
	t.Parallel()

	p := &passer{take: map[string]bool{"pane": true}}
	tree := Column(Text("words here").Selectable().On(on.Click(p.fn("text")))).On(on.Click(p.fn("pane")))
	r := New()
	r.after = immediate
	r.Render(12, 1, tree)
	r.Update(down(1, 0))
	held := r.Update(release(1, 0))
	expect(t, &p.l)
	for _, msg := range drain(held) {
		r.Update(msg)
	}
	expect(t, &p.l, "text", "pane")
}

func TestEventIsRelativeToHandlerNode(t *testing.T) {
	t.Parallel()

	var got on.Event
	// The text inside has an ID. That ID must not make positions relative to
	// the text.
	bar := Box(lipgloss.NewStyle().Border(lipgloss.NormalBorder()), Text("seek").ID("label")).
		On(on.ClickAt(func(e on.Event) tea.Cmd { got = e; return nil }))
	r := New()
	r.Render(30, 5, Row(Fixed(4, nil), Fixed(10, bar)))

	r.ClickAt(6, 1)
	if got.X != 2 || got.Y != 1 || got.W != 10 || got.H != 5 || got.Screen != image.Pt(6, 1) || !got.Inside {
		t.Fatalf("ClickAt got %+v, want 2,1 in a 10×5 box", got)
	}
}

func TestRightClickAt(t *testing.T) {
	t.Parallel()

	var got []on.Event
	box := Text("menu").On(on.RightClickAt(func(e on.Event) tea.Cmd { got = append(got, e); return nil }))
	r := New()
	r.Render(30, 5, Row(Fixed(4, nil), Fixed(10, box)))

	r.ClickAt(6, 0)
	r.Update(tea.MouseClickMsg{X: 5, Y: 0, Button: tea.MouseRight})
	r.Update(tea.MouseReleaseMsg{X: 7, Y: 0, Button: tea.MouseRight})
	if len(got) != 1 || got[0].X != 3 || got[0].Screen != image.Pt(7, 0) || !got[0].Inside {
		t.Fatalf("RightClickAt got %+v, want one event at 3,0 where the button came up", got)
	}
}

func TestScrollAt(t *testing.T) {
	t.Parallel()

	type step struct{ x, y, dx, dy int }
	var got []step
	pass := false
	box := Text("map").On(on.ScrollAt(func(e on.Event, dx, dy int) tea.Cmd {
		if pass {
			return on.Pass
		}
		got = append(got, step{e.X, e.Y, dx, dy})
		return nil
	}))
	outer := 0
	r := New()
	r.Render(30, 5, Row(Fixed(4, nil), Fixed(10, box)).On(on.Scroll(func(_, dy int) tea.Cmd { outer += dy; return nil })))

	for i, b := range []tea.MouseButton{tea.MouseWheelUp, tea.MouseWheelDown, tea.MouseWheelLeft, tea.MouseWheelRight} {
		r.Update(tea.MouseWheelMsg{X: 5 + i, Y: 0, Button: b})
	}
	want := []step{{1, 0, 0, -1}, {2, 0, 0, 1}, {3, 0, -1, 0}, {4, 0, 1, 0}}
	if !slices.Equal(got, want) || outer != 0 {
		t.Errorf("ScrollAt got %v, want %v, and the node around it %d", got, want, outer)
	}
	pass = true
	r.Update(tea.MouseWheelMsg{X: 5, Y: 0, Button: tea.MouseWheelDown})
	if outer != 1 {
		t.Errorf("a step passed on moved the node around it by %d", outer)
	}
}

func TestDoubleClick(t *testing.T) {
	t.Parallel()

	var l log
	now := time.Unix(0, 0)
	r := New(WithClock(func() time.Time { return now }))
	r.Render(10, 5, Column(
		Text("a").On(on.Click(l.add("click")), on.DoubleClick(l.add("double"))),
		Text("b").On(on.DoubleClick(l.add("b double"))),
		Space(),
		Text("one two\nthree").On(on.DoubleClick(l.add("c double"))),
	))

	r.ClickAt(0, 0)
	now = now.Add(300 * time.Millisecond)
	r.ClickAt(0, 0)
	expect(t, &l, "click", "click", "double")

	// A third click starts over, and so does a click that comes too late.
	now = now.Add(100 * time.Millisecond)
	r.ClickAt(0, 0)
	now = now.Add(500 * time.Millisecond)
	r.ClickAt(0, 0)
	expect(t, &l, "click", "click")

	// Clicks on two different nodes are not a double click. Neither are two
	// clicks on one node with a click elsewhere between them.
	r.ClickAt(0, 1)
	r.ClickAt(0, 0)
	r.ClickAt(0, 1)
	r.ClickAt(0, 2) // below both
	r.ClickAt(0, 1)
	expect(t, &l, "click")

	// Neither are clicks in two places of one node, such as on two words. The
	// second can start a double click where it is.
	r.ClickAt(0, 3)
	r.ClickAt(4, 3)
	r.ClickAt(4, 4)
	expect(t, &l)
	r.ClickAt(3, 4)
	expect(t, &l, "c double")
}

func TestHover(t *testing.T) {
	t.Parallel()

	var l log
	hover := func(name string) on.Handler {
		return on.Hover(func(over bool) tea.Cmd {
			if over {
				l = append(l, "+"+name)
			} else {
				l = append(l, "-"+name)
			}
			return nil
		})
	}
	tree := func(dialog bool) Child {
		list := Column(Text("row").On(hover("row")), Text("other")).On(hover("list"))
		base := Row(Fixed(10, list), Fill(Text("beside")))
		var layers []LayerNode
		if dialog {
			layers = append(layers, Layer(Text("dialog")).Modal().Anchor(End, End))
		}
		return Overlay(base, layers...)
	}
	r := New()
	r.Render(20, 4, tree(false))

	r.Update(move(0, 0))
	expect(t, &l, "+list", "+row") // every node under the pointer
	r.Update(move(1, 0))
	expect(t, &l)
	r.Update(move(0, 1))
	expect(t, &l, "-row")
	r.Update(move(15, 0))
	expect(t, &l, "-list")
	r.Update(move(0, 0))
	expect(t, &l, "+list", "+row")

	// A dialog that opens over the page ends the hover, even though the
	// pointer doesn't move.
	r.Render(20, 4, tree(true))
	r.Update(nil)
	expect(t, &l, "-row", "-list")
	r.Render(20, 4, tree(false))
	r.Update(nil)
	expect(t, &l, "+list", "+row")

	// When the pointer leaves, the handler from the last frame drawn runs,
	// not the one from the frame in which the pointer arrived.
	r.Render(20, 4, Overlay(Row(Fixed(10, Column(Text("row").On(hover("new row")), Text("other")).On(hover("list"))))))
	r.Update(move(0, 1))
	expect(t, &l, "-new row")
	r.Render(20, 4, tree(false))
	r.Update(move(0, 0))
	expect(t, &l, "+row")

	// The hover also ends when the window loses focus, and stays ended until
	// the pointer moves. The handlers of the last frame drawn run.
	r.Render(20, 4, Overlay(Row(Fixed(10, Column(Text("row").On(hover("new row")), Text("other")).On(hover("list"))))))
	r.Update(tea.BlurMsg{})
	expect(t, &l, "-new row", "-list")
	r.Render(20, 4, tree(false))
	r.Update(nil)
	expect(t, &l)
}

func TestHoverStyle(t *testing.T) {
	t.Parallel()

	plain := lipgloss.NewStyle()
	lit := plain.Background(lipgloss.Color("#ff0000"))
	tree := Row(Text("a").Style(plain).HoverStyle(lit), Box(plain.Padding(0, 1), Text("b")).HoverStyle(lit.Padding(0, 1)))
	r := New()
	r.Render(10, 1, tree)
	for _, tt := range []struct {
		x    int
		want string
	}{
		{0, "a........."}, // on the text
		{3, ". b ......"}, // on the box
		{9, ".........."}, // on neither
	} {
		r.Update(move(tt.x, 0))
		wantHighlighted(t, r.Render(10, 1, tree), 10, tt.want)
	}
}

func TestDrag(t *testing.T) {
	t.Parallel()

	var events []on.Event
	split := 5
	tree := func() Child {
		divider := Text("|").On(on.Drag(func(e on.Event) tea.Cmd {
			events = append(events, e)
			split = e.Screen.X
			return nil
		}))
		return Row(Fixed(split, nil), Fixed(1, divider), Fill(Text("rest").On(on.Click(func() tea.Cmd {
			t.Error("the click at the end of a drag reached the node released on")
			return nil
		}))))
	}
	r := New()
	r.Render(20, 1, tree())

	r.Update(down(5, 0))
	r.Render(20, 1, tree())
	r.Update(dragTo(9, 0)) // far outside the one-cell divider
	r.Render(20, 1, tree())
	r.Update(dragTo(12, 0))
	r.Render(20, 1, tree())
	r.Update(release(12, 0))
	if split != 12 || len(events) != 4 {
		t.Fatalf("split at %d after %d events, want 12 after 4", split, len(events))
	}
	start, mid, end := events[0], events[1], events[3]
	if start.Start != image.Pt(5, 0) || !start.Inside || start.Done {
		t.Fatalf("drag start %+v", start)
	}
	// The divider moved to 9 with the drag before the next event.
	if mid.X != 4 || mid.Inside || mid.Start != image.Pt(5, 0) {
		t.Fatalf("drag motion %+v, want 4 cells right of the divider", mid)
	}
	if !end.Done || end.Msg == nil {
		t.Fatalf("drag end %+v", end)
	}

	// Pressing and releasing other buttons doesn't end the drag.
	events = nil
	r.Update(down(12, 0))
	r.Update(tea.MouseClickMsg{X: 12, Y: 0, Button: tea.MouseRight})
	r.Update(tea.MouseReleaseMsg{X: 12, Y: 0, Button: tea.MouseRight})
	r.Update(release(12, 0))
	if len(events) != 2 || events[0].Done || !events[1].Done {
		t.Fatalf("a right click ended a left drag: %+v", events)
	}

	// No drag events are sent after the release.
	events = nil
	r.Update(dragTo(3, 0))
	if len(events) != 0 {
		t.Fatalf("drag events after the release: %+v", events)
	}
}

func TestDragEnds(t *testing.T) {
	t.Parallel()

	var done, canceled int
	handle := on.Drag(func(e on.Event) tea.Cmd {
		if e.Done {
			done++
		}
		if e.Canceled {
			canceled++
			if e.Msg != nil {
				t.Errorf("a canceled drag has a %T", e.Msg)
			}
		}
		return nil
	})
	tree := func(shown, dialog bool) Child {
		var kids []Child
		if shown {
			kids = append(kids, Text("handle").On(handle))
		}
		var layers []LayerNode
		if dialog {
			layers = append(layers, Layer(Text("dialog")).Modal())
		}
		return Overlay(Column(kids...), layers...)
	}
	r := New()
	for _, tt := range []struct {
		name string
		end  func()
	}{
		{"the node leaves the frame", func() { r.Render(20, 3, tree(false, false)); r.Update(nil) }},
		{"a dialog opens over it", func() { r.Render(20, 3, tree(true, true)); r.Update(dragTo(2, 0)) }},
		{"the release is lost", func() { r.Update(move(2, 0)) }},
		{"another press comes", func() { r.Update(down(10, 2)) }},
		{"the terminal loses focus", func() { r.Update(tea.BlurMsg{}) }},
		{"esc is pressed", func() { r.Update(keyPress("esc")) }},
		{"the program cancels it", func() { r.CancelDrag() }},
		{"the button comes up", func() {}},
	} {
		done, canceled = 0, 0
		r.Render(20, 3, tree(true, false))
		r.Update(down(0, 0))
		tt.end()
		r.Update(release(0, 0))
		if done != 1 {
			t.Fatalf("%s: drag ended %d times", tt.name, done)
		}
		if want := tt.name != "the button comes up"; (canceled == 1) != want {
			t.Fatalf("%s: canceled %d times, want it canceled: %v", tt.name, canceled, want)
		}
	}
}

// TestCancelDrag checks that esc cancels a drag and reaches no key handler, and
// that nothing is dragged or clicked after it.
func TestCancelDrag(t *testing.T) {
	t.Parallel()

	var l log
	h := newKeyHarness(t)
	bar := Text("bar").On(
		on.Drag(func(e on.Event) tea.Cmd {
			switch {
			case e.Canceled:
				l.add("canceled")()
			case e.Done:
				l.add("done")()
			default:
				l.add("drag")()
			}
			return nil
		}),
		on.Click(l.add("click")), on.DoubleClick(l.add("double")),
	)
	h.layout = func() Child {
		return Column(bar, Text("text").Selectable()).ID("dialog").Keys(
			key.Do(key.New("test.close", "close", "esc", "x").WithPriority(), l.add("close")),
			key.Do(key.New("test.seq", "sequence", "g g"), l.add("sequence")),
		)
	}
	h.draw()

	// Before the pointer moves, and after.
	for _, moves := range [][]tea.Msg{nil, {dragTo(2, 0)}} {
		h.r.Update(down(0, 0))
		want := []string{"drag"}
		for _, m := range moves {
			h.r.Update(m)
			want = append(want, "drag")
		}
		if !h.key("esc") {
			t.Fatal("the drag left esc to others")
		}
		expect(t, &l, append(want, "canceled")...)
		h.r.Update(dragTo(1, 0))
		h.r.Update(release(0, 0))
		expect(t, &l)
	}

	// Other keys still work during a drag, and esc does after it.
	h.r.Update(down(0, 0))
	h.key("x")
	expect(t, &l, "drag", "close")
	h.r.Update(release(0, 0))
	h.key("esc")
	expect(t, &l, "done", "click", "close")

	// It leaves a sequence waiting, which the next esc ends.
	h.r.Update(down(0, 0))
	h.key("g", "esc")
	expect(t, &l, "drag", "canceled")
	if h.r.Pending() != "g" {
		t.Fatalf("pending %q, want g", h.r.Pending())
	}
	h.key("esc")
	h.r.Update(release(0, 0))
	expect(t, &l)

	// Selecting text isn't a drag.
	h.r.Update(down(0, 1))
	h.r.Update(dragTo(2, 1))
	h.key("esc")
	expect(t, &l, "close")
	h.r.Update(release(2, 1))
	if _, ok := h.r.CancelDrag(); ok {
		t.Fatal("canceled a drag when there was none")
	}
}

// TestCancelDragCovered checks that esc goes to a dialog that was drawn over the
// node since the last mouse event, because that has ended the drag.
func TestCancelDragCovered(t *testing.T) {
	t.Parallel()

	var l log
	h := newKeyHarness(t)
	open := false
	h.layout = func() Child {
		bar := Text("bar").On(on.Drag(func(e on.Event) tea.Cmd {
			if e.Canceled {
				l.add("canceled")()
			}
			return nil
		}))
		if !open {
			return Overlay(bar)
		}
		return Overlay(bar, Layer(Text("dialog").Keys(key.Do(key.New("test.close", "close", "esc"), l.add("close")))).Modal())
	}
	h.draw()
	h.r.Update(down(0, 0))
	open = true
	h.key("esc")
	expect(t, &l, "canceled", "close")
}

func TestDragKeys(t *testing.T) {
	t.Parallel()

	var canceled int
	keymap, err := key.NewMap(map[string][]string{"drag.cancel": {"ctrl+g"}})
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		opt  Option
		key  string
		want int
	}{
		"rebound":     {WithKeymap(keymap), "ctrl+g", 1},
		"rebound esc": {WithKeymap(keymap), "esc", 0},
		"off":         {WithDragKeys(DragKeyMap{}), "esc", 0},
	} {
		canceled = 0
		h := newKeyHarness(t, tt.opt)
		h.layout = func() Child {
			return Text("bar").On(on.Drag(func(e on.Event) tea.Cmd {
				if e.Canceled {
					canceled++
				}
				return nil
			}))
		}
		h.draw()
		h.r.Update(down(0, 0))
		if used := h.key(tt.key); canceled != tt.want || used != (tt.want > 0) {
			t.Errorf("%s: canceled %d times, want %d; used: %v", name, canceled, tt.want, used)
		}
	}
}

func TestDragFollowsNodeByTreePosition(t *testing.T) {
	t.Parallel()

	var moves int
	handle := Text("handle").On(on.Drag(func(e on.Event) tea.Cmd {
		if !e.Done {
			moves++
		}
		return nil
	}))
	tree := func(banner bool) Child {
		b := Child(Text("banner"))
		if !banner {
			b = absentNode{}
		}
		return Column(b, handle)
	}
	r := New()
	r.Render(20, 2, tree(false))
	r.Update(down(0, 0))
	// When the sibling before the node appears, the node moves on screen,
	// but its place in the tree stays the same.
	r.Render(20, 2, tree(true))
	r.Update(dragTo(2, 1))
	if moves != 2 {
		t.Fatalf("drag lost when a sibling appeared: %d moves", moves)
	}
}

func TestClickOutside(t *testing.T) {
	t.Parallel()

	var l log
	tree := func(modal bool) Child {
		base := Row(Fixed(10, Text("field").On(on.Click(l.add("field")))), Fill(Text("rest")))
		menu := Layer(Text("menu").On(on.Click(l.add("menu")))).Anchor(End, Start).On(on.ClickOutside(l.add("close menu")))
		layers := []LayerNode{menu}
		if modal {
			layers = append(layers, Layer(Text("dialog")).Modal().Anchor(Start, End).On(on.ClickOutside(l.add("backdrop"))))
		}
		return Overlay(base, layers...)
	}
	r := New()
	r.Render(20, 3, tree(false))

	// A click outside the menu also reaches the node it is on.
	r.ClickAt(1, 0)
	expect(t, &l, "close menu", "field")
	r.ClickAt(18, 0)
	expect(t, &l, "menu")

	// A click on the backdrop of a modal layer goes to that layer, not to
	// what is beneath it, including the menu.
	r.Render(20, 3, tree(true))
	r.ClickAt(1, 0)
	expect(t, &l, "backdrop")
	r.ClickAt(1, 2)
	expect(t, &l)
}

func TestMouseEscapeHatch(t *testing.T) {
	t.Parallel()

	var got []string
	r := New()
	r.Render(10, 1, Text("x").On(on.Mouse(func(e on.Event) tea.Cmd {
		got = append(got, reflect.TypeOf(e.Msg).Name())
		return nil
	})))
	for _, msg := range []tea.MouseMsg{down(0, 0), dragTo(1, 0), release(1, 0), tea.MouseWheelMsg{}, move(0, 0)} {
		r.Update(msg)
	}
	want := []string{"MouseClickMsg", "MouseMotionMsg", "MouseReleaseMsg", "MouseWheelMsg", "MouseMotionMsg"}
	if !slices.Equal(got, want) {
		t.Fatalf("on.Mouse got %v", got)
	}
}

func TestContainersTakeHandlers(t *testing.T) {
	t.Parallel()

	var l log
	style := lipgloss.NewStyle()
	tree := Column(
		Row(Text("a"), Text("b")).Gap(2).On(on.Click(l.add("row"))), // the gap is the row's
		Grid(2, Text("c"), Text("d")).On(on.Click(l.add("grid"))),
		Wrap(Text("e")).On(on.Click(l.add("wrap"))),
		Box(style.Padding(0, 1), Text("f")).On(on.Click(l.add("box"))),
		Fixed(1, Text("g")).On(on.Click(l.add("slot"))),
	)
	r := New()
	r.Render(10, 5, tree)
	for y := range 5 {
		r.ClickAt(2, y)
	}
	expect(t, &l, "row", "grid", "wrap", "box", "slot")
}

func TestOnMouseRunsHandlersOnce(t *testing.T) {
	t.Parallel()

	var l log
	r := New()
	v := r.ViewSize(10, 1, Text("x").On(on.Click(func() tea.Cmd {
		l = append(l, "click")
		return func() tea.Msg { return "sent" }
	})))
	if v.OnMouse(down(0, 0)) != nil {
		t.Fatal("a press with no handler returned a command")
	}
	r.Update(down(0, 0))
	cmd := v.OnMouse(release(0, 0))
	expect(t, &l, "click")

	// The handler's command doesn't run on the event loop. It is batched, so
	// Bubble Tea runs it in the background.
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 1 || batch[0]() != "sent" {
		t.Fatalf("OnMouse command sent %#v", cmd())
	}

	// Update skips an event whose handlers OnMouse already ran. It runs the
	// handlers for an event that OnMouse didn't see.
	if r.Update(release(0, 0)) != nil {
		t.Fatal("Update ran handlers again")
	}
	expect(t, &l)
	r.Update(down(0, 0))
	if cmd = r.Update(release(0, 0)); cmd == nil || cmd() != "sent" {
		t.Fatal("Update did not run handlers for an event OnMouse did not see")
	}
	expect(t, &l, "click")
}

func TestViewRoutesItsOwnFrame(t *testing.T) {
	t.Parallel()

	var l log
	r := New()
	shown := r.ViewSize(10, 1, Text("old").On(on.Click(l.add("old"))))
	// A newer view, which is not on screen yet, has another node in the
	// same place.
	r.ViewSize(10, 1, Text("new").On(on.Click(l.add("new"))))
	shown.OnMouse(down(0, 0))
	shown.OnMouse(release(0, 0))
	expect(t, &l, "old")
}

func TestFocusMovesBeforeHandlers(t *testing.T) {
	t.Parallel()

	var f Focus
	r := New(WithFocus(&f))
	r.Render(20, 1, Row(
		Text("field").ID("field").Focusable(),
		Text("next").ID("next").Focusable().On(on.Press(func() tea.Cmd {
			if !f.Is("next") {
				t.Error("the button was not focused before its handler ran")
			}
			f.Set("field")
			return nil
		})),
	))
	if _, ok := r.Click("next"); !ok || !f.Is("field") {
		t.Fatalf("focus is %v, want field, where the handler moved it", f.Current())
	}
}

func TestHandlersAreFreshEachFrame(t *testing.T) {
	t.Parallel()

	var got int
	tree := func(n int) Child {
		return Text("x").ID("x").On(on.Click(func() tea.Cmd { got = n; return nil }))
	}
	r := New()
	r.Render(5, 1, tree(1))
	r.Render(5, 1, tree(2)) // the same geometry, with a new handler
	r.Click("x")
	if got != 2 {
		t.Fatalf("ran the handler of frame %d, want 2", got)
	}
	if _, ok := r.Click("missing"); ok {
		t.Fatal("clicked a node not in the frame")
	}
}

func TestMsg(t *testing.T) {
	t.Parallel()

	r := New()
	r.Render(5, 1, Text("x").On(on.Click(on.Msg("hello"))))
	if cmd := r.ClickAt(0, 0); cmd == nil || cmd() != "hello" {
		t.Fatal("on.Msg did not send its message")
	}
}

func TestThrottleMouse(t *testing.T) {
	t.Parallel()

	filter := ThrottleMouse(time.Hour)
	for i, tt := range []struct {
		msg  tea.Msg
		kept bool
	}{
		{move(0, 0), true},
		{move(1, 0), false},
		{tea.MouseWheelMsg{}, true},
		{tea.MouseWheelMsg{}, false},
		{down(0, 0), true},
		{release(0, 0), true},
		{tea.KeyPressMsg{}, true},
	} {
		if got := filter(nil, tt.msg); (got != nil) != tt.kept {
			t.Fatalf("%d: %T kept %v, want %v", i, tt.msg, got != nil, tt.kept)
		}
	}
}

func mouseTree(modal bool) Child {
	items := Column(
		Text("zero").ID("item0"),
		Text("one").ID("item1"),
		Text("two").ID("item2"),
	)
	base := Row(Fixed(10, items).ID("list"), Fill(Text("main")).ID("main"))
	if !modal {
		return base
	}
	return Overlay(base, Layer(Text("modal")).ID("modal").Modal().Anchor(End, End))
}

func TestHit(t *testing.T) {
	t.Parallel()

	f := Solve(20, 4, mouseTree(false))
	if got := f.Hit(2, 1); !slices.Equal(got, []ID{"list", "item1"}) {
		t.Fatalf("Hit on item 1 = %v", got)
	}
	if got := f.Hit(2, 3); !slices.Equal(got, []ID{"list"}) {
		t.Fatalf("Hit on the list below its items = %v", got)
	}

	f = Solve(20, 4, mouseTree(true))
	if got := f.Hit(2, 1); got != nil {
		t.Fatalf("Hit outside a modal = %v, want nil", got)
	}
	if got := f.Hit(18, 3); !slices.Equal(got, []ID{"modal"}) {
		t.Fatalf("Hit on a modal = %v", got)
	}
}

// topHit returns the ID of the topmost node at x, y, or "" if there is none.
func topHit(f *Frame, x, y int) ID {
	if path := f.Hit(x, y); len(path) > 0 {
		return path[len(path)-1]
	}
	return ""
}

func TestSlideMovesHits(t *testing.T) {
	t.Parallel()

	tree := Overlay(Text("base").ID("base"), Layer(Text("up").Cursor(tea.NewCursor(1, 0))).ID("up").Transition(0.5, fx.Slide{From: fx.Bottom}))
	r := New()
	v := r.ViewSize(10, 10, tree)
	got, _ := r.Frame().Rect("up")
	laidOut, _ := Solve(10, 10, tree).Rect("up")
	if got.Min.Y <= laidOut.Min.Y || got.Size() != laidOut.Size() {
		t.Fatalf("slid layer at %v, laid out at %v", got, laidOut)
	}
	if v.Cursor == nil || v.Cursor.Y != got.Min.Y || v.Cursor.X != got.Min.X+1 {
		t.Fatalf("cursor at %+v, want it in the slid layer at %v", v.Cursor, got)
	}
	if hit := topHit(r.Frame(), got.Min.X, got.Min.Y); hit != "up" {
		t.Fatalf("a click on the slid layer went to %v", hit)
	}

	// Drawing the same frame again is skipped, but the slide must
	// still apply.
	v = r.ViewSize(10, 10, tree)
	if again, _ := r.Frame().Rect("up"); again != got || v.Cursor == nil || v.Cursor.Y != got.Min.Y {
		t.Fatalf("redrawn slid layer at %v with cursor %+v, want %v", again, v.Cursor, got)
	}
}

func TestSlidingLayerHits(t *testing.T) {
	t.Parallel()

	// The layer starts partly outside the overlay. Sliding brings clipped
	// cells into view, and a hit on them must find the layer.
	tree := Overlay(Text("base").ID("base"),
		Layer(Text("ABCD")).ID("layer").Anchor(Start, Start).Offset(-2, 0).Transition(0.5, fx.Slide{From: fx.Right}))
	r := New()
	r.Render(8, 1, tree)
	col := strings.Index(r.r.canvas.String(), "A")
	if col < 0 {
		t.Fatalf("layer not drawn: %q", r.r.canvas.String())
	}
	if hit := topHit(r.Frame(), col, 0); hit != "layer" {
		t.Fatalf("a click on the layer's A at %d went to %v", col, hit)
	}
}

// frameReader lays out a list of 100 items that is kept scrolled to item
// keep. A click on it stores the first item shown, according to ctx.Frame.
// Layout stores the frame that ctx.Frame returns during layout.
type frameReader struct {
	keep     int
	first    *int
	inLayout **Frame
}

func (l frameReader) View() string { return Render(0, 0, l) }

func (l frameReader) Layout(ctx Context) Child {
	*l.inLayout = ctx.Frame()
	return List(100, func(i int) Child { return Text(strconv.Itoa(i)) }).Keep(l.keep).ID("list").
		On(on.Click(func() tea.Cmd {
			v, _ := ctx.Frame().List("list")
			*l.first = v.First
			return nil
		}))
}

func TestContextFrame(t *testing.T) {
	t.Parallel()

	var first int
	var inLayout *Frame
	r := New()

	// Before the first frame, ctx.Frame returns nil.
	r.Render(10, 5, frameReader{keep: 50, first: &first, inLayout: &inLayout})
	if inLayout != nil {
		t.Fatalf("Layout of the first frame got frame %p, want none", inLayout)
	}
	r.ClickAt(0, 0)
	if first != 46 {
		t.Fatalf("handler read first item %d, want 46, from the frame on screen", first)
	}

	// In the next frame, Layout gets the frame before it. The click handler
	// gets the new one.
	before := r.Frame()
	r.Render(10, 5, frameReader{keep: 80, first: &first, inLayout: &inLayout})
	if inLayout != before {
		t.Fatalf("Layout got frame %p, want the one before, %p", inLayout, before)
	}
	r.ClickAt(0, 0)
	if first != 76 {
		t.Fatalf("handler read first item %d, want 76, from the frame on screen", first)
	}

	// The handlers of an older view read that view's own frame, not the
	// newer one laid out since.
	shown := r.ViewSize(10, 5, frameReader{keep: 20, first: &first, inLayout: &inLayout})
	r.ViewSize(10, 5, frameReader{keep: 90, first: &first, inLayout: &inLayout})
	shown.OnMouse(down(0, 0))
	shown.OnMouse(release(0, 0))
	if first != 16 {
		t.Fatalf("older view's handler read first item %d, want 16, from its own frame", first)
	}

	// Outside a Root there is no frame.
	inLayout = before
	Render(10, 5, frameReader{keep: 50, first: &first, inLayout: &inLayout})
	if inLayout != nil {
		t.Fatalf("Layout outside a Root got frame %p, want none", inLayout)
	}
}

// TestEveryNodeTakesHandlers checks the node types that got an ID and
// handlers later than the others.
func TestEveryNodeTakesHandlers(t *testing.T) {
	t.Parallel()

	var l log
	click := func(name string) on.Handler { return on.Click(l.add(name)) }
	nodes := []struct {
		name string
		node Child
	}{
		{"center", Centered(Text("c")).ID("center").On(click("center"))},
		{"scroll", Scroll(Text("s"), 0).ID("scroll").On(click("scroll"))},
		{"transition", Transition(1, Text("t")).ID("transition").On(click("transition"))},
		{"drawable", Drawable(uv.NewStyledString("d")).ID("drawable").On(click("drawable"))},
		{"overlay", Overlay(Text("o")).ID("overlay").On(click("overlay"))},
		{"marquee", Marquee("m", 0).ID("marquee").On(click("marquee"))},
		{"skeleton", Skeleton(3).ID("skeleton").On(click("skeleton"))},
		{"minsize", MinSize(1, 1, Text("n")).ID("minsize").On(click("minsize"))},
		{"scrollbar", Scrollbar(10, 2, 0).ID("scrollbar").On(click("scrollbar"))},
		{"rule", Rule(lipgloss.NormalBorder()).ID("rule").On(click("rule"))},
	}
	slots := make([]Child, len(nodes))
	names := make([]string, len(nodes))
	for i, n := range nodes {
		slots[i], names[i] = Fixed(1, n.node), n.name
	}
	r := New()
	r.Render(10, len(nodes), Column(slots...))
	for y, n := range nodes {
		expectRect(t, r.Frame(), ID(n.name), image.Rect(0, y, 10, y+1))
		r.ClickAt(0, y)
	}
	expect(t, &l, names...)
	for _, n := range nodes {
		if _, ok := r.Click(ID(n.name)); !ok {
			t.Fatalf("Click(%q) found no node", n.name)
		}
	}
	expect(t, &l, names...)
}

// TestTransitionEntryMoves checks that the frame entry of a transition moves
// with its cells, like the entries of the nodes inside it.
func TestTransitionEntryMoves(t *testing.T) {
	t.Parallel()

	r := New()
	r.Render(10, 1, Transition(0.5, Text("abc").ID("text"), fx.Slide{From: Right}).ID("transition"))
	text, _ := r.Frame().Rect("text")
	tr, _ := r.Frame().Rect("transition")
	if text.Min.X == 0 {
		t.Fatalf("the transition's child did not move: %v", text)
	}
	if tr.Min != text.Min {
		t.Fatalf("the transition is at %v, but what is in it is at %v", tr, text)
	}
}

// TestPresentTakesHandlers checks that a hidden presence stays absent from
// the frame when it has an ID and handlers.
func TestPresentTakesHandlers(t *testing.T) {
	t.Parallel()

	var l log
	p := anim.NewPresence()
	tree := func() Child {
		return Column(Present(p, Text("p")).ID("present").On(on.Click(l.add("present"))), Text("b").ID("b"))
	}
	f := Solve(5, 2, tree())
	if _, ok := f.Rect("present"); ok {
		t.Fatal("a hidden presence has an entry")
	}
	expectRect(t, f, "b", image.Rect(0, 0, 5, 1))

	p.Show()
	r := New()
	r.Render(5, 2, tree())
	r.ClickAt(0, 0)
	expect(t, &l, "present")
}

// leavingPresence returns a presence that was shown and then hidden, along
// with its clock. The presence is animating out until the clock moves on.
func leavingPresence() (anim.Presence, *time.Time) {
	now := time.Unix(1, 0)
	p := anim.NewPresence(anim.Duration(time.Second), anim.Clock(func() time.Time { return now }))
	p.ShowAt(now)
	now = now.Add(2 * time.Second)
	p.Advance(now)
	p.HideAt(now)
	return p, &now
}

// TestLeavingLayerTakesNoInput checks that a modal layer that is animating
// out is drawn, but runs none of its handlers. It still keeps clicks from
// what is beneath it until it is gone.
func TestLeavingLayerTakesNoInput(t *testing.T) {
	t.Parallel()

	var l log
	p, now := leavingPresence()
	tree := func() Child {
		return Overlay(
			Text("base").ID("base").On(on.Click(l.add("base"))),
			Layer(Text("ok").ID("ok").On(on.Click(l.add("ok")))).ID("dialog").
				Modal().On(on.ClickOutside(l.add("outside"))).Presence(p),
		)
	}
	r := New()
	r.Render(20, 5, tree())
	if _, ok := r.Frame().Rect("ok"); !ok {
		t.Fatal("a layer animating out isn't in the frame")
	}
	r.Click("ok")
	r.ClickAt(0, 0)
	expect(t, &l)

	*now = now.Add(2 * time.Second)
	p.Advance(*now)
	r.Render(20, 5, tree())
	r.ClickAt(0, 0)
	expect(t, &l, "base")
}

// TestLeavingLayerIsNotFocusable checks that the focus skips the nodes of a
// layer that is animating out.
func TestLeavingLayerIsNotFocusable(t *testing.T) {
	t.Parallel()

	p, _ := leavingPresence()
	f := Solve(20, 5, Overlay(
		Text("base").ID("base").Focusable(),
		Layer(Text("ok").ID("ok").Focusable()).Presence(p),
	))
	var focus Focus
	focus.Next(f)
	focus.Next(f)
	if id := focus.Current(); id != "base" {
		t.Fatalf("focused %q, want only base to be focusable", id)
	}
}

// TestInertLayerTakesNoInput checks that an inert layer is drawn, while the
// mouse and the focus go to what is beneath it.
func TestInertLayerTakesNoInput(t *testing.T) {
	t.Parallel()

	var l log
	hover := func(name string) on.Handler {
		return on.Hover(func(over bool) tea.Cmd {
			l = append(l, name+" hover "+strconv.FormatBool(over))
			return nil
		})
	}
	r := New()
	out := r.Render(4, 1, Overlay(
		Text("base").ID("base").Focusable().On(on.Click(l.add("base")), hover("base")),
		Layer(Column(Text("over").ID("over").Focusable().On(on.Click(l.add("over")), hover("over")))).
			On(on.ClickOutside(l.add("outside"))).Inert(),
	))
	if got := ansi.Strip(out); got != "over" {
		t.Errorf("drew %q, want the inert layer", got)
	}
	r.Update(tea.MouseMotionMsg{X: 1, Y: 0})
	r.ClickAt(1, 0)
	expect(t, &l, "base hover true", "base")

	var focus Focus
	focus.Next(r.Frame())
	focus.Next(r.Frame())
	if id := focus.Current(); id != "base" {
		t.Errorf("focused %q, want only base to be focusable", id)
	}
}

// TestInertLayerWithPresence checks that a presence that shows a layer
// doesn't make it take input again, whichever of the two is set first.
func TestInertLayerWithPresence(t *testing.T) {
	t.Parallel()

	shown := anim.NewPresence()
	shown.Show()
	for name, layer := range map[string]func(LayerNode) LayerNode{
		"before": func(n LayerNode) LayerNode { return n.Inert().Presence(shown) },
		"after":  func(n LayerNode) LayerNode { return n.Presence(shown).Inert() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var l log
			r := New()
			r.Render(4, 1, Overlay(
				Text("base").On(on.Click(l.add("base"))),
				layer(Layer(Text("over").On(on.Click(l.add("over"))))),
			))
			r.ClickAt(1, 0)
			expect(t, &l, "base")
		})
	}
}

// TestLeavingPresentTakesNoInput checks that a node shown with Present runs
// none of its handlers while it animates out. A click then reaches the node
// around it.
func TestLeavingPresentTakesNoInput(t *testing.T) {
	t.Parallel()

	var l log
	p, _ := leavingPresence()
	r := New()
	r.Render(10, 1, Row(Fill(Present(p, Text("toast").On(on.Click(l.add("toast")))))).On(on.Click(l.add("row"))))
	r.ClickAt(0, 0)
	expect(t, &l, "row")
}

// TestLeavingLayerEndsHover checks a node that is hovered when its layer
// starts to animate out. The node is told that the pointer left once the
// pointer moves.
func TestLeavingLayerEndsHover(t *testing.T) {
	t.Parallel()

	var l log
	shown := anim.NewPresence()
	shown.Show()
	leaving, _ := leavingPresence()
	tree := func(p anim.Presence) Child {
		return Overlay(Text("base"), Layer(Text("card").ID("card").On(on.Hover(func(over bool) tea.Cmd {
			l = append(l, "hover "+strconv.FormatBool(over))
			return nil
		}))).Anchor(Start, Start).Presence(p))
	}
	r := New()
	r.Render(20, 5, tree(shown))
	r.Update(tea.MouseMotionMsg{X: 1, Y: 0})
	expect(t, &l, "hover true")

	r.Render(20, 5, tree(leaving))
	r.Update(tea.MouseMotionMsg{X: 2, Y: 0})
	expect(t, &l, "hover false")
}

// TestLeavingLayerPassesToDialogBeneath checks clicks while the top dialog
// of a stack animates out. They go to the dialog beneath it.
func TestLeavingLayerPassesToDialogBeneath(t *testing.T) {
	t.Parallel()

	var l log
	shown := anim.NewPresence()
	shown.Show()
	leaving, _ := leavingPresence()
	r := New()
	r.Render(20, 5, Overlay(
		Text("base").On(on.Click(l.add("base"))),
		Layer(Text("first").ID("first").On(on.Click(l.add("first")))).Anchor(Start, Start).
			Modal().On(on.ClickOutside(l.add("outside first"))).Presence(shown),
		Layer(Text("second").On(on.Click(l.add("second")))).Anchor(Start, Start).
			Modal().On(on.ClickOutside(l.add("outside second"))).Presence(leaving),
	))
	r.ClickAt(0, 0)
	expect(t, &l, "first")
	r.ClickAt(15, 4)
	expect(t, &l, "outside first")
}

// TestLeavingPresentTakesFloatsInput checks a layer that floats inside a
// node shown with Present. The layer takes no input while the node animates
// out, even though it is painted after the node.
func TestLeavingPresentTakesFloatsInput(t *testing.T) {
	t.Parallel()

	var l log
	p, _ := leavingPresence()
	r := New()
	r.Render(20, 5, Column(Present(p, Overlay(
		Text("in"),
		Layer(Text("float").ID("float").On(on.Click(l.add("float")))).Float(),
	))))
	if _, ok := r.Frame().Rect("float"); !ok {
		t.Fatal("the float isn't in the frame")
	}
	r.Click("float")
	expect(t, &l)
}

// TestLeavingLayerEndsDrag checks that a drag ends when its layer starts to
// animate out, and that the handler that began the drag is told.
func TestLeavingLayerEndsDrag(t *testing.T) {
	t.Parallel()

	var moves, done int
	handle := on.Drag(func(e on.Event) tea.Cmd {
		if e.Done {
			done++
		} else {
			moves++
		}
		return nil
	})
	shown := anim.NewPresence()
	shown.Show()
	leaving, _ := leavingPresence()
	tree := func(p anim.Presence) Child {
		return Overlay(Text("base"), Layer(Text("handle").On(handle)).Anchor(Start, Start).Presence(p))
	}
	r := New()
	r.Render(20, 3, tree(shown))
	r.Update(down(0, 0))
	r.Update(dragTo(1, 0))
	before := moves
	r.Render(20, 3, tree(leaving))
	r.Update(dragTo(2, 0))
	if done != 1 || moves != before {
		t.Fatalf("drag ended %d times and moved %d more, want once and none", done, moves-before)
	}
	r.Update(release(2, 0))
	if done != 1 {
		t.Fatalf("drag ended %d times after the release, want once", done)
	}
}

// TestLeavingLayerEndsSelection checks that a selection being dragged ends
// when its layer starts to animate out. It ends with the first mouse event
// after the frame in which the layer starts to leave.
func TestLeavingLayerEndsSelection(t *testing.T) {
	t.Parallel()

	shown := anim.NewPresence()
	shown.Show()
	leaving, _ := leavingPresence()
	tree := func(p anim.Presence) Child {
		return Overlay(Text("base"), Layer(Text("hello world").Selectable()).Anchor(Start, Start).Presence(p))
	}
	r := New()
	r.after = immediate
	r.Render(20, 3, tree(shown))
	r.Update(down(0, 0))
	r.Render(20, 3, tree(shown))
	r.Update(dragTo(4, 0))
	r.Render(20, 3, tree(shown))
	if _, ok := r.Selection(); !ok {
		t.Fatal("nothing selected while the layer is shown")
	}
	r.Render(20, 3, tree(leaving))
	r.Update(dragTo(8, 0))
	if text, ok := r.Selection(); ok || r.sel.ok || r.sel.dragging {
		t.Fatalf("selected %q in a layer animating out", text)
	}
}

// TestNodesFollowTheirNearestID checks that a button without an ID is still
// the same node after its window, a layer with an ID, is raised by the
// press. The button is known by its place in the window. The release
// therefore still finds it, for a click, a double click, and a drag.
func TestNodesFollowTheirNearestID(t *testing.T) {
	t.Parallel()

	var l log
	order := []string{"a", "b"}
	tree := func() Child {
		layers := make([]LayerNode, 0, len(order))
		for _, name := range order {
			raise := on.Mouse(func(e on.Event) tea.Cmd {
				if _, ok := e.Msg.(tea.MouseClickMsg); ok {
					order = append(slices.DeleteFunc(order, func(s string) bool { return s == name }), name)
				}
				return nil
			})
			x := 0
			if name == "b" {
				x = 5
			}
			button := Text(name).On(
				on.Click(l.add(name+" click")),
				on.DoubleClick(l.add(name+" double")),
				on.Drag(func(e on.Event) tea.Cmd {
					if !e.Done && e.Screen != e.Start {
						l.add(name + " drag")()
					}
					return nil
				}),
			)
			layers = append(layers, Layer(Row(button, Space())).ID(ID(name)).
				Anchor(Start, Start).Offset(x, 0).Size(5, 1).On(raise))
		}
		return Overlay(Text(""), layers...)
	}
	now := time.Unix(0, 0)
	r := New(WithClock(func() time.Time { return now }))
	click := func(x int) {
		r.Render(10, 1, tree())
		r.Update(down(x, 0))
		r.Render(10, 1, tree())
		r.Update(release(x, 0))
	}

	click(0)
	if !slices.Equal(order, []string{"b", "a"}) {
		t.Fatalf("order is %q, want a raised", order)
	}
	expect(t, &l, "a click")

	click(5)
	now = now.Add(100 * time.Millisecond)
	expect(t, &l, "b click")
	click(0)
	now = now.Add(100 * time.Millisecond)
	click(0)
	expect(t, &l, "a click", "a click", "a double")

	r.Render(10, 1, tree())
	r.Update(down(5, 0))
	r.Render(10, 1, tree())
	r.Update(dragTo(6, 0))
	r.Render(10, 1, tree())
	r.Update(release(6, 0))
	expect(t, &l, "b drag")
}

// TestDown checks that any button going down runs the Down handlers of every
// node under the pointer, innermost first. Clicks on those nodes still work.
func TestDown(t *testing.T) {
	t.Parallel()

	var l log
	tree := Column(
		Row(
			Text("button").On(on.Click(l.add("click")), on.Down(l.add("button down"))),
			Space(),
		).On(on.Down(l.add("window down"))),
		Text("beside"),
	)
	r := New()
	r.Render(10, 2, tree)

	r.Update(down(0, 0))
	expect(t, &l, "button down", "window down")
	r.Update(release(0, 0))
	expect(t, &l, "click")

	r.Update(down(8, 0))
	r.Update(release(8, 0))
	expect(t, &l, "window down")

	r.Update(tea.MouseClickMsg{X: 8, Y: 0, Button: tea.MouseRight})
	expect(t, &l, "window down")
	r.Update(tea.MouseReleaseMsg{X: 8, Y: 0, Button: tea.MouseRight})

	r.Update(down(0, 1))
	expect(t, &l)
}

func TestDragIsNotAClick(t *testing.T) {
	t.Parallel()

	var l log
	tree := Text("title bar").On(
		on.Drag(func(on.Event) tea.Cmd { return nil }),
		on.Click(l.add("click")),
		on.DoubleClick(l.add("double click")),
	)
	r := New()
	r.Render(10, 1, tree)

	// Two drags in a row that end on the node are not clicks, and not a
	// double click.
	for range 2 {
		r.Update(down(0, 0))
		r.Update(dragTo(3, 0))
		r.Update(release(3, 0))
	}
	expect(t, &l)

	// A drag that comes back to where it started is not a click either.
	r.Update(down(0, 0))
	r.Update(dragTo(3, 0))
	r.Update(release(0, 0))
	expect(t, &l)

	// A press released where it went down is still a click.
	r.Update(down(0, 0))
	r.Update(release(0, 0))
	expect(t, &l, "click")
}

// TestDragTakesPress checks that a press on a node with a drag handler, let go
// in place, clicks that node and the nodes in it, but not the nodes around it.
func TestDragTakesPress(t *testing.T) {
	t.Parallel()

	var l log
	now := time.Unix(1, 0)
	r := New(WithClock(func() time.Time { return now }))
	press := func(x int) {
		r.Update(down(x, 0))
		r.Update(release(x, 0))
	}
	drag := func(cmd tea.Cmd) on.Handler { return on.Drag(func(on.Event) tea.Cmd { return cmd }) }
	draw := func(inner ...on.Handler) {
		now = now.Add(time.Minute) // too late for a double click with what came before
		r.Render(10, 1, Row(Fixed(4, Row(Text("in").On(inner...))), Fixed(6, Text("beside"))).
			On(on.Click(l.add("row")), on.DoubleClick(l.add("row double"))))
	}

	// Neither the click nor the double click reaches the row.
	draw(drag(nil))
	press(0)
	press(0)
	expect(t, &l)
	// They do on the rest of the row.
	press(6)
	press(6)
	expect(t, &l, "row", "row", "row double")

	// The node's own handlers still run.
	draw(drag(nil), on.Click(l.add("own")), on.DoubleClick(l.add("own double")))
	press(0)
	press(0)
	expect(t, &l, "own", "own", "own double")

	// A click passed on from there stops at the node too.
	draw(drag(nil), on.Click(func() tea.Cmd { return on.Pass }))
	press(0)
	expect(t, &l)
	press(6)
	expect(t, &l, "row")

	// A drag that passes leaves the press to the row.
	draw(drag(on.Pass))
	press(0)
	press(0)
	expect(t, &l, "row", "row", "row double")

	// Another button still clicks the row, during the drag as well.
	r.Render(10, 1, Row(Text("in").On(drag(nil))).On(on.RightClick(l.add("right"))))
	r.Update(down(0, 0))
	r.Update(tea.MouseClickMsg{Button: tea.MouseRight})
	r.Update(release(0, 0))
	r.Update(tea.MouseReleaseMsg{Button: tea.MouseRight})
	expect(t, &l, "right")
}

// TestDragTakesPressAcrossNodes checks which nodes a press clicks when they
// aren't the ones that it went down on, or are around the one dragged.
func TestDragTakesPressAcrossNodes(t *testing.T) {
	t.Parallel()

	var l log
	r := New()
	nop := on.Drag(func(on.Event) tea.Cmd { return nil })

	// A node in the one dragged is clicked.
	r.Render(10, 1, Row(Row(Text("in").On(on.Click(l.add("in")))).On(nop)).On(on.Click(l.add("row"))))
	r.Update(down(0, 0))
	r.Update(release(0, 0))
	expect(t, &l, "in")

	// The press removes the node, such as a button that goes away. The row it
	// was in isn't clicked.
	row := func(parts ...Child) Child { return Row(parts...).ID("row").On(on.Click(l.add("row"))) }
	r.Render(10, 1, row(Text("in").ID("in").On(nop)))
	r.Update(down(0, 0))
	r.Render(10, 1, row(Text("gone").ID("gone")))
	r.Update(release(0, 0))
	expect(t, &l)
	r.Update(down(0, 0))
	r.Update(release(0, 0))
	expect(t, &l, "row")
}
