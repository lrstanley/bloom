// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// TaskState is where a task of [Tasks] stands.
type TaskState uint8

// Task states.
const (
	// TaskWaiting hasn't started: ○.
	TaskWaiting TaskState = iota
	// TaskRunning is under way: it shows a spinner and its bar.
	TaskRunning
	// TaskDone finished as it should: ✓.
	TaskDone
	// TaskFailed didn't finish: ✗. The other tasks go on.
	TaskFailed

	numTaskStates = iota
)

var taskStateNames = [numTaskStates]string{"waiting", "running", "done", "failed"} //nolint:goconst // each type names its own states.

// String returns the state's name, such as "running".
func (s TaskState) String() string {
	if int(s) < len(taskStateNames) {
		return taskStateNames[s]
	}
	return "state(" + strconv.Itoa(int(s)) + ")"
}

// Finished reports whether a task in state s has ended: it's done or failed.
func (s TaskState) Finished() bool { return s == TaskDone || s == TaskFailed }

// Task is one of the tasks that [Tasks] shows, as given to [NewTasks],
// [Tasks.SetTasks] and [Tasks.Append].
type Task struct {
	// Key identifies the task in calls such as [Tasks.Start]. It must be
	// unique. If it's empty, Name is used.
	Key string
	// Name is what the task is, such as "build". Note goes after it, muted,
	// such as "linux/amd64".
	Name, Note string
	// Total is how much there is to do, such as a file's size in bytes. Zero
	// means that it isn't known, or not yet: see [Tasks.SetTotal].
	Total float64
}

// TaskInfo is how a task is going, as returned by [Tasks.Task] and
// [Tasks.Overall], and as given to [TaskColumn.Text].
type TaskInfo struct {
	Task

	State TaskState
	// Value is how much is done.
	Value float64
	// Rate is how much is being done a second, and ETA is the time left at
	// that rate. Each is 0 while it isn't known.
	Rate float64
	ETA  time.Duration
	// Elapsed is how long the task took, or how long it has run so far.
	Elapsed time.Duration
	// Err is why it failed.
	Err string
}

// task is a [Task] as [Tasks] keeps it.
type task struct {
	Task

	width int       // of the name and the note
	bar   *Progress // how much is done, how fast, and the fill as it springs

	state          TaskState
	started, ended time.Time // zero if it never started, or hasn't ended
	err            string
}

// Tasks shows many tasks that run at once, one to a row, with how all of them
// together are going underneath. Each row has a spinner, a bar, and columns
// such as the percent, the rate and the time left. The columns line up. Make
// one with [NewTasks].
//
//	✓ base  alpine:3.20      3.4 MB  in 0.8s
//	⠴ build  linux/amd64     ██████████▊░░░  72% 11 MB/s   eta 3s    32 MB/45 MB
//	⠴ assets  web/dist       ▋░░░░░░░░░░░░░   5% 1.1 MB/s  eta 16s  0.9 MB/18 MB
//	✗ sha256:9c1f…e07        digest mismatch, expected 4be2…a1d  retry
//	○ push                   waiting
//	──────────────────────────────────────────────────────────────────────────
//	Σ total                  ███████▋░░░░░░  54% 12 MB/s   eta 9s   95 MB/193 MB
//
// The program runs the tasks and reports how each one goes, with
// [Tasks.Start], [Tasks.To] or [Tasks.Add], and [Tasks.Done] or [Tasks.Fail].
// A task that's done shows only how much it was and how long it took. One that
// fails stays where it is, with why. It doesn't stop the others. With
// [Tasks.OnRetry], the user can run it again.
//
// The last row is named "total". [Tasks.OverallLabel] renames it, or leaves it
// out, with the line above it, if it's given an empty name.
//
// For steps that run one after another, and that print output, use a
// [Checklist] instead. To show tasks under one of its steps, set [Step.Body].
//
// It fills the width it's given. If that's too narrow for its columns, it drops
// those at the end first. If there isn't room for every task, those that failed
// or are running show first, and a line counts the rest.
//
// Pass it every message. Everything in it moves together, on beats shared with
// the program's other spinners (see [Metronome]).
type Tasks struct {
	beats

	id      bloom.ID
	title   string
	header  string // the title of the column of names, or "" for no headers
	overall string // the name of the last row, or "" for none
	boxed   bool
	rows    int // the most rows of tasks, or 0 for no limit

	tasks []*task
	index map[string]int
	sum   *Progress // how all of them together are going
	// counts is whether sum counts the tasks that are done, rather than adding
	// up how much of each is, because none of them has a total.
	counts bool

	styles  styled.Styles[TasksStyles]
	look    TasksLook
	tones   []style.Tone
	columns []TaskColumn // nil to use [TasksStyles.Columns]
	unit    func(float64) string
	keys    key.Keys[TasksKeyMap]

	focus   *bloom.Focus
	focused bool
	cursor  string // the failed task that the keys act on
	hovered string // the failed task whose retry is under the pointer
	onRetry func(k string) tea.Cmd
	method  ansi.Method // how the terminal measures text, as of the last layout

	// frames moves the fills of all bars at once, so that many tasks aren't
	// drawn more often than one.
	frames anim.Ticker
	now    func() time.Time
}

