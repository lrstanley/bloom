// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// ChecklistKeyMap holds the keys of a [Checklist], which work while it
// has focus.
type ChecklistKeyMap struct {
	// Up and Down move the cursor to the previous or next step that shows,
	// and First and Last to the first or last one. On the first step, Up
	// leaves the key to the nodes around the checklist, and so does Down on
	// the last.
	Up, Down, First, Last key.Binding
	// Toggle shows what's under the step at the cursor, or hides it if it
	// shows, as a click on the step does. That's what the step printed and
	// its sub-steps.
	Toggle key.Binding
	// Open shows what's under the step at the cursor. If it already shows,
	// Open moves to the step's first sub-step. Close hides what's under the
	// step. If it's already hidden, Close moves to the step's parent.
	Open, Close key.Binding
	// PageUp and PageDown scroll what the step at the cursor printed by a
	// page, while the step is expanded.
	PageUp, PageDown key.Binding
}

// DefaultChecklistKeyMap returns the default keys. The arrows, k and j, and
// home and end move the cursor. Enter and space show or hide what's under a
// step, and the right and left arrows, l and h, open and close it. Page up
// and page down scroll what the step printed.
func DefaultChecklistKeyMap() ChecklistKeyMap {
	return ChecklistKeyMap{
		Up:     key.New("checklist.up", "previous step", "up", "k").WithHelp("↑/k").WithGroup("move"),
		Down:   key.New("checklist.down", "next step", "down", "j").WithHelp("↓/j").WithGroup("move"),
		First:  key.New("checklist.first", "first step", "home").WithSecondary(),
		Last:   key.New("checklist.last", "last step", "end").WithSecondary(),
		Toggle: key.New("checklist.toggle", "show output", "enter", "space").WithHelp("enter"),
		Open:   key.New("checklist.open", "expand", "right", "l").WithHelp("→/l").WithSecondary(),
		Close:  key.New("checklist.close", "collapse", "left", "h").WithHelp("←/h").WithSecondary(),
		PageUp: key.New("checklist.page-up", "scroll output up", "pgup").WithSecondary(),
		PageDown: key.New("checklist.page-down", "scroll output down", "pgdown").
			WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the IDs of the checklist's bindings.
var _ = key.Register(DefaultChecklistKeyMap())

// handlers returns the handlers of the checklist's bindings, which are used
// while it has focus.
func (c *Checklist) handlers() []key.Handler {
	km := c.km()
	return []key.Handler{
		key.Do(km.Up, func() tea.Cmd { return c.move(-1) }),
		key.Do(km.Down, func() tea.Cmd { return c.move(1) }),
		key.Do(km.First, func() tea.Cmd { return c.moveTo(c.edge(1)) }),
		key.Do(km.Last, func() tea.Cmd { return c.moveTo(c.edge(-1)) }),
		key.Do(km.Toggle, func() tea.Cmd {
			c.toggle(c.cur())
			return nil
		}).When(func() bool { return c.expandable(c.cur()) }),
		key.Do(km.Open, c.open),
		key.Do(km.Close, c.close),
		key.Do(km.PageUp, func() tea.Cmd { return c.page(-1) }),
		key.Do(km.PageDown, func() tea.Cmd { return c.page(1) }),
	}
}

// page scrolls what the step at the cursor printed by a page, up if dir is
// negative and down otherwise. It scrolls from the position in the frame on
// screen. If the step isn't expanded, it leaves the key to the nodes around
// the checklist.
func (c *Checklist) page(dir int) tea.Cmd {
	i := c.cur()
	if i < 0 || c.frame == nil || c.steps[i].open != openShown {
		return on.Pass
	}
	f := c.frame()
	if f == nil {
		return on.Pass
	}
	v, ok := f.Viewport(c.outID(i))
	if !ok {
		return on.Pass
	}
	c.steps[i].at = pick(dir < 0, v.PageUp(), v.PageDown())
	return nil
}

// shown reports whether the step at i shows, which it does if every step
// above it in the tree is open.
func (c *Checklist) shown(i int) bool {
	for p := c.steps[i].parent; p >= 0; p = c.steps[p].parent {
		if !c.opened(p) {
			return false
		}
	}
	return true
}

// cur puts the cursor where [Checklist.cursorAt] says it is, and returns that.
func (c *Checklist) cur() int {
	c.cursor = c.cursorAt()
	return c.cursor
}

// cursorAt returns the index of the step under the cursor, or -1 if there are
// no steps. If the cursor is on a hidden step, that's the closest parent that
// shows. If the cursor is on no step, it's the running step that shows first,
// or else the first step.
func (c *Checklist) cursorAt() int {
	if len(c.steps) == 0 {
		return -1
	}
	if i := c.cursor; i >= 0 && i < len(c.steps) {
		for !c.shown(i) {
			i = c.steps[i].parent
		}
		return i
	}
	for i := range c.steps {
		if c.steps[i].state == StepRunning && c.shown(i) {
			return i
		}
	}
	return 0
}

// nextShown returns the closest step that shows after i for dir 1, or before
// i for dir -1. It returns -1 if there is none.
func (c *Checklist) nextShown(i, dir int) int {
	for j := i + dir; j >= 0 && j < len(c.steps); j += dir {
		if c.shown(j) {
			return j
		}
	}
	return -1
}

// edge returns the first step that shows for dir 1, or the last for dir -1.
func (c *Checklist) edge(dir int) int {
	if dir > 0 {
		return c.nextShown(-1, 1)
	}
	return c.nextShown(len(c.steps), -1)
}

// moveTo puts the cursor on step i, or leaves it where it is if i is
// negative.
func (c *Checklist) moveTo(i int) tea.Cmd {
	if i >= 0 {
		c.cursor = i
	}
	return nil
}

// move moves the cursor to the next step that shows for dir 1, or to the
// previous one for dir -1. Past either end, it leaves the key to the nodes
// around the checklist.
func (c *Checklist) move(dir int) tea.Cmd {
	j := c.nextShown(c.cur(), dir)
	if j < 0 {
		return on.Pass
	}
	return c.moveTo(j)
}

// open shows what's under the step at the cursor. If it already shows, open
// moves the cursor to the first sub-step.
func (c *Checklist) open() tea.Cmd {
	i := c.cur()
	switch {
	case i < 0 || !c.expandable(i):
		return on.Pass
	case !c.opened(i):
		c.steps[i].open = openShown
	case c.steps[i].group(i):
		c.cursor = i + 1
	default:
		return on.Pass
	}
	return nil
}

// close hides what's under the step at the cursor. If it's already
// hidden, or the step has nothing under it, close moves the cursor to the
// step's parent.
func (c *Checklist) close() tea.Cmd {
	i := c.cur()
	switch {
	case i < 0:
		return on.Pass
	case c.expandable(i) && c.opened(i):
		c.steps[i].open = openHidden
	case c.steps[i].parent >= 0:
		c.cursor = c.steps[i].parent
	default:
		return on.Pass
	}
	return nil
}
