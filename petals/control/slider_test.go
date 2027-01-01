// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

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
)

// sliderHarness draws a slider with a root that has the model's focus. As
// a program does, it gives every message to the root, which routes the keys,
// and to the slider's Update. It records each change as "value", or as
// "from-value" for a range, with "…" after one of a drag still going on.
type sliderHarness struct {
	t       *testing.T
	r       *bloom.Root
	focus   bloom.Focus
	s       *Slider
	view    bloom.Child
	changes []string
	w, h    int
	out     string
}

// newSliderHarness draws s, without colors or motion, in w×h cells.
func newSliderHarness(t *testing.T, s *Slider, w, h int) *sliderHarness {
	t.Helper()
	sc := style.New(style.Derive(style.Colors{}, style.DepthNone), style.WithMotion(anim.Off)).Scope
	hs := &sliderHarness{t: t, s: s, view: s, w: w, h: h}
	s.Styles(SliderStylesFor(sc, s.look, s.tones...)).FocusFrom(&hs.focus).
		OnChange(func(m SliderMsg) tea.Cmd {
			c := fmt.Sprint(m.Value)
			if s.ranged {
				c = fmt.Sprintf("%v-%v", m.From, m.Value)
			}
			if !m.Done {
				c += "…"
			}
			hs.changes = append(hs.changes, c)
			return nil
		})
	hs.r = bloom.New(bloom.WithFocus(&hs.focus), bloom.WithClickDelay(false))
	hs.focus.Set(s.ID())
	hs.draw()
	return hs
}

func (h *sliderHarness) draw() { h.out = screen(h.r.Render(h.w, h.h, h.view)) }

func (h *sliderHarness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		h.r.Update(msg)
		h.s.Update(msg)
		h.draw()
	}
}

func (h *sliderHarness) want(changes ...string) {
	h.t.Helper()
	if !slices.Equal(h.changes, changes) {
		h.t.Fatalf("changed %q, want %q\n%s", h.changes, changes, h.out)
	}
	h.changes = nil
}

func (h *sliderHarness) shows(want string) {
	h.t.Helper()
	if want = strings.Trim(want, "\n"); h.out != want {
		h.t.Fatalf("got:\n%s\nwant:\n%s", h.out, want)
	}
}

func press(code rune, mod ...tea.KeyMod) tea.KeyPressMsg {
	k := tea.KeyPressMsg{Code: code}
	for _, m := range mod {
		k.Mod |= m
	}
	return k
}

func moved(x, y int) tea.Msg { return tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft} }

func wheel(b tea.MouseButton) tea.Msg { return tea.MouseWheelMsg{X: 1, Button: b} }

func TestSliderValue(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name    string
		s       *Slider
		v, want float64
	}{
		{"on a step", NewSlider(), 40, 40},
		{"nearest step", NewSlider().Step(5), 43, 45},
		{"steps count from the smallest", NewSlider().Min(3).Step(5), 9, 8},
		{"below", NewSlider(), -4, 0},
		{"above", NewSlider(), 104, 100},
		{"no float error", NewSlider().Max(1).Step(0.1), 0.3000001, 0.3},
		{"decimals of the smallest", NewSlider().Min(0.25).Step(1), 2.2, 2.25},
		{"largest is off the steps", NewSlider().Max(10).Step(4), 10, 10},
		{"nearer to the largest", NewSlider().Max(10).Step(4), 9.2, 10},
		{"nearer to the last step", NewSlider().Max(10).Step(4), 8.8, 8},
		{"smallest set last", NewSlider().Max(500).Min(200), 100, 200},
		{"no room", NewSlider().Min(5).Max(5), 9, 5},
	} {
		if got := tt.s.SetValue(tt.v).Value(); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}

	if from, to := NewRange().Min(10).Max(20).Range(); from != 10 || to != 20 {
		t.Errorf("a new range is %v-%v, want all of it", from, to)
	}
	if from, to := NewRange().SetRange(70, 20).Range(); from != 20 || to != 70 {
		t.Errorf("set backwards: %v-%v, want 20-70", from, to)
	}
	if from, to := NewRange().SetRange(20, 70).SetValue(10).Range(); from != 20 || to != 20 {
		t.Errorf("set to before its start: %v-%v, want 20-20", from, to)
	}
	if from, to := NewRange().SetValue(-20).Min(-60).Max(0).Range(); from != -60 || to != -20 {
		t.Errorf("set before the bounds: %v-%v, want -60--20", from, to)
	}
	if from, to := NewSlider().Min(10).SetValue(30).Range(); from != 10 || to != 30 {
		t.Errorf("the range of a single value is %v-%v, want 10-30", from, to)
	}
}

