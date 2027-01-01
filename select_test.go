// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// selectDrag presses at the first point, drags through the others, and
// releases at the last. It draws tree between events, as Bubble Tea would.
// It returns the message that the release sent, if any.
func selectDrag(r *Root, w, h int, tree func() Child, mod tea.KeyMod, pts ...[2]int) (SelectionMsg, bool) {
	r.after = immediate
	r.Render(w, h, tree())
	first, last := pts[0], pts[len(pts)-1]
	r.Update(tea.MouseClickMsg{X: first[0], Y: first[1], Button: tea.MouseLeft, Mod: mod})
	r.Render(w, h, tree())
	for _, p := range pts[1:] {
		r.Update(dragTo(p[0], p[1]))
		r.Render(w, h, tree())
	}
	cmd := r.Update(release(last[0], last[1]))
	r.Render(w, h, tree())
	// Messages that the Root sends to itself, such as a click held back, are
	// given back to it, as Bubble Tea would do.
	for range 4 {
		var next []tea.Cmd
		for _, msg := range drain(cmd) {
			switch msg := msg.(type) {
			case SelectionMsg:
				return msg, true
			case selDoneMsg, clickMsg:
				next = append(next, r.Update(msg))
			}
		}
		cmd = tea.Batch(next...)
	}
	return SelectionMsg{}, false
}

// immediate replaces a Root's after in tests. It sends the message at once.
func immediate(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
	return func() tea.Msg { return fn(time.Time{}) }
}

// drain runs cmd and the commands it batches, and returns their messages.
func drain(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, drain(c)...)
		}
		return out
	case nil:
		return nil
	default:
		return []tea.Msg{msg}
	}
}

func wantSelection(t *testing.T, r *Root, want string) {
	t.Helper()
	got, ok := r.Selection()
	if want == "" {
		if ok {
			t.Fatalf("selected %q, want nothing", got)
		}
		return
	}
	if !ok || got != want {
		t.Fatalf("selected %q (%v), want %q", got, ok, want)
	}
}

var bordered = lipgloss.NewStyle().Border(lipgloss.NormalBorder())

func TestSelectInsideBox(t *testing.T) {
	t.Parallel()

	tree := func() Child {
		return Row(
			Fixed(12, Box(bordered, Text("alpha one\nbeta two\ngamma"))).ID("left").Selectable(),
			Fill(Box(bordered, Text("other"))),
		)
	}
	r := New()
	// Drag from "one" on the first line to "two" on the second, then past
	// the box's right side. The selection stays inside the box and leaves
	// out the box's border.
	msg, ok := selectDrag(r, 20, 5, tree, 0, [2]int{7, 1}, [2]int{4, 2}, [2]int{18, 2})
	if !ok {
		t.Fatal("no SelectionMsg sent")
	}
	if want := "one\nbeta two"; msg.Text != want || msg.ID != "left" {
		t.Fatalf("SelectionMsg = %+v, want %q in left", msg, want)
	}
	wantSelection(t, r, "one\nbeta two")

	// The selected cells are drawn on a background between the terminal's
	// two default colors. The border isn't.
	out := r.Render(20, 5, tree())
	if !strings.Contains(out, "48;2;66;66;66mone") {
		t.Fatalf("selection not drawn on a background between the terminal's colors:\n%q", out)
	}

	// A click ends the selection.
	r.Update(down(3, 3))
	r.Update(release(3, 3))
	wantSelection(t, r, "")
}

func TestSelectClickSelectsNothing(t *testing.T) {
	t.Parallel()

	var l log
	tree := func() Child {
		return Column(Text("item").On(on.Click(l.add("click"))), Text("body")).Selectable()
	}
	r := New()
	if _, ok := selectDrag(r, 10, 2, tree, 0, [2]int{1, 0}); ok {
		t.Fatal("a click sent a SelectionMsg")
	}
	wantSelection(t, r, "")
	expect(t, &l, "click")

	// A drag that selects within the item doesn't click it.
	selectDrag(r, 10, 2, tree, 0, [2]int{0, 0}, [2]int{3, 0})
	wantSelection(t, r, "item")
	expect(t, &l)
}

func TestSelectDragHandlerWins(t *testing.T) {
	t.Parallel()

	var drags int
	tree := func() Child {
		return Column(
			Text("grip").On(on.Drag(func(on.Event) tea.Cmd { drags++; return nil })),
			Text("text"),
		).Selectable()
	}
	r := New()
	selectDrag(r, 10, 2, tree, 0, [2]int{0, 0}, [2]int{3, 1})
	wantSelection(t, r, "")
	if drags == 0 {
		t.Fatal("the drag handler did not run")
	}
	// A drag that starts outside the grip selects the column's text.
	selectDrag(r, 10, 2, tree, 0, [2]int{0, 1}, [2]int{3, 1})
	wantSelection(t, r, "text")
}

func TestSelectScrolledText(t *testing.T) {
	t.Parallel()

	lines := []string{"one", "two", "three", "four", "five"}
	offset := 0
	tree := func() Child {
		return Scroll(Text(strings.Join(lines, "\n")).Selectable(), offset)
	}
	r := New()
	selectDrag(r, 10, 2, tree, 0, [2]int{0, 0}, [2]int{4, 1})
	wantSelection(t, r, "one\ntwo")

	// When the selected text is scrolled out of sight, the selection still
	// has it and moves with it.
	offset = 3
	r.Render(10, 2, tree())
	wantSelection(t, r, "one\ntwo")
}

func TestSelectScrolledBoxFollowsItsText(t *testing.T) {
	t.Parallel()

	offset := 0
	tree := func() Child {
		return Box(lipgloss.NewStyle(), Scroll(Column(Text("one"), Text("two"), Text("three")), offset)).Selectable()
	}
	r := New()
	selectDrag(r, 10, 2, tree, 0, [2]int{0, 0}, [2]int{4, 1})
	wantSelection(t, r, "one\ntwo")
	// The selection is on the text inside the box. When that text scrolls,
	// the selection moves with it, and it stays even when the text is out
	// of sight.
	offset = 2
	r.Render(10, 2, tree())
	wantSelection(t, r, "one\ntwo")
}

func TestSelectUnderDialog(t *testing.T) {
	t.Parallel()

	dialog := false
	tree := func() Child {
		var layers []LayerNode
		if dialog {
			layers = append(layers, Layer(Text("DIALOG")).Anchor(Start, Start))
		}
		return Overlay(Text("base text here").Selectable(), layers...)
	}
	r := New()
	selectDrag(r, 14, 1, tree, 0, [2]int{0, 0}, [2]int{8, 0})
	wantSelection(t, r, "base text")

	// The dialog covers the selection, which still has the text beneath
	// the dialog.
	dialog = true
	out := ansi.Strip(r.Render(14, 1, tree()))
	if !strings.HasPrefix(out, "DIALOG") {
		t.Fatalf("dialog not drawn over the selection: %q", out)
	}
	wantSelection(t, r, "base text")
}

func TestSelectBlock(t *testing.T) {
	t.Parallel()

	tree := func() Child { return Text("abcdef\nghijkl\nmnopqr").Selectable() }
	r := New()
	selectDrag(r, 6, 3, tree, tea.ModAlt, [2]int{1, 0}, [2]int{3, 2})
	wantSelection(t, r, "bcd\nhij\nnop")

	selectDrag(r, 6, 3, tree, 0, [2]int{1, 0}, [2]int{3, 2})
	wantSelection(t, r, "bcdef\nghijkl\nmnop")
}

func TestSelectWide(t *testing.T) {
	t.Parallel()

	tree := func() Child { return Text("a日本b").Selectable() }
	r := New()
	// A drag that starts on the second half of 日 takes the whole character.
	selectDrag(r, 6, 1, tree, 0, [2]int{2, 0}, [2]int{4, 0})
	wantSelection(t, r, "日本")
}

func TestSelectNodeGone(t *testing.T) {
	t.Parallel()

	shown := true
	tree := func() Child {
		if !shown {
			return Text("other")
		}
		return Text("selectable").ID("text").Selectable()
	}
	r := New()
	selectDrag(r, 10, 1, tree, 0, [2]int{0, 0}, [2]int{3, 0})
	wantSelection(t, r, "sele")
	shown = false
	r.Render(10, 1, tree())
	r.Update(nil)
	wantSelection(t, r, "")
}

func TestSelectionColors(t *testing.T) {
	t.Parallel()

	tree := func() Child { return Text("abc").Selectable() }
	r := New(WithSelectionStyle(lipgloss.NewStyle().Background(lipgloss.Color("#ff0000"))))
	selectDrag(r, 3, 1, tree, 0, [2]int{0, 0}, [2]int{1, 0})
	out := r.Render(3, 1, tree())
	if !strings.Contains(out, "48;2;255;0;0") || strings.Contains(out, "\x1b[7m") {
		t.Fatalf("selection not drawn with its colors: %q", out)
	}
}

func TestSelectionWithoutColors(t *testing.T) {
	t.Parallel()

	const reversed = "\x1b[7m"
	tree := func() Child { return Text("abc").Selectable() }
	draw := func(prepare func(r *Root), opts ...Option) string {
		r := New(opts...)
		prepare(r)
		selectDrag(r, 3, 1, tree, 0, [2]int{0, 0}, [2]int{1, 0})
		return r.Render(3, 1, tree())
	}
	terminal := func(r *Root) { r.Update(tea.ColorProfileMsg{Profile: colorprofile.ASCII}) }
	theme := func(r *Root) { r.SetTheme(style.Terminal(style.Colors{}, colorprofile.ASCII)) }
	background := WithSelectionStyle(lipgloss.NewStyle().Background(lipgloss.Color("#ff0000")))
	underlined := WithSelectionStyle(lipgloss.NewStyle().Underline(true))
	for name, tc := range map[string]struct {
		out  string
		want bool
	}{
		"colors":           {draw(func(*Root) {}), false},
		"terminal without": {draw(terminal), true},
		"theme without":    {draw(theme), true},
		"background":       {draw(terminal, background), true},
		"underline":        {draw(terminal, underlined), false},
	} {
		if got := strings.Contains(tc.out, reversed); got != tc.want {
			t.Errorf("%s: reversed is %v: %q", name, got, tc.out)
		}
	}
}

