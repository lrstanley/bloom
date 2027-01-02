// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
)

// Step is a step of [Session.Steps].
type Step struct {
	// Label is what the step does, such as "Build".
	Label string
	// Run does it. Its context is done once the user cancels.
	Run func(ctx context.Context, w *Work) error
}

// Work is how work that's running says how it goes. Its methods can be called from any
// goroutine. Once the work has returned, they do nothing.
type Work struct {
	mu     sync.Mutex
	wake   func() // has the screen call take soon, or nil without a terminal
	waking bool
	over   bool
	news   news
}

// news is what a [Work] said since it was last taken.
type news struct {
	label         string
	warnings      []string
	printed       []byte
	total, done   float64
	counts, moved bool // total and done were set
}

const (
	// wakeAfter is how long a Work collects what it's told before it's drawn.
	wakeAfter = time.Second / 30
	// mostPrinted is how many bytes of what work prints are kept until they're drawn. After
	// that, mostLines is how many lines are, and mostOpen how many bytes of a last line that
	// goes on without an end, because it's drawn on each frame.
	mostPrinted = 1 << 20
	mostLines   = 10_000
	mostOpen    = 4 << 10
	// mostSteps is how many of the steps to come are laid out.
	mostSteps = 50
)

// change runs fn, and has what it changes drawn.
func (w *Work) change(fn func(n *news)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.over {
		return
	}
	fn(&w.news)
	if w.wake != nil && !w.waking {
		w.waking = true
		time.AfterFunc(wakeAfter, w.wake)
	}
}

// take returns what's new. If over is set, nothing is from then on.
func (w *Work) take(over bool) news {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := w.news
	w.news = news{done: n.done} // Add counts on from it
	w.waking, w.over = false, over
	return n
}

// Label changes the label of the work, for example to say how it went.
func (w *Work) Label(text string) { w.change(func(n *news) { n.label = text }) }

// Print prints a line of text. The last one shows under the work while it runs. If the
// work fails, the last few stay on the screen, and otherwise none of them do.
func (w *Work) Print(text string) { _, _ = w.Write([]byte(text + "\n")) }

// Write prints p, as [Work.Print] does, without ending the line. It makes a Work an
// [io.Writer], for the output of a command. It never fails.
func (w *Work) Write(p []byte) (int, error) {
	w.change(func(n *news) {
		n.printed = append(n.printed, p...)
		if over := len(n.printed) - mostPrinted; over > mostPrinted/2 { // not for each write
			kept := n.printed[over:]
			if _, rest, ok := bytes.Cut(kept, []byte("\n")); ok && len(bytes.TrimSpace(rest)) > 0 {
				kept = rest
			}
			n.printed = bytes.Clone(kept)
		}
	})
	return len(p), nil
}

// Warn has the work end with a warning under it, such as "2 tests were skipped", unless
// it fails.
func (w *Work) Warn(text string) {
	w.change(func(n *news) { n.warnings = append(n.warnings, text) })
}

// Total sets how much there is to do, for the bar of a [Session.Progress]. Zero means
// that it isn't known.
func (w *Work) Total(n float64) { w.change(func(s *news) { s.total, s.counts = n, true }) }

// To sets how much is done.
func (w *Work) To(n float64) { w.change(func(s *news) { s.done, s.moved = n, true }) }

// Add adds n to how much is done.
func (w *Work) Add(n float64) { w.change(func(s *news) { s.done += n; s.moved = true }) }

// Spin runs fn, with a spinner beside label. What's left of it is one row, with how long
// it took, and why it failed if it did. With motion reduced, the spinner is a mark that
// stays still.
//
// It returns what fn does. If the user cancels, the context of fn is done, with
// [ErrCanceled] as its cause. Spin then waits for fn to return, unless the user cancels
// again, and returns ErrCanceled. Without a terminal to draw in, only the last row is
// written.
func (s *Session) Spin(ctx context.Context, label string, fn func(ctx context.Context, w *Work) error) error {
	return s.work(ctx, &job{steps: []Step{{Label: label, Run: fn}}})
}

// Progress runs fn, as [Session.Spin] does, with a bar that shows how much of total is
// done. fn moves it with [Work.To] or [Work.Add]. If total is zero, it isn't known, and
// the bar only shows that something goes on.
func (s *Session) Progress(
	ctx context.Context, label string, total float64, fn func(ctx context.Context, w *Work) error,
) error {
	j := &job{steps: []Step{{Label: label, Run: fn}}}
	j.bar = feedback.NewProgress().Total(total).Readouts(feedback.Percent | feedback.ETA)
	return s.work(ctx, j)
}

