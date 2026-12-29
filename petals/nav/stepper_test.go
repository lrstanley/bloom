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
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// flow returns the steps the tests go through. The third one is optional.
func flow() []Step {
	return []Step{
		{Label: "Source", Detail: "acme/api · main"},
		{Label: "Build", Detail: "go build ./cmd/api"},
		{Label: "Secrets", Detail: "2 of 5 filled in", Optional: true},
		{Label: "Review"},
	}
}

// stepHarness draws a stepper with a root that has the model's focus, as
// a program does. Its line fills at once.
type stepHarness struct {
	t     *testing.T
	r     *bloom.Root
	focus bloom.Focus
	s     *Stepper
	moves []string
	w, h  int
	out   string
}

func newStepHarness(t *testing.T, s *Stepper, look StepperLook) *stepHarness {
	t.Helper()
	h := &stepHarness{t: t, s: s, w: 60, h: 10}
	h.r = bloom.New(bloom.WithFocus(&h.focus), bloom.WithClickDelay(false))
	s.FocusFrom(&h.focus).Styles(stillSteps(StepperStylesFor(depths()["nocolor"], look, style.Primary))).
		OnChange(func(m StepMsg) tea.Cmd {
			h.moves = append(h.moves, fmt.Sprintf("%d>%d", m.From, m.Index))
			return nil
		})
	h.draw()
	return h
}

func stillSteps(st StepperStyles) StepperStyles {
	st.Fill = style.Transition{}
	return st
}

func (h *stepHarness) draw() { h.out = screen(h.r.Render(h.w, h.h, h.s)) }

// send gives msgs to the root, with key presses going to Root.Key. It reports
// whether the last key press was used.
func (h *stepHarness) send(msgs ...tea.Msg) bool {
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

// click clicks the first cell of text.
func (h *stepHarness) click(text string) {
	h.t.Helper()
	for y, line := range strings.Split(h.out, "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			h.send(click(ansi.StringWidth(before), y)...)
			return
		}
	}
	h.t.Fatalf("%q isn't on screen:\n%s", text, h.out)
}

func (h *stepHarness) want(moves ...string) {
	h.t.Helper()
	if !slices.Equal(h.moves, moves) {
		h.t.Fatalf("moved %q, want %q", h.moves, moves)
	}
}

func states(s *Stepper) string {
	out := make([]string, len(s.Steps()))
	for i := range out {
		out[i] = s.StateOf(i).String()
	}
	return strings.Join(out, " ")
}

func TestStepperFlow(t *testing.T) {
	t.Parallel()

	h := newStepHarness(t, NewStepper(flow()...), StepperInline)
	s := h.s
	check := func(at int, want string) {
		t.Helper()
		if s.Index() != at || states(s) != want {
			t.Fatalf("on step %d, %s; want %d, %s", s.Index(), states(s), at, want)
		}
	}
	check(0, "upcoming upcoming upcoming upcoming")
	s.Next()
	check(1, "done upcoming upcoming upcoming")
	s.Skip()
	if s.Index() != 1 {
		t.Fatal("skipped a step that isn't optional")
	}
	s.Next()
	s.Skip()
	check(3, "done done skipped upcoming")

	// Going back keeps what was done.
	s.Prev()
	s.Go(0)
	check(0, "done done skipped upcoming")
	s.Go(3)
	check(3, "done done skipped upcoming")
	s.Next()
	check(4, "done done skipped done")
	if !s.Finished() {
		t.Fatal("not finished after the last step")
	}
	h.want("0>1", "1>2", "2>3", "3>2", "2>0", "0>3", "3>4")

	// There's nowhere further to go.
	if s.Next() != nil || s.Skip() != nil || s.Go(5) != nil || s.Go(-1) != nil {
		t.Fatal("went past the end")
	}
	s.Reset()
	check(0, "upcoming upcoming upcoming upcoming")

	// Select goes by where the steps are, and tells nobody.
	s.Select(2)
	check(2, "done done upcoming upcoming")
	s.Go(1)
	check(1, "done done upcoming upcoming")
	h.want("0>1", "1>2", "2>3", "3>2", "2>0", "0>3", "3>4", "2>1")
}

// Go marks the steps it passes, unless they already have a state that says more.
func TestStepperGoMarks(t *testing.T) {
	t.Parallel()

	steps := flow()
	steps[1].State = StepError
	s := NewStepper(steps...)
	s.Go(3)
	if got := states(s); got != "done error skipped upcoming" {
		t.Fatalf("states = %s", got)
	}
	if steps[2].State != StepAuto {
		t.Fatal("changed the caller's steps")
	}
	s.Select(1).Next() // it was put right
	if got := s.StateOf(1); got != StepDone {
		t.Fatalf("finished step is %s", got)
	}
}

func TestStepperSteps(t *testing.T) {
	t.Parallel()

	s := NewStepper(flow()...).Select(3)
	s.SetSteps(flow()[:2]...)
	if s.Index() != 2 || !s.Finished() {
		t.Fatalf("on step %d of 2", s.Index())
	}
	s.SetSteps()
	if s.Next() != nil || s.Skip() != nil || s.Prev() != nil || !s.Finished() {
		t.Fatal("moved without steps")
	}
	for _, look := range StepperLooks() {
		if got := screen(bloom.Render(20, 3, s.Look(look))); got != "" {
			t.Fatalf("%s: drew %q without steps", look, got)
		}
	}
}

