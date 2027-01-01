// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sheet

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// rig is a page with sheets over it, on a 60×16 screen. Each sheet has two nodes that take
// the focus. Nothing moves on it, so a frame shows a change at once. A Root routes its keys
// and the mouse.
type rig struct {
	t      *testing.T
	ui     *bloom.Root
	focus  bloom.Focus
	sheets []*Sheet // the outermost is last
	body   func(s *Sheet) bloom.Child
	w, h   int

	keys, clicks int      // what the page got
	sent         []string // the messages of the sheets
}

func newRig(t *testing.T, sheets ...*Sheet) *rig {
	t.Helper()
	r := &rig{t: t, sheets: sheets, w: 60, h: 16}
	r.ui = bloom.New(
		bloom.WithFocus(&r.focus),
		bloom.WithTheme(style.New(style.Default().Palette(), style.WithMotion(anim.Off))),
	)
	r.body = func(s *Sheet) bloom.Child {
		return bloom.Column(
			bloom.Fixed(1, bloom.Text("one").ID(s.ID().Sub("one")).Focusable()),
			bloom.Fixed(1, bloom.Text("two").ID(s.ID().Sub("two")).Focusable()),
		)
	}
	for _, s := range sheets {
		s.Focus(&r.focus)
	}
	r.focus.Set("page")
	r.draw()
	return r
}

func (r *rig) draw() string {
	page := bloom.Child(bloom.Column(bloom.Fill(bloom.Text("page").ID("page").Focusable())).
		On(on.Click(func() tea.Cmd { r.clicks++; return nil })).
		Keys(key.Do(key.New("test.any", "any", "x"), func() tea.Cmd { r.keys++; return nil })))
	for _, s := range r.sheets {
		page = s.Attach(page, r.body(s))
	}
	lines := strings.Split(ansi.Strip(r.ui.Render(r.w, r.h, page)), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// run runs cmd, gives the sheets what it sends, and draws the next frame.
func (r *rig) run(cmd tea.Cmd) {
	r.draw()
	r.collect(cmd)
	r.draw()
}

func (r *rig) collect(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil, redraw.Msg:
	case tea.BatchMsg:
		for _, c := range msg {
			r.collect(c)
		}
	case drawnMsg:
		r.update(msg)
	case ResizeMsg:
		r.sent = append(r.sent, fmt.Sprintf("size %d %t", msg.Size, msg.Done))
	case overlay.ClosedMsg:
		r.sent = append(r.sent, fmt.Sprintf("%s: %s", msg.ID, msg.Reason))
	}
}

func (r *rig) update(msg tea.Msg) {
	for _, s := range r.sheets {
		cmd, _ := s.Update(msg, r.ui.Frame())
		r.collect(cmd)
	}
}

func (r *rig) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		cmd := r.ui.Update(msg)
		r.update(msg)
		r.run(cmd)
	}
}

func (r *rig) wantSent(want ...string) {
	r.t.Helper()
	if !slices.Equal(r.sent, want) {
		r.t.Errorf("sent %q, want %q", r.sent, want)
	}
	r.sent = nil
}

func (r *rig) wantFocus(id bloom.ID) {
	r.t.Helper()
	if got := r.focus.Current(); got != id {
		r.t.Errorf("the focus is on %q, want %q", got, id)
	}
}

// wantSize checks how many cells of s are on screen.
func (r *rig) wantSize(s *Sheet, want int) {
	r.t.Helper()
	if n, _, _ := s.shown(); n != want {
		r.t.Errorf("it's %d cells, want %d:\n%s", n, want, r.draw())
	}
}

func down(x, y int) tea.Msg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }
func move(x, y int) tea.Msg { return tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft} }
func up(x, y int) tea.Msg   { return tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft} }

func press(code rune, mod tea.KeyMod) tea.Msg { return tea.KeyPressMsg{Code: code, Mod: mod} }

var (
	esc = press(tea.KeyEscape, 0)
	tab = press(tea.KeyTab, 0)
	x   = tea.KeyPressMsg{Code: 'x', Text: "x"}
)

