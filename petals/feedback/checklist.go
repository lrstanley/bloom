// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// StepState is where a step of a [Checklist] stands.
type StepState uint8

// Step states.
const (
	// StepPending hasn't started: ○.
	StepPending StepState = iota
	// StepRunning is under way: it shows a spinner.
	StepRunning
	// StepDone finished as it should: ✓.
	StepDone
	// StepFailed didn't finish: ✗. The checklist stops there.
	StepFailed
	// StepSkipped didn't run, for example because an earlier step failed: ⊘.
	StepSkipped
	// StepWarned finished with a warning, !, which doesn't stop the
	// checklist.
	StepWarned
)

var stepStateNames = [...]string{"pending", "running", "done", "failed", "skipped", "warned"} //nolint:goconst // each type names its own states.

// String returns the state's name, such as "running".
func (s StepState) String() string {
	if int(s) < len(stepStateNames) {
		return stepStateNames[s]
	}
	return "state(" + strconv.Itoa(int(s)) + ")"
}

// Finished reports whether a step in state s has ended: it's done, warned,
// failed or skipped.
func (s StepState) Finished() bool { return s >= StepDone && int(s) < len(stepStateNames) }

// Step is one step of a [Checklist], as given to [NewChecklist] and
// [Checklist.SetSteps].
type Step struct {
	// Key identifies the step in calls such as [Checklist.Start]. It must be
	// unique in the checklist. If it's empty, Label is used.
	Key string
	// Label is what the step does, such as "Run tests".
	Label string
	// Steps are its sub-steps, drawn under it. The state of a step with
	// sub-steps comes from theirs:
	//
	//   - Failed once one of them fails, even while others are running.
	//   - Pending until one of them starts.
	//   - Running while one of them is running, or while some are done and
	//     others haven't started.
	//   - Done once they have all finished, or warned if one of them warned.
	//   - Skipped if they were all skipped.
	//
	// Its time runs from when the first sub-step starts to when the last
	// one ends.
	Steps []Step
	// Body is drawn under the step in place of what it prints, such as [Tasks]
	// that run at once. It shows while the step runs, and hides once it's done,
	// unless the user shows it again. If the step fails, or warns of something,
	// it still shows, with the reason under it. A step with sub-steps shows it
	// above them, for as long as they show.
	//
	// The checklist only draws it. The program still passes it messages, and
	// says when the step is done. Keys bound in it work while the cursor is on
	// the step, as in [Checklist.Summary].
	Body bloom.Child
}

// StepInfo is how a step of a [Checklist] is going, as returned by
// [Checklist.Cursor], and as given to what [Checklist.Summary] and
// [Checklist.Detail] set.
type StepInfo struct {
	// Key and Label are the step's, as in [Step].
	Key, Label string
	// State is the step's state. That of a step with sub-steps comes from
	// theirs.
	State StepState
	// Elapsed is how long the step took, or how long it has run so far.
	Elapsed time.Duration
	// Err is why it failed, and Warning what it warned of.
	Err, Warning string
	// Output is what it printed, as returned by [Checklist.Output].
	Output *bloom.Buffer
	// Cursor is set while the cursor shows on the step, which it only does
	// while the checklist has focus. Hovered is set while the pointer is over
	// its row.
	Cursor, Hovered bool
}

// openState is whether a step's output and sub-steps show under it.
type openState uint8

const (
	// openAuto shows or hides them by the step's state: see
	// [Checklist.Expanded].
	openAuto openState = iota
	openShown
	openHidden
)

// step is a [Step] as the checklist keeps it. The checklist keeps all
// steps in one slice, in the order they're drawn, with each step before
// its sub-steps.
type step struct {
	progress

	key, label string
	parent     int // its parent's index, or -1 at the top
	depth      int
	end        int // the index past its last sub-step, at any depth
	last       bool

	body bloom.Child // or nil
	out  *bloom.Buffer
}

