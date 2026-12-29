// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"image"
	"strings"
	"testing"

	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestScrollbarThumb(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		total, visible, offset, h int
		top, bottom               int
	}{
		{total: 10, visible: 10, h: 10},                                   // all in view
		{total: 5, visible: 10, h: 10},                                    // shorter than its view
		{total: 20, visible: 10, h: 10, top: 0, bottom: 5},                // at the top
		{total: 20, visible: 10, offset: 10, h: 10, top: 5, bottom: 10},   // at the bottom
		{total: 20, visible: 10, offset: 99, h: 10, top: 5, bottom: 10},   // past the bottom
		{total: 20, visible: 10, offset: -3, h: 10, top: 0, bottom: 5},    // above the top
		{total: 1000, visible: 10, offset: 500, h: 10, top: 5, bottom: 6}, // the thumb is at least a row
		{total: 20, visible: 6, offset: 3, h: 6, top: 1, bottom: 3},       // rounded
		{total: 20, visible: 10, offset: 5},                               // no room
		{total: 20, offset: 5, h: 10},                                     // nothing in view
		{total: 100, visible: 99, h: 10, top: 0, bottom: 9},               // the thumb leaves a cell to move into
		{total: 100, visible: 99, offset: 1, h: 10, top: 1, bottom: 10},   // the thumb moves into that cell
		{total: 100, visible: 99, offset: 1, h: 1, top: 0, bottom: 1},     // no cell to leave on a one-cell track
	} {
		top, bottom := Scrollbar(tc.total, tc.visible, tc.offset).thumbSpan(tc.h)
		if top != tc.top || bottom != tc.bottom {
			t.Errorf("%+v: thumb %d-%d", tc, top, bottom)
		}
	}
}

func TestScrollbarOf(t *testing.T) {
	t.Parallel()

	lines := strings.TrimSuffix(strings.Repeat("line\n", 20), "\n")
	tree := func(text string, offset int) Child {
		return Box(rounded, Scroll(Text(text).ID("body"), offset)).
			Edge(Right, Stretch, ScrollbarOf("body").Style(ScrollbarStyle{Thumb: "#"}))
	}
	// 4 of 20 rows are in view, from row 10. The thumb is one row tall,
	// 10/16 of the way down the rest of the track.
	got := ansi.Strip(Render(8, 6, tree(lines, 10)))
	want := strings.Join([]string{
		"╭──────╮",
		"│line  │",
		"│line  │",
		"│line  #",
		"│line  │",
		"╰──────╯",
	}, "\n")
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	// The scroll's own ID works too, even if it's inside another scroll, and
	// draws nothing for a scroll without content.
	own := func(child Child) string {
		return ansi.Strip(Render(8, 6, Scroll(Column(Fixed(6, Box(rounded, Scroll(child, 10).ID("scroll")).
			Edge(Right, Stretch, ScrollbarOf("scroll").Style(ScrollbarStyle{Thumb: "#"})))), 0)))
	}
	if out := own(Text(lines)); out != want {
		t.Fatalf("with the scroll's own ID, got:\n%s\nwant:\n%s", out, want)
	}
	if out := own(nil); strings.Contains(out, "#") {
		t.Fatalf("a scrollbar was drawn for an empty scroll:\n%s", out)
	}
	// Content that fits shows the border, with no scrollbar over it.
	if fits := ansi.Strip(Render(8, 6, tree("line", 0))); strings.Contains(fits, "#") {
		t.Fatalf("a scrollbar was drawn for content that fits:\n%s", fits)
	}
	// There is no scrollbar when no node has the ID.
	missing := Box(rounded, Text("x")).Edge(Right, Stretch, ScrollbarOf("nope"))
	if none := ansi.Strip(Render(8, 6, missing)); strings.Contains(none, "┃") {
		t.Fatalf("a scrollbar was drawn for a missing node:\n%s", none)
	}

	// There is none for a scroll clipped out of view either. This one is
	// below the bottom of the outer scroll.
	clipped := Box(rounded, Scroll(Column(
		Fixed(3, Text("a\nb\nc")),
		Fixed(2, Scroll(Text(lines).ID("in"), 0)),
	), 0)).Edge(Right, Stretch, ScrollbarOf("in").Style(ScrollbarStyle{Thumb: "#"}))
	if out := ansi.Strip(Render(8, 5, clipped)); strings.Contains(out, "#") {
		t.Fatalf("a scrollbar was drawn for a scroll out of view:\n%s", out)
	}

	// In a row, the scrollbar takes a column, and draws its track.
	row := Row(Fill(Text("x")), Scrollbar(4, 2, 2).Style(ScrollbarStyle{Track: "."}))
	if inRow := ansi.Strip(Render(3, 4, row)); inRow != "x .\n  .\n  ┃\n  ┃" {
		t.Fatalf("got:\n%q", inRow)
	}
}

