// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

// feed is a screen of numbered rows that come and go.
type feed struct {
	*screen

	first, last int // the rows there are, up to but not including last
	start       bool
}

// newFeed shows rows 0 to n-1 in h lines, following mode.
func newFeed(t *testing.T, mode FollowMode, n, h int) *feed {
	t.Helper()
	f := &feed{last: n, start: mode == FollowStart}
	m := New(f.source()).Follow(mode)
	f.screen = newScreen(t, m, 12, h)
	return f
}

func (f *feed) source() Source {
	var out Items
	for i := f.first; i < f.last; i++ {
		out = append(out, Item{Text: strconv.Itoa(i)})
	}
	if f.start {
		slices.Reverse(out)
	}
	return out
}

// add adds n rows and drops the oldest gone, without drawing them.
func (f *feed) add(n, gone int) {
	f.last, f.first = f.last+n, f.first+gone
	f.m.SetSource(f.source())
}

// want fails the test unless the screen shows the rows from, to and those
// between, from top to bottom, with the cursor on row cursor.
func (f *feed) want(what string, from, to, cursor int) {
	f.t.Helper()
	var want []string
	for i := from; ; {
		want = append(want, strconv.Itoa(i))
		if i == to {
			break
		}
		if from < to {
			i++
		} else {
			i--
		}
	}
	if got := f.rows(); !slices.Equal(got, want) {
		f.t.Errorf("%s: shows %v, want %v", what, got, want)
	}
	if got := cursorKey(f.m); got != strconv.Itoa(cursor) {
		f.t.Errorf("%s: the cursor is on %s, want %d", what, got, cursor)
	}
}

// state fails the test unless the collection reports following and added.
func (f *feed) state(what string, following bool, added int) {
	f.t.Helper()
	if got, n := f.m.Following(), f.m.Added(); got != following || n != added {
		f.t.Errorf("%s: following %v with %d added, want %v with %d", what, got, n, following, added)
	}
}

func (f *feed) press(ks ...string) {
	f.t.Helper()
	for _, k := range ks {
		f.ui.Update(press(k))
		f.rows()
	}
}

func (f *feed) wheel(b tea.MouseButton) {
	f.ui.Update(tea.MouseWheelMsg{X: 2, Y: 1, Button: b})
}

func TestFollowEnd(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 20, 5)
	f.want("starts at the newest", 15, 19, 19)
	f.add(1, 0)
	f.want("a row", 16, 20, 20)
	f.add(1, 1)
	f.want("a row, and one gone", 17, 21, 21)
	f.add(300, 250)
	f.want("a burst", 317, 321, 321)
	f.state("a burst", true, 0)

	f.press("up", "up")
	f.add(1, 1)
	f.want("with the cursor further up", 318, 322, 319)
	f.add(1, 1)
	f.want("until it's at the top", 319, 323, 319)
	f.state("until it's at the top", true, 0)
	f.add(1, 1)
	f.want("then it stops", 319, 323, 319)
	f.add(2, 1)
	f.want("and stays", 319, 323, 319)
	f.state("and stays", false, 3)

	f.press("end")
	f.want("at the end again", 322, 326, 326)
	f.state("at the end again", true, 0)
	f.add(1, 0)
	f.want("follows again", 323, 327, 327)
}

func TestFollowScrolledUp(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 100, 5)
	f.press("pgup", "pgup")
	f.want("scrolled up", 91, 95, 91)
	f.state("scrolled up", false, 0)
	f.add(3, 10)
	f.want("rows come and go", 91, 95, 91)
	f.state("rows come and go", false, 3)
	f.add(9, 80)
	f.add(0, 1)
	f.want("several times in a frame", 91, 95, 91)
	f.state("several times in a frame", false, 12)
	f.press("up")
	f.add(1, 0)
	f.want("moves up from there", 91, 95, 91) // 90 and before are gone
	f.state("moves up from there", false, 13)

	// Rows dropped while they're read go, and those after them stay.
	f.add(1, 3)
	f.want("rows in sight are gone", 94, 98, 94)
	f.add(200, 200)
	f.want("all in sight are gone", 294, 298, 294)
	if msgs := msgs(f.m.Newest()); len(msgs) != 1 {
		t.Errorf("Newest sent %v, want a MoveMsg", msgs)
	}
	f.want("jump to the newest", 309, 313, 313)
	f.state("jump to the newest", true, 0)
}