// TestSelectionWithoutRoot draws a selection with Render, which has no theme.
func TestSelectionWithoutRoot(t *testing.T) {
	t.Parallel()

	buf := NewBuffer("abc")
	sel := Range{Head: Pos{Col: 2}}
	if got := Render(4, 1, Viewport(buf).Caret(&sel)); ansi.Strip(got) == got {
		t.Errorf("the selection isn't drawn: %q", got)
	}
}

func TestSelectLayer(t *testing.T) {
	t.Parallel()

	tree := func() Child {
		return Overlay(Text("base base base\nbase base base\nbase base base"),
			Layer(Box(bordered, Column(Text("title"), Text("token")))).Anchor(Start, Start).ID("dialog").Selectable())
	}
	r := New()
	msg, _ := selectDrag(r, 14, 3, tree, 0, [2]int{1, 1}, [2]int{5, 1})
	if msg.Text != "title" || msg.ID != "dialog" {
		t.Fatalf("SelectionMsg = %+v, want title in dialog", msg)
	}
}

func TestSelectWordAndLine(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	tree := func() Child { return Text("GET /api/v1/orders 200\nnext line").Selectable() }
	r := New(WithClock(func() time.Time { return now }))
	click := func(x int) (SelectionMsg, bool) { return selectDrag(r, 22, 2, tree, 0, [2]int{x, 0}) }

	if _, ok := click(8); ok {
		t.Fatal("a click sent a SelectionMsg")
	}
	// A double click selects the word. A whole path counts as one word.
	if msg, ok := click(8); !ok || msg.Text != "/api/v1/orders" {
		t.Fatalf("double click sent %+v (%v), want the path", msg, ok)
	}
	wantSelection(t, r, "/api/v1/orders")
	// A triple click selects the line.
	click(8)
	wantSelection(t, r, "GET /api/v1/orders 200")
	// A fourth click starts over as a single click.
	click(8)
	wantSelection(t, r, "")

	// Clicks too far apart are not a double click.
	click(1)
	now = now.Add(time.Second)
	click(1)
	wantSelection(t, r, "")

	// A drag after a double click selects whole words.
	selectDrag(r, 22, 2, tree, 0, [2]int{1, 0}, [2]int{8, 0})
	wantSelection(t, r, "GET /api/v1/orders")
}

func TestSelectScrollsPastTheEdge(t *testing.T) {
	t.Parallel()

	lines := make([]string, 10)
	for i := range lines {
		lines[i] = "line " + string(rune('0'+i))
	}
	offset := 0
	tree := func() Child {
		return Column(
			Fixed(3, Scroll(Text(strings.Join(lines, "\n")).Selectable(), offset)).
				On(on.Scroll(func(_, dy int) tea.Cmd { offset = min(max(offset+dy, 0), 7); return nil })),
			Text("status"),
		)
	}
	r := New()
	r.Render(10, 4, tree())
	r.Update(down(0, 0))
	r.Render(10, 4, tree())
	// While the pointer is held below the text, on the status line, the drag
	// scrolls the text.
	if cmd := r.Update(dragTo(3, 3)); cmd == nil {
		t.Fatal("dragging past the edge did not start scrolling")
	}
	r.Render(10, 4, tree())
	if cmd := r.Update(dragTo(4, 3)); cmd != nil {
		t.Fatal("a second tick was started while one is due")
	}
	r.Render(10, 4, tree())
	wantSelection(t, r, "line 0\nline 1\nline 2\nline")

	// Each tick scrolls one step, like the wheel. The selection follows the
	// pointer onto the text that scrolled into sight.
	r.Update(selScrollMsg{root: r})
	r.Render(10, 4, tree())
	if offset != 1 {
		t.Fatalf("offset %d after a tick, want 1", offset)
	}
	wantSelection(t, r, "line 0\nline 1\nline 2\nline 3\nline")
	for range 10 {
		r.Update(selScrollMsg{root: r})
		r.Render(10, 4, tree())
	}
	if offset != 7 {
		t.Fatalf("offset %d after scrolling to the end, want 7", offset)
	}
	// At the end of the text, the ticks stop.
	if cmd := r.Update(selScrollMsg{root: r}); cmd != nil {
		t.Fatal("still scrolling at the end")
	}
	r.Update(release(4, 3))
	got, _ := r.Selection()
	if !strings.HasSuffix(got, "line 8\nline 9") {
		t.Fatalf("selected %q, want it to run to the last line", got)
	}
}

// TestSelectScrollsOutward checks a drag past the edge of text in a scroll
// that is at its end but partly out of sight in the page around it. The drag
// scrolls the page, as the wheel would.
func TestSelectScrollsOutward(t *testing.T) {
	t.Parallel()

	lines := make([]string, 10)
	for i := range lines {
		lines[i] = "line " + string(rune('0'+i))
	}
	inner, page := 7, 0
	clamped := func(at *int, most int) on.Handler {
		return on.Scroll(func(_, dy int) tea.Cmd {
			was := *at
			if *at = min(max(*at+dy, 0), most); *at == was {
				return on.Pass
			}
			return nil
		})
	}
	tree := func() Child {
		return Column(
			Fixed(4, Scroll(Column(
				Text("a\nb\nc"),
				Fixed(3, Scroll(Text(strings.Join(lines, "\n")).Selectable(), inner)).On(clamped(&inner, 7)),
			), page)).On(clamped(&page, 2)),
			Text("status"),
		)
	}
	r := New()
	r.Render(10, 5, tree())
	// Only the first row of the inner scroll, line 7, is in sight.
	r.Update(down(0, 3))
	r.Render(10, 5, tree())
	if cmd := r.Update(dragTo(3, 4)); cmd == nil {
		t.Fatal("dragging past the edge did not start scrolling")
	}
	r.Render(10, 5, tree())
	for range 5 {
		r.Update(selScrollMsg{root: r})
		r.Render(10, 5, tree())
	}
	if inner != 7 || page != 2 {
		t.Fatalf("inner at %d, page at %d; want the page scrolled to its end, 2, and the inner left at 7", inner, page)
	}
	r.Update(release(4, 4))
	if got, _ := r.Selection(); got != "line 7\nline 8\nline 9" {
		t.Fatalf("selected %q, want the lines the page scrolled into sight", got)
	}
}

// numbered is a selectable column of lines, each with a number, a time, and a
// button beside it that a selection leaves out.
func numbered(clicked *int, lines ...string) Child {
	rows := make([]Child, len(lines))
	for i, s := range lines {
		rows[i] = Row(
			Fixed(2, Text(strconv.Itoa(i+1))).Unselectable(),
			Fixed(5, Text(s)),
			Text("3s").Unselectable(),
			Box(lipgloss.NewStyle(), Text("x")).Unselectable().On(on.Click(func() tea.Cmd { *clicked++; return nil })),
		)
	}
	return Column(rows...).ID("lines").Selectable()
}

func TestUnselectable(t *testing.T) {
	t.Parallel()

	clicks := 0
	tree := func() Child { return numbered(&clicks, "alpha", "beta", "gamma") }
	r := New()
	selectDrag(r, 10, 3, tree, 0, [2]int{2, 0}, [2]int{9, 1})
	wantSelection(t, r, "alpha\nbeta")
	// What's left out isn't drawn as selected.
	rows := strings.Split(r.Render(10, 3, tree()), "\n")
	if !strings.HasPrefix(rows[1], "2 ") || !strings.Contains(rows[1], "mbeta") || !strings.HasSuffix(rows[1], "m3sx") {
		t.Errorf("drew %q, want only beta selected", rows[1])
	}

	// A drag can start on it, and then takes the text around it.
	selectDrag(r, 10, 3, tree, 0, [2]int{0, 1}, [2]int{5, 2})
	if got, _ := r.Selection(); !strings.HasSuffix(got, "beta\ngamm") {
		t.Errorf("selected %q from the number of the second line", got)
	}
	if !r.SelectAll("lines") {
		t.Fatal("SelectAll found no lines")
	}
	wantSelection(t, r, "alpha\nbeta\ngamma")
	// With alt held, the rectangle skips it as well.
	selectDrag(r, 10, 3, tree, tea.ModAlt, [2]int{0, 0}, [2]int{9, 2})
	if got, _ := r.Selection(); strings.ContainsAny(got, "123x") {
		t.Errorf("selected %q in a rectangle, want only the lines", got)
	}

	// It still takes the mouse.
	r = New(WithClickDelay(false))
	r.Render(10, 3, tree())
	r.Update(down(9, 0))
	r.Render(10, 3, tree())
	r.Update(release(9, 0))
	if clicks != 1 {
		t.Errorf("the button heard %d clicks, want 1", clicks)
	}
}