// scrollLayout is a Layouter that returns a scroll. It is called again for
// each size it is given while measuring and arranging.
type scrollLayout struct {
	lines string
}

func (l scrollLayout) Layout(Context) Child { return Scroll(Text(l.lines).ID("body"), 10) }

func TestScrollbarOfLayouter(t *testing.T) {
	t.Parallel()

	// The box is measured at its natural width before it is arranged, so the
	// layouter's scroll is built more than once. The scrollbar must follow
	// the one on screen.
	lines := strings.TrimSuffix(strings.Repeat("line\n", 20), "\n")
	box := Box(rounded, scrollLayout{lines: lines}).Edge(Right, Stretch, ScrollbarOf("body").Style(ScrollbarStyle{Thumb: "#"}))
	if got := ansi.Strip(Render(12, 6, Row(box, Text("x")))); !strings.Contains(got, "#") {
		t.Fatalf("no scrollbar for a scroll a layouter built:\n%s", got)
	}
}

func TestScrollX(t *testing.T) {
	t.Parallel()

	long := Text("0123456789abcdef\nxy").ID("text")
	f := Solve(6, 1, Scroll(long, 1).X(3))
	expectRect(t, f, "text", image.Rect(-3, -1, 13, 1))
	if got := ansi.Strip(Render(6, 2, Scroll(long, 0).X(3))); strings.TrimSpace(got) != "345678" {
		t.Fatalf("got %q", got)
	}
	// Without X, the child gets the scroll's width, and wraps to it.
	expectRect(t, Solve(6, 1, Scroll(long, 0)), "text", image.Rect(0, 0, 6, 4))
	if got := Debug(6, 1, Scroll(long, 1).X(3)); !strings.Contains(got, "Scroll 0,0 6x1 offset=1 x=3") {
		t.Fatalf("Debug:\n%s", got)
	}
}

func TestScrollbarHorizontal(t *testing.T) {
	t.Parallel()

	// 6 of 16 columns are in view, from column 5. The track is the 4 cells
	// of the bottom edge that are at least a cell from the corners. The
	// thumb is 2 cells long, 5/10 of the way along.
	text := Text("0123456789abcdef").ID("text")
	box := Box(rounded, Scroll(text, 0).X(5)).
		Edge(Bottom, Stretch, ScrollbarOf("text").Horizontal().Style(ScrollbarStyle{Thumb: "#"}))
	got := ansi.Strip(Render(8, 3, box))
	if want := "╭──────╮\n│56789a│\n╰──##──╯"; got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	// In a column, the scrollbar takes a row.
	col := Column(Fill(Text("x")), Scrollbar(4, 2, 2).Horizontal())
	if inCol := ansi.Strip(Render(4, 2, col)); inCol != "x   \n  ━━" {
		t.Fatalf("got %q", inCol)
	}
}

