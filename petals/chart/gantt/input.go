// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/control/datetime"
	tea "charm.land/bubbletea/v2"
)

// pointer is where the pointer is over the chart.
type pointer struct {
	on   bool
	row  int
	x, y int // from the top left of the row's bars
}

// part is what of a bar the pointer is on.
type part uint8

const (
	body part = iota
	start
	end
)

// dragPhase is how far a drag has gone.
type dragPhase uint8

const (
	dragIdle    dragPhase = iota // no button is down
	dragPressed                  // the button is down, and the pointer hasn't moved sideways
	dragPanning                  // time goes along with the pointer
	dragMoving                   // a task does
	dragOver                     // the button is down, but the drag has nothing to move
)

// drag is the state of a drag.
type drag struct {
	phase dragPhase
	task  int // that the button went down on, or -1
	part  part
	at    int // the cell where that was, counted as by [Scale.column]
	// from and to are the days that the task took.
	from, to int
}

const (
	// wheelStep is how many cells a step of the wheel goes, and edgeStep how many a drag
	// does at the edge of the chart.
	wheelStep = 4
	edgeStep  = 2
	// wide is the least width of a bar whose ends are a part of it. Those of a shorter one
	// are beside it.
	wide = 3
)

// hit returns the task at a place in a row, and which part of it. Of two that are next to each
// other, it's the one whose bar is there.
func (m *Model) hit(r, x, y int) (task int, at part, ok bool) {
	if r < 0 || r >= len(m.rowsOf) || m.rowsOf[r].heading {
		return -1, body, false
	}
	p, line := &m.paint, m.rowsOf[r].top+y
	task = -1
	for _, i := range m.rowsOf[r].tasks {
		e := &m.tasks[i]
		if !e.planned || line < e.line-p.look.half() || line > e.line+p.look.half() {
			continue
		}
		from, to := p.bar(e)
		sized := m.moves(i) && !e.Milestone
		switch {
		case x >= from && x < to:
			switch {
			case !sized || to-from < wide:
				return i, body, true
			case x == from:
				return i, start, true
			case x == to-1:
				return i, end, true
			}
			return i, body, true
		case !sized || to-from >= wide:
		case x == from-1:
			task, at = i, start
		case x == to:
			task, at = i, end
		}
	}
	return task, at, task >= 0
}

// over returns the task under the pointer, and which part of it.
func (m *Model) over() (task int, at part, ok bool) {
	if !m.pointer.on {
		return -1, body, false
	}
	return m.hit(m.pointer.row, m.pointer.x, m.pointer.y)
}

// moves reports whether the user can move a task.
func (m *Model) moves(i int) bool {
	return m.movable && i >= 0 && m.tasks[i].planned && !m.tasks[i].Locked
}

// point puts the cursor on a task.
func (m *Model) point(i int) {
	m.sel = i
	m.rows.SetCursor(m.rowsOf[m.tasks[i].row].key)
}

// visit puts the cursor on a task for the user, and tells the program.
func (m *Model) visit(i int) tea.Cmd {
	if m.focus == nil {
		m.rows.Focus()
	}
	if i < 0 || i == m.sel {
		return nil
	}
	m.point(i)
	return tell(m.onMove, MoveMsg{ID: m.ID(), Task: m.tasks[i].Task})
}

// moved is called when the cursor of the rows moved to row r.
func (m *Model) moved(r int) tea.Cmd {
	m.follow = true
	return m.visit(m.near(r))
}

// near returns the task of a row that's nearest in time to the one under the cursor.
func (m *Model) near(r int) int {
	tasks := m.rowsOf[r].tasks
	if len(tasks) == 1 || m.sel < 0 || !m.tasks[m.sel].planned {
		return tasks[0]
	}
	return m.nearest(tasks, m.tasks[m.sel].from)
}

// nearest returns which of tasks is the nearest to day at.
func (m *Model) nearest(tasks []int, at int) int {
	return slices.MinFunc(tasks, func(a, b int) int { return m.far(a, at) - m.far(b, at) })
}

// far returns how many days a task is from day at.
func (m *Model) far(i, at int) int {
	e := &m.tasks[i]
	if !e.planned {
		return 1 << 40
	}
	return max(e.from-at, at-e.to+1, 0)
}

func (m *Model) opened() tea.Cmd {
	if m.focus == nil {
		m.rows.Focus()
	}
	if m.sel < 0 {
		return nil
	}
	return tell(m.onActivate, ActivateMsg{ID: m.ID(), Task: m.tasks[m.sel].Task})
}

// onMouse follows the pointer over a row.
func (m *Model) onMouse(r int) func(on.Event) tea.Cmd {
	return func(e on.Event) tea.Cmd {
		if _, ok := e.Msg.(tea.MouseMotionMsg); ok && e.Inside {
			m.pointer = pointer{on: true, row: r, x: e.X, y: e.Y}
		}
		return on.Pass
	}
}

func (m *Model) onHover(r int) func(bool) tea.Cmd {
	return func(over bool) tea.Cmd {
		if !over && m.pointer.row == r {
			m.pointer.on = false
		}
		return nil
	}
}