func TestModal(t *testing.T) {
	t.Parallel()

	s := New("Details").SetID("s")
	r := newRig(t, s)
	r.run(s.Open())
	r.wantFocus("s/one")
	r.send(tab)
	r.wantFocus("s/two")
	r.send(tab)
	r.wantFocus("s/one")
	r.send(x)
	r.send(down(30, 5), up(30, 5)) // in the sheet, beside its content
	if r.keys != 0 || r.clicks != 0 || !s.IsOpen() {
		t.Errorf("the page got %d keys and %d clicks; open %t", r.keys, r.clicks, s.IsOpen())
	}
	r.send(esc)
	r.wantFocus("page")
	r.wantSent("s: escape")

	r.run(s.Open())
	r.send(down(2, 5), up(2, 5))
	r.wantSent("s: click outside")
	if r.clicks != 0 || s.IsOpen() {
		t.Errorf("the page got %d clicks; open %t", r.clicks, s.IsOpen())
	}

	r.run(s.Toggle())
	r.send(down(56, 1), up(56, 1)) // the ×
	r.wantSent("s: close button")
	r.run(s.Toggle())
	r.run(s.Toggle())
	r.wantSent("s: closed")
	r.wantFocus("page")
	r.run(s.Close())
	r.wantSent()
}

// The program can put the focus on something else than the first node.
func TestOpenFocus(t *testing.T) {
	t.Parallel()

	s := New("Details").SetID("s")
	r := newRig(t, s)
	cmd := s.Open()
	r.focus.Set("s/two")
	r.run(cmd)
	r.wantFocus("s/two")

	r.run(s.Close())
	r.body = func(*Sheet) bloom.Child { return bloom.Text("nothing to focus") }
	r.run(s.Open())
	r.wantFocus("")
	r.send(esc)
	r.wantFocus("page")
}

func TestLive(t *testing.T) {
	t.Parallel()

	s := New("Logs").SetID("s").Side(bloom.Bottom).Modal(false).Start(6)
	r := newRig(t, s)
	r.run(s.Open())
	r.wantFocus("page")
	r.send(x, down(2, 2), up(2, 2))
	if r.keys != 1 || r.clicks != 1 || !s.IsOpen() {
		t.Errorf("the page got %d keys and %d clicks; open %t", r.keys, r.clicks, s.IsOpen())
	}
	r.send(down(50, 14), up(50, 14)) // what's under the sheet doesn't get its clicks
	if r.clicks != 1 {
		t.Error("the page got a click on the sheet")
	}
	r.send(tab)
	r.wantFocus("s/one")
	r.send(esc)
	r.wantFocus("page")
	r.wantSent("s: escape")

	r.run(s.Open())
	r.send(esc) // with the focus on the page
	r.wantSent("s: escape")
}

func TestOnDismiss(t *testing.T) {
	t.Parallel()

	var asked []overlay.Reason
	s := New("Form").SetID("s").Limits(20, 0).OnDismiss(func(why overlay.Reason) bool {
		asked = append(asked, why)
		return false
	})
	r := newRig(t, s)
	r.run(s.Open())
	r.send(esc, down(2, 5), up(2, 5), down(56, 1), up(56, 1), down(16, 9), move(55, 9), up(55, 9))
	want := []overlay.Reason{overlay.Escape, overlay.ClickOutside, overlay.CloseButton, overlay.DraggedShut}
	if !slices.Equal(asked, want) || !s.IsOpen() {
		t.Errorf("asked %v, want %v; open %t", asked, want, s.IsOpen())
	}
	r.wantSize(s, 44)
	r.sent = nil
	r.run(s.Close())
	r.wantSent("s: closed")
}

// A drag of the edge resizes a sheet at each edge, within its limits.
func TestDrag(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		side     bloom.Direction
		from, to [2]int // where the edge is, and where it's dragged
		size     int
		far      [2]int // as large as it gets
		most     int
		off      [2]int // off the screen
	}{
		{bloom.Right, [2]int{40, 8}, [2]int{30, 8}, 30, [2]int{0, 8}, 50, [2]int{58, 8}},
		{bloom.Left, [2]int{19, 8}, [2]int{29, 8}, 30, [2]int{59, 8}, 50, [2]int{1, 8}},
		{bloom.Bottom, [2]int{30, 8}, [2]int{30, 6}, 10, [2]int{30, 0}, 14, [2]int{30, 15}},
		{bloom.Top, [2]int{30, 7}, [2]int{30, 9}, 10, [2]int{30, 15}, 14, [2]int{30, 0}},
	} {
		t.Run(tt.side.String(), func(t *testing.T) {
			t.Parallel()
			s := New("Details").SetID("s").Side(tt.side).Start(20).Limits(10, 50)
			if s.stacked() {
				s.Start(8).Limits(4, 50)
			}
			was := s.start
			r := newRig(t, s)
			r.run(s.Open())
			r.wantSize(s, was)
			r.send(down(tt.from[0], tt.from[1]), move(tt.to[0], tt.to[1]))
			r.wantSize(s, tt.size)
			r.wantSent(fmt.Sprintf("size %d false", tt.size))
			r.send(up(tt.to[0], tt.to[1]))
			r.wantSent(fmt.Sprintf("size %d true", tt.size))

			r.send(down(tt.to[0], tt.to[1]), move(tt.far[0], tt.far[1]), up(tt.far[0], tt.far[1]))
			r.wantSize(s, tt.most)
			r.run(s.Reset())
			r.wantSize(s, was)
			r.sent = nil

			// It goes off the screen with the pointer, and has its size back later.
			r.send(down(tt.from[0], tt.from[1]), move(tt.off[0], tt.off[1]))
			if n, _, _ := s.shown(); n > 2 || !s.IsOpen() {
				t.Errorf("%d cells show, and it's open: %t", n, s.IsOpen())
			}
			r.send(up(tt.off[0], tt.off[1]))
			r.wantSent(fmt.Sprintf("size %d false", s.least), "size 0 true", "s: dragged shut")
			r.run(s.Open())
			r.wantSize(s, was)
		})
	}
}