// NewTasks returns tasks that are all waiting, with the default styles, columns
// and keys.
func NewTasks(tasks ...Task) *Tasks {
	t := &Tasks{
		id:      bloom.NewID("tasks"),
		overall: "total",
		keys:    key.NewKeys(DefaultTasksKeyMap()),
		now:     time.Now,
	}
	t.frames = anim.NewTicker(anim.Clock(func() time.Time { return t.now() }))
	t.sum = t.newBar()
	t.styles = styled.New(func(sc style.Scope) TasksStyles { return TasksStylesFor(sc, t.look, t.tones...) })
	return t.SetTasks(tasks...)
}

// newBar returns a bar that shares the clock and the unit of t.
func (t *Tasks) newBar() *Progress {
	p := NewProgress().Total(0).Readouts(0).Unit(t.unit)
	p.now = func() time.Time { return t.now() }
	return p
}

// ID returns the ID of the tasks' node in the frame, which takes focus.
func (t *Tasks) ID() bloom.ID { return t.id }

// SetID replaces the ID that [NewTasks] made, for example to focus the tasks by
// an ID that the program knows.
func (t *Tasks) SetID(id bloom.ID) *Tasks { t.id = id; return t }

// Title sets the title drawn above the tasks, such as "Pulling 7 layers",
// beside how many tasks are in each state. With [Tasks.Boxed], both are on the
// border. An empty title, the default, shows neither above the tasks, though a
// box still has the counts.
func (t *Tasks) Title(title string) *Tasks { t.title = title; return t }

// Header sets the title of the column of names, such as "LAYER", and shows a
// row with the titles of all columns. Empty, the default, shows no such row.
func (t *Tasks) Header(name string) *Tasks { t.header = name; return t }

// OverallLabel sets the name of the last row, which shows how all tasks
// together are going (see [Tasks.Overall]). The default is "total". Empty
// leaves the row out.
func (t *Tasks) OverallLabel(label string) *Tasks { t.overall = label; return t }

// Boxed sets whether the tasks are in a box. It also applies to styles set with
// [Tasks.Styles] and [Tasks.StylesFunc].
func (t *Tasks) Boxed(enabled bool) *Tasks { t.boxed = enabled; return t }

// MaxRows limits how many rows the tasks take, without the title, the headers
// and the last row. Zero, the default, sets no limit. There are never more rows
// than there's height for.
//
// If there are more tasks than that, those that failed show first, then those
// that run, then those that wait, and then those done last. They stay in their
// order. The last of the rows counts the others.
func (t *Tasks) MaxRows(n int) *Tasks { t.rows = max(n, 0); return t }

// Unit sets the function that formats amounts, such as [Bytes]. The default is
// [Number].
func (t *Tasks) Unit(fn func(float64) string) *Tasks {
	t.unit = fn
	for _, tk := range t.tasks {
		tk.bar.Unit(fn)
	}
	t.addUp()
	return t
}

