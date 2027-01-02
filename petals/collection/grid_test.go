// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package collection

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/vt"
	"github.com/charmbracelet/x/ansi"
)

// numbers returns n items, named by their position from 0.
func numbers(n int) Items {
	out := make(Items, n)
	for i := range out {
		out[i] = Item{Text: "n" + strconv.Itoa(i)}
	}
	return out
}

// gridScreen is a grid in a Root, which routes its keys.
type gridScreen struct{ *screen }

func newGrid(t *testing.T, m *Model, w, h int) gridScreen {
	t.Helper()
	return gridScreen{newScreen(t, m, w, h)}
}

// draw draws the grid, and returns it without styles or spaces at the ends of
// lines.
func (s gridScreen) draw() string {
	lines := strings.Split(ansi.Strip(s.ui.Render(s.w, s.h, s.m)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ┃│")
	}
	return strings.Join(lines, "\n")
}

// keys presses each of the keys in ks, which are separated by spaces.
func (s gridScreen) keys(ks string) {
	s.t.Helper()
	for k := range strings.FieldsSeq(ks) {
		if _, used := s.ui.Key(gridKey(k)); !used {
			s.t.Fatalf("%q wasn't used", k)
		}
		s.draw()
	}
}

func gridKey(k string) tea.KeyPressMsg {
	switch k {
	case "shift+left":
		return tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift}
	case "shift+right":
		return tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	}
	return press(k)
}

func (s gridScreen) on(want, after string) {
	s.t.Helper()
	if got := cursorKey(s.m); got != want {
		s.t.Fatalf("%s: the cursor is on %q, want %q\n%s", after, got, want, s.draw())
	}
}

func TestGridColumns(t *testing.T) {
	t.Parallel()
	g := Grid{MinWidth: 10, Gap: 2}
	for w, want := range map[int]int{0: 1, 5: 1, 10: 1, 21: 1, 22: 2, 33: 2, 34: 3, 1 << 20: 1} {
		if got := g.columns(w); got != want {
			t.Errorf("%d columns in %d cells, want %d", got, w, want)
		}
	}
	if got := (Grid{}).columns(80); got != 1 {
		t.Errorf("%d columns without a grid", got)
	}
}

func TestGridKeys(t *testing.T) {
	t.Parallel()
	// Three to a line, on four lines, the last with one. Three are in sight.
	s := newGrid(t, New(numbers(10)).Grid(Grid{MinWidth: 8}), 25, 3)
	for _, tt := range []struct{ keys, want string }{
		{"left", "n0"},
		{"up", "n0"},
		{"right right", "n2"},
		{"right", "n3"}, // on to the next line
		{"left", "n2"},
		{"down down", "n8"},
		{"down", "n9"}, // the last line is shorter
		{"down", "n9"},
		{"up", "n8"}, // and up goes back to the column
		{"down left right up", "n6"},
		{"home", "n0"},
		{"right pgdown", "n7"},
		{"pgdown", "n9"},
		{"pgup", "n4"},
		{"end", "n9"},
		{"h", "n8"},
		{"k", "n5"},
		{"l", "n6"},
	} {
		s.keys(tt.keys)
		s.on(tt.want, tt.keys)
		if !strings.Contains(s.draw(), tt.want) {
			t.Fatalf("%s: %s is out of sight\n%s", tt.keys, tt.want, s.draw())
		}
	}
}

func TestGridWraps(t *testing.T) {
	t.Parallel()
	s := newGrid(t, New(numbers(7)).Grid(Grid{MinWidth: 8}).Wrap(true), 25, 5)
	s.keys("right right up")
	s.on("n6", "up from the first line")
	s.keys("down")
	s.on("n2", "down from the last line")
	s.keys("home left")
	s.on("n6", "left from the first")
	s.keys("right")
	s.on("n0", "right from the last")
}