// A sheet that's pulled only a little past its smallest size comes back to it.
func TestDragBack(t *testing.T) {
	t.Parallel()

	s := New("Details").SetID("s").Start(20).Limits(16, 0)
	r := newRig(t, s)
	r.run(s.Open())
	r.send(down(40, 8), move(50, 8))
	r.wantSize(s, 10)
	if got := r.draw(); !strings.Contains(got, "┃  Details") {
		t.Errorf("it doesn't go off the screen whole:\n%s", got)
	}
	r.send(up(50, 8))
	r.wantSize(s, 16)
	if s.Size() != 16 {
		t.Errorf("the size is %d", s.Size())
	}
	r.send(down(44, 8), up(44, 8), down(44, 8), up(44, 8)) // a double click
	r.wantSize(s, 20)
}

// Esc during a drag gives the sheet its size back, and doesn't close it.
func TestDragCanceled(t *testing.T) {
	t.Parallel()

	s := New("Details").SetID("s").Start(20).Limits(16, 0)
	r := newRig(t, s)
	r.run(s.Open())
	for _, to := range []int{30, 58} { // larger, and off the screen
		r.sent = nil
		r.send(down(40, 8), move(to, 8), press(tea.KeyEscape, 0), up(to, 8))
		r.wantSize(s, 20)
		if !s.IsOpen() || s.Size() != 0 {
			t.Errorf("dragged to %d: open: %t, with size %d", to, s.IsOpen(), s.Size())
		}
		if len(r.sent) != 2 || r.sent[1] != "size 0 true" {
			t.Errorf("dragged to %d: sent %q", to, r.sent)
		}
	}
	r.send(press(tea.KeyEscape, 0))
	if s.IsOpen() {
		t.Error("esc after the drag didn't close it")
	}
}

func TestResizeKeys(t *testing.T) {
	t.Parallel()

	left, right := press(tea.KeyLeft, tea.ModCtrl), press(tea.KeyRight, tea.ModCtrl)
	upKey, downKey := press(tea.KeyUp, tea.ModCtrl), press(tea.KeyDown, tea.ModCtrl)
	reset := press('0', tea.ModAlt)
	for _, tt := range []struct {
		name  string
		side  bloom.Direction
		fixed bool
		keys  []tea.Msg
		want  int
	}{
		{"wider", bloom.Right, false, []tea.Msg{left}, 25},
		{"narrower", bloom.Right, false, []tea.Msg{right}, 15},
		{"no narrower", bloom.Right, false, []tea.Msg{right, right, right}, 10},
		{"wider on the left", bloom.Left, false, []tea.Msg{right}, 25},
		{"up does nothing", bloom.Left, false, []tea.Msg{upKey}, 20},
		{"back", bloom.Left, false, []tea.Msg{right, right, reset}, 20},
		{"lower", bloom.Bottom, false, []tea.Msg{downKey, downKey}, 12},
		{"right does nothing", bloom.Bottom, false, []tea.Msg{right}, 14},
		{"taller at the top", bloom.Top, false, []tea.Msg{upKey, upKey, downKey}, 13},
		{"fixed", bloom.Right, true, []tea.Msg{left}, 20},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := New("Details").Side(tt.side).Start(20).Limits(10, 0).Resizable(!tt.fixed)
			r := newRig(t, s)
			r.run(s.Open())
			r.send(tt.keys...)
			r.wantSize(s, tt.want)
		})
	}
}