// progress is what changes about a step during a run. [Checklist.SetSteps]
// keeps it for a step the checklist already had, and [Checklist.Reset]
// clears it.
type progress struct {
	// state is the step's own state. For a step with sub-steps, it's only
	// ever StepFailed or StepWarned, set when the step itself was failed or
	// warned, or else StepPending. The state of such a step otherwise comes
	// from its sub-steps: see stateOf.
	state          StepState
	started, ended time.Time
	at             bloom.ViewportPos // where its expanded output is scrolled to
	err            string            // why it failed
	warning        string            // what it warned of
	open           openState
}

// notRun is the progress of a step that hasn't run.
var notRun = progress{at: bloom.ViewportEnd}

// group reports whether the step, which is at index i, has sub-steps.
func (s *step) group(i int) bool { return s.end > i+1 }

// filled reports whether the step has something of its own to show under it,
// besides what [Checklist.Detail] makes.
func (s *step) filled() bool {
	return s.body != nil || s.out.Len() > 0 || s.err != "" || s.warning != ""
}

// Checklist shows a list of steps as they run. Each step shows its state,
// how long it took, and what it printed. Its state is pending, running,
// done, warned, failed or skipped. Steps can have sub-steps. Make a
// checklist with [NewChecklist].
//
// The first step that fails stops the checklist: the steps that haven't
// started are skipped, and finished steps stay as they are.
//
//	✓ Checkout             0.6s
//	✓ Install dependencies 8.2s
//	⠴ Run tests             14s
//	  ✓ bloom/layer        3.1s
//	  ⠴ bloom/focus         11s
//	    │ RUN TestFocusRing/wraps
//	  ○ bloom/fx
//	○ Publish
//
// The program runs the steps and reports how each one goes, with
// [Checklist.Start], [Checklist.Done], [Checklist.Warn], [Checklist.Fail]
// and [Checklist.Skip]. It adds what a step prints with [Checklist.Print].
//
// A running step shows the last line it printed. A step that warned shows
// its warning. A failed step shows its last lines and why it failed.
//
// A click on a step, or enter on it while the checklist has focus, shows or
// hides everything it printed, scrolled to the end. On a step with
// sub-steps, it shows or hides the sub-steps. Use [Checklist.Detail] to show
// something else in place of the output, and [Checklist.Summary] to show more
// on a step's own row, such as a progress bar.
//
// A step can have another petal under it while it runs, such as [Tasks] for
// what it does at once: see [Step.Body].
//
// Pass the checklist every message. Its spinners and times move on beats
// shared with the program's other spinners (see [Metronome]).
type Checklist struct {
	beats

	id      bloom.ID
	title   string
	steps   []step
	index   map[string]int
	styles  styled.Styles[ChecklistStyles]
	look    ChecklistLook
	outRows int // 0 to use [ChecklistStyles.Open]
	keys    key.Keys[ChecklistKeyMap]

	focus   *bloom.Focus
	focused bool
	cursor  int // the step under the cursor, or -1 for none
	hovered int // the step under the pointer, or -1 for none

	summary func(s StepInfo) bloom.Child
	detail  func(s StepInfo) bloom.Child
	frame   func() *bloom.Frame // the frame on screen, from the last layout

	now func() time.Time
}

// NewChecklist returns a checklist of steps, all pending, with the default
// styles and keys.
func NewChecklist(steps ...Step) *Checklist {
	c := &Checklist{
		id:      bloom.NewID("checklist"),
		keys:    key.NewKeys(DefaultChecklistKeyMap()),
		cursor:  -1,
		hovered: -1,
		now:     time.Now,
	}
	c.styles = styled.New(func(sc style.Scope) ChecklistStyles { return ChecklistStylesFor(sc, c.look) })
	return c.SetSteps(steps...)
}

// ID returns the checklist's ID. It's the ID of the node in the frame that
// takes focus.
func (c *Checklist) ID() bloom.ID { return c.id }