// TestUnselectableNested checks a selectable node inside one that isn't, and
// which of the two a node is that was told both.
func TestUnselectableNested(t *testing.T) {
	t.Parallel()

	tree := func() Child {
		return Column(
			Text("text"),
			Fixed(1, Text("note").ID("note").Selectable()).Unselectable(),
			Text("last").Unselectable().Selectable(),
			Text("gone").Selectable().Unselectable(),
		).ID("all").Selectable()
	}
	r := New()
	r.Render(6, 4, tree())
	r.SelectAll("all")
	wantSelection(t, r, "text\nlast")
	selectDrag(r, 6, 4, tree, 0, [2]int{0, 1}, [2]int{2, 1})
	wantSelection(t, r, "not")
	r = New()
	selectDrag(r, 6, 4, tree, 0, [2]int{1, 2}, [2]int{2, 2})
	wantSelection(t, r, "as")

	// Nothing is left to select in a node where everything is left out.
	none := func() Child {
		return Column(Text("1").Unselectable(), Text("2").Unselectable()).ID("none").Selectable()
	}
	r = New()
	r.Render(6, 2, none())
	if r.SelectAll("none") {
		t.Error("selected all of a node with nothing to select")
	}
}

// TestUnselectableInAList checks that the text of items the list did not
// build leaves the same things out as the text of those it did.
func TestUnselectableInAList(t *testing.T) {
	t.Parallel()

	item := func(i int) Child {
		if i == 2 {
			return Text("-- 2 --").Unselectable()
		}
		return Row(Fixed(3, Text(strconv.Itoa(i))).Unselectable(), Text("item "+string(rune('a'+i))))
	}
	tree := func() Child { return List(6, item).ID("list").Selectable() }
	r := New()
	r.Render(10, 2, tree())
	r.SelectAll("list")
	wantSelection(t, r, "item a\nitem b\nitem d\nitem e\nitem f")
}

// TestSelectScrollsUnderALayer checks a drag past an edge of the text that
// is covered there, as by a heading that stays at the top. What covers the
// text doesn't scroll it, but the drag does.
func TestSelectScrollsUnderALayer(t *testing.T) {
	t.Parallel()

	offset := 4
	tree := func() Child {
		text := Scroll(Text("0\n1\n2\n3\n4\n5\n6\n7").ID("text").Selectable(), offset)
		return Column(
			Text("title"),
			Fixed(3, Overlay(
				Box(lipgloss.NewStyle(), text).On(scrolled(&offset, 5)),
				Layer(Box(lipgloss.NewStyle(), Text("head")).On(on.Click(func() tea.Cmd { return nil }))).Anchor(Start, Start),
			)),
			Text("status"),
		)
	}
	r := New()
	r.Render(6, 5, tree())
	r.Update(down(0, 3))
	r.Render(6, 5, tree())
	if r.Update(dragTo(0, 0)) == nil {
		t.Fatal("dragging past the edge that the heading covers did not start scrolling")
	}
	for range 2 {
		r.Render(6, 5, tree())
		r.Update(selScrollMsg{root: r})
	}
	if offset != 2 {
		t.Fatalf("offset %d after two ticks, want 2", offset)
	}
	r.Render(6, 5, tree())
	wantSelection(t, r, "1\n2\n3\n4\n5\n6") // the row under the pointer too, as below the text
}

// TestSelectScrollsALongItem checks a drag past the edge of a list whose only
// item is taller than the list and lays out nothing but what is in sight, so
// that no text is known to be out of sight.
func TestSelectScrollsALongItem(t *testing.T) {
	t.Parallel()

	top := 5
	tree := func() Child {
		item := Column(Fixed(top, nil), Fixed(3, Text("a\nb\nc")), Fixed(20-top-3, nil))
		list := List(1, func(int) Child { return item }).ID("list").Selectable()
		return Column(Text("title"), Fixed(3, Scroll(Column(Fixed(top+3, list)), top)).On(scrolled(&top, 17)), Text("status"))
	}
	r := New()
	r.Render(6, 5, tree())
	r.Update(down(0, 2))
	r.Render(6, 5, tree())
	if r.Update(dragTo(0, 0)) == nil {
		t.Fatal("dragging above the item did not start scrolling")
	}
	r.Render(6, 5, tree())
	r.Update(selScrollMsg{root: r})
	if top != 4 {
		t.Fatalf("at %d after a tick, want 4", top)
	}
	r.Render(6, 5, tree())
	r.Update(dragTo(0, 4))
	if top != 4 {
		t.Fatalf("at %d, want 4", top)
	}
	r.Update(selScrollMsg{root: r})
	if top != 5 {
		t.Fatalf("at %d after a tick below the item, want 5", top)
	}
	// At the top of it there's nothing more to scroll to.
	top = 0
	r.Render(6, 5, tree())
	r.Update(dragTo(0, 0))
	r.Update(selScrollMsg{root: r})
	if cmd := r.Update(selScrollMsg{root: r}); cmd != nil {
		t.Fatal("still scrolling at the top")
	}
}

// TestSelectScrollsAtTheScreensEdge checks a drag in text that reaches the
// edge of the screen, which the pointer can't go past.
func TestSelectScrollsAtTheScreensEdge(t *testing.T) {
	t.Parallel()

	offset := 3
	tree := func() Child {
		return Box(lipgloss.NewStyle(), Scroll(Text("0\n1\n2\n3\n4\n5\n6\n7\n8\n9").ID("text").Selectable(), offset)).
			On(scrolled(&offset, 6))
	}
	r := New()
	r.Render(6, 4, tree())
	r.Update(down(0, 0))
	r.Render(6, 4, tree())
	// The drag started at the edge, and only goes sideways there.
	if r.Update(dragTo(3, 0)) != nil {
		t.Fatal("a drag along the first row scrolled")
	}
	if r.Update(dragTo(0, 2)) != nil {
		t.Fatal("a drag inside the text scrolled")
	}
	r.Render(6, 4, tree())
	if r.Update(dragTo(0, 3)) == nil {
		t.Fatal("a drag to the last row did not start scrolling")
	}
	r.Render(6, 4, tree())
	r.Update(selScrollMsg{root: r})
	if offset != 4 {
		t.Fatalf("offset %d after a tick at the last row, want 4", offset)
	}
	r.Update(release(0, 3))

	r = New()
	r.Render(6, 4, tree())
	r.Update(down(0, 2))
	r.Render(6, 4, tree())
	if r.Update(dragTo(0, 0)) == nil {
		t.Fatal("a drag to the first row did not start scrolling")
	}
	r.Render(6, 4, tree())
	r.Update(selScrollMsg{root: r})
	if offset != 3 {
		t.Fatalf("offset %d after a tick at the first row, want 3", offset)
	}
}

// hardWrapped is a component that wraps its text every w cells and can
// return the text without the wrapping.
type hardWrapped struct {
	s string
	w int
}

func (h hardWrapped) View() string {
	var rows []string
	for s := h.s; s != ""; s = s[min(h.w, len(s)):] {
		rows = append(rows, s[:min(h.w, len(s))])
	}
	return strings.Join(rows, "\n")
}

func (h hardWrapped) SelectedText(span Span) string {
	at := func(p image.Point) int { return min(p.Y*span.Size.W+p.X, len(h.s)) }
	return h.s[at(span.Start):min(at(span.End)+1, len(h.s))]
}

func TestSelectTextSource(t *testing.T) {
	t.Parallel()

	tree := func() Child { return Box(bordered, View(hardWrapped{s: "abcdefghij", w: 4})).ID("box") }
	r := New()
	// The component's text can be selected without a call to Selectable. The
	// selection is read from the unwrapped text, and is sent with the ID of
	// the box around the component.
	msg, ok := selectDrag(r, 6, 5, tree, 0, [2]int{3, 1}, [2]int{2, 2})
	if !ok || msg.Text != "cdef" || msg.ID != "box" {
		t.Fatalf("SelectionMsg = %+v (%v), want the wrapped text joined", msg, ok)
	}
}

func TestSelectionKeepsTextReadable(t *testing.T) {
	t.Parallel()

	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("#3a3a3a"))
	bright := lipgloss.NewStyle().Foreground(lipgloss.Color("#ffcc00"))
	tree := func() Child { return Text(dim.Render("d") + bright.Render("b")).Selectable() }
	r := New(
		WithColors(lipgloss.Color("#ffffff"), lipgloss.Color("#000000")),
		WithSelectionStyle(lipgloss.NewStyle().Background(lipgloss.Color("#333333"))),
	)
	selectDrag(r, 2, 1, tree, 0, [2]int{0, 0}, [2]int{1, 0})
	out := r.Render(2, 1, tree())
	// The dim foreground is hard to see on the selection's background, so
	// it is replaced by the terminal's. The bright one is kept, on the
	// same background.
	for _, want := range []string{"38;2;255;255;255;48;2;51;51;51md", "51;51;51md\x1b[38;2;255;204;0mb"} {
		if !strings.Contains(out, want) {
			t.Fatalf("want %q in %q", want, out)
		}
	}
}

func TestSelectMovingSlot(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	tree := func(swapped bool) Child {
		a := Fixed(6, Text("aaaaaa")).ID("a").Animate(linear...).MoveWith(fx.Fade{}).Selectable()
		b := Fixed(6, Text("bbbbbb")).ID("b").Animate(linear...).MoveWith(fx.Fade{})
		if swapped {
			a, b = b, a
		}
		return Row(a, b)
	}
	r := New(WithClock(func() time.Time { return now }))
	selectDrag(r, 12, 1, func() Child { return tree(false) }, 0, [2]int{0, 0}, [2]int{3, 0})
	wantSelection(t, r, "aaaa")

	// While the slot moves, the selection is read from what the slot draws,
	// and is drawn over it.
	r.Render(12, 1, tree(true))
	now = now.Add(500 * time.Millisecond)
	wantHighlighted(t, r.Render(12, 1, tree(true)), 12, "......aaaa..")
	wantSelection(t, r, "aaaa")
}

