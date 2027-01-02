// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"errors"
	"strconv"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// savingAfter is how long a save takes before it shows, so that a quick one doesn't
// flash.
const savingAfter = 300 * time.Millisecond

// atError is an error of one setting; see [At].
type atError struct {
	key string
	err error
}

func (e *atError) Error() string { return e.err.Error() }
func (e *atError) Unwrap() error { return e.err }

// At returns err as an error of the setting with the given key, for [Model.SaveWith] and
// [Model.SetErr]. It's for more than one setting if several are joined with
// [errors.Join]. It returns nil if err is nil.
func At(key string, err error) error {
	if err == nil {
		return nil
	}
	return &atError{key: key, err: err}
}

// saver saves changes with the program's function, one save at a time.
type saver struct {
	fn      func([]Change) error
	busy    bool
	gen     int // how many times the settings were loaded
	since   time.Time
	waiting []Change // since the save in progress began
	failed  []Change // what the last save couldn't
	why     error    // for no setting in particular
}

// savedMsg is how a save went.
type savedMsg struct {
	m       *Model
	gen     int
	changes []Change
	err     error
}

// SaveWith sets fn to save changes, for example to the program's file. It gets those that
// the user made since the last time, one for each setting, and runs in a command, so it can
// take its time and mustn't touch the model. Only one runs at a time.
//
//	m.SaveWith(func(changes []props.Change) error {
//		for _, c := range changes {
//			if c.Unset {
//				file.Delete(c.Key)
//			} else {
//				file.Set(c.Key, c.Value)
//			}
//		}
//		return file.Write()
//	})
//
// The inspector shows that the changes were saved, or why not. They're then a part of the
// next save, or of [Model.Retry]. An error made with [At] shows under its setting.
func (m *Model) SaveWith(fn func(changes []Change) error) *Model { m.fn = fn; return m }

// queue adds changes to those to save, and saves them unless a save is in progress.
func (m *Model) queue(changes []Change) tea.Cmd {
	if m.fn == nil {
		return nil
	}
	m.waiting = merge(m.waiting, changes)
	return m.save()
}

func (m *Model) save() tea.Cmd {
	if m.busy || len(m.waiting) == 0 {
		return nil
	}
	msg := savedMsg{m: m, gen: m.gen, changes: merge(m.failed, m.waiting)}
	m.busy, m.since, m.waiting, m.failed, m.why = true, m.now(), nil, nil, nil
	fn := m.fn
	return tea.Batch(redraw.After(savingAfter), func() tea.Msg {
		msg.err = fn(msg.changes)
		return msg
	})
}

// merge returns the changes of a and then b, as one for each setting.
func merge(a, b []Change) []Change {
	out := append([]Change(nil), a...)
next:
	for _, c := range b {
		for i := range out {
			if out[i].Key == c.Key {
				c.Was = out[i].Was
				out[i] = c
				continue next
			}
		}
		out = append(out, c)
	}
	return out
}

// saved takes in how a save went.
func (m *Model) saved(msg savedMsg) tea.Cmd {
	m.busy = false
	if msg.gen != m.gen {
		return m.save() // the settings were loaded since, so it says nothing about these
	}
	for _, c := range msg.changes {
		if r := m.byKey[c.Key]; r != nil {
			r.failed, r.err = msg.err != nil, nil
		}
	}
	if msg.err != nil {
		m.failed = msg.changes
		m.why = m.blame(msg.err)
		return m.save()
	}
	return tea.Batch(m.say(style.Success, "saved"), m.save())
}

// SetErr shows err, for a program that saves the changes itself. An error made with [At]
// shows under its setting until that changes. Nil clears those that show.
func (m *Model) SetErr(err error) *Model {
	if err == nil {
		for _, r := range m.rows {
			r.err = nil
		}
	}
	m.why = m.blame(err)
	return m
}

// blame gives the settings their errors, and returns the one that's for none of them.
func (m *Model) blame(err error) error {
	if err == nil {
		return nil
	}
	if at, ok := err.(*atError); ok { //nolint:errorlint // one around it is for all of them
		if r := m.byKey[at.key]; r != nil {
			r.err = at.err
			return nil
		}
		return at.err
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok { //nolint:errorlint // as above
		var rest []error
		for _, e := range joined.Unwrap() {
			rest = append(rest, m.blame(e))
		}
		return errors.Join(rest...)
	}
	return err
}

// Retry saves again what couldn't be saved.
func (m *Model) Retry() tea.Cmd {
	if m.busy || len(m.failed) == 0 {
		return nil
	}
	m.waiting = merge(m.failed, m.waiting)
	m.failed = nil
	return m.save()
}

// IsSaving reports whether a save is in progress.
func (m *Model) IsSaving() bool { return m.busy }

func plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return strconv.Itoa(n) + " " + what
}