// SetID sets the checklist's ID, in place of the one [NewChecklist] made.
// Use it to give the checklist an ID the program already has, for example
// one it focuses with [bloom.Focus].
func (c *Checklist) SetID(id bloom.ID) *Checklist { c.id = id; return c }

// Title sets the checklist's title, such as the name of what it runs. The
// title is drawn above the steps, beside the state of the whole checklist.
// With [ChecklistBoxed], both are drawn on the border. An empty title, the
// default, shows neither above the steps, though a boxed checklist still
// shows its state.
func (c *Checklist) Title(title string) *Checklist { c.title = title; return c }

// SetSteps replaces the steps. A step whose key was already in the checklist
// keeps its state, times and output, unless it gained sub-steps or lost all
// of them.
func (c *Checklist) SetSteps(steps ...Step) *Checklist {
	old, oldIndex := c.steps, c.index
	c.steps = make([]step, 0, len(steps))
	c.index = make(map[string]int, len(steps))
	c.add(steps, -1, 0)
	for i := range c.steps {
		s := &c.steps[i]
		j, ok := oldIndex[s.key]
		if !ok || c.index[s.key] != i || old[j].group(j) != s.group(i) {
			continue
		}
		s.progress, s.out = old[j].progress, old[j].out
	}
	c.cursor, c.hovered = min(c.cursor, len(c.steps)-1), -1
	return c
}

// add appends steps to the checklist at depth, as sub-steps of the step at
// index parent. Each step goes before its own sub-steps.
func (c *Checklist) add(steps []Step, parent, depth int) {
	for n, st := range steps {
		k := st.Key
		if k == "" {
			k = st.Label
		}
		i := len(c.steps)
		c.steps = append(c.steps, step{
			key: k, label: st.Label, parent: parent, depth: depth, last: n == len(steps)-1,
			body: st.Body, out: &bloom.Buffer{}, progress: notRun,
		})
		if _, dup := c.index[k]; !dup {
			c.index[k] = i
		}
		c.add(st.Steps, i, depth+1)
		c.steps[i].end = len(c.steps)
	}
}

// Summary sets fn to make what shows on a step's own row, between its label and
// its time. For example, fn can return a progress bar while the step runs, what
// it's waiting for, how it went once it's done, or a button that cancels it.
//
// fn is given how the step is going, and is called each time the checklist is
// drawn. If it returns nil, the row has only the label and the time. A nil fn goes
// back to that for every step.
//
// The summary is one row tall, and gets all of the space that the label and the
// time leave. It starts beside the label. A [bloom.Row] with a [bloom.Space] puts
// it elsewhere, for example beside the time:
//
//	c.Summary(func(s feedback.StepInfo) bloom.Child {
//		if s.State != feedback.StepRunning {
//			return nil
//		}
//		return bloom.Row(bloom.Space(), bloom.Auto(m.cancel[s.Key]))
//	})
//
// The label and the time never give up space for the summary. As the row gets
// narrower, the summary shrinks first, and is left out once it has under 8 cells,
// or less than it needs if that's fewer. For text, use [bloom.TextNode.Truncate],
// so that it's cut with "…" rather than wrapped. To leave out part of a summary
// sooner, such as a button that would be cut, give it a [bloom.Fixed] slot that's
// [bloom.SlotNode.Collapsible].
//
// The fill of the row, while it's under the cursor or the pointer, is drawn behind
// the summary. A click on the summary is a click on the step, unless something in
// the summary handles it, such as a button.
//
// Keys bound in the summary work while the checklist has focus and its cursor is on
// the step. They come before the checklist's own, and help lists them. So every
// step can bind the same key:
//
//	c.Summary(func(s feedback.StepInfo) bloom.Child {
//		if s.State != feedback.StepRunning {
//			return nil // and no key
//		}
//		return bloom.Row(bloom.Fill(m.bar)).Keys(key.Do(m.keys.Cancel, func() tea.Cmd {
//			m.ci.Skip(s.Key)
//			return nil
//		}))
//	})
//
// A button's own key works the same way (see bloom's Root.Key). A summary that's
// left out takes no keys. For a key that works at any width, use
// [Checklist.Cursor].
func (c *Checklist) Summary(fn func(s StepInfo) bloom.Child) *Checklist {
	c.summary = fn
	return c
}