// onClick puts the cursor on the task under the pointer, or if there's none there, the nearest
// one in the row. An arrow also brings the task that it points to into sight.
func (m *Model) onClick(r int) func(on.Event) tea.Cmd {
	return func(e on.Event) tea.Cmd { return m.click(r, e.X, e.Y) }
}

func (m *Model) click(r, x, y int) tea.Cmd {
	if r >= len(m.rowsOf) || m.rowsOf[r].heading {
		return nil
	}
	if i, _, ok := m.hit(r, x, y); ok {
		return m.visit(i)
	}
	before, after := m.hidden(r)
	switch {
	case before >= 0 && x == 0:
		m.follow = true
		return m.visit(before)
	case after >= 0 && x == m.paint.w-1:
		m.follow = true
		return m.visit(after)
	}
	return m.visit(m.nearest(m.rowsOf[r].tasks, m.scale.day(m.paint.off+x)))
}

// hidden returns the tasks of a row that are the nearest out of sight on either side, or -1.
func (m *Model) hidden(r int) (before, after int) {
	before, after = -1, -1
	for _, i := range m.rowsOf[r].tasks {
		e := &m.tasks[i]
		if !e.planned {
			continue
		}
		from, to := m.paint.bar(e)
		if to <= 0 && (before < 0 || e.to > m.tasks[before].to) {
			before = i
		}
		if from >= m.paint.w && (after < 0 || e.from < m.tasks[after].from) {
			after = i
		}
	}
	return before, after
}

// onDrag handles a drag that starts on a row, or with -1, on the axis.
func (m *Model) onDrag(r int) func(on.Event) tea.Cmd {
	return func(e on.Event) tea.Cmd {
		if e.Canceled {
			m.cancel()
			m.held = drag{}
			return nil
		}
		if _, pressed := e.Msg.(tea.MouseClickMsg); pressed {
			m.held = drag{phase: dragPressed, at: m.paint.off + e.X}
			m.held.task, m.held.part, _ = m.hit(r, e.X, e.Y)
			return nil
		}
		if e.Done {
			return m.release(r, e)
		}
		var cmd tea.Cmd
		if m.held.phase == dragPressed && m.paint.off+e.X != m.held.at {
			m.held.phase = dragPanning
			if i := m.held.task; m.moves(i) {
				m.held.phase, m.held.from, m.held.to = dragMoving, m.tasks[i].from, m.tasks[i].to
				cmd = m.visit(i)
			}
		}
		switch m.held.phase {
		case dragPanning:
			m.pan(m.held.at - e.X)
		case dragMoving:
			m.haul(e.X)
		case dragIdle, dragPressed, dragOver:
		}
		return cmd
	}
}

// release ends a drag. A press that never moved sideways is a click, even if the pointer moved.
func (m *Model) release(r int, e on.Event) tea.Cmd {
	was := m.held
	m.held = drag{}
	switch was.phase {
	case dragPressed:
		if e.Screen == e.Start {
			return on.Pass // it's a click already
		}
		if e.Inside && r >= 0 {
			return m.click(r, e.X, e.Y)
		}
	case dragMoving:
		return m.settle(was.task, was.from, was.to)
	case dragIdle, dragPanning, dragOver:
	}
	return nil
}

// haul moves the task that's dragged to where the pointer is, in cell x of the chart. At the
// edges, time goes on.
func (m *Model) haul(x int) {
	w := m.paint.w
	switch {
	case x <= 0:
		m.pan(m.paint.off - edgeStep)
	case x >= w-1:
		m.pan(m.paint.off + edgeStep)
	}
	x = max(min(x, w-1), 0)
	h := &m.held
	by := m.scale.day(m.paint.off+x) - m.scale.day(h.at)
	from, to := h.from, h.to
	switch h.part {
	case body:
		from, to = from+by, to+by
	case start:
		from = min(from+by, to-1)
	case end:
		to = max(to+by, from+1)
	}
	m.reschedule(h.task, from, to)
}

// reschedule gives a task other days. What's in sight stays, also if it's the first task, or a
// drag would go on by itself.
func (m *Model) reschedule(i, from, to int) {
	m.placed = m.placed || m.paint.w > 0
	e := &m.tasks[i]
	e.days(from, to)
	m.extend(e)
	if e.head >= 0 {
		m.span(e.head)
	}
}

// settle ends a move of a task, and tells the program if it has other days than from and to.
func (m *Model) settle(i, from, to int) tea.Cmd {
	m.rearrange()
	e := &m.tasks[i]
	if e.from == from && e.to == to {
		return nil
	}
	was := datetime.Range{From: dateOf(from), To: dateOf(to - 1)}
	return tell(m.onReschedule, RescheduleMsg{ID: m.ID(), Task: e.Task, Was: was})
}

// rearrange does what [Model.arrange] does for a task that has other days. Only the rows of
// [Compact] depend on them.
func (m *Model) rearrange() {
	if m.arranged == Compact {
		m.arrange()
	} else {
		m.bound()
	}
}