func TestSelectDoubleClickSlop(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	tree := func() Child { return Text("alpha beta").Selectable() }
	r := New(WithClock(func() time.Time { return now }))
	selectDrag(r, 10, 1, tree, 0, [2]int{7, 0})
	// A second click one column away still makes a double click.
	if msg, ok := selectDrag(r, 10, 1, tree, 0, [2]int{8, 0}); !ok || msg.Text != "beta" {
		t.Fatalf("double click a cell apart sent %+v (%v), want beta", msg, ok)
	}
	// A second click two columns away doesn't.
	now = now.Add(time.Second)
	selectDrag(r, 10, 1, tree, 0, [2]int{1, 0})
	selectDrag(r, 10, 1, tree, 0, [2]int{3, 0})
	wantSelection(t, r, "")
}

func TestSelectDoubleClickBlank(t *testing.T) {
	t.Parallel()

	tree := func() Child { return Text("alpha   beta").Selectable() }
	r := New(WithClock(func() time.Time { return time.Unix(1, 0) }))
	selectDrag(r, 12, 1, tree, 0, [2]int{6, 0})
	if msg, ok := selectDrag(r, 12, 1, tree, 0, [2]int{6, 0}); ok {
		t.Fatalf("double click on a blank sent %+v", msg)
	}
	wantSelection(t, r, "")
}

func TestSelectDoubleClickWaitsForATriple(t *testing.T) {
	t.Parallel()

	tree := func() Child { return Text("alpha beta").Selectable() }
	r := New(WithClock(func() time.Time { return time.Unix(1, 0) }))
	r.Render(10, 1, tree())
	click := func() tea.Cmd {
		r.Update(down(1, 0))
		r.Render(10, 1, tree())
		cmd := r.Update(release(1, 0))
		r.Render(10, 1, tree())
		return cmd
	}
	click()
	// The double click's message waits for a tick. A third click makes that
	// tick stale.
	r.after = func(_ time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(time.Time{}) }
	}
	var done tea.Msg
	for _, msg := range drain(click()) {
		if _, ok := msg.(selDoneMsg); ok {
			done = msg
		}
	}
	if done == nil {
		t.Fatal("double click did not wait to send its message")
	}
	triple := drain(click())
	if len(drain(r.Update(done))) != 0 {
		t.Fatal("the double click sent its message after a triple click")
	}
	if len(triple) != 1 || triple[0].(SelectionMsg).Text != "alpha beta" {
		t.Fatalf("triple click sent %v, want the line at once", triple)
	}
}

func TestSelectTrailingBlankRows(t *testing.T) {
	t.Parallel()

	tree := func() Child { return Column(Text("one"), Text(""), Text("")).Selectable() }
	r := New()
	selectDrag(r, 5, 3, tree, 0, [2]int{0, 0}, [2]int{4, 2})
	wantSelection(t, r, "one")
}

func TestSelectWrappedText(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]func(string) TextNode{
		"styled":   func(s string) TextNode { return Text(s).Style(lipgloss.NewStyle()) },
		"unstyled": Text,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree := func() Child {
				return Column(
					Fixed(3, text("alpha beta gamma delta")),
					Fixed(3, text("abcdefghijkl\nnext")),
				).Selectable()
			}
			r := New()
			// Rows wrapped at spaces are joined with the spaces again.
			selectDrag(r, 10, 6, tree, 0, [2]int{0, 0}, [2]int{9, 2})
			wantSelection(t, r, "alpha beta gamma delta")
			// Rows wrapped inside a word are joined with nothing between
			// them. A line break in the text itself is kept.
			selectDrag(r, 10, 6, tree, 0, [2]int{0, 3}, [2]int{9, 5})
			wantSelection(t, r, "abcdefghijkl\nnext")

			// Lines that are cut off, not wrapped, are not joined. This
			// holds even when the next line starts with the text that was
			// cut off.
			clipped := func() Child { return text("abcdefghij\nghij").NoWrap().Selectable() }
			selectDrag(r, 6, 2, clipped, 0, [2]int{0, 0}, [2]int{5, 1})
			wantSelection(t, r, "abcdef\nghij")
		})
	}
}

func TestSelectAcrossNodes(t *testing.T) {
	t.Parallel()

	field := func(label, value string) Child {
		return Row(Fixed(6, Text(label)), Fill(Text(value)))
	}
	tree := func() Child {
		return Box(bordered, Column(field("id", "7f3a"), field("path", "/api"))).
			Edge(Top, Start, Text("title")).Selectable()
	}
	r := New()
	// Drag from the first label to the last value. A value goes beside its
	// label, and the border and its title are left out.
	selectDrag(r, 14, 4, tree, 0, [2]int{0, 0}, [2]int{13, 3})
	wantSelection(t, r, "id 7f3a\npath /api")
	// Drag from inside one value to inside the next.
	selectDrag(r, 14, 4, tree, 0, [2]int{9, 1}, [2]int{8, 2})
	wantSelection(t, r, "3a\npath /a")
}

func TestSelectWords(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	double := func(r *Root, text string, x int) string {
		tree := func() Child { return Text(text).Selectable() }
		selectDrag(r, 20, 1, tree, 0, [2]int{x, 0})
		msg, _ := selectDrag(r, 20, 1, tree, 0, [2]int{x, 0})
		now = now.Add(time.Second)
		return msg.Text
	}
	clock := WithClock(func() time.Time { return now })
	r := New(clock)
	for _, tt := range []struct {
		text string
		x    int
		want string
	}{
		{"don't stop", 1, "don't"},            // as Unicode finds words
		{"see /api/v1/x now", 6, "/api/v1/x"}, // joined across word characters
		{"日本語 text", 0, "日本語"},                // wide characters, taken whole
		{"(foo), bar", 2, "foo"},
	} {
		if got := double(r, tt.text, tt.x); got != tt.want {
			t.Errorf("double click on %q at %d selected %q, want %q", tt.text, tt.x, got, tt.want)
		}
	}
	// Without word characters, words are found by Unicode's rules.
	if got := double(New(clock, WithWordChars("")), "see /api/v1/x now", 6); got != "api" {
		t.Errorf("double click with no word characters selected %q, want api", got)
	}
}

func TestSelectClickDelay(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	var l log
	tree := func() Child { return Column(Text("item one").On(on.Click(l.add("click")))).Selectable() }

	// A click inside a selectable node is held back. It runs once it can no
	// longer become a double click.
	r := New(WithClock(func() time.Time { return now }))
	if _, ok := selectDrag(r, 10, 1, tree, 0, [2]int{1, 0}); ok {
		t.Fatal("a click sent a SelectionMsg")
	}
	expect(t, &l, "click")

	// A double click selects the word, and does not click.
	r = New(WithClock(func() time.Time { return now }))
	r.Render(10, 1, tree())
	r.Update(down(1, 0))
	r.Render(10, 1, tree())
	held := r.Update(release(1, 0))
	r.Render(10, 1, tree())
	if held == nil {
		t.Fatal("the click was not held back")
	}
	selectDrag(r, 10, 1, tree, 0, [2]int{1, 0})
	wantSelection(t, r, "item")
	expect(t, &l)

	// With the click delay off, a click runs at once.
	r = New(WithClock(func() time.Time { return now }), WithClickDelay(false))
	r.Render(10, 1, tree())
	r.Update(down(1, 0))
	r.Update(release(1, 0))
	expect(t, &l, "click")
}

func TestCopySelection(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	var copied string
	tree := func() Child { return Text("alpha beta").ID("text").Selectable() }
	r := New(
		WithClock(func() time.Time { return now }),
		WithClipboard(func(text string) error { copied = text; return nil }),
	)
	if r.CopySelection() != nil {
		t.Fatal("copied with nothing selected")
	}
	selectDrag(r, 10, 1, tree, 0, [2]int{0, 0}, [2]int{4, 0})
	cmd := r.CopySelection()
	if cmd == nil {
		t.Fatal("nothing copied")
	}
	wantSelection(t, r, "")

	// Halfway through the flash, the band covers part of the text.
	selected := "48;2;66;66;66m"
	now = now.Add(flashFor / 2)
	if out := r.Render(10, 1, tree()); !strings.Contains(out, selected) {
		t.Fatalf("no band half way through the flash: %q", out)
	}
	now = now.Add(flashFor)
	if out := r.Render(10, 1, tree()); strings.Contains(out, selected) {
		t.Fatalf("the band is still drawn after the flash: %q", out)
	}

	wantCopy(t, cmd, "text", "alpha")
	if copied != "alpha" {
		t.Fatalf("copied %q, want alpha", copied)
	}
}

func TestCopySelectionMotionOff(t *testing.T) {
	setMotion(t, anim.Off)

	now := time.Unix(1, 0)
	tree := func() Child { return Text("alpha beta").ID("text").Selectable() }
	r := New(
		WithClock(func() time.Time { return now }),
		WithClipboard(func(string) error { return nil }),
	)
	ticks := 0 // how many flash ticks were asked for after selecting
	selected := "48;2;66;66;66m"
	copyHalfWay := func() string {
		t.Helper()
		selectDrag(r, 10, 1, tree, 0, [2]int{0, 0}, [2]int{4, 0})
		r.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { ticks++; return nil }
		if r.CopySelection() == nil {
			t.Fatal("nothing copied")
		}
		now = now.Add(flashFor / 2)
		return r.Render(10, 1, tree())
	}

	// With motion off, a copy sweeps no band and asks for no tick.
	if out := copyHalfWay(); strings.Contains(out, selected) || ticks != 0 {
		t.Fatalf("band swept with motion off, %d ticks: %q", ticks, out)
	}

	// With motion back on, a copy sweeps the band again.
	anim.SetMotion(anim.Full)
	if out := copyHalfWay(); !strings.Contains(out, selected) || ticks != 1 {
		t.Fatalf("no band with motion back on, %d ticks: %q", ticks, out)
	}

	// When motion is turned off partway through the flash, the next tick
	// stops it and asks for no other. The next render has no band.
	anim.SetMotion(anim.Off)
	r.Update(flashMsg{root: r})
	if ticks != 1 {
		t.Fatal("the flash kept ticking with motion off")
	}
	if out := r.Render(10, 1, tree()); strings.Contains(out, selected) {
		t.Fatalf("band still drawn after motion was turned off: %q", out)
	}
	// The band is also not drawn when motion is turned off before the tick.
	anim.SetMotion(anim.Full)
	copyHalfWay()
	anim.SetMotion(anim.Off)
	if out := r.Render(10, 1, tree()); strings.Contains(out, selected) {
		t.Fatalf("band drawn after motion was turned off, before its tick: %q", out)
	}
}