// Detail sets fn to make what shows under an expanded step, in place of the
// viewport of what it printed. For example, fn can return a log viewer with
// a search. A click on a step expands it.
//
// fn is given how the step is going, with what it printed. If it returns nil,
// the step shows the viewport. What it returns is drawn under the step's label
// at its own height, beside the lines that join sub-steps to their step. A
// nil fn goes back to the viewport for every step.
//
// fn is also called to find out whether there's anything to expand, so a step
// it returns something for can be expanded even if it printed nothing. It isn't
// called for a step with a [Step.Body].
//
// Keys bound in what it returns work while the cursor is on the step, as in
// [Checklist.Summary].
func (c *Checklist) Detail(fn func(s StepInfo) bloom.Child) *Checklist {
	c.detail = fn
	return c
}

// Look sets how the checklist is laid out: as a plain list, a tree, or in a
// box. The default is [ChecklistPlain].
func (c *Checklist) Look(l ChecklistLook) *Checklist { c.look = l; c.styles.Reset(); return c }

// OutputRows sets the most rows an expanded step's output takes.
// Longer output scrolls. It overrides [ChecklistStyles.Open], which is
// 12 by default.
func (c *Checklist) OutputRows(n int) *Checklist { c.outRows = n; return c }

// Styles sets how the checklist looks, whatever the theme. It replaces the
// styles of its [Checklist.Look].
func (c *Checklist) Styles(st ChecklistStyles) *Checklist { c.styles.Set(st); return c }

// StylesFunc sets fn to return the checklist's styles, in place of those of
// its [Checklist.Look]. It's called each time the checklist is drawn, with
// the scope of the theme and layer the checklist is drawn on (see
// [bloom.Context.Theme]). If the styles are slow to make, have fn keep them
// until what they're made from changes.
func (c *Checklist) StylesFunc(fn func(sc style.Scope) ChecklistStyles) *Checklist {
	c.styles.Func(fn)
	return c
}

// KeyMap sets the keys the checklist handles while it has focus.
func (c *Checklist) KeyMap(km ChecklistKeyMap) *Checklist { c.keys.Set(km); return c }

// Rebind makes the checklist take its keys from lk, such as the user's
// keymap. They're looked up by the IDs of the bindings in its
// [ChecklistKeyMap].
func (c *Checklist) Rebind(lk key.Lookup) *Checklist { c.keys.Use(lk); return c }

func (c *Checklist) km() *ChecklistKeyMap { return c.keys.Get() }

// Metronome makes the checklist move on m's beats. It then shares beats only
// with the spinners and bars that were also given m, not with the rest of
// the program's. Nil goes back to sharing the program's beats.
func (c *Checklist) Metronome(m *Metronome) *Checklist { c.setMetronome(m); return c }

// FocusFrom makes the checklist take its focus from f, the model's
// focus. The checklist is focused while f holds its ID. Its node also
// becomes focusable, so tab and a click focus it when the program
// uses [bloom.WithFocus].
//
// Without FocusFrom, the checklist keeps its own focus, which only
// [Checklist.Focus] and [Checklist.Blur] change.
func (c *Checklist) FocusFrom(f *bloom.Focus) *Checklist { c.focus = f; return c }

// Focus focuses the checklist. If its cursor isn't on a step yet, the cursor
// goes to the running step, or to the first step if none is running.
func (c *Checklist) Focus() tea.Cmd {
	if c.focus != nil {
		c.focus.Set(c.id)
	}
	c.focused = true
	return nil
}

// Blur takes the focus from the checklist.
func (c *Checklist) Blur() {
	if c.focus != nil && c.focus.Is(c.id) {
		c.focus.Clear()
	}
	c.focused = false
}

