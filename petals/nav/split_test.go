// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// fill is a pane of one letter, so that a test can count its cells.
type fill string

func (f fill) Layout(ctx bloom.Context) bloom.Child {
	row := strings.Repeat(string(f), ctx.Width())
	return bloom.Text(strings.TrimSuffix(strings.Repeat(row+"\n", ctx.Height()), "\n")).NoWrap()
}

// splitHarness draws a split of a and b with a root that has the model's focus, as a
// program does. The divider moves at once, unless the test sets another style.
type splitHarness struct {
	t     *testing.T
	r     *bloom.Root
	focus bloom.Focus
	s     *Split
	sent  []string
	w, h  int
	now   time.Time
	out   string
}

func newSplitHarness(t *testing.T, s *Split) *splitHarness {
	t.Helper()
	h := &splitHarness{t: t, s: s, w: 41, h: 5, now: time.Unix(0, 0)}
	h.r = bloom.New(bloom.WithFocus(&h.focus), bloom.WithClickDelay(false))
	s.now = func() time.Time { return h.now }
	st := SplitStylesFor(depths()["nocolor"], SplitLine, style.Primary)
	st.Glide = style.Transition{}
	s.FocusFrom(&h.focus).Styles(st).OnChange(func(m SplitMsg) tea.Cmd {
		h.sent = append(h.sent, fmt.Sprintf("%.3g %v %v", m.Ratio, m.Collapsed, m.Done))
		return nil
	})
	h.draw()
	return h
}

func newSplit() *Split { return NewSplit(fill("a"), fill("b")) }

func (h *splitHarness) draw() { h.out = screen(h.r.Render(h.w, h.h, h.s)) }

func (h *splitHarness) resize(w, hh int) { h.w, h.h = w, hh; h.draw() }

// send gives msgs to the root, and reports whether the last key press was used.
func (h *splitHarness) send(msgs ...tea.Msg) bool {
	used := false
	for _, msg := range msgs {
		if k, ok := msg.(tea.KeyPressMsg); ok {
			_, used = h.r.Key(k)
		} else {
			h.r.Update(msg)
		}
		h.draw()
	}
	return used
}

func press(x, y int) tea.Msg   { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }
func motion(x, y int) tea.Msg  { return tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft} }
func release(x, y int) tea.Msg { return tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft} }

// want checks how many cells each pane has, across or down.
func (h *splitHarness) want(a, b int) {
	h.t.Helper()
	line, _, _ := strings.Cut(h.out, "\n")
	if h.s.stacked {
		var column strings.Builder
		for l := range strings.SplitSeq(h.out, "\n") {
			column.WriteString(l[:1])
		}
		line = column.String()
	}
	if gotA, gotB := strings.Count(line, "a"), strings.Count(line, "b"); gotA != a || gotB != b {
		h.t.Fatalf("panes have %d and %d cells, want %d and %d:\n%s", gotA, gotB, a, b, h.out)
	}
}

func (h *splitHarness) wantSent(sent ...string) {
	h.t.Helper()
	if !slices.Equal(h.sent, sent) {
		h.t.Fatalf("sent %q, want %q", h.sent, sent)
	}
	h.sent = nil
}

func shifted(k tea.KeyPressMsg) tea.KeyPressMsg { k.Mod = tea.ModShift; return k }

var space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}

func TestSplitKeys(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Min(5, 10).Start(0.25))
	h.want(10, 30)
	if h.send(arrowRight) {
		t.Fatal("moved without focus")
	}
	h.s.Focus()
	h.draw()
	h.send(arrowRight, letter('l'), arrowLeft)
	h.want(11, 29)
	h.wantSent("0.275 none true", "0.3 none true", "0.275 none true")
	h.send(shifted(arrowRight))
	h.want(16, 24)
	h.send(end)
	h.want(30, 10)
	if h.send(arrowRight) || h.send(end) || h.send(arrowUp) || h.send(space) {
		t.Fatal("used a key that does nothing")
	}
	h.send(shifted(arrowLeft), home)
	h.want(5, 35)
	if h.send(arrowLeft) || h.send(home) {
		t.Fatal("used a key that does nothing")
	}
	h.send(enter)
	h.want(10, 30)
	if h.s.Ratio() != 0.25 {
		t.Fatalf("ratio = %v after a reset", h.s.Ratio())
	}
}

func TestSplitStacked(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Stacked(true).Min(2, 2))
	h.resize(10, 11)
	h.want(5, 5)
	h.s.Focus()
	h.draw()
	h.send(arrowDown, letter('j'))
	h.want(7, 3)
	h.send(arrowUp)
	h.want(6, 4)
	if h.send(arrowLeft) {
		t.Fatal("used an arrow of the other direction")
	}
	h.send(press(4, 6), motion(9, 3), release(9, 3))
	h.want(3, 7)
}