func TestSliderKeys(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewSlider().SetValue(50), 11, 1)
	h.send(press(tea.KeyRight), letter('l'), press(tea.KeyLeft), letter('h'))
	h.want("51", "52", "51", "50")
	h.send(press(tea.KeyPgUp), press(tea.KeyRight, tea.ModShift), press(tea.KeyPgDown))
	h.want("60", "70", "60")
	h.send(press(tea.KeyEnd), press(tea.KeyRight), press(tea.KeyHome), press(tea.KeyLeft))
	h.want("100", "0") // nothing past the ends
	// Up and down are for what's around it.
	if _, used := h.s.HandleKey(press(tea.KeyUp)); used {
		t.Fatal("used up")
	}

	h.s.Vertical(true)
	h.draw()
	h.send(press(tea.KeyUp), letter('k'), press(tea.KeyDown))
	h.want("1", "2", "1")
	if _, used := h.s.HandleKey(press(tea.KeyRight)); used {
		t.Fatal("a vertical one used right")
	}

	h.s.Disabled(true)
	h.focus.Set(h.s.ID())
	h.draw()
	h.send(press(tea.KeyUp), press(tea.KeyEnd))
	h.want()
}

func TestSliderStepsFromBetweenSteps(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewSlider().Max(10).Step(4).SetValue(8), 11, 1)
	h.send(press(tea.KeyRight), press(tea.KeyLeft), press(tea.KeyLeft))
	h.want("10", "8", "4")
	h.s.BigStep(8)
	h.draw()
	h.send(press(tea.KeyPgUp), press(tea.KeyPgDown))
	h.want("10", "4")
}

func TestSliderRangeKeys(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewRange().SetRange(20, 70), 11, 1)
	other := NewSlider().SetID("other").FocusFrom(&h.focus)
	h.view = bloom.Column(h.s, other)
	h.h = 2
	h.draw()

	h.send(press(tea.KeyRight))
	h.want("21-70")
	h.send(press(tea.KeyEnd)) // as far as the other thumb
	h.want("70-70")
	h.send(press(tea.KeyHome))
	h.want("0-70")
	h.send(press(tea.KeyTab), press(tea.KeyRight), press(tea.KeyHome))
	h.want("0-71", "0-0")
	h.send(press(tea.KeyTab, tea.ModShift), press(tea.KeyLeft))
	h.want()
	// Past the last thumb, tab moves the focus. Coming back, it starts over.
	h.send(press(tea.KeyTab), press(tea.KeyTab))
	if !other.Focused() {
		t.Fatalf("focus is on %q, want the slider after it", h.focus.Current())
	}
	h.s.SetRange(20, 70)
	h.send(press(tea.KeyTab, tea.ModShift), press(tea.KeyRight))
	h.want("21-70")
}

func TestSliderDrag(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewSlider(), 11, 1)
	h.focus.Clear()
	h.send(down(3, 0))
	h.want("30…")
	if !h.s.Focused() {
		t.Fatal("a press didn't focus it")
	}
	h.send(moved(5, 0), moved(5, 4), moved(40, 0), up(40, 0))
	h.want("50…", "100…", "100") // the last says it's done
	h.send(down(10, 0), up(10, 0))
	h.want() // a press on the thumb

	// The thumb's cell stands for 50, but a press there keeps 53, and so does
	// coming back to it.
	h.s.SetValue(53)
	h.draw()
	h.send(down(5, 0), up(5, 0))
	h.want()
	h.send(down(5, 0), moved(6, 0), moved(5, 0), up(5, 0))
	h.want("60…", "53…", "53")

	// A value set by the program during a press stays, if the pointer does.
	h.send(down(5, 0))
	h.s.SetValue(54)
	h.draw()
	h.send(up(5, 0))
	h.want()
	// A move with no button down means that the release was missed, which cancels it.
	h.send(down(5, 0), moved(6, 0), tea.MouseMotionMsg{X: 9})
	h.want("60…", "54")

	h.s.Disabled(true)
	h.draw()
	h.send(down(1, 0), up(1, 0))
	h.want()
}

