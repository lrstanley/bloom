// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// grouped returns three groups of six items, then a separator and six items
// in no group.
func grouped() Items {
	var out Items
	for _, g := range []string{"A", "B", "C", ""} {
		out = append(out, Item{Key: "#" + g, Text: g, Inert: true})
		for i := range 6 {
			out = append(out, Item{Text: strings.ToLower(g+"-") + strconv.Itoa(i)})
		}
	}
	return out
}

// nested returns two branches, each with two branches of four items and then
// two items.
func nested() Items {
	var out Items
	for _, a := range []string{"x", "y"} {
		top := Items{}
		for _, b := range []string{"m", "n"} {
			kids := Items{}
			for i := range 4 {
				kids = append(kids, Item{Text: a + b + strconv.Itoa(i)})
			}
			top = append(top, Item{Text: a + b, Children: kids})
		}
		top = append(top, Item{Text: a + "8"}, Item{Text: a + "9"})
		out = append(out, Item{Text: a, Children: top})
	}
	return out
}

func openAll(m *Model) *Model {
	return m.SetExpandedKeys(true, "x", "y", "xm", "xn", "ym", "yn")
}

// screen is a collection in a Root, w cells wide and h tall.
type screen struct {
	t    *testing.T
	ui   *bloom.Root
	m    *Model
	w, h int
}

func newScreen(t *testing.T, m *Model, w, h int) *screen {
	t.Helper()
	s := &screen{t: t, ui: bloom.New(), m: m, w: w, h: h}
	s.rows()
	return s
}

// rows draws the collection, and returns the text of each row on screen,
// without the scrollbar.
func (s *screen) rows() []string {
	lines := strings.Split(ansi.Strip(s.ui.Render(s.w, s.h, s.m)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(strings.Trim(l, " ▎▾▸┃│"), "[ ] ")
	}
	return lines
}

func (s *screen) want(rows ...string) {
	s.t.Helper()
	if got := s.rows(); !slices.Equal(got, rows) {
		s.t.Fatalf("got %q, want %q", got, rows)
	}
}

func (s *screen) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		s.ui.Update(msg)
		s.rows()
	}
}

func (s *screen) view() bloom.ListView {
	v, _ := s.ui.Frame().List(s.m.ListID())
	return v
}

// inSight checks that the cursor's row is on screen, and that no heading at
// the top is over it.
func (s *screen) inSight(after string) {
	s.t.Helper()
	s.rows()
	r, ok := s.m.Cursor()
	rect, shown := s.m.CursorRect(s.ui.Frame())
	v := s.view()
	// A row too tall for the room below the headings is shown from its top.
	fits := rect.Max.Y <= s.h || rect.Min.Y <= (s.h+1)/2 && rect.Dy() > s.h-rect.Min.Y
	if !ok || !shown || rect.Min.Y < 0 || !fits || r.At < v.First+v.Covered {
		s.t.Fatalf("after %s: cursor on %s at %v (%v), with %+v:\n%s", after, r.Key, rect, shown, v, strings.Join(s.rows(), "\n"))
	}
}

func TestStickyHeading(t *testing.T) {
	t.Parallel()

	s := newScreen(t, New(grouped()).Sticky(true).Free(true), 12, 5)
	s.want("A", "a-0", "a-1", "a-2", "a-3")
	for top, want := range map[int][]string{
		1:  {"A", "a-1", "a-2", "a-3", "a-4"},
		5:  {"A", "a-5", "B", "b-0", "b-1"},
		6:  {"A", "B", "b-0", "b-1", "b-2"},
		7:  {"B", "b-0", "b-1", "b-2", "b-3"},
		19: {"C", "c-5", "", "-0", "-1"}, // the separator is a line
		22: {"-0", "-1", "-2", "-3", "-4"},
	} {
		s.m.ScrollTo(top, s.ui.Frame())
		got := s.rows()
		for i := range got {
			got[i] = strings.Trim(got[i], "─")
		}
		if !slices.Equal(got, want) {
			t.Errorf("scrolled to %d: got %q, want %q", top, got, want)
		}
	}

	// It's off by default.
	s = newScreen(t, New(grouped()).Free(true), 12, 3)
	s.m.ScrollTo(2, s.ui.Frame())
	s.want("a-1", "a-2", "a-3")
}