// Columns sets what each row shows after the name, in place of the columns of
// its [Tasks.Look]. If they don't fit, those at the end are dropped first. With
// no columns, it goes back to those of the look.
//
//	m.pull.Columns(feedback.ColumnBar, feedback.ColumnPercent, feedback.ColumnElapsed)
func (t *Tasks) Columns(columns ...TaskColumn) *Tasks { t.columns = columns; return t }

// Look sets how the bars are drawn, or leaves them out. The default is
// [TasksBlock].
func (t *Tasks) Look(l TasksLook) *Tasks { t.look = l; return t.restyle() }

// Tone sets the tone of the spinners and the bars. Given more than one, the
// bars have a gradient of them. The default is [style.Primary].
func (t *Tasks) Tone(tones ...style.Tone) *Tasks { t.tones = tones; return t.restyle() }

func (t *Tasks) restyle() *Tasks { t.styles.Reset(); return t }

// Styles sets how the tasks look, whatever the theme. It replaces the styles of
// their [Tasks.Look] and [Tasks.Tone].
func (t *Tasks) Styles(st TasksStyles) *Tasks { t.styles.Set(st); return t }

// StylesFunc sets fn to return the tasks' styles, in place of those of their
// [Tasks.Look] and [Tasks.Tone]. fn runs each time they're drawn, with the scope
// of the theme and layer they're drawn on (see [bloom.Context.Theme]).
func (t *Tasks) StylesFunc(fn func(sc style.Scope) TasksStyles) *Tasks {
	t.styles.Func(fn)
	return t
}

// Metronome makes the tasks move on m's beats, apart from the rest of the
// program's spinners. Nil goes back to sharing the program's beats.
func (t *Tasks) Metronome(m *Metronome) *Tasks { t.setMetronome(m); return t }

// OnRetry sets fn to run when the user asks to run a task that failed again,
// with a click on "retry" in its row, or with a key while the tasks have focus.
// fn is given the task's key. It usually calls [Tasks.Start], and returns that
// command along with the one that runs the task. Without OnRetry, a task that
// failed can't be retried, and the tasks take no focus.
func (t *Tasks) OnRetry(fn func(k string) tea.Cmd) *Tasks { t.onRetry = fn; return t }

// KeyMap sets the keys the tasks handle while they have focus.
func (t *Tasks) KeyMap(km TasksKeyMap) *Tasks { t.keys.Set(km); return t }

// Rebind makes the tasks take their keys from lk, such as the user's keymap, by
// the IDs of their [TasksKeyMap].
func (t *Tasks) Rebind(lk key.Lookup) *Tasks { t.keys.Use(lk); return t }

// FocusFrom makes the tasks take their focus from f, the model's focus. With
// [bloom.WithFocus], the tab key and a click then focus them, while there's a
// task to retry (see [Tasks.OnRetry]).
//
// Without FocusFrom, the tasks keep their own focus, which only [Tasks.Focus]
// and [Tasks.Blur] change.
func (t *Tasks) FocusFrom(f *bloom.Focus) *Tasks { t.focus = f; return t }

// Focus focuses the tasks.
func (t *Tasks) Focus() tea.Cmd {
	if t.focus != nil {
		t.focus.Set(t.id)
	}
	t.focused = true
	return nil
}

// Blur takes the focus from the tasks.
func (t *Tasks) Blur() {
	if t.focus != nil && t.focus.Is(t.id) {
		t.focus.Clear()
	}
	t.focused = false
}

// Focused reports whether the tasks have focus.
func (t *Tasks) Focused() bool {
	if t.focus != nil {
		return t.focus.Is(t.id)
	}
	return t.focused
}

// SetTasks replaces the tasks. A task whose key was already there keeps its
// state, how much is done, and its times.
func (t *Tasks) SetTasks(tasks ...Task) *Tasks {
	old := make(map[string]*task, len(t.tasks))
	for _, tk := range t.tasks {
		old[tk.Key] = tk
	}
	t.tasks, t.index = make([]*task, 0, len(tasks)), make(map[string]int, len(tasks))
	t.add(tasks, old)
	return t
}

