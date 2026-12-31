// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"bloomfx.dev/petals/internal/recall"

	tea "charm.land/bubbletea/v2"
)

// History is the values submitted before, for a [Text] or an [Area] to bring
// back with up and down. The program makes one with [NewHistory] and gives it
// to the input with [Text.History] or [Area.History]. Inputs given the same
// History share its values.
//
// Like the inputs, it isn't safe for concurrent use.
//
//   - Limit caps it at a number of values, and drops the oldest to keep to it.
//     Zero, the default, means no limit.
//   - Add adds a value as the newest. It does nothing if the value is blank or the
//     same as the newest. An input adds each value it submits, so call Add only for
//     values that come from elsewhere.
//   - Values returns a copy of the values, oldest first, for example to save them.
type History = recall.History

// NewHistory returns a history of values, oldest first, for example those that
// History.Values returned when the program last ran. It adds them as History.Add
// does.
func NewHistory(values ...string) *History { return recall.New(values...) }

// recallOlder shows the value before the one shown. after is run as after an
// edit.
func (m *field) recallOlder(after func(changed bool) tea.Cmd) tea.Cmd {
	shown := m.Value()
	if !m.past.Older(m.ed, shown, m.recalled) {
		return nil
	}
	return after(m.Value() != shown)
}

// recallNewer shows the value after the one shown, or past the newest, the
// draft. It's only for an input that shows a value from the history.
func (m *field) recallNewer(after func(changed bool) tea.Cmd) tea.Cmd {
	shown := m.Value()
	m.past.Newer(m.ed, shown, m.recalled)
	return after(m.Value() != shown)
}

func (m *field) recalled(v string) { m.ed.Reset(v) }