func TestSplitDrag(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Min(10, 5))
	h.want(20, 20)
	h.send(press(20, 1))
	h.send(motion(26, 4))
	h.want(26, 14)
	h.send(motion(26, 1)) // along the divider
	h.wantSent("0.65 none false")

	// It stops at the smallest sizes, and is under the pointer again once that's back.
	h.send(motion(2, 1))
	h.want(10, 30)
	h.send(motion(40, 1))
	h.want(35, 5)
	h.send(motion(24, 1))
	h.want(24, 16)
	h.send(release(23, 1))
	h.want(23, 17)
	h.wantSent("0.25 none false", "0.875 none false", "0.6 none false", "0.575 none true")

	// A click changes nothing, and nor does a drag that can't go anywhere.
	h.send(click(23, 1)...)
	h.wantSent()
	h.s.SetRatio(0)
	h.draw()
	h.send(press(10, 1), motion(4, 1), release(4, 1))
	h.wantSent()
	if h.s.Ratio() != 0 {
		t.Fatalf("ratio = %v, want the one that was set", h.s.Ratio())
	}
}

func TestSplitDragCanceled(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Min(10, 5).Collapsible(true, false))
	h.send(press(20, 1), motion(26, 1), esc)
	h.want(20, 20)
	h.wantSent("0.65 none false", "0.5 none true")
	h.send(motion(30, 1), release(30, 1))
	h.want(20, 20)
	h.wantSent()

	// Nothing was chosen, so Start still sets it.
	h.s.Start(0.25)
	h.draw()
	h.want(10, 30)
	h.s.Start(0.5)
	h.draw()

	// A pane that was collapsed comes back, and one that came back is collapsed again.
	h.send(press(20, 1), motion(2, 1))
	h.want(0, 40)
	h.send(esc)
	h.want(20, 20)
	h.s.SetCollapsed(SplitFirst)
	h.draw()
	h.send(press(0, 1), motion(25, 1), esc)
	h.want(0, 40)
	h.sent = nil

	// Without a move there's nothing to put back.
	h.send(press(0, 1), esc, release(0, 1))
	h.wantSent()
	if h.s.Collapsed() != SplitFirst {
		t.Fatal("a canceled press brought the pane back")
	}
}

func TestSplitDoubleClick(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Start(0.75).SetRatio(0.5))
	h.want(20, 20)
	h.send(click(20, 1)...)
	h.want(20, 20)
	h.send(click(20, 1)...)
	h.want(30, 10)
	h.wantSent("0.75 none true")
}

// The ratio that was chosen is kept while the terminal is too small for it.
func TestSplitKeepsRatio(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Min(10, 10).SetRatio(0.25))
	h.want(10, 30)
	h.resize(25, 5)
	h.want(10, 14)
	h.resize(81, 5)
	h.want(20, 60)

	// Without room for both, one of them has all of it.
	h.resize(20, 5)
	h.want(20, 0)
	h.s.Keep(SplitSecond)
	h.draw()
	h.want(0, 20)
	h.s.Focus()
	h.draw()
	if h.send(arrowRight) || h.send(end) {
		t.Fatal("used a key without a divider")
	}
	h.resize(81, 5)
	h.want(20, 60)
	h.wantSent()
}

func TestSplitCollapseDrag(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Min(10, 10).Collapsible(true, false))
	h.send(press(20, 1), motion(5, 1))
	h.want(10, 30)
	h.send(motion(4, 1))
	h.want(0, 40)
	h.send(motion(12, 1)) // back in the same drag
	h.want(12, 28)
	h.send(motion(1, 1), release(1, 1))
	h.want(0, 40)
	h.wantSent("0.25 none false", "0.5 first false", "0.3 none false", "0.5 first false", "0.5 first true")

	// A tug brings it back at its old size, and the divider waits there for the pointer.
	h.send(press(0, 1), motion(3, 1))
	h.want(0, 40)
	h.send(motion(6, 1))
	h.want(20, 20)
	h.send(motion(15, 1))
	h.want(20, 20)
	h.send(motion(22, 1))
	h.want(22, 18)
	h.send(motion(15, 1), release(15, 1))
	h.want(15, 25)

	// The other pane can't be collapsed.
	h.send(press(15, 1), motion(40, 1), release(40, 1))
	h.want(30, 10)
}

