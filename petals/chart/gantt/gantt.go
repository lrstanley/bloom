// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
)

// MoveMsg is sent when the user moves the cursor to another task, unless [Model.OnMove] is set.
type MoveMsg struct {
	Task

	// ID is the ID of the chart.
	ID bloom.ID
}

// ActivateMsg is sent when the user opens a task, with a double click or with enter, unless
// [Model.OnActivate] is set.
type ActivateMsg struct {
	Task

	// ID is the ID of the chart.
	ID bloom.ID
}

// RescheduleMsg is sent when the user gave a task other dates, unless [Model.OnReschedule] is
// set. The task has them already.
type RescheduleMsg struct {
	Task

	// ID is the ID of the chart, and Was the days that the task took before.
	ID  bloom.ID
	Was datetime.Range
}

// ScaleMsg is sent when the user changes the scale, unless [Model.OnScale] is set.
type ScaleMsg struct {
	// ID is the ID of the chart, and Scale its new scale.
	ID    bloom.ID
	Scale Scale
}

// Model shows tasks as bars over time. Make one with [New].
type Model struct {
	rows   *collection.Model
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look
	tone   style.Tone

	scale     Scale
	weekStart time.Weekday
	title     string
	unread    bool
	movable   bool
	now       func() time.Time

	tasks []entry
	index map[string]int // by key
	sel   int            // the task under the cursor, or -1

	// These are made from the tasks, for the look in arranged.
	arranged    Look
	rowsOf      []row
	lines       int
	labels      int  // how wide the names of the rows are
	values      bool // whether any task has progress
	tones       []style.Tone
	first, last int // the days that the tasks take, if last is after first
	links       []link
	through     [][]int32 // the links that go through each [bucket] of lines

	// placed is set once something scrolled through time. follow is set while the task under the
	// cursor is kept in sight, and centered while the day in center is in the middle.
	placed, follow, centered bool
	center                   int
	held                     drag
	pointer                  pointer
	hoverScale               int // which scale the pointer is over, from 1, or 0

	focus *bloom.Focus

	onMove       func(MoveMsg) tea.Cmd
	onActivate   func(ActivateMsg) tea.Cmd
	onReschedule func(RescheduleMsg) tea.Cmd
	onScale      func(ScaleMsg) tea.Cmd

	paint painter // of the last layout, whose place in time the next one goes on from
}

// New returns a chart of tasks, in the order they're in, with the cursor on the first.
func New(tasks ...Task) *Model {
	m := &Model{
		keys: key.NewKeys(DefaultKeyMap()), tone: style.Primary, weekStart: time.Monday, now: time.Now, sel: -1,
	}
	m.paint.m = m
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, m.tone) })
	m.rows = collection.New(source{m}).SetID(bloom.NewID("gantt")).Empty("No tasks").
		Free(true).Drag(false).ActivateOnDoubleClick(true).Render(m.row).RenderInert(m.heading).
		StylesFunc(func(style.Scope) collection.Styles { return m.paint.st.Rows }).
		OnMove(func(e collection.Event) tea.Cmd { return m.moved(e.Index) }).
		OnActivate(func(collection.Event) tea.Cmd { return m.opened() })
	m.rows.Blur()
	return m.SetTasks(tasks...)
}

// ID returns the chart's ID. It's the ID of its node in the frame, which takes focus.
func (m *Model) ID() bloom.ID { return m.rows.ID() }

// SetID sets the chart's ID, in place of the one it was made with. Use it to give the chart an
// ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.rows.SetID(id); return m }

// ListID returns the ID of the [bloom.List] that holds the rows, for use with
// [bloom.Frame.List].
func (m *Model) ListID() bloom.ID { return m.rows.ListID() }

// Look sets how the tasks are drawn. The default is [Solid].
func (m *Model) Look(l Look) *Model {
	m.look = l
	m.styles.Reset()
	m.arrange()
	return m
}

// Tone sets the tone of the bars of tasks without one. The default is [style.Primary].
func (m *Model) Tone(t style.Tone) *Model { m.tone = t; m.styles.Reset(); m.arrange(); return m }

// SetScale sets how much time is in sight. What's in the middle stays there. The default is
// [Week]. It doesn't send a [ScaleMsg].
func (m *Model) SetScale(s Scale) *Model { m.zoomTo(s, m.paint.w/2); return m }

// Scale returns how much time is in sight.
func (m *Model) Scale() Scale { return m.scale }

// WeekStart sets the first day of the week. The default is Monday.
func (m *Model) WeekStart(d time.Weekday) *Model { m.weekStart = d; return m }