// A sheet takes no more than the screen leaves it, and no more than its content needs if it
// starts that way.
func TestSize(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		s    *Sheet
		w, h int
		want int
	}{
		{"default", New("Details"), 60, 16, 44},
		{"some of the page", New("Details"), 40, 16, 36},
		{"none of the page", New("Details").Limits(30, 0), 32, 16, 30},
		{"all of the screen", New("Details"), 10, 16, 10},
		{"its content", New("").Side(bloom.Bottom), 60, 16, 3},
		{"its content across", New("").Start(0).Limits(1, 0), 60, 16, 11}, // the button and its key
		{"set", New("Details").SetSize(30), 60, 16, 30},
		{"set to too much", New("Details").SetSize(99), 60, 16, 56},
		{"most", New("Details").Limits(1, 30), 60, 16, 30},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, tt.s)
			r.w, r.h = tt.w, tt.h
			r.run(tt.s.Open())
			r.wantSize(tt.s, tt.want)
		})
	}
}

func TestStack(t *testing.T) {
	t.Parallel()

	a := New("release").SetID("a").Start(40)
	b := New("commit").SetID("b").Over(a)
	c := New("file").SetID("c").Over(b)
	r := newRig(t, a, b, c)
	r.run(a.Open())
	r.run(b.Open())
	r.run(c.Open())
	r.wantFocus("c/one")
	r.wantSize(a, 40)
	r.wantSize(b, 36)
	r.wantSize(c, 32)
	if got := r.draw(); !strings.Contains(got, "› file") {
		t.Errorf("the title doesn't lead from those below:\n%s", got)
	}

	// Esc and a click outside close only the top one.
	r.send(esc)
	r.wantSent("c: escape")
	r.wantFocus("b/one")
	r.run(c.Open())
	r.send(down(21, 8), up(21, 8)) // on the one at the bottom
	r.wantSent("c: click outside")

	// A click on a title below goes back to it.
	r.run(c.Open())
	r.draw()
	at, ok := r.ui.Frame().Rect("c/under/1")
	if !ok {
		t.Fatalf("no title of the lowest:\n%s", r.draw())
	}
	r.send(down(at.Min.X, at.Min.Y), up(at.Min.X, at.Min.Y))
	r.wantSent("c: close button", "b: close button")
	r.wantFocus("a/one")

	// Closing the lowest closes them all.
	r.run(b.Open())
	r.run(c.Open())
	r.run(a.Close())
	r.wantSent("c: closed", "b: closed", "a: closed")
	r.wantFocus("page")

	// One that stays keeps those below it.
	r.run(a.Open())
	r.run(b.Open())
	r.run(c.Open())
	b.OnDismiss(func(overlay.Reason) bool { return false })
	r.send(down(at.Min.X, at.Min.Y), up(at.Min.X, at.Min.Y))
	r.wantSent("c: close button")
	if !a.IsOpen() || !b.IsOpen() {
		t.Error("it closed")
	}

	b.Over(nil)
	r.run(a.Close())
	if !b.IsOpen() {
		t.Error("it closed with the one that it's no longer over")
	}
}

func TestScroll(t *testing.T) {
	t.Parallel()

	s := New("Notes").SetID("s").Scroll(true)
	r := newRig(t, s)
	lines := make([]bloom.Child, 30)
	for i := range lines {
		lines[i] = bloom.Fixed(1, bloom.Text(fmt.Sprintf("line %d.", i)).ID(bloom.ID("line").Sub(i)))
	}
	lines[29] = bloom.Fixed(1, bloom.Text("the last").ID("last").Focusable())
	r.body = func(*Sheet) bloom.Child { return bloom.Column(lines...) }
	cmd := s.Open()
	r.focus.Set("nothing")
	r.run(cmd)
	shows := func(want string, not ...string) {
		t.Helper()
		got := r.draw()
		if !strings.Contains(got, want) || len(not) > 0 && strings.Contains(got, not[0]) {
			t.Errorf("want %q and not %q:\n%s", want, not, got)
		}
	}
	shows("line 0.", "line 12.")
	r.send(press(tea.KeyDown, 0))
	shows("line 1.", "line 0.")
	r.send(tea.MouseWheelMsg{X: 40, Y: 8, Button: tea.MouseWheelDown})
	shows("line 4.", "line 3.")
	r.send(press(tea.KeyPgDown, 0), press(tea.KeyPgUp, 0))
	shows("line 4.", "line 3.")
	r.send(tab) // the node with the focus comes into sight
	shows("the last", "line 4.")
}