// Append adds tasks after the others, for example as they're found. One whose
// key is already there is skipped.
func (t *Tasks) Append(tasks ...Task) *Tasks {
	t.add(tasks, nil)
	return t
}

// add appends tasks. Those whose key is in old go on from there.
func (t *Tasks) add(tasks []Task, old map[string]*task) {
	for _, in := range tasks {
		if in.Key == "" {
			in.Key = in.Name
		}
		if _, dup := t.index[in.Key]; dup {
			continue
		}
		tk := old[in.Key]
		if tk == nil {
			tk = &task{bar: t.newBar()}
		}
		total := max(in.Total, 0)
		if tk.Total != total && !tk.state.Finished() {
			tk.bar.Total(total)
		}
		tk.Task = in
		tk.Total = total
		tk.width = t.nameWidth(in.Name, in.Note)
		t.index[in.Key] = len(t.tasks)
		t.tasks = append(t.tasks, tk)
	}
	t.addUp()
	t.sum.fill.Set(t.sum.Fraction())
}

// nameGap is the number of cells between a task's name and its note.
const nameGap = 2

func (t *Tasks) nameWidth(name, note string) int {
	w := t.method.StringWidth(name)
	if note != "" {
		w += nameGap + t.method.StringWidth(note)
	}
	return w
}

func (t *Tasks) lookup(k string) *task {
	if i, ok := t.index[k]; ok {
		return t.tasks[i]
	}
	return nil
}

// Start starts task k, with nothing done and its time at zero. Call it again to
// retry the task. Return the command, which moves the spinner, the bar and the
// times.
func (t *Tasks) Start(k string) tea.Cmd {
	tk := t.lookup(k)
	if tk == nil {
		return nil
	}
	t.start(tk)
	return t.changed(tk)
}

func (t *Tasks) start(tk *task) {
	tk.state, tk.started, tk.ended, tk.err = TaskRunning, t.now(), time.Time{}, ""
	tk.bar.Total(tk.Total).Set(0)
	tk.bar.begin()
	if t.sum.started.IsZero() {
		t.sum.begin()
	}
}

// To sets how much of task k is done to n, and its bar springs there. It starts
// a task that's waiting, and does nothing to one that has finished. Return the
// command, which moves the bar.
//
// A task whose bar is full isn't done until [Tasks.Done] says so, because
// something can be left to do, such as to check a download.
func (t *Tasks) To(k string, n float64) tea.Cmd {
	tk := t.lookup(k)
	if tk == nil || tk.state.Finished() {
		return nil
	}
	if tk.state == TaskWaiting {
		t.start(tk)
	}
	tk.bar.move(n)
	return t.changed(tk)
}

// Add adds n to how much of task k is done, as [Tasks.To] does.
func (t *Tasks) Add(k string, n float64) tea.Cmd {
	if tk := t.lookup(k); tk != nil {
		return t.To(k, tk.bar.value+n)
	}
	return nil
}

// SetTotal sets how much there is to do in task k, for example once a server
// says how large a file is. While it's zero, the total isn't known, and a band
// of light sweeps across the task's bar. Return the command, which moves the
// bars.
func (t *Tasks) SetTotal(k string, n float64) tea.Cmd {
	tk := t.lookup(k)
	if tk == nil || tk.state.Finished() {
		return nil
	}
	tk.Total = max(n, 0)
	tk.bar.total = tk.Total
	tk.bar.move(tk.bar.value)
	return t.changed(tk)
}

// SetNote sets the note after the name of task k, for example to say what it's
// doing now.
func (t *Tasks) SetNote(k, note string) *Tasks {
	if tk := t.lookup(k); tk != nil {
		tk.Note, tk.width = note, t.nameWidth(tk.Name, note)
	}
	return t
}

