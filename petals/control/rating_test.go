// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// ratingHarness draws a rating with a root that has the model's focus, and
// gives that root every message. It records each change.
type ratingHarness struct {
	t       *testing.T
	r       *bloom.Root
	focus   bloom.Focus
	m       *Rating
	changes []float64
	w, h    int
	out     string
}

// newRatingHarness draws m without colors. It's focused, unless it can't be.
func newRatingHarness(t *testing.T, m *Rating) *ratingHarness {
	t.Helper()
	sc := style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope
	h := &ratingHarness{t: t, m: m, w: 30, h: 3}
	m.StylesFunc(func(style.Scope) RatingStyles { return RatingStylesFor(sc, m.look, m.look.Tone()) }).
		FocusFrom(&h.focus).
		OnChange(func(msg RatingMsg) tea.Cmd {
			h.changes = append(h.changes, msg.Value)
			return nil
		})
	h.r = bloom.New(bloom.WithFocus(&h.focus), bloom.WithClickDelay(false))
	m.Focus()
	h.draw()
	return h
}

func (h *ratingHarness) draw() { h.out = screen(h.r.Render(h.w, h.h, h.m)) }

func (h *ratingHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		h.r.Update(msg)
		h.draw()
	}
}

func (h *ratingHarness) want(changes ...float64) {
	h.t.Helper()
	if !slices.Equal(h.changes, changes) {
		h.t.Fatalf("changed to %v, want %v\n%s", h.changes, changes, h.out)
	}
	h.changes = nil
}

func (h *ratingHarness) shows(want string) {
	h.t.Helper()
	if h.out != want {
		h.t.Fatalf("got %q, want %q", h.out, want)
	}
}

// over returns the pointer moving to x, y with no button down.
func over(x, y int) tea.Msg { return tea.MouseMotionMsg{X: x, Y: y} }

func TestRatingValue(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name    string
		m       *Rating
		v, want float64
	}{
		{"whole", NewRating(), 3, 3},
		{"nearest whole", NewRating(), 3.6, 4},
		{"half", NewRating().Half(true), 3.6, 3.5},
		{"below", NewRating(), -2, 0},
		{"above", NewRating().Max(3), 9, 3},
		{"not a number", NewRating(), math.NaN(), 0},
		{"infinite", NewRating(), math.Inf(1), 5},
		{"average", NewRating().ReadOnly(true), 4.23, 4.23},
		{"average above", NewRating().ReadOnly(true), 7, 5},
	} {
		if got := tt.m.SetValue(tt.v).Value(); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	// The order in which it's configured doesn't matter.
	if got := NewRating().SetValue(8.5).Max(10).Half(true).Value(); got != 8.5 {
		t.Errorf("set before its bounds: %v, want 8.5", got)
	}
}

func TestRatingKeys(t *testing.T) {
	t.Parallel()

	h := newRatingHarness(t, NewRating())
	h.shows("☆☆☆☆☆")
	h.send(press(tea.KeyRight), letter('l'), press(tea.KeyLeft), letter('h'), press(tea.KeyLeft))
	h.want(1, 2, 1, 0) // nothing below none
	h.send(letter('4'), letter('4'), letter('0'), press(tea.KeyEnd), press(tea.KeyRight), press(tea.KeyHome))
	h.want(4, 0, 5, 0)
	h.send(letter('3'))
	h.shows("★★★☆☆")
	h.want(3)
	for _, k := range []tea.KeyPressMsg{letter('6'), press(tea.KeyUp), press(tea.KeyEnter)} {
		if _, used := h.m.HandleKey(k); used {
			t.Errorf("used %s", k)
		}
	}

	h.m.Half(true)
	h.draw()
	h.send(press(tea.KeyRight))
	h.want(3.5)
	h.shows("★ ★ ★ ½ ☆")

	h.m.Max(10)
	h.draw()
	h.send(letter('9'), press(tea.KeyEnd))
	h.want(9, 10)
}

func TestRatingRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"rating.set": {"a", "b"}, "rating.max": {}})
	if err != nil {
		t.Fatal(err)
	}
	h := newRatingHarness(t, NewRating().Rebind(km))
	h.send(letter('b'), letter('1'), press(tea.KeyEnd), letter('a'))
	h.want(2, 1)
	h.m.KeyMap(RatingKeyMap{})
	h.draw()
	h.send(letter('b'), press(tea.KeyRight))
	h.want()
}