func TestStepperClick(t *testing.T) {
	t.Parallel()

	for _, look := range []StepperLook{StepperNumbers, StepperInline, StepperVertical} {
		t.Run(look.String(), func(t *testing.T) {
			t.Parallel()
			h := newStepHarness(t, NewStepper(flow()...).Select(2), look)
			h.click("Source")
			h.click("Build")
			h.want("2>0", "0>1")

			// Build is done, and Secrets is optional, so Review can be reached.
			h.click("Review")
			h.want("2>0", "0>1", "1>3")
			if got := h.s.StateOf(2); got != StepSkipped {
				t.Fatalf("the optional step is %s", got)
			}
		})
	}
	t.Run("ahead", func(t *testing.T) {
		t.Parallel()
		h := newStepHarness(t, NewStepper(flow()...), StepperInline)
		h.click("Build")
		h.want()
		h.s.AnyOrder(true)
		h.draw()
		h.click("Review")
		h.want("0>3")
	})
	t.Run("disabled", func(t *testing.T) {
		t.Parallel()
		h := newStepHarness(t, NewStepper(flow()...).Select(2).Disabled(true), StepperInline)
		h.click("Source")
		h.want()
	})
	t.Run("dots", func(t *testing.T) {
		t.Parallel()
		h := newStepHarness(t, NewStepper(flow()...).Select(2), StepperDots)
		h.click("●━")
		h.want("2>0")
	})
}

// With OnGo, the program decides whether to go where the user picked.
func TestStepperOnGo(t *testing.T) {
	t.Parallel()

	var picked []int
	h := newStepHarness(t, NewStepper(flow()...).Select(2), StepperInline)
	h.s.OnGo(func(i int) tea.Cmd { picked = append(picked, i); return nil })
	h.click("Source")
	h.s.Focus()
	h.send(arrowLeft)
	h.want()
	if !slices.Equal(picked, []int{0, 1}) || h.s.Index() != 2 {
		t.Fatalf("picked %v, on step %d", picked, h.s.Index())
	}
}

func TestStepperMsg(t *testing.T) {
	t.Parallel()

	s := NewStepper(flow()...).Styles(stillSteps(DefaultStepperStyles(depths()["16"])))
	cmd := s.Next()
	if cmd == nil {
		t.Fatal("no command")
	}
	if got, want := cmd(), (StepMsg{ID: s.ID(), From: 0, Index: 1}); got != want {
		t.Fatalf("sent %#v, want %#v", got, want)
	}
}

func TestStepperKeys(t *testing.T) {
	t.Parallel()

	h := newStepHarness(t, NewStepper(flow()...).Select(2), StepperNumbers)
	if h.send(arrowLeft) {
		t.Fatal("left was used without focus")
	}
	h.s.Focus()
	h.send(arrowLeft, arrowLeft)
	h.want("2>1", "1>0")
	if h.send(arrowLeft) || h.send(arrowDown) {
		t.Fatal("used a key that goes nowhere")
	}
	h.send(end) // past the optional step
	h.send(home)
	h.want("2>1", "1>0", "0>3", "3>0")

	// An arrow doesn't go past a step that isn't finished.
	h.s.Reset()
	if h.send(arrowRight) || h.send(end) {
		t.Fatal("went past a step that isn't finished")
	}

	v := newStepHarness(t, NewStepper(flow()...).Select(2), StepperVertical)
	v.s.Focus()
	v.send(arrowUp, letter('j'))
	v.want("2>1", "1>2")
	if v.send(arrowLeft) {
		t.Fatal("left was used by steps laid out down")
	}

	// A program that routes keys itself.
	if _, used := v.s.HandleKey(arrowUp); !used {
		t.Fatal("HandleKey didn't use up")
	}
	v.s.Blur()
	if _, used := v.s.HandleKey(arrowUp); used {
		t.Fatal("HandleKey used up without focus")
	}
}

// Whatever the room, the current step shows, and nothing is wider than it.
func TestStepperFits(t *testing.T) {
	t.Parallel()

	many := make([]Step, 12)
	for i := range many {
		many[i] = Step{Label: fmt.Sprintf("step%d", i), Detail: "some detail that wraps", Optional: i%3 == 0}
	}
	for _, look := range StepperLooks() {
		for at := 0; at <= len(many); at += 4 {
			for w := 1; w <= 130; w += 3 {
				s := NewStepper(many...).Look(look).Select(at)
				size := bloom.Measure(w, 0, s)
				if size.W > w {
					t.Fatalf("%s: %d cells wide in %d", look, size.W, w)
				}
				if label := fmt.Sprintf("step%d", min(at, len(many)-1)); w > 14 && look != StepperDots &&
					!strings.Contains(screen(bloom.Render(w, size.H, s)), label) {
					t.Fatalf("%s: no %q in %d cells", look, label, w)
				}
			}
			for h := 1; h <= 40; h++ {
				if look != StepperVertical {
					break
				}
				out := screen(bloom.Render(30, h, NewStepper(many...).Look(look).Select(at)))
				if label := fmt.Sprintf("step%d", min(at, len(many)-1)); !strings.Contains(out, label) {
					t.Fatalf("no %q in %d rows:\n%s", label, h, out)
				}
			}
		}
	}
}