func TestGridHeadings(t *testing.T) {
	t.Parallel()
	src := Items{
		{Text: "One", Inert: true},
		{Text: "a"},
		{Text: "b"},
		{Text: "c"},
		{Text: "d"},
		{Text: "Two", Inert: true},
		{Text: "e"},
		{Text: "f"},
	}
	m := New(src).Grid(Grid{MinWidth: 8})
	s := newGrid(t, m, 25, 8)
	want := "  One\n▎ a       b       c\n  d\n  Two\n  e       f"
	if got := strings.TrimRight(s.draw(), "\n"); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	s.keys("right down")
	s.on("d", "down to the short line")
	s.keys("down")
	s.on("f", "down past the heading")
	s.keys("left left")
	s.on("d", "left past the heading")

	// A filter keeps the headings, and packs what's left.
	m.Filter("b").Filter("")
	m.Matcher(Contains)
	m.SetSource(append(src, Item{Text: "ab"}, Item{Text: "abc"}))
	m.Filter("b")
	want = "  One\n▎ b\n  Two\n  ab      abc"
	if got := strings.TrimRight(s.draw(), "\n"); got != want {
		t.Fatalf("filtered, got\n%s\nwant\n%s", got, want)
	}
	s.keys("down right")
	s.on("abc", "down in the filter")
}

// The mapping between rows and lines agrees with itself, whatever headings
// there are.
func TestGridLines(t *testing.T) {
	t.Parallel()
	for _, inert := range [][]int{nil, {0}, {3}, {0, 1, 5}, {9}, {2, 3, 8, 9}} {
		src := numbers(10)
		for _, i := range inert {
			src[i].Inert = true
		}
		m := New(src)
		for cols := 1; cols <= 12; cols++ {
			next := 0
			for line := range m.lineCount(cols) {
				from, to := m.rowsOf(line, cols)
				if from != next || to <= from || to-from > cols {
					t.Fatalf("inert %v, %d columns: line %d has rows %d to %d, after %d", inert, cols, line, from, to, next)
				}
				for j := from; j < to; j++ {
					if got := m.lineOf(j, cols); got != line {
						t.Fatalf("inert %v, %d columns: row %d is on line %d, want %d", inert, cols, j, got, line)
					}
					if cols > 1 && src[j].Inert && to-from > 1 {
						t.Fatalf("inert %v, %d columns: heading %d shares its line", inert, cols, j)
					}
				}
				next = to
			}
			if next != 10 {
				t.Fatalf("inert %v, %d columns: the lines have %d rows", inert, cols, next)
			}
		}
	}
}

func TestGridSkipsDisabled(t *testing.T) {
	t.Parallel()
	src := numbers(9)
	src[3].Disabled, src[4].Disabled, src[5].Disabled, src[7].Disabled = true, true, true, true
	s := newGrid(t, New(src).Grid(Grid{MinWidth: 8}).SkipDisabled(true), 25, 5)
	s.keys("right down")
	s.on("n6", "down past a line that's all disabled")
	s.keys("up")
	s.on("n1", "up again")
}

func TestGridRange(t *testing.T) {
	t.Parallel()
	m := New(numbers(9)).Grid(Grid{MinWidth: 8}).Selection(SelectMultiple)
	s := newGrid(t, m, 25, 5)
	selects := func(after string, want ...string) {
		t.Helper()
		if got := m.Selected(); !slices.Equal(got, want) {
			t.Fatalf("%s: selected %v, want %v", after, got, want)
		}
	}
	s.keys("right shift+right shift+down")
	selects("right and down", "n1", "n2", "n3", "n4", "n5")
	s.keys("shift+left")
	selects("left", "n1", "n2", "n3", "n4")
	s.keys("shift+up")
	selects("up", "n1")
}