// wantCopy fails t unless cmd sends exactly one CopyMsg, with text from the
// node with ID id and no error. cmd comes from CopySelection.
func wantCopy(t *testing.T, cmd tea.Cmd, id ID, text string) {
	t.Helper()
	var msgs []CopyMsg
	for _, m := range drainSequences(cmd) {
		if c, ok := m.(CopyMsg); ok {
			msgs = append(msgs, c)
		}
	}
	if len(msgs) != 1 || msgs[0].Text != text || msgs[0].ID != id || msgs[0].Err != nil {
		t.Fatalf("sent %+v, want one CopyMsg of %q from %v", msgs, text, id)
	}
}

// drainSequences is like drain, but it also runs the commands of sequences.
// It skips commands that wait.
func drainSequences(cmd tea.Cmd) []tea.Msg {
	var out []tea.Msg
	for _, msg := range drain(cmd) {
		v := reflect.ValueOf(msg)
		if v.Kind() != reflect.Slice || v.Type().Elem() != reflect.TypeFor[tea.Cmd]() {
			out = append(out, msg)
			continue
		}
		for i := range v.Len() {
			if c, _ := reflect.TypeAssert[tea.Cmd](v.Index(i)); c != nil {
				if m := c(); m != nil {
					out = append(out, m)
				}
			}
		}
	}
	return out
}

func TestSelectionStyle(t *testing.T) {
	t.Parallel()

	// The selected cells are drawn reversed and bold. The cell after them is
	// drawn as usual.
	tree := func() Child { return Text("abc").Selectable() }
	r := New(WithSelectionStyle(lipgloss.NewStyle().Reverse(true).Bold(true)))
	selectDrag(r, 3, 1, tree, 0, [2]int{0, 0}, [2]int{1, 0})
	wantSelection(t, r, "ab")
	c := canvas.Parse(r.Render(3, 1, tree()), ansi.GraphemeWidth)
	const both = uv.AttrReverse | uv.AttrBold
	for x, want := range []uint8{both, both, 0} {
		if got := c.CellAt(x, 0).Style.Attrs & both; got != want {
			t.Errorf("cell %d drawn with attributes %b, want %b", x, got, want)
		}
	}
}

func TestSelectTruncatedText(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	padded := lipgloss.NewStyle().Padding(0, 1)
	tree := func() Child {
		return Column(
			Fixed(1, Text("alpha beta gamma").Truncate()),
			Fixed(1, Text("7f3a9c2e-41b8-4d0e").Style(padded).Truncate()),
		).Selectable()
	}
	r := New(WithClock(func() time.Time { return now }))
	r.Render(10, 2, tree())
	if out := ansi.Strip(r.Render(10, 2, tree())); !strings.Contains(out, "alpha bet…") {
		t.Fatalf("text not cut: %q", out)
	}
	// Selecting the "…" also selects the text it cut off.
	selectDrag(r, 10, 2, tree, 0, [2]int{0, 0}, [2]int{9, 0})
	wantSelection(t, r, "alpha beta gamma")
	// A selection that ends before the "…" has only the text shown.
	selectDrag(r, 10, 2, tree, 0, [2]int{0, 0}, [2]int{4, 0})
	wantSelection(t, r, "alpha")
	// A double click on a word cut off by the "…" selects the whole word.
	// This also works in a style with padding.
	for _, tt := range []struct {
		x, y int
		want string
	}{{7, 0, "beta"}, {3, 1, "7f3a9c2e-41b8-4d0e"}} {
		now = now.Add(time.Second)
		selectDrag(r, 10, 2, tree, 0, [2]int{tt.x, tt.y})
		selectDrag(r, 10, 2, tree, 0, [2]int{tt.x, tt.y})
		wantSelection(t, r, tt.want)
	}
}

func TestSelectReleaseWhereNotDrawn(t *testing.T) {
	t.Parallel()

	tree := func() Child { return Text("abcdef").Selectable() }
	r := New()
	r.Render(6, 1, tree())
	r.Update(down(0, 0))
	r.Render(6, 1, tree())
	r.Update(dragTo(2, 0))
	r.Render(6, 1, tree())
	// The release comes further on than the last drag, with no frame drawn
	// in between, like when motion is throttled.
	var got string
	for _, msg := range drain(r.Update(release(4, 0))) {
		if m, ok := msg.(SelectionMsg); ok {
			got = m.Text
		}
	}
	if got != "abcde" {
		t.Fatalf("SelectionMsg text %q, want abcde", got)
	}
}

func TestSelectScrollsAContainer(t *testing.T) {
	t.Parallel()

	offset := 0
	tree := func() Child {
		return Column(
			Fixed(2, Scroll(Column(Text("one"), Text("two"), Text("three"), Text("four")).Selectable(), offset)).
				On(scrolled(&offset, 2)),
			Text("status"),
		)
	}
	r := New()
	r.Render(6, 3, tree())
	r.Update(down(0, 0))
	r.Render(6, 3, tree())
	if r.Update(dragTo(0, 2)) == nil {
		t.Fatal("dragging past the edge of a selectable column did not start scrolling")
	}
	r.Render(6, 3, tree())
	r.Update(selScrollMsg{root: r})
	if offset != 1 {
		t.Fatalf("offset %d after a tick, want 1", offset)
	}
	r.Render(6, 3, tree())
	wantSelection(t, r, "one\ntwo\nthree\nf")
}

func TestSelectAll(t *testing.T) {
	t.Parallel()

	tree := func() Child {
		return Column(
			Fixed(2, Box(lipgloss.NewStyle(), Scroll(Column(Text("one"), Text("two").ID("two"), Text("three")), 1)).
				ID("pane").Selectable()),
			Text("other").ID("other"),
		)
	}
	r := New()
	if r.SelectAll("pane") {
		t.Fatal("selected all before a frame was drawn")
	}
	r.Render(6, 3, tree())
	// SelectAll selects all of the text at once, including text scrolled out
	// of sight.
	if !r.SelectAll("pane") {
		t.Fatal("SelectAll found no pane")
	}
	wantSelection(t, r, "one\ntwo\nthree")
	// The next frame draws the selection.
	if out := r.Render(6, 3, tree()); !strings.Contains(out, "48;2;66;66;66mtwo") {
		t.Fatalf("select all not drawn: %q", out)
	}
	// SelectAll of a node inside a selectable node selects all of the
	// selectable node.
	r.ClearSelection()
	if !r.SelectAll("two") {
		t.Fatal("SelectAll found no selectable node around two")
	}
	wantSelection(t, r, "one\ntwo\nthree")
	// SelectAll of a selectable node with no text clears the selection. It
	// doesn't leave the old one.
	empty := func() Child {
		return Column(Text("abc").ID("text").Selectable(), Fixed(1, nil).ID("empty").Selectable())
	}
	r2 := New()
	selectDrag(r2, 3, 2, empty, 0, [2]int{0, 0}, [2]int{1, 0})
	wantSelection(t, r2, "ab")
	if r2.SelectAll("empty") {
		t.Fatal("selected all of a node with no text")
	}
	wantSelection(t, r2, "")

	// SelectAll selects nothing for a node that isn't selectable, or for an
	// ID that isn't in the frame.
	for _, id := range []ID{"other", "missing"} {
		r.ClearSelection()
		if r.SelectAll(id) {
			t.Fatalf("SelectAll(%q) selected something", id)
		}
		wantSelection(t, r, "")
	}
}

// scroller is a TextMap that scrolls and wraps its own text, like a
// component would. It shows height rows, starting at line top. Each row
// has a gutter of two cells on its left, and the text wraps at width minus
// the gutter.
type scroller struct {
	lines         []string
	top           int
	width, height int
}

// srow is a row of a scroller. It holds the bytes of a line between from
// and to.
type srow struct{ line, from, to int }

const gutterW = 2

// rows returns the rows the scroller shows.
func (s *scroller) rows() []srow {
	var rows []srow
	w := s.width - gutterW
	for i := s.top; i < len(s.lines) && len(rows) < s.height; i++ {
		line, from, cells := s.lines[i], 0, 0
		for at, c := range line {
			cw := ansi.StringWidth(string(c))
			if cells+cw > w {
				rows = append(rows, srow{line: i, from: from, to: at})
				from, cells = at, 0
			}
			cells += cw
		}
		rows = append(rows, srow{line: i, from: from, to: len(line)})
	}
	return rows[:min(len(rows), s.height)]
}

func (s *scroller) View() string {
	out := make([]string, s.height)
	rows := s.rows()
	for y := range out {
		text := ""
		if y < len(rows) {
			r := rows[y]
			text = "> " + s.lines[r.line][r.from:r.to]
		}
		out[y] = text + strings.Repeat(" ", max(s.width-ansi.StringWidth(text), 0))
	}
	return strings.Join(out, "\n")
}