// Focused reports whether the checklist has focus.
func (c *Checklist) Focused() bool {
	if c.focus != nil {
		return c.focus.Is(c.id)
	}
	return c.focused
}

// Cursor returns the step under the cursor, and whether there is one. There is
// none only if the checklist has no steps. Use it for a key of the program's own
// that acts on a step, such as one that cancels it. A key bound in what
// [Checklist.Summary] or [Checklist.Detail] returns, or in a [Step.Body], doesn't
// need it.
//
//	key.Do(m.keys.Cancel, func() tea.Cmd {
//		if s, ok := m.ci.Cursor(); ok && s.State == feedback.StepRunning {
//			m.ci.Skip(s.Key)
//		}
//		return nil
//	})
//
// The cursor shows only while the checklist has focus, but keeps its step
// without it.
func (c *Checklist) Cursor() (StepInfo, bool) {
	i := c.cursorAt()
	if i < 0 {
		return StepInfo{}, false
	}
	return c.info(i, c.Focused()), true
}

// info returns how the step at i is going. cursor is set if the cursor shows
// on it.
func (c *Checklist) info(i int, cursor bool) StepInfo {
	s := &c.steps[i]
	took, _ := c.elapsed(i)
	return StepInfo{
		Key: s.key, Label: s.label, State: c.stateOf(i), Elapsed: took, Err: s.err, Warning: s.warning,
		Output: s.out, Cursor: cursor, Hovered: i == c.hovered,
	}
}

// lookup returns the index of the step keyed k.
func (c *Checklist) lookup(k string) (int, bool) {
	i, ok := c.index[k]
	return i, ok
}

// leaves calls fn with each step under the step at i, at any depth, that
// has no sub-steps. If the step at i has none itself, it calls fn with
// that step.
func (c *Checklist) leaves(i int, fn func(s *step)) {
	for j := i; j < c.steps[i].end; j++ {
		if !c.steps[j].group(j) {
			fn(&c.steps[j])
		}
	}
}

// Start starts step k, with its time at zero and its output cleared. It can
// also be called to run a step again.
//
// Starting a step clears any failure or warning set on the steps it's under.
// A step with sub-steps runs when they do, so calling Start on one does
// nothing. Return the command, which moves the step's spinner and time.
func (c *Checklist) Start(k string) tea.Cmd {
	i, ok := c.lookup(k)
	if !ok || c.steps[i].group(i) {
		return nil
	}
	s := &c.steps[i]
	open := s.open
	s.progress = notRun
	s.state, s.started, s.open = StepRunning, c.now(), open
	s.out.Clear()
	for p := s.parent; p >= 0; p = c.steps[p].parent {
		kept := c.steps[p].open
		c.steps[p].progress = notRun
		c.steps[p].open = kept
	}
	return c.metronome().want()
}

// end ends s now, in state st. If s never started, it's also given now as
// its start time.
func (c *Checklist) end(s *step, st StepState) {
	now := c.now()
	if s.started.IsZero() {
		s.started = now
	}
	s.state, s.ended = st, now
}

// Done finishes step k successfully. For a step with sub-steps, it finishes
// each sub-step that hasn't finished.
func (c *Checklist) Done(k string) *Checklist {
	if i, ok := c.lookup(k); ok {
		c.leaves(i, func(s *step) {
			if !s.state.Finished() {
				c.end(s, StepDone)
			}
		})
	}
	return c
}

// Warn finishes step k with a warning, which shows under it, such as "2
// tests skipped". It doesn't stop the checklist.
//
// Warn also adds the warning to a step that's already done, for warnings
// known only after it finishes. It does nothing to a step that failed or was
// skipped. For a step with sub-steps, the warning is set on the step itself,
// and each sub-step that hasn't finished is finished as done.
func (c *Checklist) Warn(k, warning string) *Checklist {
	i, ok := c.lookup(k)
	if !ok {
		return c
	}
	s := &c.steps[i]
	if s.group(i) {
		if st := c.stateOf(i); st == StepFailed || st == StepSkipped {
			return c
		}
		s.state, s.warning = StepWarned, warning
		return c.Done(k)
	}
	switch s.state {
	case StepPending, StepRunning:
		c.end(s, StepWarned)
	case StepDone:
		s.state = StepWarned
	case StepWarned:
	case StepFailed, StepSkipped:
		return c
	}
	s.warning = warning
	return c
}