func TestFollowBetweenFrames(t *testing.T) {
	t.Parallel()

	// Keys are handled for the rows on screen, though others have come and gone
	// since it was drawn.
	f := newFeed(t, FollowEnd, 100, 5)
	f.add(4, 20)
	f.ui.Update(press("up"))
	f.want("up after rows arrive", 99, 103, 102)

	f = newFeed(t, FollowEnd, 100, 5)
	f.press("pgup", "pgup", "down", "down")
	f.want("scrolled up", 91, 95, 93)
	f.add(4, 20)
	f.ui.Update(press("up"))
	f.want("up in sight", 91, 95, 92)

	f = newFeed(t, FollowEnd, 100, 5)
	f.m.Free(true)
	f.rows()
	f.add(4, 20)
	f.wheel(tea.MouseWheelUp)
	f.add(4, 20)
	f.want("the wheel goes up from the rows on screen", 92, 96, 107)
	f.state("the wheel goes up from the rows on screen", false, 4)

	// The wheel, a key, then a row.
	f = newFeed(t, FollowEnd, 100, 5)
	f.m.Free(true)
	f.press("pgup", "pgup", "down", "down")
	f.wheel(tea.MouseWheelUp)
	f.ui.Update(press("up"))
	f.add(1, 0)
	f.want("a key after the wheel", 88, 92, 92)

	// The scrollbar goes to a row as they are now.
	f = newFeed(t, FollowEnd, 100, 5)
	f.m.ScrollTo(20, f.ui.Frame())
	f.rows()
	f.add(0, 5)
	f.m.ScrollTo(20, f.ui.Frame())
	f.want("the scrollbar after rows are gone", 25, 29, 25)

	f = newFeed(t, FollowEnd, 100, 5)
	f.ui.Update(press("home"))
	f.add(4, 0)
	f.want("home, then rows", 0, 4, 0)
	f.ui.Update(press("end"))
	f.add(4, 0)
	f.want("end, then rows", 103, 107, 107)
}

func TestFollowFree(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 50, 5)
	f.m.Free(true)
	f.press("up")
	for range 10 {
		f.add(1, 0)
		f.rows()
	}
	f.want("goes on past the cursor", 55, 59, 48)
	f.state("goes on past the cursor", true, 0)

	f.wheel(tea.MouseWheelUp)
	f.add(2, 5)
	f.want("the wheel stops it", 52, 56, 48)
	f.state("the wheel stops it", false, 2)
	f.add(1, 45)
	f.want("the cursor's row is gone", 52, 56, 50)
	for range 3 {
		f.wheel(tea.MouseWheelDown)
	}
	f.state("the wheel comes back", true, 0)
	f.add(1, 0)
	f.want("and follows", 59, 63, 50)

	f.m.Newest()
	f.wheel(tea.MouseWheelUp)
	f.add(3, 0)
	f.want("a cursor on the newest moves along out of sight", 56, 60, 66)
}

func TestFollowScrollbar(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 50, 5)
	f.m.ScrollTo(20, f.ui.Frame())
	f.add(1, 1)
	f.want("dragged up", 20, 24, 20)
	f.state("dragged up", false, 1)
	f.m.ScrollTo(99, f.ui.Frame())
	f.state("dragged to the end", true, 0)
	f.add(1, 1)
	f.want("dragged to the end", 47, 51, 51)
}

func TestFollowStart(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowStart, 20, 5)
	f.want("starts at the newest", 19, 15, 19)
	f.add(1, 1)
	f.want("a row", 20, 16, 20)
	f.press("down", "down")
	f.add(2, 1)
	f.want("with the cursor further down", 22, 18, 18)
	f.state("with the cursor further down", true, 0)
	f.add(1, 1)
	f.want("then it stops", 22, 18, 18)
	f.state("then it stops", false, 1)
	f.press("down", "down")
	f.want("scrolls down", 20, 16, 16)
	f.add(5, 5)
	f.add(5, 5)
	f.want("rows come and go", 20, 16, 16)
	f.state("rows come and go", false, 11)
	f.press("home")
	f.add(1, 0)
	f.want("at the start again", 34, 30, 34)
	f.state("at the start again", true, 0)
}