// The same items stay in sight as the width changes, with the cursor.
func TestGridResize(t *testing.T) {
	t.Parallel()
	m := New(numbers(200)).Grid(Grid{MinWidth: 8}).Free(true)
	s := newGrid(t, m, 41, 4) // five to a line
	s.ui.Update(tea.MouseMotionMsg{X: 4, Y: 1})
	for range 20 {
		s.ui.Update(tea.MouseWheelMsg{X: 4, Y: 1, Button: tea.MouseWheelDown})
		s.draw()
	}
	if got := s.draw(); !strings.HasPrefix(got, "  n100") {
		t.Fatalf("scrolled to\n%s", got)
	}
	s.w = 17 // two to a line
	if got := s.draw(); !strings.HasPrefix(got, "  n100") {
		t.Fatalf("narrower, it shows\n%s", got)
	}
	s.ui.Update(tea.MouseWheelMsg{X: 4, Y: 1, Button: tea.MouseWheelDown})
	if got := s.draw(); !strings.HasPrefix(got, "  n102") {
		t.Fatalf("scrolled on to\n%s", got)
	}

	m.Free(false).SetCursor("n0")
	s.draw()
	s.keys("end")
	s.w = 41
	if got := s.draw(); !strings.Contains(got, "n199") {
		t.Fatalf("wider, the cursor is out of sight\n%s", got)
	}
}

func TestGridWidths(t *testing.T) {
	t.Parallel()
	at := func(g Grid, w int) (xs []int, wide int) {
		m := New(numbers(3)).Grid(g).HideScrollbar(true)
		f := bloom.Solve(w, 3, m)
		for j := range 3 {
			r, ok := f.Rect(m.rowID(j))
			if !ok {
				t.Fatalf("item %d isn't in the frame", j)
			}
			xs, wide = append(xs, r.Min.X), max(wide, r.Dx())
		}
		return xs, wide
	}
	if xs, wide := at(Grid{MinWidth: 8, Gap: 2}, 40); xs[0] != 0 || xs[1] < 10 || xs[2] < 20 || wide < 8 {
		t.Errorf("sharing the width, they start at %v, and are up to %d wide", xs, wide)
	}
	if xs, wide := at(Grid{MinWidth: 8, MaxWidth: 8, Gap: 2}, 48); !slices.Equal(xs, []int{0, 10, 20}) || wide != 8 {
		t.Errorf("at a fixed width, they start at %v, and are up to %d wide", xs, wide)
	}
	if xs, wide := at(Grid{MinWidth: 8, MaxWidth: 9}, 15); !slices.Equal(xs, []int{0, 0, 0}) || wide != 9 {
		t.Errorf("one to a line, they start at %v, and are up to %d wide", xs, wide)
	}
	if xs, wide := at(Grid{MinWidth: 20}, 12); !slices.Equal(xs, []int{0, 0, 0}) || wide != 12 {
		t.Errorf("with too little room, they start at %v, and are up to %d wide", xs, wide)
	}
}

func TestGridMouse(t *testing.T) {
	t.Parallel()
	h := drive(t, New(numbers(40)).Grid(Grid{MinWidth: 12}).Selection(SelectMultiple), 40, 6)
	h.Wait("on n0 | -")
	h.Locate(reel.Contains("n4")).LeftClick()
	h.Wait("on n4 |").Wait("[x] n4")

	// The wheel goes a line at a time, in the same column.
	h.Locate(reel.Contains("n4")).Wheel(vt.MouseWheelDown)
	h.Wait("on n7 |")

	// A drag marks what's between its ends, in reading order.
	h.Locate(reel.Contains("n8")).LeftDrag(h.Locate(reel.Contains("n10")))
	h.Wait("on n10 |").Wait("[x] n8").Wait("[x] n9").Wait("[x] n10").WaitNot("[x] n7")
}