// Fail fails step k and stops the checklist. The step shows err under it, or
// no reason if err is nil. Every step that hasn't started is skipped, and
// finished steps stay as they are.
//
// A step running beside k keeps running, and the program still has to finish
// it. For a step with sub-steps, the step itself fails, and so do its
// sub-steps that are running.
func (c *Checklist) Fail(k string, err error) *Checklist {
	i, ok := c.lookup(k)
	if !ok {
		return c
	}
	s := &c.steps[i]
	if err != nil {
		s.err = err.Error()
	}
	if s.group(i) {
		s.state = StepFailed
		c.leaves(i, func(l *step) {
			if l.state == StepRunning {
				c.end(l, StepFailed)
			}
		})
	} else {
		c.end(s, StepFailed)
	}
	for j := range c.steps {
		if l := &c.steps[j]; !l.group(j) && l.state == StepPending {
			l.state = StepSkipped
		}
	}
	return c
}

// Skip skips step k, whether it hasn't started or is running. For a step
// with sub-steps, it skips each sub-step that hasn't finished.
func (c *Checklist) Skip(k string) *Checklist {
	if i, ok := c.lookup(k); ok {
		c.leaves(i, func(s *step) {
			switch s.state {
			case StepPending:
				s.state = StepSkipped
			case StepRunning:
				c.end(s, StepSkipped)
			case StepDone, StepWarned, StepFailed, StepSkipped:
			}
		})
	}
	return c
}

// Reset makes every step pending again, so the checklist can run again. It
// clears their times and output. What shows under each step goes back to the
// default described in [Checklist.Expanded].
func (c *Checklist) Reset() *Checklist {
	for i := range c.steps {
		c.steps[i].progress = notRun
		c.steps[i].out.Clear()
	}
	return c
}

// Print adds text, of one line or more, to what step k printed, then ends
// the line. Use it, for example, for each line of a command's output. To
// write a line in parts, write to [Checklist.Output] instead.
//
// The text is written as by [bloom.Buffer.Write]: a carriage return starts
// its line over, as for a progress meter in a terminal. Colors in the text
// show when the step is expanded. They're dropped from the last lines shown
// under a running or failed step.
func (c *Checklist) Print(k, text string) *Checklist {
	if i, ok := c.lookup(k); ok {
		_, _ = c.steps[i].out.WriteString(strings.TrimSuffix(text, "\n") + "\n")
	}
	return c
}

// tail returns the last n lines of what s printed, without their styles and
// with each tab replaced by spaces.
func (s *step) tail(n int) []string {
	from := max(s.out.Len()-n, 0)
	out := make([]string, 0, s.out.Len()-from)
	for j := from; j < s.out.Len(); j++ {
		out = append(out, strings.ReplaceAll(s.out.Text(j), "\t", "    "))
	}
	return out
}

// Output returns what step k printed, or nil for a key the checklist doesn't
// have. The program can write to it as an [io.Writer], or show it elsewhere,
// for example in a viewport of its own. Write to it in Update, as with every
// other change to the checklist. Starting the step or resetting the
// checklist clears it.
func (c *Checklist) Output(k string) *bloom.Buffer {
	if i, ok := c.lookup(k); ok {
		return c.steps[i].out
	}
	return nil
}

// Err returns why step k failed, as given to [Checklist.Fail], or "".
func (c *Checklist) Err(k string) string {
	if i, ok := c.lookup(k); ok {
		return c.steps[i].err
	}
	return ""
}