func TestFollowFromEmpty(t *testing.T) {
	t.Parallel()

	for _, mode := range []FollowMode{FollowEnd, FollowStart} {
		f := newFeed(t, mode, 0, 5)
		f.state("empty", true, 0)
		for range 9 {
			f.add(1, 0)
			f.rows()
		}
		from, to := 4, 8
		if mode == FollowStart {
			from, to = to, from
		}
		f.want("filled", from, to, 8)

		// Nothing is left to have scrolled away from.
		f.press("home", "pgdown", "up")
		f.first = f.last
		f.add(0, 0)
		f.rows()
		f.add(9, 0)
		f.want("emptied and filled", from+9, to+9, 17)
	}
}

func TestFollowNone(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowNone, 20, 5)
	f.press("end")
	f.add(5, 0)
	f.want("stays on its row", 15, 19, 19)
	f.state("stays on its row", false, 0)
	if f.m.Newest() != nil {
		t.Error("Newest moved the cursor")
	}
	f.m.Follow(FollowEnd)
	f.want("turned on", 20, 24, 24)
	f.m.Follow(FollowNone)
	f.add(5, 0)
	f.want("turned off", 20, 24, 24)
}

func TestFollowFilter(t *testing.T) {
	t.Parallel()

	// Matches in the order of the rows are followed like all rows.
	f := newFeed(t, FollowEnd, 100, 3)
	f.m.KeepOrder(true).Matcher(Contains).Filter("7")
	if got := f.rows(); !slices.Equal(got, []string{"79", "87", "97"}) {
		t.Errorf("filtered: shows %v", got)
	}
	f.add(20, 0)
	if got := f.rows(); !slices.Equal(got, []string{"97", "107", "117"}) {
		t.Errorf("matches arrive: shows %v", got)
	}
	f.m.Filter("")
	f.want("cleared", 117, 119, 119)
	f.press("home")
	f.m.Filter("7")
	if got := cursorKey(f.m); got != "7" {
		t.Errorf("a filter while not following goes to %s, want the first match", got)
	}

	// With the best first, they land anywhere, so it waits for the filter to go.
	f = newFeed(t, FollowEnd, 100, 3)
	f.m.Filter("7")
	f.rows()
	f.state("best first", false, 0)
	f.add(20, 0)
	if got := cursorKey(f.m); got != "7" {
		t.Errorf("best first: the cursor is on %s, want 7", got)
	}
	f.m.Filter("")
	f.want("cleared", 117, 119, 119)
	f.state("cleared", true, 0)

	// It doesn't take the cursor from a match that the user went to.
	f.m.Filter("7")
	f.press("down")
	f.m.Filter("")
	f.state("moved meanwhile", false, 0)
}

func TestFollowPaused(t *testing.T) {
	t.Parallel()

	sorted := func(f *feed) Source {
		src := f.source().(Items)
		slices.SortFunc(src, func(a, b Item) int { return strings.Compare(a.Text, b.Text) })
		return src
	}
	f := newFeed(t, FollowEnd, 100, 3)
	f.m.PauseFollow(true).SetSource(sorted(f))
	f.want("sorted", 97, 99, 99)
	f.state("sorted", false, 0)
	f.last += 20
	f.m.SetSource(sorted(f))
	f.want("sorted, with more", 97, 99, 99)
	f.m.PauseFollow(false).SetSource(f.source())
	f.want("in order again", 117, 119, 119)
	f.state("in order again", true, 0)

	// It doesn't start by itself if it wasn't following before.
	f.press("home", "down")
	f.add(2, 0)
	f.m.PauseFollow(true).SetSource(sorted(f))
	f.rows()
	f.last += 3
	f.m.SetSource(sorted(f))
	f.rows()
	f.m.PauseFollow(false).SetSource(f.source())
	f.want("where it was", 0, 2, 1)
	f.state("where it was", false, 5)

	// Newest has it start once it's in order.
	f.m.PauseFollow(true).SetSource(sorted(f))
	f.rows()
	f.m.Newest()
	f.m.PauseFollow(false)
	f.state("asked to", true, 0)
	f.m.SetSource(f.source())
	f.want("asked to", 122, 124, 124)

	// So does turning it on.
	f.m.Follow(FollowNone)
	f.press("home")
	f.m.PauseFollow(true).Follow(FollowEnd).SetSource(sorted(f))
	f.rows()
	f.m.PauseFollow(false).SetSource(f.source())
	f.want("turned on", 122, 124, 124)
	f.state("turned on", true, 0)

	// A filter in the meantime doesn't stop it.
	f.m.KeepOrder(true).Matcher(Contains).PauseFollow(true).SetSource(sorted(f))
	f.rows()
	f.m.Filter("7")
	f.m.PauseFollow(false).SetSource(f.source())
	if got := f.rows(); !slices.Equal(got, []string{"97", "107", "117"}) || !f.m.Following() {
		t.Errorf("filtered: shows %v, following %v", got, f.m.Following())
	}
	f.m.Filter("")
	f.rows()

	// Going elsewhere does, and there's nothing to count from.
	f.m.Follow(FollowNone).PauseFollow(true).Follow(FollowEnd).SetSource(sorted(f))
	f.press("home")
	f.m.PauseFollow(false).SetSource(f.source())
	f.want("moved", 0, 2, 0)
	f.state("moved", false, 0)

	// So does RevealFrom, when it scrolls away from the newest row.
	f.press("end", "up")
	f.m.PauseFollow(true).SetSource(f.source())
	f.rows()
	f.m.RevealFrom(0)
	f.m.PauseFollow(false)
	f.state("revealed", false, 0)
}

