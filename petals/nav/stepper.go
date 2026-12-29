// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// StepState is how far along a [Step] is.
type StepState uint8

const (
	// StepAuto goes by where the step is: one before the current step is done,
	// and one after it is upcoming.
	StepAuto StepState = iota
	// StepUpcoming is a step that hasn't been done yet.
	StepUpcoming
	// StepDone is a finished step, also after the user went back to one
	// before it.
	StepDone
	// StepSkipped is a [Step.Optional] step that was passed over.
	StepSkipped
	// StepError is a step with something wrong in it. It has to be put right
	// before the user can go past it, unless it's optional.
	StepError
)

var stepStateNames = [...]string{"auto", "upcoming", "done", "skipped", "error"}

// String returns the state's name, such as "done".
func (s StepState) String() string {
	if int(s) < len(stepStateNames) {
		return stepStateNames[s]
	}
	return "state(" + strconv.Itoa(int(s)) + ")"
}

// Step is one step of a [Stepper].
type Step struct {
	// Label names the step.
	Label string
	// Detail says more about the step, such as what was chosen in it or what's
	// wrong with it. It's under the label with [StepperVertical], and in the
	// step's tooltip otherwise.
	Detail string
	// Optional marks a step that can be skipped.
	Optional bool
	// State is how far along the step is. [Stepper.Next], [Stepper.Skip] and
	// [Stepper.Go] set it for the steps they leave behind, and the program sets
	// [StepError] itself. The current step looks the same whatever its state,
	// unless it has an error.
	State StepState
}

// StepMsg says that a [Stepper] went to another step. The stepper sends it when
// [Stepper.OnChange] isn't set.
type StepMsg struct {
	// ID is the ID of the [Stepper].
	ID bloom.ID
	// From is the index of the step it was on, and Index that of the step it's
	// on now. Index is the number of steps once all of them are finished.
	From, Index int
}

// Stepper shows the steps of a flow, with where the user is and what's left. The
// program decides what each step shows, by reading [Stepper.Index], and calls
// [Stepper.Next] once the step is finished. [StepperLook] lists the ways to lay
// the steps out. Make one with [NewStepper].
type Stepper struct {
	id     bloom.ID
	steps  []Step
	at     int // len(steps) once finished
	styles styled.Styles[StepperStyles]
	look   StepperLook
	tone   style.Tone
	keys   key.Keys[StepperKeyMap]
	count  func(n, total int) string

	anyOrder, disabled bool

	focus   *bloom.Focus
	focused bool
	hovered int // -1 for none

	onChange func(StepMsg) tea.Cmd
	onGo     func(i int) tea.Cmd

	moved  time.Time // when it went to the step it's on
	filled float64   // how many of the lines were filled then
	now    func() time.Time
}

// NewStepper returns a stepper on the first of steps, with the default styles
// and keys.
func NewStepper(steps ...Step) *Stepper {
	s := &Stepper{
		id:      bloom.NewID("stepper"),
		steps:   slices.Clone(steps), // because Go changes them
		tone:    style.Primary,
		keys:    key.NewKeys(DefaultStepperKeyMap()),
		count:   countSteps,
		hovered: -1,
		now:     time.Now,
	}
	s.styles = styled.New(func(sc style.Scope) StepperStyles { return StepperStylesFor(sc, s.look, s.tone) })
	return s
}

func countSteps(n, total int) string {
	return "step " + strconv.Itoa(n) + " of " + strconv.Itoa(total)
}

// ID returns the stepper's ID. It is the ID of its node in the frame, which
// takes focus, and the IDs of the single steps are made from it.
func (s *Stepper) ID() bloom.ID { return s.id }

// SetID replaces the ID that [NewStepper] made.
func (s *Stepper) SetID(id bloom.ID) *Stepper { s.id = id; return s }

// SetSteps replaces the steps, for example when an answer adds one. The stepper
// stays on the step with the same index, or is finished if there is none.
func (s *Stepper) SetSteps(steps ...Step) *Stepper {
	s.steps = slices.Clone(steps)
	s.at = min(s.at, len(steps))
	return s
}

// Steps returns the steps. Change one in place, such as its state, and the change
// shows the next time the stepper is drawn.
func (s *Stepper) Steps() []Step { return s.steps }

// Look sets how the steps are laid out. The default is [StepperNumbers].
func (s *Stepper) Look(l StepperLook) *Stepper { s.look = l; return s.restyle() }

// Tone sets the tone of the current step. The default is [style.Primary].
func (s *Stepper) Tone(t style.Tone) *Stepper { s.tone = t; return s.restyle() }