func TestScrollbarOnScroll(t *testing.T) {
	t.Parallel()

	lines := strings.TrimSuffix(strings.Repeat("line\n", 20), "\n")
	offset, calls := 0, 0
	tree := func() Child {
		return Box(rounded, Scroll(Text(lines).ID("body"), offset)).
			Edge(Right, Stretch, ScrollbarOf("body").OnScroll(func(o int) tea.Cmd {
				offset, calls = o, calls+1
				return nil
			}))
	}
	r := New()
	frame := func() { r.Render(8, 6, tree()) }

	// The track is the 4 rows of the right border, from y=1. With 4 of 20
	// rows in view, the thumb is one row tall, at the top.
	frame()
	r.Update(down(7, 1)) // on the thumb: grabbed, nothing moves yet
	if calls != 0 {
		t.Fatalf("pressing the thumb scrolled to %d", offset)
	}
	r.Update(dragTo(7, 3))
	if offset != 11 {
		t.Fatalf("dragged two rows down to offset %d, want 11", offset)
	}
	frame()
	r.Update(dragTo(7, 9)) // past the end
	if offset != 16 {
		t.Fatalf("dragged past the end to offset %d, want 16", offset)
	}
	frame()
	r.Update(release(7, 9))
	frame()

	// An offset that the thumb cannot show exactly stays as it is when the
	// thumb is pressed and released, or dragged away and back.
	offset, calls = 1, 0
	frame()
	r.Update(down(7, 1))
	r.Update(release(7, 1))
	frame()
	r.Update(down(7, 1))
	r.Update(dragTo(7, 3))
	frame()
	r.Update(dragTo(7, 1))
	frame()
	r.Update(release(7, 1))
	if offset != 1 {
		t.Fatalf("a press on the thumb, and a drag back to it, moved offset 1 to %d", offset)
	}

	// A press on the track jumps there, centering the thumb on it.
	offset = 0
	frame()
	r.Update(down(7, 3))
	r.Update(release(7, 3))
	if offset != 11 {
		t.Fatalf("clicking the track scrolled to %d, want 11", offset)
	}

	// A scrollbar with nothing to scroll takes no clicks, so they reach the
	// box.
	clicked := false
	fits := Box(rounded, Scroll(Text("x").ID("body"), 0)).
		On(on.Click(func() tea.Cmd { clicked = true; return nil })).
		Edge(Right, Stretch, ScrollbarOf("body").OnScroll(func(int) tea.Cmd { t.Fatal("scrolled"); return nil }))
	r.Render(8, 6, fits)
	r.ClickAt(7, 2)
	if !clicked {
		t.Fatal("a click on a border with no scrollbar did not reach the box")
	}
}

func TestScrollbarLook(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		sb           ScrollbarNode
		hovered      bool
		thumb, track string
	}{
		{sb: Scrollbar(2, 1, 0), thumb: "┃"},
		{sb: Scrollbar(2, 1, 0), hovered: true, thumb: "┃"},
		{sb: Scrollbar(2, 1, 0).Horizontal(), thumb: "━"},
		{sb: Scrollbar(2, 1, 0).Horizontal(), hovered: true, thumb: "━"},
		// Without a hover style, the scrollbar's own glyph stays.
		{sb: Scrollbar(2, 1, 0).Style(ScrollbarStyle{Thumb: "#", Track: "."}), hovered: true, thumb: "#", track: "."},
		// A hover style replaces the whole style, so its empty thumb is the
		// default.
		{sb: Scrollbar(2, 1, 0).Style(ScrollbarStyle{Thumb: "#", Track: "."}).HoverStyle(ScrollbarStyle{}), hovered: true, thumb: "┃"},
		{sb: Scrollbar(2, 1, 0).HoverStyle(ScrollbarStyle{Thumb: "█"}), hovered: true, thumb: "█"},
		{sb: Scrollbar(2, 1, 0).Style(ScrollbarStyle{Thumb: "#"}).HoverStyle(ScrollbarStyle{Thumb: "@"}), thumb: "#"},
	} {
		if got := tc.sb.look(tc.hovered); got.Thumb != tc.thumb || got.Track != tc.track {
			t.Errorf("%+v, hovered %v: thumb %q, track %q", tc.sb.style, tc.hovered, got.Thumb, got.Track)
		}
	}
}