// After a pause, it starts again where the cursor was, also if that's not on the
// newest row.
func TestFollowPausedAbove(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 50, 5)
	f.press("up", "up")
	f.state("above the newest", true, 0)
	byText := f.source().(Items)
	slices.SortFunc(byText, func(a, b Item) int { return strings.Compare(b.Text, a.Text) })
	f.m.PauseFollow(true).SetSource(byText)
	f.rows()
	f.m.PauseFollow(false).SetSource(f.source())
	f.want("in order again", 45, 49, 47)
	f.state("in order again", true, 0)
}

// The newest row can go too, and only the rows that come in its place are new.
func TestFollowNewestGone(t *testing.T) {
	t.Parallel()

	for _, mode := range []FollowMode{FollowEnd, FollowStart} {
		f := newFeed(t, mode, 100, 5)
		f.m.MoveTo(50, 1)
		f.rows()
		f.last--
		f.m.SetSource(f.source())
		f.state("gone", false, 0)
		f.rows()
		f.add(3, 0)
		f.state("and three added", false, 3)
		f.rows()
		f.first, f.last = 200, 400
		f.m.SetSource(f.source())
		f.state("none of them left", false, 203)
	}
}

// Rows past the newest that the cursor can't rest on are only new once.
func TestFollowDisabledEnd(t *testing.T) {
	t.Parallel()

	src := func(n int) Source {
		var out Items
		for i := range n {
			out = append(out, Item{Text: strconv.Itoa(i)})
		}
		return append(out, Item{Text: "loading", Disabled: true}, Item{Text: "more", Disabled: true})
	}
	m := New(src(30)).SkipDisabled(true).Follow(FollowEnd)
	s := newScreen(t, m, 12, 5)
	m.Home()
	s.rows()
	for n := range 3 {
		m.SetSource(src(31 + n))
		if got := m.Added(); got != n+1 {
			t.Errorf("%d added, want %d", got, n+1)
		}
		s.rows()
	}
}

// Turning it off leaves the rows where they are.
func TestFollowOff(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 50, 5)
	f.m.Free(true)
	f.add(30, 0)
	f.rows()
	f.wheel(tea.MouseWheelUp)
	was := f.rows()
	f.add(30, 0)
	f.rows()
	f.m.Follow(FollowNone)
	if got := f.rows(); !slices.Equal(got, was) {
		t.Errorf("shows %v, want %v", got, was)
	}
	f.m.Follow(FollowEnd)
	f.want("on again", 105, 109, 109)
	f.add(30, 0)
	f.want("with more", 135, 139, 139)
	f.press("up", "up")
	f.add(30, 0) // and past the cursor
	was = f.rows()
	f.m.Follow(FollowNone)
	if got := f.rows(); !slices.Equal(got, was) || was[len(was)-1] != "169" {
		t.Errorf("off at the end: shows %v, want %v", got, was)
	}
}

// The rows can be changed in place before they're given again, as a ring buffer
// does, so what was there can't be read anymore.
func TestFollowInPlace(t *testing.T) {
	t.Parallel()

	ring := make([]int, 20)
	for i := range ring {
		ring[i] = i
	}
	src := Of(ring, func(v int) Item { return Item{Text: strconv.Itoa(v)} })
	m := New(src).Follow(FollowEnd)
	s := newScreen(t, m, 12, 4)
	add := func(n int) []string {
		for range n {
			copy(ring, ring[1:])
			ring[len(ring)-1]++
			m.SetSource(src)
		}
		return s.rows()
	}
	if got := add(3); !slices.Equal(got, []string{"19", "20", "21", "22"}) {
		t.Errorf("following: shows %v", got)
	}
	m.Step(-6)
	before := s.rows()
	if got := add(5); !slices.Equal(got, before) || m.Added() != 5 {
		t.Errorf("scrolled up: shows %v with %d added, want %v with 5", got, m.Added(), before)
	}
}

