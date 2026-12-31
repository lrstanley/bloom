// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the keys a [Timer] handles while it has focus. An expiry has none.
type KeyMap struct {
	// Toggle starts, pauses and resumes the timer. Help and [Timer.Controls] show
	// which it does now in place of its label.
	Toggle key.Binding
	// Lap ends a lap of a stopwatch.
	Lap key.Binding
	// Reset stops the timer at the beginning.
	Reset key.Binding
}

// DefaultKeyMap returns space to start and pause, l for a lap, and r to reset.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Toggle: key.New("timer.toggle", "start or pause", "space"),
		Lap:    key.New("timer.lap", "lap", "l"),
		Reset:  key.New("timer.reset", "reset", "r"),
	}
}

// Registered so that a [key.Map] knows the IDs of the timer's bindings.
var _ = key.Register(DefaultKeyMap())

// action is something that can be done with the timer.
type action struct {
	key.Binding

	run func() tea.Cmd
}

// actions returns what can be done with the timer now.
func (t *Timer) actions() []action {
	if t.expires() {
		return nil
	}
	km, state := t.keys.Get(), t.State()
	km.Toggle.Label = [...]string{Ready: "start", Running: "pause", Paused: "resume", Done: "restart"}[state]
	out := []action{{km.Toggle, t.Toggle}}
	if t.up && state == Running {
		out = append(out, action{km.Lap, func() tea.Cmd { t.Lap(); return nil }})
	}
	if state != Ready {
		out = append(out, action{km.Reset, func() tea.Cmd { t.Reset(); return nil }})
	}
	for i, a := range out {
		out[i].run = func() tea.Cmd {
			cmd := a.run()
			if t.onChange != nil {
				cmd = tea.Batch(cmd, t.onChange())
			}
			return cmd
		}
	}
	return out
}

func (t *Timer) handlers() []key.Handler {
	actions := t.actions()
	out := make([]key.Handler, len(actions))
	for i, a := range actions {
		out[i] = key.Do(a.Binding, a.run)
	}
	return out
}

// HandleKey handles the timer's keys while it has focus, as [key.Run] does. Use it
// in a program that routes keys itself rather than with [bloom.Root.Update].
func (t *Timer) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !t.Focused() {
		return nil, false
	}
	return key.Run(k, t.handlers()...)
}