func TestSliderDragCanceled(t *testing.T) {
	t.Parallel()

	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	h := newSliderHarness(t, NewSlider().SetValue(53), 11, 1)
	// The press moves the thumb, and esc puts it back.
	h.send(down(3, 0), moved(8, 0), esc, moved(9, 0), up(9, 0))
	h.want("30…", "80…", "53")
	h.send(down(5, 0), esc, up(5, 0))
	h.want()
	h.send(down(3, 0), tea.BlurMsg{}, up(3, 0))
	h.want("30…", "53")

	h = newSliderHarness(t, NewRange().SetRange(20, 70), 11, 1)
	h.send(down(2, 0), moved(5, 0), esc)
	h.want("50-70…", "20-70")
}

func TestSliderDragDown(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewSlider().Vertical(true).Label("Mid"), 3, 12)
	h.send(down(0, 0), moved(2, 10), up(2, 10)) // from beside the track too
	h.want("100…", "0…", "0")
}

func TestSliderDragRange(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewRange().SetRange(20, 70), 11, 1)
	h.send(down(4, 0), moved(9, 0), up(9, 0)) // the nearest, up to the other
	h.want("40-70…", "70-70…", "70-70")
	// With both in one cell, where the drag goes says which it's for.
	h.send(down(7, 0), moved(8, 0), up(8, 0))
	h.want("70-80…", "70-80")
	h.s.SetRange(70, 70)
	h.draw()
	h.send(down(7, 0), moved(6, 0), up(6, 0))
	h.want("60-70…", "60-70")
	// Going back to where it started gives that thumb its own value back.
	h.s.SetRange(50, 53)
	h.draw()
	h.send(down(5, 0), moved(6, 0), moved(5, 0), up(5, 0))
	h.want("50-60…", "50-53…", "50-53")
	h.s.SetRange(60, 70)
	h.draw()
	h.send(down(6, 0), up(6, 0))
	h.want()
	// The keys then move the thumb that was dragged.
	h.send(press(tea.KeyRight))
	h.want("61-70")
	h.send(down(10, 0), up(10, 0), press(tea.KeyLeft))
	h.want("61-100…", "61-100", "61-99")
}

func TestSliderWheel(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewSlider(), 11, 1)
	h.send(wheel(tea.MouseWheelUp), wheel(tea.MouseWheelRight), wheel(tea.MouseWheelDown))
	h.want("1", "2", "1")
	h.focus.Clear()
	h.draw()
	h.send(wheel(tea.MouseWheelUp))
	h.want()
}

func TestSliderTicks(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewSlider().TickEvery(25), 21, 3)
	h.shows(`
●────────────────────
╵    ╵    ╵    ╵    ╵
0    25   50   75 100`)
	h.send(down(6, 2), up(6, 2)) // the 5 of 25
	h.want("25")

	h.w = 11 // too narrow for every label, so every second one shows
	h.draw()
	h.shows(`
━━━●───────
╵  ╵ ╵  ╵ ╵
0    50 100`)

	h.w = 21
	h.s.Ticks(0, 60, 400).Format(func(v float64) string {
		if v == 0 {
			return "off"
		}
		return fmt.Sprintf("%.0fms", v)
	})
	h.draw()
	h.shows(`
━━━━━●───────────────
╵           ╵
off        60ms`)

	h = newSliderHarness(t, NewSlider().Vertical(true).TickEvery(50), 9, 5)
	h.shows(`
│╶ 100
│
│╶ 50
│
●╶ 0`)
	h.send(down(3, 2), up(3, 2))
	h.want("50")
}

// The last tick shows even though 3 × 0.1 is more than 0.3.
func TestSliderTickAtMax(t *testing.T) {
	t.Parallel()

	ts := NewSlider().Max(0.3).Step(0.1).TickEvery(0.1).ticksIn(20)
	if len(ts) != 4 || ts[3].label != "0.3" {
		t.Fatalf("ticks are %v, want 4 up to 0.3", ts)
	}
}