func TestFollowResize(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 50, 6)
	f.press("up", "up")
	f.h = 4
	f.want("shorter", 46, 49, 47)
	f.h = 8
	f.want("taller", 42, 49, 47)
	f.state("taller", true, 0)

	f.press("pgup")
	f.press("pgup")
	top := f.rows()[0]
	f.h = 5
	if got := f.rows()[0]; got != top {
		t.Errorf("scrolled up: starts at %s, want %s", got, top)
	}

	// Without room for a row, there's nothing to say it was scrolled away.
	f.press("end")
	f.h = 0
	f.rows()
	f.add(5, 0)
	f.rows()
	f.h = 5
	f.want("no room for a while", 50, 54, 54)
}

// The rows stay in place when one of them opens, and so does a branch, rather
// than stay at the end.
func TestFollowOpen(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 50, 6)
	open := ""
	f.m.RenderUnder(func(r Row) bloom.Child {
		if r.Key != open {
			return nil
		}
		return bloom.Text("more")
	})
	f.press("up", "up")
	f.add(1, 0)
	f.rows()
	open = "48"
	if got, want := f.rows(), []string{"45", "46", "47", "48", "more", "49"}; !slices.Equal(got, want) {
		t.Errorf("opened: shows %v, want %v", got, want)
	}
	f.add(2, 0)
	if got, want := f.rows(), []string{"45", "46", "47", "48", "more", "49"}; !slices.Equal(got, want) {
		t.Errorf("rows arrive: shows %v, want %v", got, want)
	}
	f.state("rows arrive", false, 2)

	kids := Items{{Text: "x1"}, {Text: "x2"}, {Text: "x3"}}
	tree := Items{{Text: "a"}, {Text: "b"}, {Text: "x", Children: kids}, {Text: "y", Children: kids2()}}
	m := New(tree).Follow(FollowEnd)
	s := newScreen(t, m, 12, 4)
	m.SetCursor("x")
	s.rows()
	m.SetExpanded("x", true)
	if got, want := s.rows(), []string{"a", "b", "x", "x1"}; !slices.Equal(got, want) {
		t.Errorf("expanded: shows %v, want %v", got, want)
	}
	m.SetExpandedKeys(true, "y")
	s.rows()
	m.SetSource(append(slices.Clip(tree), Item{Text: "z"}))
	s.rows()
	if m.Following() || m.Added() != 1 {
		t.Errorf("following %v with %d added, want only z to be new", m.Following(), m.Added())
	}
}

func kids2() Items { return Items{{Text: "y1"}, {Text: "y2"}} }

func TestFollowHeadings(t *testing.T) {
	t.Parallel()

	var src Items
	n := 0
	add := func(rows int) Items {
		for range rows {
			if n%4 == 0 {
				src = append(src, Item{Key: fmt.Sprintf("h%d", n), Text: fmt.Sprintf("H%d", n), Inert: true})
			}
			src = append(src, Item{Text: strconv.Itoa(n)})
			n++
		}
		return slices.Clone(src)
	}
	m := New(add(8)).Sticky(true).Follow(FollowEnd)
	s := newScreen(t, m, 12, 5)
	for range 9 {
		m.SetSource(add(1))
		s.rows()
	}
	if got, want := s.rows(), []string{"H12", "14", "15", "H16", "16"}; !slices.Equal(got, want) {
		t.Errorf("shows %v, want %v", got, want)
	}
	m.Step(-5)
	s.rows()
	m.SetSource(add(5))
	s.rows()
	if m.Added() != 5 {
		t.Errorf("%d added, want 5 without the heading", m.Added())
	}
}