// The second pane collapses and comes back as the first one does.
func TestSplitCollapseSecond(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Min(10, 10).Collapsible(false, true))
	h.send(press(20, 1), motion(38, 1), release(38, 1))
	h.want(40, 0)
	h.send(press(40, 1), motion(33, 1))
	h.want(20, 20)
	h.send(motion(18, 1), release(18, 1))
	h.want(18, 22)
	h.s.Focus()
	h.draw()
	h.send(space)
	h.want(40, 0)
	if h.send(arrowRight) || h.send(end) {
		t.Fatal("moved toward the collapsed pane")
	}
	h.send(arrowLeft)
	h.want(18, 22)
	h.send(space, home)
	h.want(10, 30)
}

func TestSplitCollapseKey(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit().Collapsible(true, true).SetRatio(0.25))
	h.s.Focus()
	h.draw()
	h.send(space)
	h.want(0, 40)
	h.send(space)
	h.want(10, 30)
	h.wantSent("0.25 first true", "0.25 none true")
	h.s.SetRatio(0.75)
	h.draw()
	h.send(space) // the smaller one
	h.want(40, 0)

	// A click on the divider brings it back, and enter resets.
	h.send(click(40, 1)...)
	h.want(30, 10)
	h.send(space, enter)
	h.want(20, 20)
}

func TestSplitMethods(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit())
	h.s.Toggle(SplitFirst)
	h.s.Collapse(SplitFirst) // already is
	h.draw()
	h.want(0, 40)
	h.s.Toggle(SplitFirst)
	h.s.Resize(0.25)
	h.draw()
	h.want(10, 30)
	h.s.Reset()
	h.wantSent("0.5 first true", "0.5 none true", "0.25 none true", "0.5 none true")

	h.s.SetRatio(2).SetCollapsed(SplitSecond)
	h.wantSent()
	if h.s.Ratio() != 1 || h.s.Collapsed() != SplitSecond {
		t.Fatalf("ratio %v, collapsed %v", h.s.Ratio(), h.s.Collapsed())
	}
	h.s.Start(0.3)
	if h.s.Ratio() != 1 {
		t.Fatal("Start changed a ratio that was chosen")
	}

	// Without OnChange, it sends a message, and before it's drawn there are no keys.
	s := newSplit()
	s.Focus()
	if _, used := s.HandleKey(arrowRight); used {
		t.Fatal("used a key before it was drawn")
	}
	msg, ok := s.Resize(0.7)().(SplitMsg)
	if want := (SplitMsg{ID: s.ID(), Ratio: 0.7, Done: true}); !ok || msg != want {
		t.Fatalf("sent %+v, want %+v", msg, want)
	}
}

// A program that routes keys itself passes them on.
func TestSplitHandleKey(t *testing.T) {
	t.Parallel()

	s := newSplit()
	r := bloom.New()
	r.Render(41, 3, s)
	if _, used := s.HandleKey(arrowRight); used {
		t.Fatal("used a key without focus")
	}
	s.Focus()
	if _, used := s.HandleKey(arrowRight); !used || s.Ratio() != 21.0/40 {
		t.Fatalf("used %v, ratio %v", used, s.Ratio())
	}
}

func TestSplitNested(t *testing.T) {
	t.Parallel()

	inner := NewSplit(fill("a"), fill("c")).Stacked(true).Min(1, 1)
	h := newSplitHarness(t, NewSplit(inner, fill("b")))
	h.want(20, 20)
	h.send(press(5, 2), motion(5, 3), release(5, 3))
	if inner.Ratio() != 0.75 || h.s.Ratio() != 0.5 {
		t.Fatalf("ratios %v and %v", inner.Ratio(), h.s.Ratio())
	}
	h.send(press(20, 2), motion(30, 2), release(30, 2))
	h.want(30, 10)
	if inner.Ratio() != 0.75 {
		t.Fatalf("the inner split has ratio %v", inner.Ratio())
	}
}

// Keys and methods glide, and a drag takes over from there.
func TestSplitGlide(t *testing.T) {
	t.Parallel()

	h := newSplitHarness(t, newSplit())
	st := DefaultSplitStyles(depths()["nocolor"])
	st.Glide = style.Transition{Duration: 100 * time.Millisecond, Ease: anim.Linear, Move: true}
	h.s.Styles(st)
	later := func(ms int) { h.now = h.now.Add(time.Duration(ms) * time.Millisecond); h.draw() }
	h.s.Resize(0.25)
	h.draw()
	h.want(20, 20)
	later(50)
	h.want(15, 25)

	// Setting what was just sent doesn't stop it, and a new target starts from there.
	h.s.SetRatio(0.25)
	h.draw()
	h.want(15, 25)
	h.s.Resize(0.625)
	h.draw()
	h.want(15, 25)
	later(50)
	h.want(20, 20)
	h.send(press(20, 1), motion(22, 1))
	h.want(22, 18)
	later(50)
	h.want(22, 18)
	h.send(release(22, 1))

	// It doesn't glide as the terminal changes size.
	later(1000)
	h.resize(81, 5)
	h.want(44, 36)
	h.resize(41, 5)

	// A collapsing pane is cut, and not laid out smaller than it can get.
	h.s.SetPanes(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		if ctx.Width() < 10 {
			t.Errorf("laid out %d wide", ctx.Width())
		}
		return fill("a")
	}), fill("b")).Min(10, 10)
	h.s.Collapse(SplitFirst)
	h.draw()
	later(75)
	h.want(6, 34)
	later(25)
	h.want(0, 40)

	// With reduced motion, it moves at once.
	st.Glide.Move = false
	h.s.Styles(st).Expand()
	h.draw()
	h.want(22, 18)
}