// Done finishes task k as it should, with all of it done. It does nothing to a
// task that has finished. Return the command, which moves the bar of the last
// row.
func (t *Tasks) Done(k string) tea.Cmd {
	tk := t.lookup(k)
	if tk == nil || tk.state.Finished() {
		return nil
	}
	tk.state, tk.ended = TaskDone, t.now()
	if tk.bar.Known() {
		tk.bar.move(tk.bar.total)
	}
	return t.changed(tk)
}

// Fail finishes task k as failed. Its row shows err in place of its bar, or only
// that it failed if err is nil. The other tasks go on. A task that was done can
// still fail, for example if a later check finds that it's broken. Return the
// command, as for [Tasks.Done].
func (t *Tasks) Fail(k string, err error) tea.Cmd {
	tk := t.lookup(k)
	if tk == nil {
		return nil
	}
	tk.err = TaskFailed.String()
	if err != nil {
		tk.err = err.Error()
	}
	if tk.state != TaskFailed {
		tk.state, tk.ended = TaskFailed, t.now()
	}
	return t.changed(tk)
}

// Reset makes every task wait again, with nothing done.
func (t *Tasks) Reset() *Tasks {
	for _, tk := range t.tasks {
		tk.state, tk.started, tk.ended, tk.err = TaskWaiting, time.Time{}, time.Time{}, ""
		tk.bar = t.newBar().Total(tk.Total)
	}
	t.sum = t.newBar()
	t.addUp()
	return t
}

// addUp works out how all tasks together are going. That's how much of each is
// done, out of all of their totals. It isn't known until every total is, but a
// task that's done without one counts as whatever it did. If no task has a
// total, it's how many of them are done.
func (t *Tasks) addUp() {
	var total, value float64
	var done int
	known, counts := true, true
	for _, tk := range t.tasks {
		if tk.state == TaskDone {
			done++
		}
		value += tk.bar.value
		switch {
		case tk.bar.Known():
			counts = false
			total += tk.bar.total
		case tk.state == TaskDone:
			total += tk.bar.value
		default:
			known = false
		}
	}
	if t.counts = counts; counts {
		known, total, value = true, float64(len(t.tasks)), float64(done)
	}
	unit := t.unit
	if counts {
		unit = nil // whatever unit the tasks have, this is a number of them
	}
	t.sum.Unit(unit).total = pick(known, total, 0)
	t.sum.move(value)
}

// changed updates the last row after a change to tk, and moves both of their
// fills to where they belong. It returns the command that keeps them and the
// spinners moving.
func (t *Tasks) changed(tk *task) tea.Cmd {
	t.addUp()
	st := t.styles.Get()
	now := t.now()
	if tk.bar.springs(&st.Bar) {
		tk.bar.fill.SetTarget(tk.bar.Fraction(), now)
	}
	if t.sum.springs(&st.OverallBar) {
		t.sum.fill.SetTarget(t.sum.Fraction(), now)
	}
	var cmds [2]tea.Cmd
	if t.moving() {
		cmds[0] = t.frames.Start()
	}
	if t.running() {
		cmds[1] = t.metronome().want()
	}
	return tea.Batch(cmds[:]...)
}

// moving reports whether the fill of any bar is moving.
func (t *Tasks) moving() bool {
	if t.sum.fill.Animating() {
		return true
	}
	for _, tk := range t.tasks {
		if tk.bar.fill.Animating() {
			return true
		}
	}
	return false
}

// advance moves every fill to where it should be now, and reports whether any
// has further to go.
func (t *Tasks) advance() bool {
	now := t.now()
	more := t.sum.fill.Advance(now)
	for _, tk := range t.tasks {
		more = tk.bar.fill.Advance(now) || more
	}
	return more
}

// running reports whether any task is running.
func (t *Tasks) running() bool { return t.count()[TaskRunning] > 0 }

// tally is how many tasks are in each state.
type tally [numTaskStates]int

// count returns how many of the tasks are in each state.
func (t *Tasks) count() (n tally) {
	for _, tk := range t.tasks {
		n[tk.state]++
	}
	return n
}

// Count returns how many tasks are in state st.
func (t *Tasks) Count(st TaskState) int {
	if int(st) >= numTaskStates {
		return 0
	}
	return t.count()[st]
}