// Steps runs the steps in order, as [Session.Spin] does, and shows those that are still
// to come under the one that runs. The first one that fails ends them, and Steps returns
// its error.
func (s *Session) Steps(ctx context.Context, steps ...Step) error {
	if len(steps) == 0 {
		return nil
	}
	return s.work(ctx, &job{steps: slices.Clone(steps)})
}

// work runs j.
func (s *Session) work(ctx context.Context, j *job) error {
	if !s.mu.TryLock() {
		return ErrBusy
	}
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	j.s, j.st = s, s.st()
	j.ctx, j.stop = context.WithCancelCause(ctx)
	defer j.stop(nil)
	j.list = feedback.NewChecklist().Summary(j.summary)
	s.space(worked)
	if s.terminal() {
		return s.run(ctx, j)
	}
	for !j.done {
		j.begin(nil)
		s.print(s.render(0, j.finish(j.steps[j.at].Run(j.ctx, j.now))...))
	}
	return j.err
}

// job is the work of a [Session.Steps], or of another method as its only step.
type job struct {
	s    *Session
	st   *Styles
	ctx  context.Context // that of the steps
	stop context.CancelCauseFunc

	steps     []Step
	at        int   // the step that runs
	now       *Work // what it says
	warnings  []string
	canceling bool // the user canceled
	done      bool
	err       error

	list *feedback.Checklist // the step that runs, and those after it
	bar  *feedback.Progress  // or nil
}

// ranMsg says that a step returned.
type ranMsg struct{ err error }

// newsMsg says that the running step has news.
type newsMsg struct{ of *Work }

// key returns the key of the step that runs in the list.
func (j *job) key() string { return strconv.Itoa(j.at) }

// listed returns n steps for a list, or fewer if there aren't as many, from position i on.
func (j *job) listed(i, n int) []feedback.Step {
	end := min(i+n, len(j.steps))
	out := make([]feedback.Step, 0, end-i)
	for ; i < end; i++ {
		out = append(out, feedback.Step{Key: strconv.Itoa(i), Label: j.steps[i].Label})
	}
	return out
}

// begin starts the next step. wake is called for a Work that has news, unless it's nil.
func (j *job) begin(wake func(w *Work)) tea.Cmd {
	w, shown := &Work{}, 1
	if wake != nil {
		w.wake, shown = func() { wake(w) }, mostSteps
	}
	if j.now != nil {
		j.at++
	}
	j.now, j.warnings = w, nil
	j.list.SetSteps(j.listed(j.at, shown)...)
	cmd := j.list.Start(j.key())
	if j.bar == nil {
		return cmd
	}
	return tea.Batch(cmd, j.bar.Start())
}

// tell shows what the running step said.
func (j *job) tell(n news) tea.Cmd {
	if n.label != "" {
		j.steps[j.at].Label = n.label
		j.list.SetSteps(j.listed(j.at, mostSteps)...)
	}
	j.warnings = append(j.warnings, n.warnings...)
	if len(n.printed) > 0 {
		out := j.list.Output(j.key())
		_, _ = out.Write(n.printed) // it never fails
		if over := out.Len() - mostLines; over > 0 {
			out.Delete(bloom.Pos{}, bloom.Pos{Line: over})
		}
		last := out.Len() - 1
		unended := j.s.terminal() && !bytes.HasSuffix(n.printed, []byte("\n"))
		if over := len(out.Text(last)) - mostOpen; unended && over > 0 {
			out.Delete(bloom.Pos{Line: last}, bloom.Pos{Line: last, Col: over})
		}
	}
	if j.bar == nil {
		return nil
	}
	if n.counts {
		j.bar.Total(n.total)
	}
	if n.moved {
		return j.bar.To(n.done)
	}
	return nil
}

// finish ends the step that runs, which returned err, and returns what stays on the
// screen. The job is done if it was the last step, or if it didn't go well.
func (j *job) finish(err error) []bloom.Child {
	j.tell(j.now.take(true))
	k, rest := j.key(), j.at+1
	var below []bloom.Child
	switch stopped := j.ctx.Err() != nil; {
	case err != nil && stopped:
		j.list.Skip(k)
	case err != nil:
		j.list.Fail(k, err)
		below = j.failure(k, err)
	case len(j.warnings) > 0:
		warning := strings.Join(j.warnings, "\n")
		j.list.Warn(k, warning)
		below = j.st.below(warning, j.st.Warning)
	default:
		j.list.Done(k)
	}
	if j.err = context.Cause(j.ctx); j.err == nil { // it wasn't stopped
		j.err = err
	}
	j.done = j.err != nil || rest == len(j.steps)

	j.list.Expand(k, false).SetSteps(j.listed(j.at, 1)...)
	rows := append([]bloom.Child{j.st.work(j.list, j.s.cols)}, below...)
	if j.done && rest < len(j.steps) {
		skipped := feedback.NewChecklist(j.listed(rest, len(j.steps))...)
		for i := rest; i < len(j.steps); i++ {
			skipped.Skip(strconv.Itoa(i))
		}
		rows = append(rows, j.st.work(skipped, j.s.cols))
	}
	return rows
}

