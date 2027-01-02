// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"cmp"
	"math"
	"slices"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/internal/safe"
)

// Task is something to do, from one day to another.
type Task struct {
	// Key tells the task from the others when they're replaced, and in After. If it's empty,
	// that's Text. No two tasks should have the same one.
	Key string
	// Text is the task's name.
	Text string
	// Group is the name of the group it's in, if any.
	Group string

	// Start is its first day and End its last. Without End, it takes one day, and without
	// Start, it's not planned yet and has no bar.
	Start, End datetime.Date
	// Baseline has the days that it was first planned for, to show how far it has moved from
	// them. Zero shows none, and so does a task without Start. A milestone has only the first.
	Baseline datetime.Range
	// Milestone makes it a point in time, at Start, rather than something that takes a while.
	Milestone bool
	// Progress is how much of it is done, from 0 to 1.
	Progress float64
	// After has the keys of the tasks that it waits for. A line goes from the end of each to
	// its start.
	After []string

	// Tone gives the bar a color that means something. Zero, which is [style.Neutral], is the
	// tone of [Model.Tone].
	Tone style.Tone
	// Locked keeps the user from moving it (see [Model.Movable]).
	Locked bool
}

func (t *Task) key() string { return cmp.Or(t.Key, t.Text) }

// Days returns the days that the task takes. It's zero if it's not planned.
func (t *Task) Days() datetime.Range {
	if t.Start.IsZero() {
		return datetime.Range{}
	}
	end := t.Start
	if !t.Milestone && t.End.After(end) {
		end = t.End
	}
	return datetime.Range{From: t.Start, To: end}
}

// entry is a task as it's drawn.
type entry struct {
	Task

	label   string
	wide    int // the width of the label
	planned bool
	// from is its first day, and to the one after its last.
	from, to int
	// was and due are those of the baseline. They're the same without one.
	was, due int
	row      int
	head     int // the row with the name of its group, or -1
	line     int // the one that the middle of the bar is on, of all lines of the rows
}

// slip returns how many days later than planned the task ends, or with less than 0, earlier.
func (e *entry) slip() int {
	if e.was == e.due {
		return 0
	}
	return e.to - e.due
}

// reach returns the days that the task takes, with those of its baseline.
func (e *entry) reach() (from, to int) {
	if e.was == e.due {
		return e.from, e.to
	}
	return min(e.from, e.was), max(e.to, e.due)
}

// days sets the days of a task, in its dates too.
func (e *entry) days(from, to int) {
	e.from, e.to, e.Start = from, to, dateOf(from)
	if !e.Milestone && (to-from > 1 || !e.End.IsZero()) {
		e.End = dateOf(to - 1)
	}
}

// row is a row of the chart: a task, the name of a group, or with [Compact], all tasks of one.
type row struct {
	key, label string
	group      bool  // it's for a group, either its name or its tasks
	heading    bool  // it's only the name
	tasks      []int // in the order of their start, with Compact
	top, lines int
	from, to   int // the days that the tasks of a heading take, if there are any
}

// The keys of the rows that are for a group. No text has them, as they aren't text.
const groupKey = "\xffgroup:"

// source is the collection's source: the rows.
type source struct{ m *Model }

func (s source) Len() int { return len(s.m.rowsOf) }

func (s source) Item(i int) collection.Item {
	r := &s.m.rowsOf[i]
	return collection.Item{Key: r.key, Text: r.label, Inert: r.heading}
}

// SetTasks replaces the tasks. The cursor stays with its key, and a drag goes on.
func (m *Model) SetTasks(tasks ...Task) *Model {
	var sel, held string
	if m.sel >= 0 {
		sel = m.tasks[m.sel].key()
	}
	var from, to int
	if i := m.held.task; m.held.phase != dragIdle && i >= 0 {
		held, from, to = m.tasks[i].key(), m.tasks[i].from, m.tasks[i].to
	}

	m.tasks, m.index = make([]entry, len(tasks)), make(map[string]int, len(tasks))
	m.values, m.tones = false, nil
	for i := range tasks {
		e := &m.tasks[i]
		*e = entry{Task: tasks[i], label: safe.Line(tasks[i].Text), planned: !tasks[i].Start.IsZero()}
		if !(e.Progress > 0) { //nolint:staticcheck // false for NaN too
			e.Progress = 0
		}
		e.Progress = min(e.Progress, 1)
		if e.planned {
			r := e.Days()
			e.from, e.to = dayOf(r.From), dayOf(r.To)+1
			if b := e.Baseline; !b.From.IsZero() {
				e.was, e.due = dayOf(b.From), dayOf(b.From)+1
				if !e.Milestone && b.To.After(b.From) {
					e.due = dayOf(b.To) + 1
				}
			}
		}
		m.values = m.values || e.Progress > 0
		if !slices.Contains(m.tones, e.Tone) {
			m.tones = append(m.tones, e.Tone)
		}
		m.index[e.key()] = i
	}

	if m.held.phase != dragIdle {
		i, ok := m.index[held]
		if !ok || held == "" {
			i = -1
		}
		m.held.task = i
		if m.held.phase == dragMoving {
			if !m.moves(i) {
				m.held = drag{phase: dragOver, task: -1}
			} else {
				e := &m.tasks[i]
				m.held.from, m.held.to = e.from, e.to
				e.days(from, to)
			}
		}
	}
	m.sel = -1
	if i, ok := m.index[sel]; ok {
		m.sel = i
	}
	m.arrange()
	return m
}