func TestStickyBranches(t *testing.T) {
	t.Parallel()

	s := newScreen(t, openAll(New(nested()).Sticky(true).Free(true)), 16, 6)
	s.want("x", "xm", "xm0", "xm1", "xm2", "xm3")
	s.m.ScrollTo(2, s.ui.Frame())
	s.want("x", "xm", "xm2", "xm3", "xn", "xn0")
	s.m.ScrollTo(5, s.ui.Frame())
	s.want("x", "xn", "xn0", "xn1", "xn2", "xn3")
	s.m.ScrollTo(10, s.ui.Frame())
	s.want("x", "x8", "x9", "y", "ym", "ym0")

	// A heading among the children of a branch is one level more.
	src := Items{{Text: "top", Children: Items{
		{Text: "one"}, {Key: "#", Text: "Group", Inert: true}, {Text: "two"}, {Text: "three"}, {Text: "four"}, {Text: "five"}, {Text: "six"},
	}}}
	s = newScreen(t, New(src).Sticky(true).Free(true).SetExpanded("top", true), 16, 5)
	s.m.ScrollTo(3, s.ui.Frame())
	s.want("top", "Group", "four", "five", "six")
}

func TestStickyFiltered(t *testing.T) {
	t.Parallel()

	// A filter keeps the headings, and sorts within each group.
	s := newScreen(t, New(grouped()).Sticky(true), 12, 4)
	s.m.Filter("-")
	s.send(tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyDown})
	s.want("A", "a-2", "a-3", "a-4")
	// Without headings, there's nothing to keep.
	s.m.FilterHeadings(false)
	s.want("a-2", "a-3", "a-4", "a-5")
}

// TestStickyKeepsCursorClear moves the cursor every way there is, and checks
// that it's in sight and that no heading is over it.
func TestStickyKeepsCursorClear(t *testing.T) {
	t.Parallel()

	tall := func(m *Model) *Model {
		return m.Render(func(r Row) bloom.Child {
			return bloom.Text(r.Item.Text + strings.Repeat("\n·", r.At%4))
		})
	}
	comfortable := func(m *Model) *Model {
		return m.Styles(StylesFor(style.Default().Scope, Bar, Comfortable))
	}
	guided := func(m *Model) *Model {
		return m.StylesFunc(func(sc style.Scope) Styles {
			st := StylesFor(sc, Bar, Comfortable)
			st.Guide = GuideLines
			return st
		})
	}
	for name, build := range map[string]func() *Model{
		"groups":             func() *Model { return New(grouped()) },
		"groups-tall":        func() *Model { return tall(New(grouped())) },
		"groups-comfortable": func() *Model { return comfortable(New(grouped())) },
		"tree":               func() *Model { return openAll(New(nested())) },
		"tree-tall":          func() *Model { return tall(openAll(New(nested()))) },
		"tree-guided":        func() *Model { return guided(openAll(New(nested()))) },
	} {
		for _, h := range []int{4, 5, 8, 13} {
			t.Run(fmt.Sprintf("%s-%d", name, h), func(t *testing.T) {
				t.Parallel()

				s := newScreen(t, build().Sticky(true), 20, h)
				for _, k := range []tea.KeyPressMsg{{Code: tea.KeyDown}, {Code: tea.KeyUp}, {Code: tea.KeyPgDown}, {Code: tea.KeyPgUp}, {Code: tea.KeyEnd}, {Code: tea.KeyHome}} {
					was := -1
					for steps := 0; s.m.cur != was; steps++ {
						was = s.m.cur
						s.send(k)
						s.inSight(k.String())
						if steps > s.m.Len() {
							t.Fatalf("%s never gets to the end", k)
						}
					}
					if end := s.m.count() - 1; k.Code == tea.KeyPgDown && s.m.cur != end || k.Code == tea.KeyDown && s.m.cur != end {
						t.Fatalf("%s stopped at row %d of %d", k, s.m.cur, end)
					}
				}
				for _, b := range []tea.MouseButton{tea.MouseWheelDown, tea.MouseWheelUp} {
					for range s.m.Len() {
						s.send(tea.MouseWheelMsg{X: 2, Y: h - 1, Button: b})
						s.inSight("the wheel")
					}
				}

				// The scrollbar goes all the way, both ways.
				x := s.w - 1
				s.send(tea.MouseClickMsg{X: x, Y: 0, Button: tea.MouseLeft})
				for y := range h + 3 { // how far it goes depends on how many rows are in sight as it moves
					s.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
					s.inSight("dragging the scrollbar down")
				}
				if v := s.view(); v.First+v.Visible < v.Count {
					t.Fatalf("the scrollbar stopped at %+v", v)
				}
				for y := h; y >= -1; y-- {
					s.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
					s.inSight("dragging the scrollbar up")
				}
				if v := s.view(); v.First != 0 {
					t.Fatalf("the scrollbar stopped at %+v", v)
				}
			})
		}
	}
}