// Help lists the digits once, and only those that have a score.
func TestRatingHelp(t *testing.T) {
	t.Parallel()

	h := newRatingHarness(t, NewRating().Max(3))
	var got []string
	for _, scope := range h.r.Bindings() {
		for _, b := range scope.Bindings {
			if strings.HasPrefix(b.ID, "rating.") && !b.Hidden && !b.Shadowed {
				got = append(got, fmt.Sprintf("%s %s", b.ID, b.HelpKey()))
			}
		}
	}
	slices.Sort(got)
	want := []string{"rating.clear 0", "rating.less left", "rating.max end", "rating.more right", "rating.set 1-3"}
	if !slices.Equal(got, want) {
		t.Fatalf("listed %q, want %q", got, want)
	}
}

func TestRatingMouse(t *testing.T) {
	t.Parallel()

	h := newRatingHarness(t, NewRating().SetValue(2).ShowValue(true).Count(7))
	h.focus.Clear()
	h.draw()
	h.shows("★★☆☆☆ 2 (7)")

	// It fills up to the pointer, both ways, and goes back when it leaves.
	h.send(over(3, 0))
	h.shows("★★★★☆ 4 (7)")
	h.send(over(0, 0))
	h.shows("★☆☆☆☆ 1 (7)")
	h.send(over(6, 0)) // the score isn't a symbol
	h.shows("★★☆☆☆ 2 (7)")
	h.send(over(3, 0), over(3, 1))
	h.shows("★★☆☆☆ 2 (7)")
	h.want()

	h.send(over(3, 0), down(3, 0), up(3, 0))
	h.want(4)
	if !h.m.Focused() {
		t.Fatal("a click didn't focus it")
	}
	// A key shows its score at once, although the pointer is still there.
	h.send(press(tea.KeyLeft))
	h.shows("★★★☆☆ 3 (7)")
	h.want(3)
	// A click on the score there is clears it.
	h.send(over(2, 0), down(2, 0), up(2, 0))
	h.shows("☆☆☆☆☆ 0 (7)")
	h.want(0)
	// Below it is something else's.
	h.send(down(2, 1), up(2, 1), down(6, 0), up(6, 0))
	h.want()
}

func TestRatingMouseHalf(t *testing.T) {
	t.Parallel()

	h := newRatingHarness(t, NewRating().Half(true))
	for x, want := range []float64{1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5} {
		h.send(over(x, 0))
		if got := h.m.shown(); got != want {
			t.Errorf("over cell %d: %v, want %v", x, got, want)
		}
	}
	h.send(over(7, 0))
	h.shows("★ ★ ★ ★ ½")
	h.send(down(7, 0), up(7, 0))
	h.want(4.5)

	// Each cell of a wide symbol is a half, and needs no space.
	st := h.m.styles.Get()
	st.Glyphs = RatingGlyphs{Full: "⭐", Half: "✨", Empty: "·"}
	h.m.Styles(st)
	h.draw()
	h.shows("⭐⭐⭐⭐✨")
	for x, want := range []float64{0.5, 1, 1.5, 2, 2.5} {
		h.send(over(x, 0))
		if got := h.m.shown(); got != want {
			t.Errorf("wide, over cell %d: %v, want %v", x, got, want)
		}
	}
}

// With whole steps, the space after a symbol belongs to it.
func TestRatingMouseSpace(t *testing.T) {
	t.Parallel()

	h := newRatingHarness(t, NewRating().Max(3))
	st := h.m.styles.Get()
	st.Space = 2
	h.m.Styles(st)
	h.draw()
	h.shows("☆  ☆  ☆")
	for x, want := range []float64{1, 1, 1, 2, 2, 2, 3} {
		h.send(over(x, 0))
		if got := h.m.shown(); got != want {
			t.Errorf("over cell %d: %v, want %v", x, got, want)
		}
	}
}

func TestRatingWheel(t *testing.T) {
	t.Parallel()

	wheel := func(b tea.MouseButton) tea.Msg { return tea.MouseWheelMsg{X: 4, Button: b} }
	h := newRatingHarness(t, NewRating().Half(true))
	h.send(wheel(tea.MouseWheelUp), wheel(tea.MouseWheelRight), wheel(tea.MouseWheelDown))
	h.want(0.5, 1, 0.5)
	h.shows("½ ☆ ☆ ☆ ☆") // not the score under the pointer
	h.focus.Clear()
	h.draw()
	h.send(wheel(tea.MouseWheelUp))
	h.want()
}