func (s *scroller) clamp(p Pos) Pos {
	switch {
	case p.Line < 0:
		return Pos{}
	case p.Line >= len(s.lines):
		return Pos{Line: len(s.lines) - 1, Col: len(s.lines[len(s.lines)-1])}
	}
	return Pos{Line: p.Line, Col: min(max(p.Col, 0), len(s.lines[p.Line]))}
}

func (s *scroller) PosAt(cell image.Point, _ Size) Pos {
	rows := s.rows()
	switch {
	case cell.Y < 0:
		return Pos{Line: rows[0].line, Col: rows[0].from}
	case cell.Y >= len(rows):
		return s.clamp(Pos{Line: len(s.lines)})
	}
	r := rows[cell.Y]
	x := gutterW
	for at, c := range s.lines[r.line][r.from:r.to] {
		cw := ansi.StringWidth(string(c))
		if cell.X < x+cw {
			return Pos{Line: r.line, Col: r.from + at}
		}
		x += cw
	}
	return Pos{Line: r.line, Col: r.to}
}

func (s *scroller) Cells(from, to Pos, _ Size, row func(y, x0, x1 int)) {
	from, to = s.clamp(from), s.clamp(to)
	for y, r := range s.rows() {
		if r.line < from.Line || r.line > to.Line {
			continue
		}
		lo, hi := r.from, r.to
		if r.line == from.Line {
			lo = max(lo, from.Col)
		}
		if r.line == to.Line {
			hi = min(hi, to.Col)
		}
		if lo >= hi {
			continue
		}
		cells := func(b int) int { return gutterW + ansi.StringWidth(s.lines[r.line][r.from:b]) }
		row(y, cells(lo), cells(hi))
	}
}

func (s *scroller) Text(from, to Pos) string {
	from, to = s.clamp(from), s.clamp(to)
	if from.Line == to.Line {
		return s.lines[from.Line][from.Col:max(to.Col, from.Col)]
	}
	parts := []string{s.lines[from.Line][from.Col:]}
	parts = append(parts, s.lines[from.Line+1:to.Line]...)
	return strings.Join(append(parts, s.lines[to.Line][:to.Col]), "\n")
}

func TestSelectTextMap(t *testing.T) {
	t.Parallel()

	s := &scroller{lines: []string{"alpha beta", "gamma delta epsilon", "zeta", "eta theta", "iota"}, width: 10, height: 3}
	tree := func() Child {
		return Fixed(3, View(s)).ID("pane").On(on.Scroll(func(_, dy int) tea.Cmd {
			s.top = min(max(s.top+dy, 0), len(s.lines)-1)
			return nil
		}))
	}
	r := New()
	// The component can be selected without a call to Selectable. Its first
	// row is "alpha be", beside the gutter, and its second is "ta". The
	// character under the pointer is selected, and the gutter isn't.
	msg, ok := selectDrag(r, 10, 3, tree, 0, [2]int{0, 0}, [2]int{3, 1})
	if !ok || msg.Text != "alpha beta" || msg.ID != "pane" {
		t.Fatalf("SelectionMsg = %+v (%v), want all of the first line", msg, ok)
	}
	wantHighlighted(t, r.Render(10, 3, tree()), 10, "..alpha be", "..ta......", "..........")

	// When the component scrolls, the selection stays on its text. It is
	// still read from that text when the text is out of sight.
	s.top = 1
	wantHighlighted(t, r.Render(10, 3, tree()), 10, "..........", "..........", "..........")
	wantSelection(t, r, "alpha beta")

	// Drag from "delta" to below the pane and hold. The drag scrolls the
	// pane through its handler, and goes on to text that was out of sight.
	s.top = 0
	r.Render(10, 3, tree())
	r.Update(down(8, 2))
	r.Render(10, 3, tree())
	if cmd := r.Update(dragTo(4, 5)); cmd == nil {
		t.Fatal("dragging past the edge did not start scrolling")
	}
	r.Render(10, 3, tree())
	for range 2 {
		r.Update(selScrollMsg{root: r})
		r.Render(10, 3, tree())
	}
	if s.top != 2 {
		t.Fatalf("top %d after two ticks, want 2", s.top)
	}
	r.Update(dragTo(4, 1))
	r.Render(10, 3, tree())
	r.Update(release(4, 1))
	r.Render(10, 3, tree())
	wantSelection(t, r, "delta epsilon\nzeta\neta")

	// A copy reads the selection from the component's text.
	wantCopy(t, r.CopySelection(), "pane", "delta epsilon\nzeta\neta")
}

func TestSelectTextMapWordsAndWide(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	s := &scroller{lines: []string{"ab 日本 cd", "one two three four"}, width: 12, height: 3}
	tree := func() Child { return View(s) }
	r := New(WithClock(func() time.Time { return now }))
	// A drag that ends on the first half of 本 takes the whole character. So
	// does one that starts on the second half of 日.
	selectDrag(r, 12, 3, tree, 0, [2]int{6, 0}, [2]int{7, 0})
	wantSelection(t, r, "日本")
	wantHighlighted(t, r.Render(12, 3, tree()), 12, ".....日本...", "............", "............")

	click := func(x, y int) { selectDrag(r, 12, 3, tree, 0, [2]int{x, y}) }
	// A double click selects the word drawn under the pointer.
	now = now.Add(time.Second)
	click(7, 1)
	click(7, 1)
	wantSelection(t, r, "two")
	// A triple click selects the whole line, on every row it wraps to.
	click(7, 1)
	wantSelection(t, r, "one two three four")
	// wantHighlighted shows each wide character of the first row as one dot.
	wantHighlighted(t, r.Render(12, 3, tree()), 12, "..........", "..one two th", "..ree four..")
}

func TestSelectTextMapBesideText(t *testing.T) {
	t.Parallel()

	s := &scroller{lines: []string{"first line", "second"}, width: 8, height: 3}
	tree := func() Child {
		return Column(Text("title"), Fixed(3, View(s))).Selectable()
	}
	r := New()
	// Drag from the title into the middle of the component, which wraps
	// "first line" to "first " and "line".
	selectDrag(r, 8, 4, tree, 0, [2]int{1, 0}, [2]int{3, 2})
	wantSelection(t, r, "itle\nfirst li")
	// Drag from the text before the component to the text after it.
	tree2 := func() Child {
		return Column(Text("title"), Fixed(3, View(s)), Text("end")).Selectable()
	}
	selectDrag(r, 8, 5, tree2, 0, [2]int{0, 0}, [2]int{1, 4})
	wantSelection(t, r, "title\nfirst line\nsecond\nen")
	// Inside the component, a drag with alt held selects text as usual, not
	// a rectangle.
	selectDrag(r, 8, 5, tree2, tea.ModAlt, [2]int{4, 1}, [2]int{3, 3})
	wantSelection(t, r, "rst line\nse")
}

// input is an Editable with one line of plain text, like a text input.
type input struct {
	text string
	sel  Range
}

func (f *input) View() string { return f.text }

func (f *input) clamp(p Pos) Pos {
	if p.Line > 0 {
		return Pos{Col: len(f.text)}
	}
	return Pos{Col: min(max(p.Col, 0), len(f.text))}
}

func (f *input) PosAt(cell image.Point, _ Size) Pos { return f.clamp(Pos{Col: cell.X}) }

func (f *input) Cells(from, to Pos, _ Size, row func(y, x0, x1 int)) {
	row(0, f.clamp(from).Col, f.clamp(to).Col)
}

func (f *input) Text(from, to Pos) string { return f.text[f.clamp(from).Col:f.clamp(to).Col] }

func (f *input) Selection() Range { return f.sel }

func (f *input) Select(r Range) { f.sel = Range{Anchor: f.clamp(r.Anchor), Head: f.clamp(r.Head)} }

func caret(col int) Range { return Range{Anchor: Pos{Col: col}, Head: Pos{Col: col}} }

func span(anchor, head int) Range { return Range{Anchor: Pos{Col: anchor}, Head: Pos{Col: head}} }

func TestSelectEditableMouse(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	f := &input{text: "hello big world"}
	tree := func() Child { return Column(Fixed(1, View(f)).ID("input"), Text("other text").Selectable()) }
	r := New(WithClock(func() time.Time { return now }))

	// A click puts the caret under the pointer.
	selectDrag(r, 15, 2, tree, 0, [2]int{3, 0})
	if f.sel != caret(3) {
		t.Fatalf("after a click, range %+v", f.sel)
	}
	wantSelection(t, r, "")
	// A click with shift moves the caret and keeps the anchor.
	now = now.Add(time.Second)
	selectDrag(r, 15, 2, tree, tea.ModShift, [2]int{8, 0})
	if f.sel != span(3, 8) {
		t.Fatalf("after shift+click, range %+v", f.sel)
	}
	wantSelection(t, r, "lo bi")
	// A drag selects from the caret at the press to the caret at the
	// pointer, in either direction. It sends the selected text.
	now = now.Add(time.Second)
	if msg, ok := selectDrag(r, 15, 2, tree, 0, [2]int{10, 0}, [2]int{6, 0}); !ok || msg.Text != "big " || msg.ID != "input" {
		t.Fatalf("SelectionMsg = %+v (%v)", msg, ok)
	}
	if f.sel != span(10, 6) {
		t.Fatalf("after a drag, range %+v", f.sel)
	}
	wantHighlighted(t, r.Render(15, 2, tree()), 15, "......big .....", "...............")

	// A double click selects the word, and a triple click selects the line.
	now = now.Add(time.Second)
	selectDrag(r, 15, 2, tree, 0, [2]int{12, 0})
	selectDrag(r, 15, 2, tree, 0, [2]int{12, 0})
	wantSelection(t, r, "world")
	selectDrag(r, 15, 2, tree, 0, [2]int{12, 0})
	wantSelection(t, r, "hello big world")

	// Selecting elsewhere collapses the input's range to its caret.
	now = now.Add(time.Second)
	selectDrag(r, 15, 2, tree, 0, [2]int{0, 1}, [2]int{4, 1})
	if f.sel != caret(15) {
		t.Fatalf("after selecting elsewhere, range %+v", f.sel)
	}
	wantSelection(t, r, "other")
	// No highlight is drawn over an empty range.
	wantHighlighted(t, r.Render(15, 2, tree()), 15, "...............", "other..........")
}

