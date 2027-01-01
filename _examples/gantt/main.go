// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command gantt is the roadmap of a release, with what's done of each task and what it waits
// for. The thin lines are when the tasks were first planned.
//
// Drag a bar to other days, or one of its ends to make it longer or shorter. A toast says when
// the task is now, or warns that it starts before what it waits for is done. u takes it back.
// Enter or a double click opens the details of a task beside the chart, which then follow the
// cursor.
//
// The names of the scales at the top zoom, and so does ctrl with the wheel. A drag between the
// bars goes through time, and so does shift with the wheel.
//
// Keys: up and down (or k and j) move the cursor, left and right (or h and l) go through time,
// and + and - zoom. Shift with left and right moves the task, and alt with them moves its end.
// t goes to today, v changes the look, u takes back the last move, and q quits.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/theme"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart/gantt"
	"bloomfx.dev/petals/collection/kv"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/feedback/toast"
	"bloomfx.dev/petals/help"
	"bloomfx.dev/petals/overlay/sheet"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// keys are the app's bindings.
type keys struct {
	Look, Undo, Quit, Exit key.Binding
}

func defaultKeys() keys {
	return keys{
		Look: key.New("app.look", "look", "v"),
		Undo: key.New("app.undo", "undo", "u"),
		Quit: key.New("app.quit", "quit", "q"),
		Exit: key.New("app.exit", "quit", "ctrl+c").WithPriority().WithHidden(),
	}
}

var _ = key.Register(defaultKeys())

// dates is how a day is written.
const dates = "Mon, Jan 2"

type model struct {
	ui    *bloom.Root
	focus bloom.Focus
	theme *style.Theme
	keys  keys

	plan    *gantt.Model
	details *sheet.Sheet
	fields  *kv.Model
	done    *feedback.Progress
	toasts  *toast.Stack
	bar     *help.Bar

	look  gantt.Look
	moves []gantt.RescheduleMsg // those to take back, the newest last
}

func newModel() *model {
	t := theme.New(tint.TintTokyoNight, colorprofile.TrueColor)
	m := &model{theme: t, keys: defaultKeys()}
	m.ui = bloom.New(bloom.WithTheme(t), bloom.WithFocus(&m.focus), bloom.WithTooltips(bloom.Tooltips{}))
	m.plan = gantt.New(roadmap()...).Title("Platform v2").Movable(true).Clock(today).FocusFrom(&m.focus).
		OnReschedule(m.moved).
		OnMove(func(e gantt.MoveMsg) tea.Cmd { return m.show(e.Task) }).
		OnActivate(func(e gantt.ActivateMsg) tea.Cmd { return tea.Batch(m.show(e.Task), m.details.Open()) })
	m.details = sheet.New("").Modal(false).Focus(&m.focus)
	m.fields = kv.New().Copyable(false)
	m.done = feedback.NewProgress().Total(1)
	m.toasts = toast.New(m.ui).Focus(&m.focus)
	m.bar = help.NewBar(m.ui)
	m.focus.Set(m.plan.ID())
	return m
}

// moved says where the user moved a task, which the chart already has there.
func (m *model) moved(e gantt.RescheduleMsg) tea.Cmd {
	m.moves = append(m.moves, e)
	t := toast.Success(e.Text + " moved").Detail(when(e.Task))
	if late := m.late(e.Task); late != "" {
		t = toast.Warning(e.Text + " is too early").Detail(late)
	}
	return tea.Batch(m.show(e.Task), m.toasts.Show(t.ID("moved").Action("Undo", m.keys.Undo, m.undo)))
}

// undo puts back the task that was moved last.
func (m *model) undo() tea.Cmd {
	if len(m.moves) == 0 {
		return nil
	}
	last := m.moves[len(m.moves)-1]
	m.moves = m.moves[:len(m.moves)-1]
	tasks := m.plan.Tasks()
	for i := range tasks {
		if tasks[i].Key == last.Key {
			tasks[i].Start, tasks[i].End = last.Was.From, last.Was.To
		}
	}
	m.plan.SetTasks(tasks...).SetCursor(last.Key)
	now, _ := m.plan.Cursor()
	return tea.Batch(m.show(now), m.toasts.Dismiss("moved"))
}