// A Scroll measures a slider with no limit on its height, which must not make
// a track without end. The last rows are 7 to 11, of a track of 10 and a label.
func TestSliderInScroll(t *testing.T) {
	t.Parallel()

	s := NewSlider().Vertical(true).Label("A")
	want := "│\n│\n│\n●\nA"
	if got := strings.TrimSpace(screen(bloom.New().Render(1, 5, bloom.Scroll(s, 6)))); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSliderNarrow(t *testing.T) {
	t.Parallel()

	h := newSliderHarness(t, NewSlider().Label("Volume").LabelWidth(8).ShowValue(true).SetValue(50), 21, 1)
	h.shows("Volume   ━━━━●───  50")
	h.w = 14 // the value goes first, then the label
	h.draw()
	h.shows("Volume   ━━●──")
	h.w = 6
	h.draw()
	h.shows("━━━●──")
	h.w = 0
	h.draw()

	h.w = 40
	h.s.Length(5)
	h.draw()
	h.shows("Volume   ━━●──  50")
}

func TestSliderGlide(t *testing.T) {
	t.Parallel()

	now := time.Unix(0, 0)
	st := DefaultSliderStyles(style.Default().Scope)
	st.Slide = style.Transition{Duration: time.Second, Ease: anim.Linear}
	s := NewSlider().Styles(st)
	s.clock = []anim.Option{anim.Clock(func() time.Time { return now })}
	s.Focus()
	draw := func() string { return screen(bloom.New().Render(11, 1, s)) }

	frame := func(cmd tea.Cmd) tea.Cmd {
		for _, c := range cmd().(tea.BatchMsg) {
			if msg, ok := c().(anim.FrameMsg); ok {
				next, used := s.Update(msg)
				if !used {
					t.Fatal("didn't use its frame")
				}
				return next
			}
		}
		t.Fatal("no frame")
		return nil
	}
	cmd, _ := s.HandleKey(press(tea.KeyEnd))
	if got := draw(); s.Value() != 100 || got != "●──────────" {
		t.Fatalf("at %v, drawn as %s", s.Value(), got)
	}
	now = now.Add(time.Second / 2)
	frame(cmd)
	if got := draw(); got != "━━━━━●─────" {
		t.Fatalf("halfway: %s", got)
	}
	// Setting the value it has doesn't stop it, and another one does.
	s.SetValue(100)
	if got := draw(); got != "━━━━━●─────" {
		t.Fatalf("set to the same: %s", got)
	}
	s.SetValue(20)
	if got := draw(); got != "━━●────────" {
		t.Fatalf("set: %s", got)
	}
}

func TestSliderMsg(t *testing.T) {
	t.Parallel()

	s := NewSlider()
	msgs, ok := s.StepBy(3)().(tea.BatchMsg)
	if !ok {
		t.Fatal("no glide with its message")
	}
	var got SliderMsg
	for _, c := range msgs {
		if m, sent := c().(SliderMsg); sent {
			got = m
		}
	}
	if want := (SliderMsg{ID: s.ID(), Value: 3, Done: true}); got != want {
		t.Fatalf("sent %+v, want %+v", got, want)
	}
}

func TestSliderLookNames(t *testing.T) {
	t.Parallel()

	for look, want := range []string{"line", "block", "look(2)"} {
		if got := SliderLook(look).String(); got != want {
			t.Errorf("look %d is %q, want %q", look, got, want)
		}
	}
}

// A click on the track isn't one on what's around the slider.
func TestSliderTakesClick(t *testing.T) {
	t.Parallel()

	row := 0
	hs := newSliderHarness(t, NewSlider(), 11, 1)
	hit := func() tea.Cmd { row++; return nil }
	hs.view = bloom.Row(hs.s).On(on.Click(hit), on.DoubleClick(hit))
	hs.draw()
	at, _ := hs.r.Frame().Rect(hs.s.ID().Sub("track"))
	press := []tea.Msg{down(at.Min.X+1, at.Min.Y), up(at.Min.X+1, at.Min.Y)}
	hs.send(append(press, press...)...) // twice, in time for a double click
	if len(hs.changes) == 0 || row != 0 {
		t.Errorf("changed %q, and the row was clicked %d times, want 0", hs.changes, row)
	}
	hs.s.Disabled(true)
	hs.draw()
	hs.send(append(press, press...)...)
	if row != 0 {
		t.Error("a click on the disabled slider clicked the row")
	}
}
