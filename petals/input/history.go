// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"math"
	"slices"
	"strings"

	"bloomfx.dev/petals/input/textedit"

	tea "charm.land/bubbletea/v2"
)

// History is the values submitted before, for a [Text] or an [Area] to bring
// back with up and down. The program makes one with [NewHistory] and gives it
// to the input with [Text.History] or [Area.History]. Inputs given the same
// History share its values.
//
// Like the inputs, it isn't safe for concurrent use.
type History struct {
	values  []string // oldest first
	dropped int      // how many values were dropped from the start to keep to the limit
	limit   int      // 0 for no limit
}

// NewHistory returns a history of values, oldest first, for example those that
// [History.Values] returned when the program last ran. It adds them as
// [History.Add] does.
func NewHistory(values ...string) *History {
	h := &History{}
	for _, v := range values {
		h.Add(v)
	}
	return h
}

// Limit caps the history at n values, and drops the oldest to keep to it.
// Zero, the default, means no limit.
func (h *History) Limit(n int) *History {
	h.limit = max(n, 0)
	h.trim()
	return h
}

// Add adds v as the newest value. It does nothing if v is blank or the same as
// the newest value. An input adds each value it submits, so call Add only for
// values that come from elsewhere.
func (h *History) Add(v string) {
	if strings.TrimSpace(v) == "" || len(h.values) > 0 && h.values[len(h.values)-1] == v {
		return
	}
	h.values = append(h.values, v)
	h.trim()
}

// Values returns a copy of the values, oldest first, for example to save them.
func (h *History) Values() []string { return slices.Clone(h.values) }

func (h *History) trim() {
	if n := len(h.values) - h.limit; h.limit > 0 && n > 0 {
		h.values = slices.Delete(h.values, 0, n)
		h.dropped += n
	}
}

// end returns the number that the next value added will have. Values are
// numbered in the order they were added, so a value keeps its number while
// others are added and dropped.
func (h *History) end() int { return h.dropped + len(h.values) }

// atDraft is the place of an input that shows no value from its history. It's
// past every value's number.
const atDraft = math.MaxInt

// recall is an input's place in its history.
type recall struct {
	history *History // nil if the input has none
	at      int      // the number of the value shown, or atDraft
	// left holds the text that each place was left with: the draft, and values
	// that may have been edited. An edited value is then still edited when the
	// user comes back to it. The history itself doesn't change.
	left map[int]leftText
}

// leftText is the text that an input's place in its history was left with. The
// snapshot has the chips in it.
type leftText struct {
	value string
	snap  textedit.Snapshot
}

// reset goes back to the end of the history, and forgets the draft.
func (r *recall) reset() { *r = recall{history: r.history, at: atDraft} }

// walking reports whether an input with a history shows a value from it.
func (r *recall) walking() bool { return r.at != atDraft }

func (r *recall) text(at int) string {
	if l, ok := r.left[at]; ok {
		return l.value
	}
	return r.history.values[at-r.history.dropped]
}

// older returns the number of the value before the one shown. It passes over
// those that are the same as shown, the text in the input, because going to
// one would look like the key did nothing. That's so after a submit that
// leaves the text in the input.
func (r *recall) older(shown string) (at int, ok bool) {
	for at = min(r.at, r.history.end()); at > r.history.dropped; {
		at--
		if r.text(at) != shown {
			return at, true
		}
	}
	return 0, false
}

// newer returns the number of the value after the one shown, or atDraft past
// the newest. Like older, it passes over those that are the same.
func (r *recall) newer(shown string) int {
	// The value shown may have been dropped since, and others after it.
	for at := max(r.at+1, r.history.dropped); at < r.history.end(); at++ {
		if r.text(at) != shown {
			return at
		}
	}
	return atDraft
}

// setHistory sets the history that the input recalls values from.
func (m *field) setHistory(h *History) { m.past = recall{history: h, at: atDraft} }

// submitted adds the value to the history, and goes back to its end.
func (m *field) submitted() {
	if m.past.history != nil {
		m.past.history.Add(m.Value())
		m.past.reset()
	}
}

// canRecall reports whether there's an older value to show, for an input with a
// history.
func (m *field) canRecall() bool {
	_, ok := m.past.older(m.Value())
	return ok
}

// recallOlder shows the value before the one shown. after is run as after an
// edit.
func (m *field) recallOlder(after func(changed bool) tea.Cmd) tea.Cmd {
	at, ok := m.past.older(m.Value())
	if !ok {
		return nil
	}
	return m.recallAt(at, after)
}

// recallNewer shows the value after the one shown, or past the newest, the
// draft. It's only for an input that shows a value from the history.
func (m *field) recallNewer(after func(changed bool) tea.Cmd) tea.Cmd {
	return m.recallAt(m.past.newer(m.Value()), after)
}

// recallAt shows the value numbered at, or the draft for atDraft, with the
// caret at its end.
func (m *field) recallAt(at int, after func(changed bool) tea.Cmd) tea.Cmd {
	p, shown := &m.past, m.Value()
	if p.left == nil {
		p.left = map[int]leftText{}
	}
	p.left[p.at], p.at = leftText{value: shown, snap: m.ed.Snapshot()}, at
	// Undo is for the edits of one value. If it went back to the value before,
	// it would leave the input's place in the history behind.
	if l, ok := p.left[at]; ok {
		m.ed.Restore(l.snap)
		m.ed.SetCursor(m.ed.Buffer().End(), false)
	} else {
		m.ed.Reset(p.text(at))
	}
	return after(m.Value() != shown)
}