func (s *Stepper) restyle() *Stepper { s.styles.Reset(); return s }

// Styles sets how the stepper looks, whatever the theme. It replaces the styles
// that [Stepper.Look] and [Stepper.Tone] give.
func (s *Stepper) Styles(st StepperStyles) *Stepper { s.styles.Set(st); return s }

// StylesFunc sets fn to return the styles for the theme and layer the stepper is
// drawn on (see [bloom.Context.Theme]). It replaces the styles that
// [Stepper.Look] and [Stepper.Tone] give. fn runs each time the stepper is drawn,
// so cache styles that are slow to make until what they're made from changes.
func (s *Stepper) StylesFunc(fn func(sc style.Scope) StepperStyles) *Stepper {
	s.styles.Func(fn)
	return s
}

// Count sets fn to return the text after the dots of [StepperDots], on step n of
// total. The default is such as "step 3 of 5". Return the label of the step to
// show that instead, or "" to show nothing.
func (s *Stepper) Count(fn func(n, total int) string) *Stepper { s.count = fn; return s }

// KeyMap sets the keys the stepper handles.
func (s *Stepper) KeyMap(km StepperKeyMap) *Stepper { s.keys.Set(km); return s }

// Rebind makes the stepper take its keys from lk, such as the user's keymap, by
// the IDs of its [StepperKeyMap].
func (s *Stepper) Rebind(lk key.Lookup) *Stepper { s.keys.Use(lk); return s }

// AnyOrder sets whether the user can go to every step. By default, the user can
// go back to any step before the current one, and forward only past steps that
// are done, skipped or optional.
func (s *Stepper) AnyOrder(on bool) *Stepper { s.anyOrder = on; return s }

// Disabled sets whether the user can't go to another step, for example while what
// they filled in is being saved. The stepper looks the same, and the program can
// still move it.
func (s *Stepper) Disabled(on bool) *Stepper { s.disabled = on; return s }

// OnChange sets fn to run when the stepper goes to another step. Without it, the
// stepper sends a [StepMsg].
func (s *Stepper) OnChange(fn func(StepMsg) tea.Cmd) *Stepper { s.onChange = fn; return s }

// OnGo sets fn to run when the user picks step i, with a click or a key, in place
// of going there. Use it to check or ask something first, such as whether to drop
// what was typed. Then call [Stepper.Go].
func (s *Stepper) OnGo(fn func(i int) tea.Cmd) *Stepper { s.onGo = fn; return s }

// FocusFrom makes the stepper take focus from f, the model's focus. The stepper
// is focused while f has its ID, and the arrows go to the steps before and after
// then. With [bloom.WithFocus], the tab key and a click focus it.
//
// Without FocusFrom, the stepper keeps its own focus, which only [Stepper.Focus]
// and [Stepper.Blur] change. It is drawn focused only while the model's focus
// reaches it too (see [bloom.Context.Focus]).
func (s *Stepper) FocusFrom(f *bloom.Focus) *Stepper { s.focus = f; return s }

// Focus focuses the stepper.
func (s *Stepper) Focus() tea.Cmd {
	if s.focus != nil {
		s.focus.Set(s.id)
	}
	s.focused = true
	return nil
}

// Blur removes the focus from the stepper.
func (s *Stepper) Blur() {
	if s.focus != nil && s.focus.Is(s.id) {
		s.focus.Clear()
	}
	s.focused = false
}

// Focused reports whether the stepper has focus.
func (s *Stepper) Focused() bool {
	if s.focus != nil {
		return s.focus.Is(s.id)
	}
	return s.focused
}

// Index returns the index of the current step, or the number of steps once all of
// them are finished.
func (s *Stepper) Index() int { return s.at }

// Finished reports whether the stepper is past its last step.
func (s *Stepper) Finished() bool { return s.at >= len(s.steps) }

// StateOf returns how far along step i is. For a step with [StepAuto], that goes
// by where it is. The current step is upcoming unless its state says otherwise.
func (s *Stepper) StateOf(i int) StepState {
	if i < 0 || i >= len(s.steps) {
		return StepUpcoming
	}
	switch st := s.steps[i].State; {
	case st != StepAuto:
		return st
	case i < s.at:
		return StepDone
	}
	return StepUpcoming
}

// Select puts the stepper on step i at once, or past the last step if i is the
// number of steps. It changes no step's state, and doesn't run
// [Stepper.OnChange]. It does nothing if i is out of range.
func (s *Stepper) Select(i int) *Stepper {
	if i >= 0 && i <= len(s.steps) && i != s.at {
		s.at, s.moved = i, time.Time{}
	}
	return s
}