// Tasks returns the tasks, with the dates that the user gave them. One that's dragged has those
// from before until the drag is over.
func (m *Model) Tasks() []Task {
	out := make([]Task, len(m.tasks))
	for i := range m.tasks {
		out[i] = m.tasks[i].Task
	}
	if h := &m.held; h.phase == dragMoving {
		e := m.tasks[h.task]
		e.days(h.from, h.to)
		out[h.task] = e.Task
	}
	return out
}

// arrange puts the tasks into rows, for the look that they're drawn in.
func (m *Model) arrange() {
	m.arranged = m.styles.Get().Look
	// Tasks without a group are first, so that they aren't under the name of one.
	groups, at := [][]int{nil}, map[string]int{"": 0}
	for i := range m.tasks {
		g, ok := at[m.tasks[i].Group]
		if !ok {
			g = len(groups)
			at[m.tasks[i].Group] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], i)
	}

	m.rowsOf, m.lines = nil, 0
	for g, tasks := range groups {
		head := -1
		if g > 0 {
			name := m.tasks[tasks[0]].Group
			r := row{key: groupKey + name, label: safe.Line(name), group: true, tasks: tasks}
			if m.arranged == Compact {
				for _, i := range tasks {
					m.tasks[i].head = -1
				}
				m.add(r)
				continue
			}
			r.heading = true
			head = m.add(r)
			m.span(head)
		}
		for _, i := range tasks {
			e := &m.tasks[i]
			e.head = head
			m.add(row{key: e.key(), label: e.label, tasks: []int{i}})
		}
	}
	m.measure()
	m.bound()
	m.connect()

	m.rows.SetSource(source{m})
	if m.sel < 0 {
		// The cursor of the rows is at the same place, on another one.
		if r, ok := m.rows.Cursor(); ok {
			m.sel = m.rowsOf[r.Index].tasks[0]
		}
	}
	if m.sel >= 0 {
		m.rows.SetCursor(m.rowsOf[m.tasks[m.sel].row].key)
	}
}

// add adds a row at the end, and returns its number.
func (m *Model) add(r row) int {
	n, high := len(m.rowsOf), 2*m.arranged.half()+1
	r.top, r.lines = m.lines, 1
	if !r.heading {
		for _, i := range r.tasks {
			m.tasks[i].row, m.tasks[i].line = n, r.top+high/2
		}
		r.lines = high
		if len(r.tasks) > 1 {
			r.tasks = slices.Clone(r.tasks)
			r.lines = m.stack(&r)
		}
	}
	m.lines += r.lines
	m.rowsOf = append(m.rowsOf, r)
	return n
}

// measure works out how wide the names of the tasks and of the rows are.
func (m *Model) measure() {
	method := m.paint.Method
	for i := range m.tasks {
		m.tasks[i].wide = method.StringWidth(m.tasks[i].label)
	}
	m.labels = 0
	for i := range m.rowsOf {
		m.labels = max(m.labels, method.StringWidth(m.rowsOf[i].label))
	}
}

// stack sorts the tasks of a row, and puts each on the first line that's free by the day it
// starts. The baselines have to fit too. It returns how many lines they take.
func (m *Model) stack(r *row) int {
	slices.SortStableFunc(r.tasks, func(a, b int) int {
		x, y := &m.tasks[a], &m.tasks[b]
		if x.planned != y.planned {
			if x.planned {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(x.from, y.from), cmp.Compare(x.to, y.to))
	})
	ends := []int{math.MinInt}
	for _, i := range r.tasks {
		e := &m.tasks[i]
		if !e.planned {
			continue
		}
		from, to := e.reach()
		line := slices.IndexFunc(ends, func(end int) bool { return end <= from })
		if line < 0 {
			line, ends = len(ends), append(ends, 0)
		}
		ends[line] = to
		e.line = r.top + line
	}
	return len(ends)
}

// span works out which days the tasks of a heading take.
func (m *Model) span(head int) {
	r := &m.rowsOf[head]
	r.from, r.to = 0, 0
	for _, i := range r.tasks {
		e := &m.tasks[i]
		switch {
		case !e.planned:
		case r.from == r.to:
			r.from, r.to = e.from, e.to
		default:
			r.from, r.to = min(r.from, e.from), max(r.to, e.to)
		}
	}
}

// bound works out which days the tasks and their baselines take.
func (m *Model) bound() {
	m.first, m.last = 0, 0
	for i := range m.tasks {
		if e := &m.tasks[i]; e.planned {
			m.extend(e)
		}
	}
}

func (m *Model) extend(e *entry) {
	from, to := e.reach()
	if m.first == m.last {
		m.first, m.last = from, to
		return
	}
	m.first, m.last = min(m.first, from), max(m.last, to)
}