// Warning returns what step k warned of, as given to [Checklist.Warn], or "".
func (c *Checklist) Warning(k string) string {
	if i, ok := c.lookup(k); ok {
		return c.steps[i].warning
	}
	return ""
}

// State returns the state of step k, or [StepPending] for a key the
// checklist doesn't have. The state of a step with sub-steps comes from
// theirs (see [Step.Steps]).
func (c *Checklist) State(k string) StepState {
	if i, ok := c.lookup(k); ok {
		return c.stateOf(i)
	}
	return StepPending
}

// stateOf returns the state of the step at i. For a step with sub-steps,
// that's the combined state of its sub-steps, unless the step itself failed.
// It's StepWarned if the step itself warned and its sub-steps are done.
func (c *Checklist) stateOf(i int) StepState {
	s := &c.steps[i]
	if !s.group(i) {
		return s.state
	}
	if s.state == StepFailed {
		return StepFailed
	}
	st := c.combine(i+1, s.end)
	if st == StepDone && s.state == StepWarned {
		return StepWarned
	}
	return st
}

// combine returns the combined state of the steps at one depth, starting at
// index from and ending before index to. The state of a step with sub-steps
// comes from theirs.
//
//   - Failed, if any step is.
//   - Running, if any step is, or if some are done and others are pending.
//   - Pending, if any is pending and none is done, or if there are no steps.
//   - Skipped, if all of them are.
//   - Warned, if they have all finished and one warned.
//   - Done otherwise.
func (c *Checklist) combine(from, to int) StepState {
	var running, pending, done, warned, skipped, n int
	for j := from; j < to; j = c.steps[j].end {
		n++
		switch c.stateOf(j) {
		case StepFailed:
			return StepFailed
		case StepRunning:
			running++
		case StepPending:
			pending++
		case StepSkipped:
			skipped++
		case StepDone:
			done++
		case StepWarned:
			done++
			warned++
		}
	}
	switch {
	case running > 0 || (pending > 0 && done > 0):
		return StepRunning
	case n == 0 || pending > 0:
		return StepPending
	case skipped == n:
		return StepSkipped
	case warned > 0:
		return StepWarned
	}
	return StepDone
}

// Status returns the state of the whole checklist. It's worked out from the
// steps in the way a step's state is from its sub-steps (see [Step.Steps]).
func (c *Checklist) Status() StepState { return c.combine(0, len(c.steps)) }

// running reports whether any step is running.
func (c *Checklist) running() bool {
	for i := range c.steps {
		if c.steps[i].state == StepRunning {
			return true
		}
	}
	return false
}

// Stopped reports whether the checklist stopped because a step failed. It's
// true until [Checklist.Reset], or until the failed step is started again.
func (c *Checklist) Stopped() bool {
	for i := range c.steps {
		if c.steps[i].state == StepFailed {
			return true
		}
	}
	return false
}

// Next returns the key of the first step that hasn't started, so the
// program can run steps one after another. It only returns steps without
// sub-steps. It returns false once no step is left to start, or once the
// checklist has stopped.
func (c *Checklist) Next() (string, bool) {
	if c.Stopped() {
		return "", false
	}
	for i := range c.steps {
		if s := &c.steps[i]; !s.group(i) && s.state == StepPending {
			return s.key, true
		}
	}
	return "", false
}

// Elapsed returns how long step k took, or how long it has run so far. For a
// step with sub-steps, that's from when the first one started to when the
// last one ended.
func (c *Checklist) Elapsed(k string) time.Duration {
	if i, ok := c.lookup(k); ok {
		d, _ := c.elapsed(i)
		return d
	}
	return 0
}

// elapsed returns how long the step at i took, and whether it started.
func (c *Checklist) elapsed(i int) (time.Duration, bool) {
	var from, to time.Time
	running := false
	c.leaves(i, func(s *step) {
		if s.started.IsZero() {
			return
		}
		if from.IsZero() || s.started.Before(from) {
			from = s.started
		}
		if s.state == StepRunning {
			running = true
		} else if s.ended.After(to) {
			to = s.ended
		}
	})
	if from.IsZero() {
		return 0, false
	}
	if running || c.stateOf(i) == StepRunning {
		to = c.now()
	}
	return max(to.Sub(from), 0), true
}