// late says which task that t waits for isn't done when t starts, if any.
func (m *model) late(t gantt.Task) string {
	for _, before := range m.before(t) {
		end := before.Days().To
		// A milestone can be on the day that what it waits for ends.
		if end.After(t.Start) || end == t.Start && !t.Milestone && !before.Milestone {
			return before.Text + " ends " + end.Format("Jan 2")
		}
	}
	return ""
}

// before returns the tasks that t waits for.
func (m *model) before(t gantt.Task) []gantt.Task {
	var out []gantt.Task
	for _, other := range m.plan.Tasks() {
		for _, k := range t.After {
			if other.Key == k {
				out = append(out, other)
			}
		}
	}
	return out
}

// when says in words when t is.
func when(t gantt.Task) string {
	days := t.Days()
	if days.Days() == 1 {
		return days.From.Format(dates)
	}
	return days.From.Format(dates) + " to " + days.To.Format(dates)
}

// show puts t in the details.
func (m *model) show(t gantt.Task) tea.Cmd {
	m.details.Title(t.Text)
	days := t.Days()
	items := []kv.Item{{Label: "team", Value: t.Group}, {Label: "owner", Value: owners[t.Key]}}
	if t.Milestone {
		items = append(items, kv.Item{Label: "on", Value: days.From.Format(dates)})
	} else {
		items = append(items,
			kv.Item{Label: "start", Value: days.From.Format(dates)},
			kv.Item{Label: "end", Value: days.To.Format(dates), Note: fmt.Sprintf("%d days", days.Days())},
			kv.Item{Label: "done", Child: m.done},
		)
	}
	if due := t.Baseline.To; due != days.To {
		items = append(items, kv.Item{Label: "was due", Value: due.Format(dates)})
	}
	if before := m.before(t); len(before) > 0 {
		names := make([]string, len(before))
		for i := range before {
			names[i] = before[i].Text
		}
		it := kv.Item{Label: "after", Value: strings.Join(names, ", ")}
		if m.late(t) != "" {
			it.Tone, it.Note = style.Danger, "too late"
		}
		items = append(items, it)
	}
	m.fields.SetItems(items...)
	return m.done.To(t.Progress)
}

func (m *model) Init() tea.Cmd {
	first, _ := m.plan.Cursor()
	return tea.Batch(m.ui.Init(), m.show(first))
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{m.ui.Update(msg)}
	cmd, _ := m.details.Update(msg, m.ui.Frame())
	cmds = append(cmds, cmd)
	cmd, _ = m.toasts.Update(msg)
	cmds = append(cmds, cmd)
	cmd, _ = m.done.Update(msg)
	return m, tea.Batch(append(cmds, cmd)...)
}

func (m *model) View() tea.View {
	v := m.ui.View(m.layout())
	v.WindowTitle = "gantt"
	v.ReportFocus = true // the time of a toast stops while the terminal isn't looked at
	return v
}

func (m *model) layout() bloom.Child {
	page := bloom.Box(m.theme.Fill().Padding(0, 1), m.plan)
	return m.toasts.Attach(bloom.Column(
		bloom.Fill(m.details.Attach(page, m.fields)),
		bloom.Fixed(1, bloom.Box(m.theme.Fill().Padding(0, 1), m.bar)),
	).Keys(
		key.Do(m.keys.Look, func() tea.Cmd {
			m.look = (m.look + 1) % gantt.Look(len(gantt.Looks())) //nolint:gosec // there are few
			m.plan.Look(m.look)
			return nil
		}),
		key.Do(m.keys.Undo, m.undo).When(func() bool { return len(m.moves) > 0 }),
		key.Do(m.keys.Quit, func() tea.Cmd { return tea.Quit }),
		key.Do(m.keys.Exit, func() tea.Cmd { return tea.Quit }),
	))
}

// today is the day that the roadmap is looked at.
func today() time.Time { return datetime.NewDate(2026, time.March, 29).In(time.Local) }

func main() {
	if _, err := tea.NewProgram(newModel()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