// Status returns the state of all tasks together:
//
//   - Running, if any task is, or if some have finished and others wait.
//   - Waiting, if none has started, or if there are none.
//   - Failed, if all have finished and any failed.
//   - Done, if all are.
func (t *Tasks) Status() TaskState { return t.count().status() }

func (n tally) status() TaskState {
	finished := n[TaskDone] + n[TaskFailed]
	switch {
	case n[TaskRunning] > 0 || n[TaskWaiting] > 0 && finished > 0:
		return TaskRunning
	case finished == 0:
		return TaskWaiting
	case n[TaskFailed] > 0:
		return TaskFailed
	}
	return TaskDone
}

// Task returns how task k is going, and whether there is such a task.
func (t *Tasks) Task(k string) (TaskInfo, bool) {
	tk := t.lookup(k)
	if tk == nil {
		return TaskInfo{}, false
	}
	return t.info(tk), true
}

func (t *Tasks) info(tk *task) TaskInfo {
	in := TaskInfo{Task: tk.Task, State: tk.state, Value: tk.bar.value, Elapsed: t.elapsed(tk), Err: tk.err}
	in.pace(tk.bar)
	return in
}

// pace sets the rate and the time left to those of p, if it's running.
func (in *TaskInfo) pace(p *Progress) {
	if in.State != TaskRunning {
		return
	}
	in.Rate, _ = p.Rate()
	in.ETA, _ = p.ETA()
}

// elapsed returns how long tk took, or how long it has run so far.
func (t *Tasks) elapsed(tk *task) time.Duration {
	switch {
	case tk.started.IsZero():
		return 0
	case tk.ended.IsZero():
		return t.now().Sub(tk.started)
	}
	return max(tk.ended.Sub(tk.started), 0)
}

// Overall returns how all tasks together are going, as the last row shows. It
// adds up how much of each is done, out of all of their totals, so they should
// share a unit. Its Total is 0 until every task that isn't done has one. If none
// has a total, it counts the tasks that are done.
//
// A task that failed counts as what it had done. Unless that was all of it, the
// whole isn't done until it's retried, and the time left includes the rest of it.
func (t *Tasks) Overall() TaskInfo {
	in := TaskInfo{
		Name: t.overall, Total: t.sum.total,
		State: t.Status(), Value: t.sum.value, Elapsed: t.took(),
	}
	in.pace(t.sum)
	return in
}

// took returns the time from when the first task started to when the last one
// ended, or to now if not all have.
func (t *Tasks) took() time.Duration {
	var from, to time.Time
	for _, tk := range t.tasks {
		if !tk.started.IsZero() && (from.IsZero() || tk.started.Before(from)) {
			from = tk.started
		}
		if tk.ended.After(to) {
			to = tk.ended
		}
	}
	if from.IsZero() {
		return 0
	}
	if t.Status() == TaskRunning {
		to = t.now()
	}
	return max(to.Sub(from), 0)
}

// Update handles the messages that move the tasks, and reports whether it used
// msg. Pass it every message. It ignores key presses, which reach the tasks
// through [bloom.Root.Update] or [Tasks.HandleKey].
func (t *Tasks) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg.(type) {
	case anim.FrameMsg:
		was := t.frames.Animating()
		cmd := t.frames.Update(msg)
		if cmd == nil && was == t.frames.Animating() {
			return nil, false // it's something else's frame
		}
		if !t.advance() {
			t.frames.Stop()
			return nil, true
		}
		return cmd, true
	case tea.FocusMsg, tea.BlurMsg:
		t.frames.Update(msg)
	}
	if !t.beat(msg) || !t.running() {
		return nil, false
	}
	return t.metronome().want(), true
}

// HandleKey handles the tasks' keys while they have focus, as [key.Run] does.
// Use it in a program that routes keys itself rather than with
// [bloom.Root.Update].
func (t *Tasks) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !t.Focused() || t.onRetry == nil {
		return nil, false
	}
	return key.Run(k, t.handlers()...)
}