// The edge glides for a key, and the sheet slides in and out.
func TestMotion(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	s := New("Details").Start(20).Limits(10, 0)
	s.now = func() time.Time { return now }
	r := newRig(t, s)
	r.ui.SetTheme(style.New(style.Default().Palette()))
	r.run(s.Open())
	s.Resize(40) // the frames would be waited for
	r.draw()
	r.wantSize(s, 20)
	now = now.Add(60 * time.Millisecond)
	r.draw()
	r.wantSize(s, 30)
	now = now.Add(time.Second)
	r.draw()
	r.wantSize(s, 40)
	s.SetSize(25)
	if s.Size() != 25 {
		t.Errorf("the size is %d", s.Size())
	}
	r.draw()
	r.wantSize(s, 25)
}

// A program can route the keys itself.
func TestHandleKey(t *testing.T) {
	t.Parallel()

	s := New("Details").SetID("s")
	r := newRig(t, s)
	k := tea.KeyPressMsg{Code: tea.KeyEscape}
	if _, used := s.HandleKey(k, r.ui.Frame()); used {
		t.Error("it used a key while closed")
	}
	r.run(s.Open())
	s.HandleKey(tea.KeyPressMsg{Code: tea.KeyTab}, r.ui.Frame())
	r.wantFocus("s/two")
	if _, used := s.HandleKey(x, r.ui.Frame()); used {
		t.Error("it used a key that it has no binding for")
	}
	if _, used := s.HandleKey(k, r.ui.Frame()); !used || s.IsOpen() {
		t.Error("esc didn't close it")
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()

	if got := fmt.Sprintf("%v %v", Looks(), Look(9)); got != "[panel boxed spacious floating accent] look(9)" {
		t.Errorf("got %s", got)
	}
}

// A live sheet can be used over a modal one.
func TestLiveOverModal(t *testing.T) {
	t.Parallel()

	a := New("release").SetID("a").Start(40)
	b := New("logs").SetID("b").Side(bloom.Bottom).Modal(false).Start(6).Over(a)
	r := newRig(t, a, b)
	r.run(a.Open())
	r.run(b.Open())
	r.wantFocus("b/one")
	r.send(down(30, 14), up(30, 14))
	r.wantSent()
	r.send(esc)
	r.wantSent("b: escape")
	r.wantFocus("a/one")
}

// The lowest closes those over one between them that isn't open.
func TestStackGap(t *testing.T) {
	t.Parallel()

	a, b := New("release").SetID("a"), New("commit").SetID("b")
	b.Over(a)
	c := New("file").SetID("c").Over(b)
	r := newRig(t, a, b, c)
	r.run(a.Open())
	r.run(c.Open())
	r.run(a.Close())
	r.wantSent("c: closed", "a: closed")
	r.wantFocus("page")

	c.Modal(false)
	r.run(a.Open())
	r.run(c.Open())
	r.wantFocus("c/one") // it's modal, as the lowest is
	r.send(esc)
	r.wantSent("c: escape")
}

// One that opens under another closes that.
func TestOpenUnder(t *testing.T) {
	t.Parallel()

	a := New("release").SetID("a")
	b := New("commit").SetID("b").Over(a).Modal(false)
	r := newRig(t, a, b)
	r.run(b.Open())
	r.run(a.Open())
	r.wantSent("b: closed")
	r.wantFocus("a/one")

	// Both at once, from the lowest.
	r.run(a.Close())
	r.sent = nil
	r.run(tea.Batch(a.Open(), b.Open()))
	r.wantFocus("b/one")
}

// The content gets the focus before a button in the header, which gets it if nothing else can.
func TestActionsFocus(t *testing.T) {
	t.Parallel()

	for _, scroll := range []bool{false, true} {
		s := New("Details").SetID("s").Scroll(scroll).Actions(bloom.Text("delete").ID("delete").Focusable())
		r := newRig(t, s)
		r.run(s.Open())
		r.wantFocus("s/one")
		r.run(s.Close())
		r.body = func(*Sheet) bloom.Child { return bloom.Text("nothing to focus") }
		r.run(s.Open())
		r.wantFocus("delete")
	}
}

// A sheet that's as tall as its content doesn't lay out what there's no room for.
func TestLongContent(t *testing.T) {
	t.Parallel()

	most := 0
	s := New("Logs").SetID("s").Side(bloom.Bottom)
	r := newRig(t, s)
	r.body = func(*Sheet) bloom.Child {
		return bloom.List(10_000, func(i int) bloom.Child { most = max(most, i); return bloom.Text("line") })
	}
	r.run(s.Open())
	if most > 100 {
		t.Errorf("it built %d rows", most)
	}
}