func TestScrollbarHover(t *testing.T) {
	t.Parallel()

	lines := strings.TrimSuffix(strings.Repeat("line\n", 20), "\n")
	offset := 0
	scroll := func(o int) tea.Cmd { offset = o; return nil }
	tree := func(sb ScrollbarNode) Child {
		return Box(rounded, Scroll(Text(lines).ID("body"), offset)).Edge(Right, Stretch, sb)
	}
	// edge returns the right border's column, from y=1, under the top
	// corner.
	edge := func(out string) string {
		var col strings.Builder
		for _, line := range strings.Split(ansi.Strip(out), "\n")[1:5] {
			r := []rune(line)
			col.WriteRune(r[len(r)-1])
		}
		return col.String()
	}

	r := New()
	// With no hover style, the scrollbar looks the same under the pointer.
	plain := ScrollbarOf("body").OnScroll(scroll)
	r.Render(8, 6, tree(plain))
	r.Update(move(7, 3))
	if got := edge(r.Render(8, 6, tree(plain))); got != "┃│││" {
		t.Fatalf("hovered with no hover style: %q", got)
	}
	r.Update(move(3, 3))

	sb := plain.HoverStyle(ScrollbarStyle{Thumb: "█"})
	if got := edge(r.Render(8, 6, tree(sb))); got != "┃│││" {
		t.Fatalf("before hover: %q", got)
	}
	// The thumb grows when the pointer is over the track, and shrinks back
	// when it leaves the scrollbar.
	r.Update(move(7, 3))
	if got := edge(r.Render(8, 6, tree(sb))); got != "█│││" {
		t.Fatalf("hovered: %q", got)
	}
	r.Update(move(3, 3))
	if got := edge(r.Render(8, 6, tree(sb))); got != "┃│││" {
		t.Fatalf("after hover: %q", got)
	}

	// The drag goes two rows down, to offset 11, with the pointer off the
	// scrollbar. The scrollbar keeps its hover look until the button is
	// released.
	r.Update(down(7, 1))
	r.Update(dragTo(2, 3))
	if got := edge(r.Render(8, 6, tree(sb))); got != "││█│" {
		t.Fatalf("dragged away: %q", got)
	}
	r.Update(release(2, 3))
	if got := edge(r.Render(8, 6, tree(sb))); got != "││┃│" {
		t.Fatalf("after the drag: %q", got)
	}

	// A hover style replaces the whole of the scrollbar's own style.
	offset = 0
	styled := sb.Style(ScrollbarStyle{Thumb: "#", Track: "."}).HoverStyle(ScrollbarStyle{Thumb: "@"})
	r.Update(move(7, 3))
	if got := edge(r.Render(8, 6, tree(styled))); got != "@│││" {
		t.Fatalf("hover style: %q", got)
	}
	// A scrollbar that takes no mouse is not hovered.
	still := ScrollbarOf("body").HoverStyle(ScrollbarStyle{Thumb: "@"})
	r.Render(8, 6, tree(still))
	r.Update(move(7, 3))
	if got := edge(r.Render(8, 6, tree(still))); got != "┃│││" {
		t.Fatalf("hovered without OnScroll: %q", got)
	}
}

// TestScrollbarOn checks that a scrollbar's own handlers run as well as the
// drag of OnScroll, and only on the cells the scrollbar draws.
func TestScrollbarOn(t *testing.T) {
	t.Parallel()

	var l log
	offset := 0
	lines := strings.TrimSuffix(strings.Repeat("line\n", 20), "\n")
	tree := func() Child {
		return Row(
			Fill(Scroll(Text(lines).ID("body"), offset)),
			Fixed(2, ScrollbarOf("body").ID("bar").On(on.Click(l.add("bar"))).OnScroll(func(o int) tea.Cmd {
				offset = o
				return nil
			})),
		)
	}
	r := New()
	r.Render(8, 4, tree())
	r.ClickAt(6, 3) // on the track: jumps there, and runs the click handler
	if offset == 0 {
		t.Fatal("a click on the track did not scroll")
	}
	expect(t, &l, "bar")
	r.Render(8, 4, tree())
	r.ClickAt(7, 3) // beside the scrollbar's column, in its slot
	expect(t, &l)

	// Without OnScroll, the handlers run on their own.
	r.Render(8, 4, Row(Fill(Scroll(Text(lines).ID("body"), 0)), Fixed(1, ScrollbarOf("body").On(on.Click(l.add("bar"))))))
	r.ClickAt(7, 0)
	expect(t, &l, "bar")
}