func TestGridSticky(t *testing.T) {
	t.Parallel()
	var src Items
	for g := range 3 {
		src = append(src, Item{Key: "g" + strconv.Itoa(g), Text: "Group " + strconv.Itoa(g), Inert: true})
		for i := range 12 {
			src = append(src, Item{Text: "n" + strconv.Itoa(g*12+i)})
		}
	}
	s := newGrid(t, New(src).Grid(Grid{MinWidth: 8}).Sticky(true), 25, 4)
	s.keys("down down down")
	if got := s.draw(); !strings.HasPrefix(got, "  Group 0") || !strings.Contains(got, "▎ n9") {
		t.Fatalf("scrolled in the first group, it shows\n%s", got)
	}
	s.keys("down down down")
	if got := s.draw(); !strings.HasPrefix(got, "  Group 1") || !strings.Contains(got, "▎ n18") {
		t.Fatalf("scrolled in the second group, it shows\n%s", got)
	}
}

// A tree has one item on each line, and its own use for left and right.
func TestGridTree(t *testing.T) {
	t.Parallel()
	m := New(Items{{Text: "a", Children: Strings("b", "c")}, {Text: "d"}}).Grid(Grid{MinWidth: 8})
	s := newGrid(t, m, 40, 5)
	s.keys("right right")
	s.on("b", "right into the branch")
	s.keys("down down")
	s.on("d", "down")
}

func TestGridNoConflicts(t *testing.T) {
	t.Parallel()
	// A Map leaves out the bindings that share a key by default, which are those
	// that this looks for.
	n := 0
	for _, scope := range key.Scopes() {
		if !slices.ContainsFunc(scope, func(b key.Binding) bool { return strings.HasPrefix(b.ID, "collection.") }) {
			continue
		}
		n++
		for _, c := range key.Conflicts(scope...) {
			t.Errorf("%q is bound twice: %v", c.Key, c.Bindings)
		}
	}
	if n == 0 {
		t.Error("no scope has the keys of a collection")
	}
}

func TestGridGlideIsAtOnce(t *testing.T) {
	t.Parallel()
	// With one item to a line, nothing but the grid keeps the highlight from
	// gliding.
	m := New(numbers(9)).Grid(Grid{MinWidth: 20}).Styles(glideStyles())
	newGrid(t, m, 25, 12).keys("down")
	if m.glide.to != 0 {
		t.Error("the highlight glides over the items between two lines")
	}
}

// The program can move by lines without a message having come first, and right
// after the width changes.
func TestGridStepLinesFromTheProgram(t *testing.T) {
	t.Parallel()
	s := newGrid(t, New(numbers(30)).Grid(Grid{MinWidth: 8}), 25, 5)
	s.m.StepLines(1)
	s.on("n3", "one line down")
	s.draw()
	s.w = 41
	s.draw()
	s.m.StepLines(1)
	s.on("n8", "one line down, five to a line")
}

// The column to keep to is forgotten once the cursor goes elsewhere.
func TestGridForgetsColumn(t *testing.T) {
	t.Parallel()
	s := newGrid(t, New(numbers(10)).Grid(Grid{MinWidth: 8}), 25, 5)
	s.keys("right right down down down home end up")
	s.on("n6", "up from where end went")
}

// The same items stay at the top as the grid changes, or goes away.
func TestGridChanges(t *testing.T) {
	t.Parallel()
	for _, free := range []bool{true, false} {
		m := New(numbers(200)).Grid(Grid{MinWidth: 8}).Free(free)
		s := newGrid(t, m, 41, 4)
		m.ScrollTo(20, s.ui.Frame())
		if got := s.draw(); !strings.Contains(strings.SplitN(got, "\n", 2)[0], "n100") {
			t.Fatalf("free %v: scrolled to\n%s", free, got)
		}
		for _, g := range []Grid{{MinWidth: 18}, {}, {MinWidth: 8}} {
			m.Grid(g)
			for range 2 {
				if got := s.draw(); !strings.Contains(strings.SplitN(got, "\n", 2)[0], "n100") {
					t.Fatalf("free %v: with %+v, it shows\n%s", free, g, got)
				}
			}
		}
	}
}