// Expand shows or hides what step k printed and its sub-steps, as a click on
// the step does. It overrides what shows by default (see
// [Checklist.Expanded]).
func (c *Checklist) Expand(k string, open bool) *Checklist {
	if i, ok := c.lookup(k); ok {
		c.steps[i].open = pick(open, openShown, openHidden)
	}
	return c
}

// Expanded reports whether what's under step k shows: its output or its
// sub-steps. [Checklist.Expand], [Checklist.Toggle] or a click decides that.
// Until one of them does, it depends on the step's state:
//
//   - A running step shows the last line it printed.
//   - A step that warned shows its warning.
//   - A failed step shows its last lines and why it failed.
//   - A step with a [Step.Body] shows that instead of what it printed.
//   - A step that's pending, done or skipped shows nothing.
//   - A step with sub-steps shows them until it's done. If it warned, they
//     still show, so the one that warned can be seen.
func (c *Checklist) Expanded(k string) bool {
	if i, ok := c.lookup(k); ok {
		return c.opened(i)
	}
	return false
}

// opened reports whether what's under the step at i shows. See
// [Checklist.Expanded].
func (c *Checklist) opened(i int) bool {
	s := &c.steps[i]
	switch s.open {
	case openShown:
		return true
	case openHidden:
		return false
	case openAuto:
	}
	st := c.stateOf(i)
	if s.group(i) {
		return st != StepDone
	}
	return s.filled() && (st == StepRunning || st == StepFailed || st == StepWarned && s.warning != "")
}

// expandable reports whether the step at i has anything under it to show or
// hide: sub-steps, a body, output, why it failed or warned, or what
// [Checklist.Detail] makes.
func (c *Checklist) expandable(i int) bool {
	if i < 0 || i >= len(c.steps) {
		return false
	}
	s := &c.steps[i]
	return s.group(i) || s.filled() || c.own(i, c.Focused() && i == c.cursorAt()) != nil
}

// own returns what shows under the step at i, when it's expanded, in place of
// what it printed: its [Step.Body], or else what [Checklist.Detail] makes. It
// returns nil without either. cursor is whether the cursor shows on the step.
func (c *Checklist) own(i int, cursor bool) bloom.Child {
	if b := c.steps[i].body; b != nil || c.detail == nil {
		return b
	}
	return c.detail(c.info(i, cursor))
}

// Toggle shows what's under step k, or hides it if it shows, as a click on
// the step does. That's its output and its sub-steps.
func (c *Checklist) Toggle(k string) *Checklist {
	if i, ok := c.lookup(k); ok {
		c.toggle(i)
	}
	return c
}

func (c *Checklist) toggle(i int) {
	if c.expandable(i) {
		c.steps[i].open = pick(c.opened(i), openHidden, openShown)
	}
}

// Update handles the checklist's beats, and reports whether it used msg.
// Pass it every message. It ignores key presses, which reach the checklist
// through [bloom.Root.Update] or [Checklist.HandleKey].
func (c *Checklist) Update(msg tea.Msg) (tea.Cmd, bool) {
	if !c.beat(msg) || !c.running() {
		return nil, false
	}
	return c.metronome().want(), true
}

// HandleKey handles the checklist's keys while it has focus, as
// [key.Run] does. Use it in a program that routes keys itself rather
// than with [bloom.Root.Update]. Keys bound in the [Step.Body] of the step
// under the cursor, or in what [Checklist.Summary] or [Checklist.Detail]
// returned for it, come first. They work as they were last drawn.
func (c *Checklist) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !c.Focused() {
		return nil, false
	}
	var hs []key.Handler
	if c.frame != nil {
		hs = c.frame().KeysIn(c.id)
	}
	return key.Run(k, append(hs, c.handlers()...)...)
}
