// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package recall brings back the values submitted before in an input, as a shell
// does with up and down.
package recall

import (
	"math"
	"slices"
	"strings"

	"bloomfx.dev/petals/input/textedit"
)

// History is the values submitted before. It's documented as input.History.
type History struct {
	values  []string // oldest first
	dropped int      // how many values were dropped from the start to keep to the limit
	limit   int      // 0 for no limit
}

// New returns a history of values, oldest first.
func New(values ...string) *History {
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

// Walk is an input's place in a history. An input without a history has the zero Walk.
type Walk struct {
	history *History
	at      int // the number of the value shown, or atDraft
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

// Of returns a walk that starts at the end of h, which can be nil.
func Of(h *History) Walk { return Walk{history: h, at: atDraft} }

// HasHistory reports whether there's a history to go through.
func (w *Walk) HasHistory() bool { return w.history != nil }

// Reset goes back to the end of the history, and forgets the draft.
func (w *Walk) Reset() { *w = Of(w.history) }

// Submitted adds v to the history, if there is one, and goes back to its end.
func (w *Walk) Submitted(v string) {
	if w.history != nil {
		w.history.Add(v)
	}
	w.Reset()
}

// Walking reports whether the input shows a value from its history.
func (w *Walk) Walking() bool { return w.history != nil && w.at != atDraft }

// CanGoBack reports whether Older has a value to show in place of shown, the value
// in the input. There has to be a history.
func (w *Walk) CanGoBack(shown string) bool {
	_, ok := w.older(shown)
	return ok
}

// Older puts the value before the one shown in ed, with the caret at its end, and
// reports whether there was one. load puts a value in ed that wasn't there before.
func (w *Walk) Older(ed *textedit.Model, shown string, load func(v string)) bool {
	at, ok := w.older(shown)
	if ok {
		w.show(at, ed, shown, load)
	}
	return ok
}

// Newer puts the value after the one shown in ed, as Older does, or past the
// newest, the draft. It's only for while the input shows a value from its history.
func (w *Walk) Newer(ed *textedit.Model, shown string, load func(v string)) {
	w.show(w.newer(shown), ed, shown, load)
}

func (w *Walk) show(at int, ed *textedit.Model, shown string, load func(v string)) {
	if w.left == nil {
		w.left = map[int]leftText{}
	}
	w.left[w.at], w.at = leftText{value: shown, snap: ed.Snapshot()}, at
	// Undo is for the edits of one value. If it went back to the value before,
	// it would leave the input's place in the history behind.
	if l, ok := w.left[at]; ok {
		ed.Restore(l.snap)
		ed.SetCursor(ed.Buffer().End(), false)
	} else {
		load(w.text(at))
	}
}

func (w *Walk) text(at int) string {
	if l, ok := w.left[at]; ok {
		return l.value
	}
	return w.history.values[at-w.history.dropped]
}

// older returns the number of the value before the one shown. It passes over
// those that are the same as shown, the text in the input, because going to
// one would look like the key did nothing. That's so after a submit that
// leaves the text in the input.
func (w *Walk) older(shown string) (at int, ok bool) {
	for at = min(w.at, w.history.end()); at > w.history.dropped; {
		at--
		if w.text(at) != shown {
			return at, true
		}
	}
	return 0, false
}

// newer returns the number of the value after the one shown, or atDraft past
// the newest. Like older, it passes over those that are the same.
func (w *Walk) newer(shown string) int {
	// The value shown may have been dropped since, and others after it.
	for at := max(w.at+1, w.history.dropped); at < w.history.end(); at++ {
		if w.text(at) != shown {
			return at
		}
	}
	return atDraft
}