// A terminal with no room for both panes doesn't change the ratio that was chosen, also
// when a pane comes back in it.
func TestSplitExpandNarrow(t *testing.T) {
	t.Parallel()

	for name, expand := range map[string][]tea.Msg{
		"drag": {press(0, 2), motion(8, 2), release(8, 2)},
		"end":  {end},
		"key":  {space},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newSplitHarness(t, newSplit().Min(14, 4).Collapsible(true, false).SetRatio(0.4))
			h.s.SetCollapsed(SplitFirst).Focus()
			h.resize(10, 5)
			h.send(expand...)
			if h.s.Ratio() != 0.4 || h.s.Collapsed() != SplitNone {
				t.Fatalf("ratio %v, %v collapsed", h.s.Ratio(), h.s.Collapsed())
			}
			h.resize(41, 5)
			h.want(16, 24)
		})
	}
}

// Collapsing a pane doesn't choose a ratio, so Start still sets it.
func TestSplitStartAfterCollapse(t *testing.T) {
	t.Parallel()

	s := newSplit().SetCollapsed(SplitFirst).Start(0.3)
	s.Expand()
	s.Collapse(SplitSecond)
	if s.Ratio() != 0.3 {
		t.Fatalf("ratio %v", s.Ratio())
	}
	s.Start(0.2)
	if s.Ratio() != 0.2 {
		t.Fatalf("ratio %v after Start", s.Ratio())
	}
	s.SetRatio(0.2).Start(0.7)
	if s.Ratio() != 0.2 {
		t.Fatalf("Start replaced the ratio that was set, with %v", s.Ratio())
	}
}

// Without a limit, the panes share as much as both need together.
func TestSplitNatural(t *testing.T) {
	t.Parallel()

	s := NewSplit(bloom.Text("one\ntwo"), bloom.Text("three")).Start(0.4)
	if got, want := bloom.Measure(0, 0, s), (bloom.Size{W: 9, H: 2}); got != want {
		t.Fatalf("measured %v, want %v", got, want)
	}
	if got, want := screen(bloom.Render(0, 0, s.Min(1, 1))), "one│three\ntwo│"; got != want {
		t.Fatalf("drew\n%s\nwant\n%s", got, want)
	}
	if got, want := screen(bloom.Render(0, 0, s.Stacked(true).SetCollapsed(SplitSecond))), "one\ntwo\n─▴─"; got != want {
		t.Fatalf("drew\n%s\nwant\n%s", got, want)
	}
}

// TestSplitLooks draws every look side by side and stacked, in each state.
func TestSplitLooks(t *testing.T) {
	t.Parallel()

	files := bloom.Text("Files\n▸ cmd/\n▾ internal/\n  store.go").NoWrap()
	code := bloom.Text("store.go\npackage db\ntype DB struct {").NoWrap()
	for depth, sc := range depths() {
		for _, look := range SplitLooks() {
			t.Run(depth+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				column := func(stacked bool) bloom.Child {
					split := func() *Split {
						return NewSplit(files, code).Stacked(stacked).Min(2, 2).
							Styles(SplitStylesFor(sc, look, style.Primary))
					}
					focused, hovered := split(), split()
					focused.Focus()
					hovered.handle.Mouse(hovered.edge())[0].Handle(on.Event{Inside: true})
					return bloom.Row(
						bloom.Fill(split()), bloom.Fill(hovered), bloom.Fill(focused),
						bloom.Fill(split().SetCollapsed(SplitFirst)), bloom.Fill(split().SetCollapsed(SplitSecond)),
					).Gap(2)
				}
				snapshot.RequireEqual(t, bloom.New().Render(120, 15, bloom.Column(
					bloom.Fixed(6, column(false)), bloom.Fixed(1, nil), bloom.Fill(column(true)),
				)))
			})
		}
	}
}