func TestStickyClick(t *testing.T) {
	t.Parallel()

	press := func(b tea.MouseButton, x, y int) tea.Msg { return tea.MouseClickMsg{X: x, Y: y, Button: b} }
	release := func(b tea.MouseButton, x, y int) tea.Msg { return tea.MouseReleaseMsg{X: x, Y: y, Button: b} }

	// A click on a heading of a list goes nowhere, least of all to the item
	// beneath it.
	s := newScreen(t, New(grouped()).Sticky(true).Free(true), 12, 5)
	s.m.ScrollTo(3, s.ui.Frame())
	s.send(press(tea.MouseLeft, 3, 0), release(tea.MouseLeft, 3, 0))
	if r, _ := s.m.Cursor(); r.Key != "a-0" {
		t.Fatalf("a click on the heading moved the cursor to %s", r.Key)
	}

	// A click on a branch collapses it, with the cursor on it where it was.
	s = newScreen(t, openAll(New(nested()).Sticky(true).Free(true)), 16, 6)
	s.m.ScrollTo(3, s.ui.Frame())
	s.want("x", "xm", "xm3", "xn", "xn0", "xn1")
	s.send(press(tea.MouseLeft, 5, 1), release(tea.MouseLeft, 5, 1))
	if r, _ := s.m.Cursor(); r.Key != "xm" || r.Expanded {
		t.Fatalf("a click on a branch left the cursor on %+v", r)
	}
	s.want("x", "xm", "xn", "xn0", "xn1", "xn2")

	// The right button moves the cursor there, but the rows stay, so that it
	// comes up on the same row.
	s = newScreen(t, openAll(New(nested()).Sticky(true)), 16, 6)
	for range 12 {
		s.send(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	was := s.rows()
	s.send(press(tea.MouseRight, 5, 0))
	if r, _ := s.m.Cursor(); r.Key != "x" {
		t.Fatalf("a right press left the cursor on %s", r.Key)
	}
	s.want(was...)
}

func TestStickyDrag(t *testing.T) {
	t.Parallel()

	// A drag up onto a branch at the top scrolls the rows, rather than going
	// to where the branch is.
	s := newScreen(t, openAll(New(nested()).Sticky(true).Selection(SelectMultiple).Cascade(false)), 24, 6)
	s.send(tea.KeyPressMsg{Code: tea.KeyEnd})
	s.want("y", "yn", "yn2", "yn3", "y8", "y9")
	at := func(y int) tea.MouseMotionMsg { return tea.MouseMotionMsg{X: 14, Y: y, Button: tea.MouseLeft} }
	s.send(tea.MouseClickMsg{X: 14, Y: 3, Button: tea.MouseLeft}, at(2), at(1))
	if got := s.m.Selected(); !slices.Equal(got, []string{"yn1", "yn2", "yn3"}) {
		t.Fatalf("selected %v", got)
	}
	s.send(tea.MouseMotionMsg{X: 15, Y: 1, Button: tea.MouseLeft})
	if got := s.m.Selected(); !slices.Equal(got, []string{"yn0", "yn1", "yn2", "yn3"}) {
		t.Fatalf("selected %v", got)
	}

	// Moving about on the branch that was pressed isn't a drag.
	s.send(tea.MouseReleaseMsg{X: 15, Y: 1, Button: tea.MouseLeft})
	s.m.ClearSelection()
	s.m.End()
	s.rows()
	s.send(tea.MouseClickMsg{X: 14, Y: 0, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: 15, Y: 0, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: 15, Y: 0, Button: tea.MouseLeft})
	if got := s.m.Selected(); !slices.Equal(got, []string{"y"}) {
		t.Fatalf("selected %v", got)
	}

	// A drag up onto a heading that the cursor passes over scrolls too.
	s = newScreen(t, New(grouped()).Sticky(true).Selection(SelectMultiple), 24, 6)
	for range 11 {
		s.send(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	s.want("B", "b-1", "b-2", "b-3", "b-4", "b-5")
	s.send(tea.MouseClickMsg{X: 14, Y: 3, Button: tea.MouseLeft}, at(2), at(1), at(0))
	if got := s.m.Selected(); !slices.Equal(got, []string{"b-0", "b-1", "b-2", "b-3"}) {
		t.Fatalf("selected %v", got)
	}

	// Moving about on that heading isn't a drag either, also after a right
	// click on a row.
	s.send(tea.MouseReleaseMsg{X: 14, Y: 0, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 14, Y: 2, Button: tea.MouseRight}, tea.MouseReleaseMsg{X: 14, Y: 2, Button: tea.MouseRight})
	s.m.ClearSelection()
	s.m.SetCursor("b-5")
	s.want("B", "b-1", "b-2", "b-3", "b-4", "b-5")
	s.send(tea.MouseClickMsg{X: 14, Y: 0, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: 15, Y: 0, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: 15, Y: 0, Button: tea.MouseLeft})
	if r, _ := s.m.Cursor(); r.Key != "b-5" || len(s.m.Selected()) > 0 {
		t.Fatalf("selected %v, with the cursor on %s", s.m.Selected(), r.Key)
	}
}

func TestStickyRow(t *testing.T) {
	t.Parallel()

	// The program can tell a row at the top from one in its usual place.
	var stuck []string
	note := func(r Row) {
		if r.Stuck {
			stuck = append(stuck, r.Item.Text)
		}
	}
	m := openAll(New(nested()).Sticky(true).Free(true)).
		Render(func(r Row) bloom.Child { note(r); return bloom.Text(r.Item.Text) }).
		RenderUnder(func(r Row) bloom.Child {
			if r.Branch && !r.Stuck {
				return bloom.Text("under " + r.Key)
			}
			return nil
		})
	s := newScreen(t, m, 16, 8)
	s.want("x", "under x", "xm", "under xm", "xm0", "xm1", "xm2", "xm3")
	stuck = nil
	s.m.ScrollTo(3, s.ui.Frame())
	s.want("x", "xm", "xm3", "xn", "under xn", "xn0", "xn1", "xn2")
	if !slices.Equal(stuck, []string{"x", "xm"}) {
		t.Fatalf("stuck %v", stuck)
	}

	stuck = nil
	s = newScreen(t, New(grouped()).Sticky(true).Free(true).RenderInert(func(r Row) bloom.Child { note(r); return nil }), 12, 5)
	s.m.ScrollTo(3, s.ui.Frame())
	s.want("A", "a-3", "a-4", "a-5", "B")
	if !slices.Equal(stuck, []string{"A"}) {
		t.Fatalf("stuck %v", stuck)
	}
}

// counted counts how many items are read from it.
type counted struct {
	n    int
	read *int
}

func (c counted) Len() int { return c.n }

func (c counted) Item(i int) Item {
	*c.read++
	if i%500_000 == 0 {
		return Item{Key: strconv.Itoa(i), Text: fmt.Sprint("group ", i/500_000), Inert: true}
	}
	return Item{Text: strconv.Itoa(i)}
}

func TestStickyFindsHeadingAtOnce(t *testing.T) {
	t.Parallel()

	read := 0
	s := newScreen(t, New(counted{n: 1_000_000, read: &read}).Sticky(true), 16, 6)
	s.m.MoveTo(999_000, 1)
	s.rows()
	read = 0
	s.want("group 1", "998996", "998997", "998998", "998999", "999000")
	if read > 100 {
		t.Fatalf("read %d items to draw 6 rows", read)
	}
}

func TestStickyLook(t *testing.T) {
	t.Parallel()

	sc := style.Default().Scope
	t.Run("groups", func(t *testing.T) {
		t.Parallel()
		m := New(grouped()).Styles(DefaultStyles(sc)).Sticky(true)
		m.Step(9)
		snapshot.RequireEqual(t, draw(m, 24, 6, -1))
	})
	t.Run("tree", func(t *testing.T) {
		t.Parallel()
		st := DefaultStyles(sc)
		st.Guide = GuideLines
		m := openAll(New(nested()).Styles(st).Sticky(true))
		m.Step(10)
		snapshot.RequireEqual(t, draw(m, 24, 8, -1))
	})
}
