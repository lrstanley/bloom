// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// TasksKeyMap holds the keys of [Tasks], which work while they have focus and a
// task has failed.
type TasksKeyMap struct {
	// Retry runs a task that failed again, as a click on "retry" does. Its key
	// shows in the row of the task that it retries.
	Retry key.Binding
	// Up and Down move to the previous or next task that failed. At either
	// end, they leave the key to the nodes around the tasks.
	Up, Down key.Binding
}

// DefaultTasksKeyMap returns the default keys: r retries a task, and the arrows,
// k and j move between those that failed.
func DefaultTasksKeyMap() TasksKeyMap {
	return TasksKeyMap{
		Retry: key.New("tasks.retry", "retry", "r"),
		Up:    key.New("tasks.up", "previous failed task", "up", "k").WithHelp("↑/k").WithGroup("move").WithSecondary(),
		Down:  key.New("tasks.down", "next failed task", "down", "j").WithHelp("↓/j").WithGroup("move").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the IDs of the tasks' bindings.
var _ = key.Register(DefaultTasksKeyMap())

// handlers returns the handlers of the tasks' bindings, which are used while
// they have focus.
func (t *Tasks) handlers() []key.Handler {
	km := t.keys.Get()
	return []key.Handler{
		key.Do(km.Retry, func() tea.Cmd { return t.retry(t.current()) }).When(func() bool { return t.current() != nil }),
		key.Do(km.Up, func() tea.Cmd { return t.step(-1) }).When(func() bool { return t.Count(TaskFailed) > 1 }),
		key.Do(km.Down, func() tea.Cmd { return t.step(1) }).When(func() bool { return t.Count(TaskFailed) > 1 }),
	}
}

// retry asks the program to run tk again.
func (t *Tasks) retry(tk *task) tea.Cmd {
	if tk == nil || tk.state != TaskFailed || t.onRetry == nil {
		return on.Pass
	}
	return t.onRetry(tk.Key)
}

// current returns the failed task that the keys act on, or nil if none failed.
// If the one they last acted on runs again, it's the next one that failed, or
// else the first.
func (t *Tasks) current() *task {
	if tk := t.nextFailed(t.index[t.cursor], 1); tk != nil {
		return tk
	}
	return t.nextFailed(0, 1)
}

// nextFailed returns the closest task that failed from index i on, in the
// direction of dir, or nil.
func (t *Tasks) nextFailed(i, dir int) *task {
	for ; i >= 0 && i < len(t.tasks); i += dir {
		if t.tasks[i].state == TaskFailed {
			return t.tasks[i]
		}
	}
	return nil
}

// step moves to the next task that failed for dir 1, or to the previous one for
// dir -1.
func (t *Tasks) step(dir int) tea.Cmd {
	cur := t.current()
	if cur == nil {
		return on.Pass
	}
	next := t.nextFailed(t.index[cur.Key]+dir, dir)
	if next == nil {
		return on.Pass
	}
	t.cursor = next.Key
	return nil
}