// TestGridScrollsFromWhatShows checks that the wheel goes on from the lines in
// sight. A change of the grid keeps the line at the top, but the cursor can
// scroll the rows on from there.
func TestGridScrollsFromWhatShows(t *testing.T) {
	t.Parallel()
	m := New(numbers(200)).Grid(Grid{MinWidth: 8}).Free(true)
	m.MoveTo(100, 1)
	s := newGrid(t, m, 41, 4)
	s.draw()
	first := s.view().First
	if first == 0 {
		t.Fatal("the cursor isn't in sight")
	}
	m.ScrollTo(first+1, s.ui.Frame())
	s.draw()
	if s.view().First != first+1 {
		t.Errorf("scrolled from line %d to %d", first, s.view().First)
	}
	m.MoveTo(0, 1)
	m.Grid(Grid{MinWidth: 18})
	m.MoveTo(100, 1)
	m.Grid(Grid{MinWidth: 8})
	s.draw()
	first = s.view().First
	m.sync(s.ui.Frame())
	m.wheel(1, 1)
	s.draw()
	if s.view().First != first+1 {
		t.Errorf("after a change, the wheel scrolled from line %d to %d", first, s.view().First)
	}

	// Two changes before the rows are drawn still keep the line at the top.
	m.ScrollTo(20, s.ui.Frame())
	s.draw()
	m.Reveal()
	m.MoveTo(100, 1)
	s.draw()
	top := m.firstOf(s.view().First, 5)
	m.Grid(Grid{MinWidth: 18}).Grid(Grid{})
	s.draw()
	if s.view().First != top {
		t.Errorf("after two changes, row %d is at the top, want %d", s.view().First, top)
	}
}

// TestGridRunsOfTwoWidths checks that a collection laid out in two widths by
// turns, as by a parent that measures it, doesn't work out its lines each time.
func TestGridRunsOfTwoWidths(t *testing.T) {
	items := append(Items{{Text: "One", Inert: true}}, numbers(50)...)
	items = append(items, Item{Text: "Two", Inert: true}, Item{Text: "last"})
	m := New(items).Grid(Grid{MinWidth: 8})
	want := [2]int{m.lineCount(3), m.lineCount(4)}
	if want != [2]int{20, 16} {
		t.Fatalf("there are %v lines", want)
	}
	first, second := &m.runsOf(3)[0], &m.runsOf(4)[0]
	for range 3 {
		if &m.runsOf(3)[0] != first || &m.runsOf(4)[0] != second {
			t.Fatal("the lines were worked out again")
		}
	}
	m.SetSource(numbers(12))
	if got := [2]int{m.lineCount(3), m.lineCount(4)}; got != [2]int{4, 3} {
		t.Errorf("with other items, there are %v lines", got)
	}
}

// inLines draws the items of a line as text, with [] around the one under the cursor
// and <> around the one under the pointer.
func inLines(rows []Row, width int) bloom.Child {
	var b strings.Builder
	for i := range rows {
		r := &rows[i]
		s := r.Item.Text
		switch {
		case r.Cursor:
			s = "[" + s + "]"
		case r.Hovered:
			s = "<" + s + ">"
		}
		if r.Selected {
			s += "*"
		}
		if i > 0 {
			b.WriteString("|")
		}
		b.WriteString(s + strings.Repeat(" ", width-len(s)))
	}
	return bloom.Text(b.String()).NoWrap()
}