func TestFollowGrid(t *testing.T) {
	t.Parallel()

	for _, lines := range []bool{false, true} {
		f := &feed{last: 30}
		m := New(f.source()).Grid(Grid{MinWidth: 9}).Follow(FollowEnd)
		if lines {
			m.RenderLine(inLines)
		}
		f.screen = newScreen(t, m, 29, 3)
		f.add(4, 0)
		if got := f.rows(); !strings.Contains(got[2], "33") || cursorKey(m) != "33" {
			t.Errorf("lines %v: shows %q, want 33 at the end", lines, got)
		}
		m.StepLines(-5)
		f.rows()
		top, _ := m.Scrolled(f.ui.Frame())
		f.add(30, 3) // a line of them
		f.rows()
		if got, _ := m.Scrolled(f.ui.Frame()); got.First != top.First-1 {
			t.Errorf("lines %v: starts at line %d, want %d", lines, got.First, top.First-1)
		}
		m.Newest()
		f.add(1, 0)
		if got := f.rows(); !strings.Contains(got[2], "64") || !m.Following() {
			t.Errorf("lines %v: shows %q, want 64 at the end", lines, got)
		}
	}
}

// The hover stays with the pointer, rather than with the row that scrolls away
// from under it.
func TestFollowHover(t *testing.T) {
	t.Parallel()

	f := newFeed(t, FollowEnd, 50, 5)
	f.ui.Update(tea.MouseMotionMsg{X: 2, Y: 1})
	at := func() string {
		r, _ := f.m.Hovered()
		return r.Key
	}
	if got := at(); got != "46" {
		t.Fatalf("hovers %q, want 46", got)
	}
	f.add(3, 1)
	if got := at(); got != "49" {
		t.Errorf("rows arrive: hovers %q, want 49", got)
	}
	f.press("pgup", "pgup")
	f.ui.Update(tea.MouseMotionMsg{X: 2, Y: 2})
	was := at()
	f.add(3, 4)
	if got := at(); got != was {
		t.Errorf("scrolled up: hovers %q, want %q", got, was)
	}
}

// TestFollowRandom does what users and programs do in a random order, and checks
// what Follow promises after each.
func TestFollowRandom(t *testing.T) {
	t.Parallel()

	for seed := range uint64(100) {
		rnd := rand.New(rand.NewPCG(seed, 1))
		mode := FollowMode(1 + seed%2)
		f := newFeed(t, mode, rnd.IntN(40), 3+rnd.IntN(6))
		f.m.Free(seed%4 > 1)
		f.rows()
		for step := range 60 {
			switch op := rnd.IntN(10); op {
			case 0, 1:
				if k := []string{"up", "down", "pgdown", "home", "end"}[rnd.IntN(5)]; f.last > f.first {
					f.ui.Update(press(k))
				}
			case 2:
				f.wheel(tea.MouseWheelUp)
			case 3:
				f.wheel(tea.MouseWheelDown)
			default:
				shown := f.rows()
				following, added, cur := f.m.Following(), f.m.Added(), cursorKey(f.m)
				newest := f.last > f.first && cur == strconv.Itoa(f.last-1)
				more, gone := rnd.IntN(8), 0
				if rnd.IntN(3) == 0 {
					gone = rnd.IntN(min(f.last-f.first, 8) + 1)
				}
				for range more { // one at a time, without drawing them
					f.add(1, 0)
				}
				f.add(0, gone)
				did := fmt.Sprintf("%d rows, %d gone", more, gone)
				got := f.rows()
				if newest && f.last > f.first && cursorKey(f.m) != strconv.Itoa(f.last-1) {
					t.Fatalf("seed %d, step %d, %s: the cursor left the newest row", seed, step, did)
				}
				if k, _ := strconv.Atoi(cur); !newest && k >= f.first && cur != "" && cursorKey(f.m) != cur {
					t.Fatalf("seed %d, step %d, %s: the cursor left %s for %s", seed, step, did, cur, cursorKey(f.m))
				}
				if f.m.Following() && f.last > f.first && !slices.Contains(got, strconv.Itoa(f.last-1)) {
					t.Fatalf("seed %d, step %d, %s: follows, but shows %v of %d", seed, step, did, got, f.last)
				}
				if !following {
					if !f.m.Following() && f.m.Added() != added+more {
						t.Fatalf("seed %d, step %d, %s: %d added, want %d", seed, step, did, f.m.Added(), added+more)
					}
					// The rows that are left stay where they are, unless there
					// are none to fill the lines above or below them.
					top, _ := strconv.Atoi(shown[0])
					bottom, _ := strconv.Atoi(shown[len(shown)-1])
					if min(top, bottom) >= f.first && !slices.Equal(got, shown) {
						t.Fatalf("seed %d, step %d, %s: shows %v, want %v", seed, step, did, got, shown)
					}
				}
			}
			f.rows()
		}
	}
}