// failure returns the rows under a step that failed: the last ones it printed, and why it
// failed.
func (j *job) failure(k string, err error) []bloom.Child {
	out := j.list.Output(k)
	to := out.Len()
	for to > 0 && strings.TrimSpace(out.Text(to-1)) == "" {
		to--
	}
	from := 0
	if j.s.terminal() {
		from = max(to-j.st.Tail, 0)
	}
	var rows []bloom.Child
	for i := from; i < to; i++ {
		rows = append(rows, j.st.below(out.Text(i), j.st.Output)...)
	}
	return append(rows, j.st.below(err.Error(), j.st.Error)...)
}

// summary returns what's beside the label of a step: the bar, or that it's canceled.
func (j *job) summary(info feedback.StepInfo) bloom.Child {
	switch {
	case info.Key != j.key():
		return nil
	case info.State == feedback.StepSkipped:
		return bloom.Text(j.st.CanceledWord).Style(j.st.CanceledText).Truncate()
	case info.State != feedback.StepRunning:
		return nil
	case j.canceling:
		return bloom.Text(j.st.Canceling).Style(j.st.CanceledText).Truncate()
	case j.bar != nil:
		return bloom.Row(bloom.Fill(j.bar).Max(j.st.BarWidth + readoutWidth))
	}
	return nil
}

// readoutWidth is how many cells the percent and the time left take after a bar.
const readoutWidth = 14

// next starts the next step on p's screen.
func (j *job) next(p *program) (started, ran tea.Cmd) {
	started = j.begin(func(w *Work) { p.send(newsMsg{w}) })
	fn, w := j.steps[j.at].Run, j.now
	return started, func() tea.Msg { return ranMsg{fn(j.ctx, w)} }
}

// start implements [screen].
func (j *job) start(p *program) tea.Cmd {
	p.focus.Set(askID)
	return tea.Batch(j.next(p))
}

// update implements [screen].
func (j *job) update(p *program, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case newsMsg:
		if msg.of != j.now {
			return nil
		}
		return j.tell(j.now.take(false))
	case ranMsg:
		left := j.finish(msg.err)
		if j.done {
			return p.end(j.err, left...)
		}
		text := j.s.renderBy(p.method, j.s.cols, left...)
		started, ran := j.next(p)
		// The next step runs once this one is written, so that they stay in order.
		return tea.Batch(started, tea.Sequence(tea.Println(text), ran))
	}
	cmd, _ := j.list.Update(msg)
	if j.bar == nil {
		return cmd
	}
	bar, _ := j.bar.Update(msg)
	return tea.Batch(cmd, bar)
}

// layout implements [screen].
func (j *job) layout(p *program, w, h int) bloom.Child {
	child := j.st.work(j.list, w)
	rows := bloom.Measure(w, 0, child).H
	hidden := max(len(j.steps)-j.at-mostSteps, 0)
	out := []bloom.Child{bloom.Auto(child)}
	if (rows > h || hidden > 0) && h > 1 {
		shown := min(rows, h-1)
		more := bloom.Text("… " + strconv.Itoa(rows-shown+hidden) + " " + j.st.More).Style(j.st.Help)
		out = []bloom.Child{bloom.Fixed(shown, child), bloom.Fixed(1, j.st.work(bloom.Row(bloom.Auto(more)), w))}
	}
	return bloom.Column(bloom.Auto(bloom.Column(out...))).ID(askID).Focusable().Keys(p.cancels()...)
}

// cancel implements [screen]. The first time, it asks the step that runs to stop. After
// that, it doesn't wait for it.
func (j *job) cancel(p *program, err error) tea.Cmd {
	if !errors.Is(err, ErrCanceled) { // the caller's context is done, and so is the step's
		return nil
	}
	if j.canceling {
		return p.end(ErrCanceled, j.finish(err)...)
	}
	j.canceling = true
	j.stop(ErrCanceled)
	return nil
}