// The steps stay where they are as the stepper goes through them.
func TestStepperStill(t *testing.T) {
	t.Parallel()

	many := make([]Step, 11)
	for i := range many {
		many[i] = Step{Label: fmt.Sprintf("s%d", i)}
	}
	for _, look := range []StepperLook{StepperNumbers, StepperInline} {
		s := NewStepper(many...).Look(look)
		at := func() int {
			_, row, _ := strings.Cut(screen(bloom.Render(120, 2, s)), "\n")
			if look == StepperInline {
				row = screen(bloom.Render(120, 2, s))
			}
			before, _, _ := strings.Cut(row, "s10")
			return ansi.StringWidth(before)
		}
		start := at()
		for i := range len(many) + 1 {
			s.Select(i)
			if at() != start {
				t.Fatalf("%s: the last step moved on step %d", look, i)
			}
		}
	}
}

// The line to the next step fills in, and empties on the way back. Where colors
// can't be mixed, it does so a cell at a time.
func TestStepperLineFills(t *testing.T) {
	t.Parallel()

	line := func(depth string, level anim.MotionLevel, at, was int, share float64) string {
		sc := style.New(depths()[depth].Theme().Palette(), style.WithMotion(level)).Scope
		st := StepperStylesFor(sc, StepperInline, style.Primary)
		now := time.Unix(100, 0)
		s := NewStepper(flow()...).Styles(st).Select(was)
		s.now = func() time.Time { return now }
		s.Go(at)
		now = now.Add(time.Duration(share * float64(st.Fill.Duration)))
		return strings.Join(s.line(&st, 1, 4), "")
	}
	for _, depth := range []string{"16", "truecolor"} {
		empty, filled := line(depth, anim.Full, 0, 0, 0), line(depth, anim.Full, 1, 1, 0)
		if empty == filled {
			t.Fatalf("%s: a filled line looks like an empty one", depth)
		}
		half := line(depth, anim.Full, 1, 0, 0.5)
		if half == empty || half == filled {
			t.Errorf("%s: the line is %q halfway", depth, half)
		}
		if back := line(depth, anim.Full, 0, 1, 0.5); back != half {
			t.Errorf("%s: the line is %q halfway back, want %q", depth, back, half)
		}
		if start, end := line(depth, anim.Full, 1, 0, 0), line(depth, anim.Full, 1, 0, 1); start != empty || end != filled {
			t.Errorf("%s: the line goes from %q to %q", depth, start, end)
		}
		if off := line(depth, anim.Off, 1, 0, 0); off != filled {
			t.Errorf("%s: the line is %q without motion, want it filled at once", depth, off)
		}
	}
	if faded := ansi.Strip(line("truecolor", anim.Reduced, 1, 0, 0.25)); faded != "────" {
		t.Errorf("the line is %q with reduced motion, want it to change as a whole", faded)
	}
}

func TestStepperFocusShows(t *testing.T) {
	t.Parallel()

	st := DefaultStepperStyles(depths()["nocolor"])
	draw := func(at int, focused bool) string {
		s := NewStepper(flow()...).Styles(st).Select(at)
		if focused {
			s.Focus()
		}
		return bloom.Render(60, 2, s)
	}
	for _, at := range []int{0, len(flow())} { // once finished too
		if draw(at, true) == draw(at, false) {
			t.Errorf("on step %d, focused and blurred look the same", at)
		}
	}
}

func TestStepperNames(t *testing.T) {
	t.Parallel()

	for got, want := range map[string]string{
		StepperNumbers.String(): "numbers", StepperVertical.String(): "vertical", StepperLook(9).String(): "look(9)",
		StepAuto.String(): "auto", StepError.String(): "error", StepState(9).String(): "state(9)",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestStepperLooks(t *testing.T) {
	t.Parallel()

	failed := flow()
	failed[1].State, failed[1].Detail = StepError, "exit status 2"
	revisited := flow()
	revisited[1].State, revisited[2].State = StepDone, StepSkipped
	for depth, sc := range depths() {
		for _, look := range StepperLooks() {
			for _, w := range []int{60, 26} {
				t.Run(fmt.Sprintf("%s-%s-%d", depth, look, w), func(t *testing.T) {
					t.Parallel()
					st := StepperStylesFor(sc, look, style.Primary)
					on := func(at int, steps []Step) *Stepper { return NewStepper(steps...).Styles(st).Select(at) }
					focused := on(2, flow())
					focused.Focus()
					focused.hovered = 0
					all := bloom.Column(focused, on(1, failed), on(0, revisited), on(4, flow())).Gap(1)
					snapshot.RequireEqual(t, bloom.New().Render(w, bloom.Measure(w, 0, all).H, all))
				})
			}
		}
	}
}