func TestGridRenderLine(t *testing.T) {
	t.Parallel()
	src := append(Items{{Key: "h", Text: "Head", Inert: true}}, numbers(60)...)
	s := newGrid(t, New(src).Grid(Grid{MinWidth: 6, MaxWidth: 8, Gap: 1}).RenderLine(inLines).Free(true), 36, 6)
	// Five columns of six cells fit, and share the width.
	want := "  Head\n[n0]  |n1    |n2    |n3    |n4\nn5    |n6    |n7    |n8    |n9"
	if got := s.draw(); !strings.HasPrefix(got, want) {
		t.Fatalf("it shows\n%s", got)
	}
	over := func(want string) {
		t.Helper()
		r, ok := s.m.Hovered()
		if ok != (want != "") || r.Key != want {
			t.Fatalf("the pointer is over %q, want %q\n%s", r.Key, want, s.draw())
		}
	}
	s.send(tea.MouseMotionMsg{X: 7, Y: 2})
	over("n6")
	s.send(tea.MouseMotionMsg{X: 6, Y: 2}) // the gap
	over("")
	s.send(tea.MouseMotionMsg{X: 14, Y: 2})
	over("n7")
	if got := s.draw(); !strings.Contains(got, "<n7>") {
		t.Fatalf("it shows\n%s", got)
	}
	// The wheel brings another item under the pointer.
	s.send(tea.MouseWheelMsg{X: 14, Y: 2, Button: tea.MouseWheelDown}, tea.MouseMotionMsg{X: 14, Y: 2})
	over("n12")
	s.send(tea.MouseMotionMsg{X: 14, Y: 40})
	over("")

	s.ui.ClickAt(21, 1)
	s.draw()
	if r, _ := s.m.Cursor(); r.Key != "n8" {
		t.Fatalf("a click went to %q\n%s", r.Key, s.draw())
	}
	if r, ok := s.m.CursorRect(s.ui.Frame()); !ok || r.Min.X != 21 || r.Min.Y != 1 || r.Dx() != 6 || r.Dy() != 1 {
		t.Fatalf("the cursor is at %v\n%s", r, s.draw())
	}
}

// The frame that scrolls already shows the hover on the item that comes under the
// pointer, also from a heading, and not on the one that was there.
func TestGridRenderLineScroll(t *testing.T) {
	t.Parallel()
	src := append(numbers(10), Item{Key: "h", Text: "Head", Inert: true})
	for i := range 60 {
		k := "m" + strconv.Itoa(i)
		src = append(src, Item{Key: k, Text: k})
	}
	s := newGrid(t, New(src).Grid(Grid{MinWidth: 6, MaxWidth: 8, Gap: 1}).RenderLine(inLines).Free(true).WheelStep(1), 36, 5)
	s.send(tea.MouseMotionMsg{X: 8, Y: 1})
	for i, want := range []string{"n6", "", "m1", "m6", "m11", "m16"} {
		if i > 0 {
			// Straight to the root, so that nothing that a frame asks for runs before
			// it's looked at.
			s.ui.Update(tea.MouseWheelMsg{X: 8, Y: 1, Button: tea.MouseWheelDown})
			if r, _ := s.m.Hovered(); r.Key != want {
				t.Errorf("after %d steps, before the frame, the pointer is over %q, want %q", i, r.Key, want)
			}
		}
		got := s.draw()
		if r, _ := s.m.Hovered(); r.Key != want || strings.Contains(got, "<") != (want != "") || !strings.Contains(got, want) {
			t.Fatalf("after %d steps the pointer is over %q, want %q\n%s", i, r.Key, want, got)
		}
		if again := s.draw(); again != got {
			t.Fatalf("after %d steps the next frame differs:\n%s\n\n%s", i, got, again)
		}
	}
	// The cursor takes the lines along, and so do fewer of them.
	for i, change := range []func(){
		func() { s.m.SetCursor("m55") },
		func() { s.m.SetCursor("n2") },
		func() { s.m.SetCursor("m59") },
		func() { s.m.SetSource(numbers(40)) },
		func() { s.m.SetSource(numbers(12)) },
	} {
		change()
		got := s.draw()
		if again := s.draw(); again != got || !strings.Contains(got, "<") {
			t.Fatalf("after change %d the next frame differs:\n%s\n\n%s", i, got, again)
		}
	}
	// It leaves.
	s.send(tea.MouseMotionMsg{X: 8, Y: 30})
	if r, ok := s.m.Hovered(); ok || strings.Contains(s.draw(), "<") {
		t.Errorf("the pointer left, but it's over %q", r.Key)
	}
}