func TestSelectEditableKeyboard(t *testing.T) {
	t.Parallel()

	now := time.Unix(1, 0)
	f := &input{text: "hello world"}
	tree := func() Child { return Column(Fixed(1, View(f)).ID("input"), Text("other text").Selectable()) }
	var copied string
	r := New(WithClock(func() time.Time { return now }), WithClipboard(func(s string) error { copied = s; return nil }))
	selectDrag(r, 11, 2, tree, 0, [2]int{0, 1}, [2]int{4, 1})
	wantSelection(t, r, "other")

	// A range that the component makes itself, for example with shift+right,
	// becomes the selection at once, before a frame is drawn. It clears the
	// other selection.
	f.sel = span(0, 5)
	wantSelection(t, r, "hello")
	if out := highlighted(r.Render(11, 2, tree()), 11); out[1] != "..........." {
		t.Fatalf("the other selection is still drawn: %q", out)
	}
	// Copying keeps the range and sweeps the band across it.
	cmd := r.CopySelection()
	if cmd == nil || f.sel != span(0, 5) {
		t.Fatalf("copy returned %v, left range %+v", cmd, f.sel)
	}
	wantCopy(t, cmd, "input", "hello")
	if copied != "hello" {
		t.Fatalf("copied %q", copied)
	}
	steady := highlighted(r.Render(11, 2, tree()), 11)[0]
	now = now.Add(flashFor / 2)
	if band := highlighted(r.Render(11, 2, tree()), 11)[0]; band == steady {
		t.Fatalf("no band half way through the flash: %q", band)
	}
	now = now.Add(flashFor)
	if got := highlighted(r.Render(11, 2, tree()), 11)[0]; got != "hello......" {
		t.Fatalf("the selection is not drawn after the flash: %q", got)
	}
	// The flash ends when the range changes.
	r.CopySelection()
	now = now.Add(flashFor / 2)
	f.sel = span(0, 4)
	if got := highlighted(r.Render(11, 2, tree()), 11)[0]; got != "hell......." {
		t.Fatalf("the flash went on over a changed range: %q", got)
	}

	// ClearSelection collapses the range to its caret.
	r.ClearSelection()
	if f.sel != caret(4) {
		t.Fatalf("after ClearSelection, range %+v", f.sel)
	}
	wantSelection(t, r, "")
	// SelectAll selects all of the input's text, by the ID of the slot
	// around the input.
	if !r.SelectAll("input") || f.sel != span(0, 11) {
		t.Fatalf("after SelectAll, range %+v", f.sel)
	}
	wantSelection(t, r, "hello world")
	// No message is sent for a range that the component makes.
	f.sel = span(6, 11)
	for _, m := range drain(r.Update(nil)) {
		if _, ok := m.(SelectionMsg); ok {
			t.Fatal("a SelectionMsg was sent for a range the component made")
		}
	}
	wantSelection(t, r, "world")

	// CopySelection also sees a range made since the last frame at once.
	f.sel = span(0, 2)
	// It copies the range made since the last copy.
	wantCopy(t, r.CopySelection(), "input", "he")
}

func TestSelectionTextKept(t *testing.T) {
	t.Parallel()

	// Select from item 1 to item 52 of a list that shows four items, then
	// scroll back to the top. Most of the selected items are then built
	// separately from the frame.
	built, texts := map[int]int{}, 0
	label := "item"
	withText := false
	offset := 0
	tree := func() Child {
		n := List(100, func(i int) Child { built[i]++; return Text(fmt.Sprintf("%s %02d", label, i)) }).
			Offset(offset).Selectable().On(scrolled(&offset, 96))
		if withText {
			n = n.ItemText(func(i int) string { texts++; return fmt.Sprintf("%s %02d", label, i) })
		}
		return n
	}
	r := New()
	r.after = immediate
	r.Render(8, 4, tree())
	r.Update(down(2, 1))
	r.Render(8, 4, tree())
	r.Update(dragTo(3, 2))
	r.Render(8, 4, tree())
	wheel(r, 8, 4, tree, 3, 2, 50)
	r.Update(release(3, 2))
	offset = 0
	r.Render(8, 4, tree())
	want := "em 01\n" + listRows(2, 52) + "\nitem"

	// Reading the selection again in the same frame builds nothing.
	clear(built)
	wantSelection(t, r, want)
	once := len(built)
	for range 3 {
		wantSelection(t, r, want)
	}
	if len(built) != once || once == 0 {
		t.Fatalf("built %d items over four reads, %d for the first", len(built), once)
	}
	for i, n := range built {
		if n != 1 {
			t.Fatalf("item %d built %d times over four reads", i, n)
		}
	}
	// In the next frame, the items out of sight are read as that frame would
	// build them. Each is built once.
	label = "next"
	r.Render(8, 4, tree())
	clear(built)
	for range 2 {
		wantSelection(t, r, "xt 01\n"+strings.ReplaceAll(listRows(2, 52), "item", "next")+"\nnext")
	}
	if len(built) != once {
		t.Fatalf("built %d items over two reads in the next frame, want %d", len(built), once)
	}

	// Copying the selection after reading it also builds nothing.
	label = "item"
	r.Render(8, 4, tree())
	wantSelection(t, r, want)
	clear(built)
	if cmd := r.CopySelection(); cmd == nil {
		t.Fatal("nothing copied")
	}
	if len(built) != 0 {
		t.Fatalf("built %d items to copy what was read", len(built))
	}

	// With ItemText, the text of each item is also read only once.
	withText, label = true, "item"
	offset = 0
	r.Render(8, 4, tree())
	r.Update(down(2, 1))
	r.Render(8, 4, tree())
	r.Update(dragTo(3, 2))
	r.Render(8, 4, tree())
	wheel(r, 8, 4, tree, 3, 2, 50)
	r.Update(release(3, 2))
	offset = 0
	r.Render(8, 4, tree())
	texts = 0
	for range 4 {
		wantSelection(t, r, want)
	}
	if texts != 48 {
		t.Fatalf("read the text of %d items over four reads, want 48", texts)
	}
}

func TestSelectionTextFollowsRange(t *testing.T) {
	t.Parallel()

	// The release changes the range after the last frame, which didn't see
	// the pointer there. The text is read for the new range.
	tree := func() Child { return Text("hello world\nsecond line").ID("t").Selectable() }
	r := New()
	r.after = immediate
	r.Render(12, 2, tree())
	r.Update(down(0, 0))
	r.Render(12, 2, tree())
	r.Update(dragTo(4, 0))
	r.Render(12, 2, tree())
	wantSelection(t, r, "hello")
	r.Update(release(5, 1))
	wantSelection(t, r, "hello world\nsecond")

	// After SelectAll in the same frame, the text is read for the
	// new selection.
	r.Render(12, 2, tree())
	wantSelection(t, r, "hello world\nsecond")
	if !r.SelectAll("t") {
		t.Fatal("select all found nothing")
	}
	wantSelection(t, r, "hello world\nsecond line")
}

func TestSelectionTextFollowsEdits(t *testing.T) {
	t.Parallel()

	// Edit the buffer of a viewport in sight after the frame.
	b := NewBuffer("hello world\nsecond line")
	tree := func() Child { return Viewport(b).Selectable() }
	r := New()
	selectDrag(r, 12, 2, tree, 0, [2]int{0, 0}, [2]int{4, 1})
	wantSelection(t, r, "hello world\nsecon")
	b.Replace(Pos{Line: 0, Col: 0}, Pos{Line: 0, Col: 5}, "HOWDY")
	wantSelection(t, r, "HOWDY world\nsecon")
	b.Insert(Pos{Line: 1, Col: 0}, ">")
	wantSelection(t, r, "HOWDY world\n>secon")

	// Edit the buffer of a viewport in a list item that the frame
	// didn't build.
	bufs := map[int]*Buffer{}
	offset := 0
	item := func(i int) Child {
		if bufs[i] == nil {
			bufs[i] = NewBuffer(fmt.Sprintf("view %d", i))
		}
		return Viewport(bufs[i])
	}
	list := func() Child { return List(20, item).Offset(offset).ID("list").Selectable() }
	r = New()
	r.Render(8, 4, list())
	if !r.SelectAll("list") {
		t.Fatal("select all found nothing")
	}
	got, _ := r.Selection()
	if !strings.Contains(got, "\nview 10\n") {
		t.Fatalf("selected %q, want item 10 in it", got)
	}
	bufs[10].Replace(Pos{}, Pos{Col: 4}, "VIEW")
	if got, _ = r.Selection(); !strings.Contains(got, "\nVIEW 10\n") {
		t.Fatalf("selected %q after item 10 was edited", got)
	}

	// Change the range of a viewport's caret after the frame, then edit
	// its buffer.
	b = NewBuffer("hello world\nsecond line")
	sel := Range{Anchor: Pos{0, 0}, Head: Pos{0, 5}}
	caret := func() Child { return Viewport(b).ID("v").Caret(&sel) }
	r = New()
	r.Render(12, 2, caret())
	wantSelection(t, r, "hello")
	sel.Head = Pos{1, 6}
	wantSelection(t, r, "hello world\nsecond")
	b.Replace(Pos{Line: 1, Col: 0}, Pos{Line: 1, Col: 6}, "SECOND")
	wantSelection(t, r, "hello world\nSECOND")
	// Show another buffer in the next frame.
	b = NewBuffer("other text\nin another buffer")
	r.Render(12, 2, caret())
	wantSelection(t, r, "other text\nin ano")

	// Give the caret of another viewport the same range, which makes that
	// range the selection.
	b1, b2 := NewBuffer("first buffer"), NewBuffer("second buffer")
	sel1, sel2 := Range{Head: Pos{0, 5}}, Range{}
	two := func() Child {
		return Column(Fixed(1, Viewport(b1).Caret(&sel1)), Fixed(1, Viewport(b2).Caret(&sel2)))
	}
	r = New()
	r.Render(13, 2, two())
	wantSelection(t, r, "first")
	sel2 = sel1
	wantSelection(t, r, "secon")
}