// Title sets what's over the names of the tasks.
func (m *Model) Title(s string) *Model { m.title = safe.Line(s); return m }

// Readout sets whether the dates of the task under the cursor are written under the chart, and
// what it waits for. It's on by default. To write it elsewhere, use [Model.Cursor].
func (m *Model) Readout(show bool) *Model { m.unread = !show; return m }

// Movable sets whether the user can give tasks other dates, by dragging a bar or one of its
// ends, or with the keys. Each time, the chart sends a [RescheduleMsg]. [Task] Locked keeps
// one as it is. It's off by default.
func (m *Model) Movable(on bool) *Model {
	if m.movable = on; !on {
		m.cancel()
	}
	return m
}

// Clock sets fn to return the time, which says what day is today. The default is [time.Now].
func (m *Model) Clock(now func() time.Time) *Model { m.now = now; return m }

// EmptyText sets what the chart says without tasks. The default is "No tasks".
func (m *Model) EmptyText(s string) *Model { m.rows.Empty(s); return m }

// Styles sets how the chart looks, whatever the theme. It replaces the styles of its
// [Model.Look] and [Model.Tone].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); m.arrange(); return m }

// StylesFunc sets fn to return the chart's styles, in place of those of its [Model.Look] and
// [Model.Tone]. The scope passed to fn is for the theme and the layer the chart is drawn on
// (see [bloom.Context.Theme]).
//
// fn runs each time the chart is drawn. If the styles are slow to make, keep them until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the chart's own keys.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys that move the cursor from row to row and open the task under it.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model { m.rows.KeyMap(km); return m }

// Rebind makes the chart look up its keys by ID in lk, for example in the user's keymap.
// That's both the chart's own and those of the rows.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); m.rows.Rebind(lk); return m }

// Keys adds the program's own bindings to the chart's node, after those of the rows. They work
// while the chart has focus.
func (m *Model) Keys(hs ...key.Handler) *Model { m.rows.Keys(hs...); return m }

// OnMove sets fn to run when the user moves the cursor to another task. Without it, the chart
// sends a [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when the user opens a task, for example to show all about it.
// Without it, the chart sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnReschedule sets fn to run when the user gave a task other dates, for example to save them.
// Without it, the chart sends a [RescheduleMsg].
func (m *Model) OnReschedule(fn func(RescheduleMsg) tea.Cmd) *Model { m.onReschedule = fn; return m }

// OnScale sets fn to run when the user changes the scale. Without it, the chart sends a
// [ScaleMsg].
func (m *Model) OnScale(fn func(ScaleMsg) tea.Cmd) *Model { m.onScale = fn; return m }

// Cursor returns the task under the cursor. It reports false if there are no tasks.
func (m *Model) Cursor() (Task, bool) {
	if m.sel < 0 {
		return Task{}, false
	}
	return m.tasks[m.sel].Task, true
}

// SetCursor moves the cursor to the task with key k, brings it into sight, and reports whether
// there is one. If there isn't, the cursor stays. It doesn't send a [MoveMsg].
func (m *Model) SetCursor(k string) bool {
	i, ok := m.index[k]
	if ok {
		m.point(i)
		m.follow = true
	}
	return ok
}

// ShowDate brings a day into sight, in the middle of the chart.
func (m *Model) ShowDate(d datetime.Date) *Model {
	m.show(dayOf(d))
	return m
}

// Dragging reports whether the user is dragging a task.
func (m *Model) Dragging() bool { return m.held.phase == dragMoving }

// FocusFrom makes the chart take its focus from f, the model's focus. The chart is then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can focus it.
//
// Without FocusFrom, the chart keeps its own focus, which [Model.Focus], [Model.Blur] and a
// click change. If a node around it can take the model's focus, the chart is then drawn
// focused only while the nearest such node has that focus (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; m.rows.FocusFrom(f); return m }

// Focus focuses the chart.
func (m *Model) Focus() tea.Cmd { return m.rows.Focus() }

// Blur takes the focus from the chart.
func (m *Model) Blur() { m.rows.Blur() }

// Focused reports whether the chart has focus.
func (m *Model) Focused() bool { return m.rows.Focused() }

// HandleKey handles key press k with the chart's keys, as [key.Run] does, and reports whether
// it used it. f is the frame on screen. It's for a program that routes keys itself rather than
// with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	if cmd, ok := m.rows.HandleKey(k, f); ok {
		return cmd, true
	}
	return key.Run(k, m.handlers()...)
}

// tell runs fn, or without one sends msg.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}