// Without the grid, the rows are drawn one by one, and their own hover counts.
func TestGridRenderLineOff(t *testing.T) {
	t.Parallel()
	s := newGrid(t, New(numbers(20)).Grid(Grid{MinWidth: 6, Gap: 1}).RenderLine(inLines).Free(true), 36, 8)
	s.send(tea.MouseMotionMsg{X: 1, Y: 0})
	s.m.Grid(Grid{})
	s.draw()
	s.send(tea.MouseMotionMsg{X: 1, Y: 3})
	if r, _ := s.m.Hovered(); r.Key != "n3" {
		t.Errorf("the pointer is over %q, want n3\n%s", r.Key, s.draw())
	}
}

// RevealFrom puts a row at the top, as far as the cursor stays in sight.
func TestGridRevealFrom(t *testing.T) {
	t.Parallel()
	src := append(numbers(30), Item{Key: "h", Text: "Head", Inert: true})
	for i := range 60 {
		k := "m" + strconv.Itoa(i)
		src = append(src, Item{Key: k, Text: k})
	}
	s := newGrid(t, New(src).Grid(Grid{MinWidth: 6, MaxWidth: 8, Gap: 1}).Free(true), 36, 5) // five columns
	for _, tt := range []struct {
		cursor string
		first  int // the line that's at the top
	}{
		{"m7", 6}, {"m15", 6}, {"m20", 7}, {"n3", 0}, {"m59", 14},
	} {
		s.m.SetCursor(tt.cursor)
		s.m.RevealFrom(30)
		s.draw()
		f := s.ui.Frame()
		if v, _ := s.m.Scrolled(f); v.First != tt.first {
			t.Errorf("with the cursor on %s, line %d is at the top, want %d\n%s", tt.cursor, v.First, tt.first, s.draw())
		}
		if _, ok := s.m.CursorRect(f); !ok {
			t.Errorf("%s isn't in sight\n%s", tt.cursor, s.draw())
		}
	}
	if n := s.m.LineOf(30, s.ui.Frame()); n != 6 {
		t.Errorf("the heading is on line %d, want 6", n)
	}
}

// Without a limit to the width, such as while it's measured, an item is as wide as the
// least it can be, and not as wide as there's room for.
func TestGridRenderLineUnlimited(t *testing.T) {
	t.Parallel()
	widths := map[int]bool{}
	m := New(numbers(9)).Grid(Grid{MinWidth: 6, Gap: 1}).RenderLine(func(rows []Row, width int) bloom.Child {
		widths[width] = true
		return inLines(rows, width)
	})
	bloom.Render(0, 4, m)
	if len(widths) != 1 || !widths[6] {
		t.Errorf("the items were %v cells wide, want 6", widths)
	}
}

func TestGridRenderLineMouse(t *testing.T) {
	t.Parallel()
	g := Grid{MinWidth: 6, Gap: 1}
	h := drive(t, New(numbers(40)).Grid(g).RenderLine(inLines).Selection(SelectMultiple), 36, 6)
	h.Locate(reel.Contains("n7")).LeftClick()
	h.Wait("on n7 |").Wait("[n7]*")
	h.Locate(reel.Contains("n8")).LeftDrag(h.Locate(reel.Contains("n16")))
	h.Wait("on n16 |").Wait("n8*").Wait("n9*").Wait("n15*").Wait("[n16]*").WaitNot("n6*").WaitNot("n17*")

	// The clock stands still, so the clicks are a double click on a slow machine too.
	still := bloom.WithClock(func() time.Time { return time.Unix(0, 0) })
	h = driveIn(t, bloom.New(still), New(numbers(40)).Grid(g).RenderLine(inLines).ActivateOnDoubleClick(true), 36, 6)
	h.Locate(reel.Contains("n7")).LeftClick()
	h.Wait("on n7 | -")
	h.Locate(reel.Contains("n7")).LeftClick()
	h.Wait("on n7 | activated n7")
}