func TestSelectionTextAskedAgain(t *testing.T) {
	t.Parallel()

	// A TextMap and an Editable are asked for their text on every read,
	// because it may have changed since the last one.
	s := &scroller{lines: []string{"first line", "second"}, width: 12, height: 2}
	tree := func() Child { return Column(Text("title"), Fixed(2, View(s))).Selectable() }
	r := New()
	selectDrag(r, 12, 3, tree, 0, [2]int{0, 0}, [2]int{5, 2})
	wantSelection(t, r, "title\nfirst line\nseco")
	s.lines[1] = "SECOND"
	wantSelection(t, r, "title\nfirst line\nSECO")

	f := &input{text: "hello big world", sel: span(0, 5)}
	r = New()
	r.Render(15, 1, View(f))
	wantSelection(t, r, "hello")
	f.text = "HELLO big world"
	wantSelection(t, r, "HELLO")
}

func TestSelectionReadAfterEdits(t *testing.T) {
	t.Parallel()

	// The selection runs through a viewport, from the text before it to the
	// text after it. The viewport is read up to where its text ends now.
	b := NewBuffer("abcdef")
	through := func() Child { return Column(Text("head"), Fixed(1, Viewport(b)), Text("tail")).Selectable() }
	r := New()
	selectDrag(r, 8, 3, through, 0, [2]int{0, 0}, [2]int{3, 2})
	wantSelection(t, r, "head\nabcdef\ntail")
	b.Delete(Pos{}, Pos{Col: 1})
	wantSelection(t, r, "head\nbcdef\ntail")
	b.Insert(b.End(), "gh")
	wantSelection(t, r, "head\nbcdefgh\ntail")

	// A selection starts past the end of a viewport's text and runs into the
	// next leaf. It reads the same before the next frame as after it.
	b = NewBuffer("abc")
	from := func() Child { return Column(Fixed(1, Viewport(b)), Text("tail")).Selectable() }
	r = New()
	selectDrag(r, 8, 2, from, 0, [2]int{5, 0}, [2]int{2, 1})
	wantSelection(t, r, "\ntai")
	b.Insert(b.End(), "d")
	wantSelection(t, r, "d\ntai")
	r.Render(8, 2, from())
	wantSelection(t, r, "d\ntai")

	// A selection whose text is removed is gone at once, and still gone
	// after the next frame.
	b = NewBuffer("abcde")
	gone := func() Child { return Viewport(b).Selectable() }
	r = New()
	selectDrag(r, 8, 1, gone, 0, [2]int{1, 0}, [2]int{2, 0})
	wantSelection(t, r, "bc")
	b.Delete(Pos{Col: 1}, Pos{Col: 3})
	wantSelection(t, r, "")
	r.Render(8, 1, gone())
	wantSelection(t, r, "")

	// A rectangle in a viewport stays on its text when lines are inserted
	// above it. It is lost when its text is.
	b = NewBuffer("abcd\nefgh\nijkl\nmnop")
	block := func() Child { return Viewport(b).Selectable() }
	r = New()
	selectDrag(r, 6, 5, block, tea.ModAlt, [2]int{1, 1}, [2]int{2, 2})
	wantSelection(t, r, "fg\njk")
	b.Insert(Pos{}, "new\n")
	wantSelection(t, r, "fg\njk")
	b.SetContent("other")
	wantSelection(t, r, "")

	// A rectangle with one corner in a viewport and the other in another
	// leaf is also lost with its text.
	b = NewBuffer("abcd\nefgh")
	across := func() Child { return Column(Fixed(2, Viewport(b)), Text("tail")).Selectable() }
	r = New()
	selectDrag(r, 6, 3, across, tea.ModAlt, [2]int{1, 1}, [2]int{2, 2})
	wantSelection(t, r, "fg\nai")
	b.SetContent("other\ntext")
	wantSelection(t, r, "")

	// A rectangle across leaves is read from cells. The cells of a viewport
	// that was edited since they were laid out can't be used, because the
	// viewport may have fewer rows now. The selection is empty until the
	// next frame.
	b = NewBuffer("abcd\nefgh")
	r = New()
	selectDrag(r, 6, 3, across, tea.ModAlt, [2]int{1, 1}, [2]int{2, 2})
	wantSelection(t, r, "fg\nai")
	b.Delete(Pos{Col: 4}, Pos{Line: 1})
	wantSelection(t, r, "")
	r.Render(6, 3, across())
	wantSelection(t, r, "bc\n\nai")
	// It is also empty when the edit moves its corner outside the rows where
	// the viewport was.
	b = NewBuffer("abcd\nefgh")
	r = New()
	selectDrag(r, 6, 3, across, tea.ModAlt, [2]int{1, 1}, [2]int{2, 2})
	b.Insert(Pos{}, "new\n")
	wantSelection(t, r, "")
}

func TestSelectWordsAcrossLeaves(t *testing.T) {
	t.Parallel()

	// A double click is dragged out of a viewport into a text node. Words
	// are found in the viewport's text, and in the text node's cells. The
	// word at each end is selected.
	now := time.Unix(1, 0)
	b := NewBuffer("view text")
	tree := func() Child { return Column(Fixed(1, Viewport(b)), Text("plain words here")).Selectable() }
	r := New(WithClock(func() time.Time { return now }))
	selectDrag(r, 16, 2, tree, 0, [2]int{1, 0})
	now = now.Add(time.Millisecond)
	selectDrag(r, 16, 2, tree, 0, [2]int{1, 0}, [2]int{8, 1})
	wantSelection(t, r, "view text\nplain words")
}

func TestViewportCaretRedrawnForItsText(t *testing.T) {
	t.Parallel()

	// Replacing the tab with spaces draws the same cells, but the range then
	// covers fewer of them.
	b := NewBuffer("a\tz")
	sel := Range{Head: Pos{Col: 2}}
	tree := func() Child { return Viewport(b).ID("v").Caret(&sel) }
	r := New()
	wantHighlighted(t, r.Render(8, 1, tree()), 8, "a   ....")
	b.Replace(Pos{Col: 1}, Pos{Col: 2}, "   ")
	wantHighlighted(t, r.Render(8, 1, tree()), 8, "a ......")

	// Another buffer that draws the same cells also redraws the
	// caret's range.
	b = NewBuffer("a\tz")
	r = New()
	wantHighlighted(t, r.Render(8, 1, tree()), 8, "a   ....")
	b = NewBuffer("a   z")
	wantHighlighted(t, r.Render(8, 1, tree()), 8, "a ......")
}

// TestSelectEveryNode checks that text can be selected in the node types
// that got Selectable later than the others.
func TestSelectEveryNode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		node Child
		want string
	}{
		{"wrap", Wrap(Text("alpha"), Text("beta")).Gap(1, 0), "alpha beta"},
		{"scroll", Scroll(Text("hidden\nalpha beta"), 1), "alpha beta"},
		{"center", Centered(Text("alpha beta")), "alpha beta"},
		{"marquee", Marquee("alpha beta", 0), "alpha beta"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var node Child
			switch n := tt.node.(type) {
			case WrapNode:
				node = n.ID("node").Selectable()
			case ScrollNode:
				node = n.ID("node").Selectable()
			case CenterNode:
				node = n.ID("node").Selectable()
			case MarqueeNode:
				node = n.ID("node").Selectable()
			}
			tree := func() Child { return Column(Fixed(1, node), Text("other")) }
			msg, ok := selectDrag(New(), 12, 2, tree, 0, [2]int{0, 0}, [2]int{11, 1})
			if !ok {
				t.Fatal("no SelectionMsg sent")
			}
			if msg.Text != tt.want || msg.ID != "node" {
				t.Fatalf("SelectionMsg = %+v, want %q in node", msg, tt.want)
			}
		})
	}
}

// TestSelectionWhileLaidOut checks Selection when it is called during
// layout, for example by a binding's When that help lists. It returns the
// selection of the frame on screen, not none.
func TestSelectionWhileLaidOut(t *testing.T) {
	t.Parallel()

	var during []bool
	tree := func() Child {
		return Column(
			Text("alpha beta").ID("text").Selectable(),
			LayoutFunc(func(Context) Child { return nil }),
		)
	}
	r := New()
	selectDrag(r, 10, 2, tree, 0, [2]int{0, 0}, [2]int{4, 0})
	probe := func() Child {
		return Column(
			Text("alpha beta").ID("text").Selectable(),
			LayoutFunc(func(Context) Child {
				_, ok := r.Selection()
				during = append(during, ok)
				return nil
			}),
		)
	}
	r.Render(10, 2, probe())
	r.Render(10, 2, probe())
	if len(during) == 0 || slices.Contains(during, false) {
		t.Fatalf("Selection while laid out: %v, want true", during)
	}
	if got, ok := r.Selection(); !ok || got != "alpha" {
		t.Fatalf("Selection after: %q %v", got, ok)
	}
}