func TestRatingLocked(t *testing.T) {
	t.Parallel()

	for name, lock := range map[string]func(*Rating) *Rating{
		"read-only": func(m *Rating) *Rating { return m.ReadOnly(true) },
		"disabled":  func(m *Rating) *Rating { return m.Disabled(true) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newRatingHarness(t, NewRating().SetValue(3))
			h.send(over(4, 0))
			lock(h.m)
			h.draw()
			h.shows("★★★☆☆")
			if h.m.Focused() || h.focus.Current() != "" {
				t.Fatal("kept the focus")
			}
			h.m.Focus()
			h.focus.Set(h.m.ID()) // by the program
			h.draw()
			h.send(over(0, 0), down(0, 0), up(0, 0), letter('5'), press(tea.KeyLeft))
			h.m.Rate(1)
			h.draw()
			h.shows("★★★☆☆")
			h.want()
		})
	}
}

// Nothing moves as a form disables its fields while it's submitted.
func TestRatingHalfDisabled(t *testing.T) {
	t.Parallel()

	h := newRatingHarness(t, NewRating().Half(true).SetValue(3.5))
	h.shows("★ ★ ★ ½ ☆")
	h.m.Disabled(true)
	h.draw()
	h.shows("★ ★ ★ ½ ☆")
}

func TestRatingMsg(t *testing.T) {
	t.Parallel()

	m := NewRating().SetID("score")
	if m.Rate(0) != nil || m.Rate(math.NaN()) != nil {
		t.Fatal("sent something without a change")
	}
	cmd := m.Rate(4)
	if cmd == nil {
		t.Fatal("sent nothing")
	}
	if got, want := cmd(), (RatingMsg{ID: "score", Value: 4}); got != want {
		t.Fatalf("sent %v, want %v", got, want)
	}
}

func TestRatingAverage(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		v    float64
		n, w int
		want string
	}{
		{4.2, 1284, 30, "★★★★☆ 4.2 (1,284)"},
		{4.25, 12, 30, "★★★★½ 4.2 (12)"},
		{4.8, 0, 30, "★★★★★ 4.8 (0)"},
		{4.2, -1, 30, "★★★★☆ 4.2"},
		{4.2, 1284, 12, "★★★★☆ 4.2"},
		{4.2, 1284, 6, "★★★★☆"},
	} {
		m := NewRating().ReadOnly(true).ShowValue(true).SetValue(tt.v).Count(tt.n)
		if got := screen(bloom.New().Render(tt.w, 1, m)); got != tt.want {
			t.Errorf("%v of %d in %d cells: %q, want %q", tt.v, tt.n, tt.w, got, tt.want)
		}
	}

	// Without a symbol for half, it's drawn to the nearest whole one.
	st := DefaultRatingStyles(style.Default().Scope)
	st.Glyphs.Half = ""
	if got := screen(bloom.New().Render(9, 1, NewRating().ReadOnly(true).SetValue(3.3).Styles(st))); got != "★★★☆☆" {
		t.Errorf("without a half: %q", got)
	}
}

// What's after the score stays where it is as the score changes.
func TestRatingFormat(t *testing.T) {
	t.Parallel()

	words := []string{"-", "bad", "good", "excellent"}
	h := newRatingHarness(t, NewRating().Max(3).ShowValue(true).Count(3).
		Format(func(v float64) string { return words[int(v)] }))
	h.shows("☆☆☆ -         (3)")
	h.send(over(2, 0))
	h.shows("★★★ excellent (3)")
}

// What a click would add is drawn apart from the score there is.
func TestRatingPreviewStyle(t *testing.T) {
	t.Parallel()

	m := NewRating().SetValue(2)
	draw := func() string { return bloom.New().Render(5, 1, m) }
	m.hover = 4
	preview := draw()
	m.hover = 0
	m.SetValue(4)
	if preview == draw() {
		t.Error("a preview of 4 looks like a score of 4")
	}
	// Going down only takes symbols away, so it looks like the score it gives.
	m.hover = 1
	preview = draw()
	m.hover = 0
	m.SetValue(1)
	if preview != draw() {
		t.Error("a preview of a lower score doesn't look like that score")
	}
}

func TestRatingStepBy(t *testing.T) {
	t.Parallel()
	var got []float64
	m := NewRating().Half(true).SetValue(4).OnChange(func(msg RatingMsg) tea.Cmd { got = append(got, msg.Value); return nil })
	for _, n := range []int{1, 3, 1, -2, -20, 0} {
		m.StepBy(n)
	}
	if want := []float64{4.5, 5, 4, 0}; !slices.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
	m.ReadOnly(true).StepBy(1)
	if m.Value() != 0 {
		t.Error("it stepped while it's read-only")
	}
}