// cancel puts the task that's dragged back where it was.
func (m *Model) cancel() {
	if m.held.phase == dragMoving {
		m.reschedule(m.held.task, m.held.from, m.held.to)
		m.held = drag{phase: dragOver, task: -1}
		m.rearrange()
	}
}

// nudge moves the ends of the task under the cursor by some days.
func (m *Model) nudge(from, to int) tea.Cmd {
	e := &m.tasks[m.sel]
	was := [2]int{e.from, e.to}
	if e.to+to <= e.from+from {
		return nil
	}
	m.reschedule(m.sel, e.from+from, e.to+to)
	m.follow = true
	return m.settle(m.sel, was[0], was[1])
}

// onWheel scrolls through time sideways or with shift, and zooms with ctrl. Otherwise the rows
// scroll, or with along, time does too.
func (m *Model) onWheel(along bool) func(e on.Event, dx, dy int) tea.Cmd {
	return func(e on.Event, dx, dy int) tea.Cmd {
		mod := e.Msg.Mouse().Mod
		if mod.Contains(tea.ModCtrl) {
			return m.zoom(-dx-dy, e.X)
		}
		if dx == 0 && (along || mod.Contains(tea.ModShift)) {
			dx = dy
		}
		if dx == 0 || !m.pan(m.paint.off+dx*wheelStep) {
			return on.Pass
		}
		return nil
	}
}

// pan scrolls to cell off, or as far as there's something to see, and reports whether that's
// elsewhere.
func (m *Model) pan(off int) bool {
	if m.paint.w <= 0 {
		return false
	}
	off = m.within(off, m.paint.w)
	if off == m.paint.off {
		return false
	}
	m.paint.off, m.placed, m.follow, m.centered = off, true, false, false
	return true
}

// show scrolls a day into the middle.
func (m *Model) show(day int) {
	m.placed, m.follow, m.centered, m.center = true, false, true, day
}

// zoomTo changes the scale, while the day in cell x stays there.
func (m *Model) zoomTo(s Scale, x int) {
	if s == m.scale {
		return
	}
	day := m.scale.day(m.paint.off + x)
	m.held.at = s.column(m.scale.day(m.held.at))
	m.scale = s
	if m.paint.w > 0 {
		m.paint.off, m.placed, m.centered = s.column(day)-x, true, false
	}
}

// zoom goes to a scale with more detail, or with less below 0, if there is one.
func (m *Model) zoom(by, x int) tea.Cmd {
	all := Scales()
	i := slices.Index(all, m.scale) - by
	if i < 0 || i >= len(all) {
		return nil
	}
	return m.rescale(all[i], x)
}

func (m *Model) rescale(s Scale, x int) tea.Cmd {
	if s == m.scale {
		return nil
	}
	m.zoomTo(s, x)
	m.follow = false // what's at x stays there
	return tell(m.onScale, ScaleMsg{ID: m.ID(), Scale: s})
}

// anchor returns the cell that stays in place while a key zooms: where the task under the
// cursor starts, or the middle if that's out of sight.
func (m *Model) anchor() int {
	if m.sel >= 0 && m.tasks[m.sel].planned {
		if x, _ := m.paint.bar(&m.tasks[m.sel]); x >= 0 && x < m.paint.w {
			return x
		}
	}
	return m.paint.w / 2
}

// step goes to the task before or after in the row of the cursor, or if there's none, scrolls.
func (m *Model) step(by int) tea.Cmd {
	if m.sel >= 0 {
		tasks := m.rowsOf[m.tasks[m.sel].row].tasks
		if at := slices.Index(tasks, m.sel) + by; at >= 0 && at < len(tasks) {
			m.follow = true
			return m.visit(tasks[at])
		}
	}
	m.pan(m.paint.off + by*wheelStep)
	return nil
}

// handlers returns the chart's own key handlers.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd { fn(); return nil })
	}
	zoom := func(b key.Binding, by int, last Scale) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.zoom(by, m.anchor()) }).
			When(func() bool { return m.scale != last })
	}
	nudge := func(b key.Binding, from, to int, when func() bool) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.nudge(from, to) }).When(when)
	}
	movable := func() bool { return m.moves(m.sel) && !m.Dragging() }
	sized := func() bool { return movable() && !m.tasks[m.sel].Milestone }
	return []key.Handler{
		key.Do(km.Left, func() tea.Cmd { return m.step(-1) }),
		key.Do(km.Right, func() tea.Cmd { return m.step(1) }),
		do(km.PageLeft, func() { m.pan(m.paint.off - max(m.paint.w/2, 1)) }),
		do(km.PageRight, func() { m.pan(m.paint.off + max(m.paint.w/2, 1)) }),
		do(km.Today, func() { m.show(m.today()) }),
		zoom(km.ZoomIn, 1, Day), zoom(km.ZoomOut, -1, Month),
		nudge(km.Earlier, -1, -1, movable), nudge(km.Later, 1, 1, movable),
		nudge(km.Shorten, 0, -1, sized), nudge(km.Lengthen, 0, 1, sized),
		key.Show(bloom.DefaultDragKeyMap().Cancel).When(m.Dragging), // the root handles it
	}
}