// Reset starts over: the stepper is on its first step, and the state of every
// step is [StepAuto]. It doesn't run [Stepper.OnChange].
func (s *Stepper) Reset() *Stepper {
	for i := range s.steps {
		s.steps[i].State = StepAuto
	}
	return s.Select(0)
}

// Next finishes the current step and goes to the one after it. After the last
// step, the stepper is [Stepper.Finished].
func (s *Stepper) Next() tea.Cmd { return s.leave(StepDone) }

// Skip skips the current step, and goes to the one after it. It does nothing if
// the step isn't [Step.Optional].
func (s *Stepper) Skip() tea.Cmd {
	if s.Finished() || !s.steps[s.at].Optional {
		return nil
	}
	return s.leave(StepSkipped)
}

func (s *Stepper) leave(as StepState) tea.Cmd {
	if s.Finished() {
		return nil
	}
	s.steps[s.at].State = as
	return s.Go(s.at + 1)
}

// Prev goes to the step before the current one, for a key or a button of the
// program's own. The state of the current step stays as it is.
func (s *Stepper) Prev() tea.Cmd { return s.Go(s.at - 1) }

// Go goes to step i, or past the last step if i is the number of steps, and runs
// [Stepper.OnChange]. The way there isn't checked, as it is for the user. Going
// forward, the steps on the way that weren't done are now done, or skipped if
// they're optional. One with an error keeps it, unless it's optional. Going back
// keeps what was done.
//
// It does nothing if i is out of range, or the current step.
func (s *Stepper) Go(i int) tea.Cmd {
	if i < 0 || i > len(s.steps) || i == s.at {
		return nil
	}
	for j := s.at; j < i; j++ {
		step := &s.steps[j]
		switch st := s.StateOf(j); {
		case st == StepDone, st == StepSkipped, st == StepError && !step.Optional:
		case step.Optional:
			step.State = StepSkipped
		default:
			step.State = StepDone
		}
	}
	for j := i; j < s.at; j++ {
		s.steps[j].State = s.StateOf(j) // it was done by where it was, which changes
	}

	tr := s.styles.Get().Fill
	msg := StepMsg{ID: s.id, From: s.at, Index: i}
	s.filled = s.fill(tr)
	s.at, s.moved = i, s.now()
	frames := redraw.Frames(0, tr.Duration)
	if s.onChange != nil {
		return tea.Batch(frames, s.onChange(msg))
	}
	return tea.Batch(frames, func() tea.Msg { return msg })
}

// reach reports whether the user can go to step i. Going forward, that needs
// every step on the way to be done, skipped or optional.
func (s *Stepper) reach(i int) bool {
	if s.disabled || i < 0 || i >= len(s.steps) || i == s.at {
		return false
	}
	for j := s.at; j < i && !s.anyOrder; j++ {
		if st := s.StateOf(j); st != StepDone && st != StepSkipped && !s.steps[j].Optional {
			return false
		}
	}
	return true
}

// pick goes to step i for the user.
func (s *Stepper) pick(i int) tea.Cmd {
	switch {
	case !s.reach(i):
		return nil
	case s.onGo != nil:
		return s.onGo(i)
	}
	return s.Go(i)
}

// furthest returns the last step that the user can go to after the current one,
// or -1 if there is none.
func (s *Stepper) furthest() int {
	for i := len(s.steps) - 1; i > s.at; i-- {
		if s.reach(i) {
			return i
		}
	}
	return -1
}

// HandleKey runs the stepper's binding for k with [key.Run], if it has focus and
// there is one, and reports whether it used k.
//
// It's for a program that routes keys itself. With [bloom.Root.Update], the Root
// gives keys to the bindings on the stepper's node.
func (s *Stepper) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !s.Focused() {
		return nil, false
	}
	return key.Run(k, s.handlers(s.styles.Get().Look == StepperVertical)...)
}

// handlers returns the stepper's bindings. vertical is whether the steps are laid
// out down rather than across.
func (s *Stepper) handlers(vertical bool) []key.Handler {
	km := s.keys.Get()
	// As with tabs, the arrows in the other direction are left to the nodes
	// around the stepper.
	prev, next := km.Left, km.Right
	if vertical {
		prev, next = km.Up, km.Down
	}
	// A key that has nowhere to go is left to the nodes around the stepper too,
	// and out of help.
	to := func(b key.Binding, i int) key.Handler {
		return key.Do(b, func() tea.Cmd { return s.pick(i) }).When(func() bool { return s.reach(i) })
	}
	return []key.Handler{to(prev, s.at-1), to(next, s.at+1), to(km.First, 0), to(km.Last, s.furthest())}
}
