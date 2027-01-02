// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// recording is a key that's being pressed, or typed as text.
type recording struct {
	id      string // the binding that gets it, or "" to search for it
	slot    int    // which of its keys it replaces, or how many there are to add one
	strokes []string
	seq     int      // counts the keys pressed, so that an earlier wait doesn't end this one
	taken   []string // the bindings that have what's pressed so far
	waits   []wait   // what it would wait for, or make wait
	err     error    // what's wrong with the one that's typed
}

func (r *recording) pressed() string { return strings.Join(r.strokes, " ") }

// waitedMsg ends a recording, unless another key was pressed since.
type waitedMsg struct {
	m   *Model
	seq int
}

// Recording reports whether the editor waits for a key to bind or to find. It takes every key
// then, including those that quit the program.
func (m *Model) Recording() bool { return m.mode == recordMode }

// busyWith returns the binding that gets a key, or "" if none does.
func (m *Model) busyWith() string {
	switch m.mode {
	case recordMode, typeMode:
		return m.rec.id
	case askMode:
		return m.ask.id
	case rowsMode, searchMode:
	}
	return ""
}

// cancel ends a recording, typing or a question, and changes nothing.
func (m *Model) cancel() {
	switch m.mode {
	case recordMode, typeMode, askMode:
		m.rec = recording{seq: m.rec.seq}
		m.ask = question{}
		m.setMode(rowsMode)
	case rowsMode, searchMode:
	}
}

// begin has the next key go to slot of the binding under the cursor.
func (m *Model) begin(md mode, slot int) tea.Cmd {
	r := m.current()
	if r == nil {
		return nil
	}
	m.cancel()
	m.rec = recording{id: r.b.ID, slot: min(slot, len(r.keys)), seq: m.rec.seq}
	m.pick = m.rec.slot
	if md == typeMode {
		m.typed.SetValue("")
	}
	m.setMode(md)
	if !m.Focused() {
		return m.Focus()
	}
	return nil
}

// Change records a key for the binding under the cursor, as its [KeyMap] key does. It goes in
// place of the picked one. On a widget's row, it folds or unfolds the widget.
func (m *Model) Change() tea.Cmd {
	if e := m.at(); e != nil && e.row == nil {
		return m.fold(e.g, !e.g.closed)
	}
	return m.begin(recordMode, m.pick)
}

// Add records one more key for the binding under the cursor.
func (m *Model) Add() tea.Cmd {
	if r := m.current(); r != nil {
		return m.begin(recordMode, len(r.keys))
	}
	return nil
}

// Type has a key typed as text, in place of the picked one.
func (m *Model) Type() tea.Cmd { return m.begin(typeMode, m.pick) }

// Find records a key, and then shows the bindings that have it.
func (m *Model) Find() tea.Cmd {
	m.cancel()
	m.setMode(recordMode)
	if !m.Focused() {
		return m.Focus()
	}
	return nil
}

// stroke takes a key press for the recording.
func (m *Model) stroke(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if k.IsRepeat || isModifier(k.Code) {
		return nil, true
	}
	s := k.String()
	if key.Valid(s) != nil {
		return m.say(style.Warning, "that key can't be bound"), true
	}
	m.rec.strokes = append(m.rec.strokes, s)
	return m.await(), true
}

// await ends the recording if no other key is pressed for a while.
func (m *Model) await() tea.Cmd {
	m.rec.seq++
	m.rec.taken, m.rec.waits = nil, nil
	if r := m.byID[m.rec.id]; r != nil {
		k := m.rec.pressed()
		m.rec.taken, m.rec.waits = m.takenBy(map[string][]string{r.b.ID: append(slices.Clone(r.keys), k)}, r.b.ID, k)
	}
	msg := waitedMsg{m: m, seq: m.rec.seq}
	return tea.Tick(m.wait, func(time.Time) tea.Msg { return msg })
}

// back drops the last key of the recording.
func (m *Model) back() tea.Cmd {
	m.rec.strokes = m.rec.strokes[:len(m.rec.strokes)-1]
	if len(m.rec.strokes) == 0 {
		m.rec.seq++ // what was pressed isn't awaited anymore
		m.rec.taken, m.rec.waits = nil, nil
		return nil
	}
	return m.await()
}

// isModifier reports whether c is a key that only changes others. Some terminals report
// those by themselves.
func isModifier(c rune) bool {
	return c >= tea.KeyLeftShift && c <= tea.KeyIsoLevel5Shift ||
		c == tea.KeyCapsLock || c == tea.KeyNumLock || c == tea.KeyScrollLock
}

// recorded ends the recording, and binds or finds what was pressed.
func (m *Model) recorded() tea.Cmd {
	rec := m.rec
	m.cancel()
	if rec.id == "" {
		m.Search(`"` + rec.pressed() + `"`)
		return nil
	}
	return m.propose(rec, rec.pressed())
}

// typedKey ends typing. It doesn't if what's typed isn't a key.
func (m *Model) typedKey() tea.Cmd {
	rec, k := m.rec, normal(m.typed.Value())
	if k == "" {
		m.cancel()
		return nil
	}
	if err := key.Valid(k); err != nil {
		if inner := errors.Unwrap(err); inner != nil {
			err = inner // without the key, which is right above it
		}
		m.rec.err = err
		return nil
	}
	m.cancel()
	return m.propose(rec, k)
}

// question is what to do about a key that another binding has.
type question struct {
	id     string
	key    string   // the new one
	old    string   // the one it replaces, or "" if it's one more
	keys   []string // what the binding has with it
	others []string // the bindings that have it too

	answers []answer
	at      int // the one that's picked
}

// answer is what a question can be answered with.
type answer uint8

const (
	swap answer = iota
	unbind
	both
	never
)

// canSwap reports whether the other binding of q can have the key that this one had.
func (m *Model) canSwap(q *question) bool {
	if q.old == "" || len(q.others) != 1 {
		return false
	}
	other := m.byID[q.others[0]]
	taken, _ := m.takenBy(map[string][]string{
		q.id: q.keys, other.b.ID: replaced(other.keys, q.key, q.old),
	}, other.b.ID, q.old)
	return len(taken) == 0
}

// replaced returns keys with k in the place of old, once.
func replaced(keys []string, old, k string) []string {
	out := slices.Clone(keys)
	if i := index(out, old); i >= 0 {
		out[i] = k
	}
	return once(out)
}

// without returns keys but for k.
func without(keys []string, k string) []string {
	return slices.DeleteFunc(slices.Clone(keys), func(o string) bool { return normal(o) == normal(k) })
}

// once returns keys without those that are there before.
func once(keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if !has(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// takenBy returns the listed bindings that the one with the given ID would share k with, if
// those in keys had these, and which keys would wait for another.
func (m *Model) takenBy(keys map[string][]string, id, k string) (taken []string, waits []wait) {
	k = normal(k)
	over := m.km.Overrides()
	maps.Copy(over, keys)
	for _, c := range m.conflicts(over) {
		if c.Prefix {
			for _, w := range m.waits(c) {
				if w.short.b.ID == id && w.key == k || w.long.b.ID == id && w.seq == k {
					waits = append(waits, w)
				}
			}
			continue
		}
		if c.Key != k || !slices.ContainsFunc(c.Bindings, func(b key.Binding) bool { return b.ID == id }) {
			continue
		}
		for _, o := range m.others(m.byID[id], c) {
			if !slices.Contains(taken, o) {
				taken = append(taken, o)
			}
		}
	}
	return taken, waits
}

// propose binds k to what rec is for, or asks what to do if another binding has it.
func (m *Model) propose(rec recording, k string) tea.Cmd {
	r := m.byID[rec.id]
	q := question{id: rec.id, key: k}
	keys := slices.Clone(r.keys)
	if at := index(keys, k); at >= 0 {
		m.pick = at
		if at == rec.slot {
			return nil
		}
		return m.say(style.Neutral, r.b.Label+" has "+key.Format(k)+" already")
	}
	if rec.slot < len(keys) {
		q.old, keys[rec.slot] = keys[rec.slot], k
	} else {
		keys = append(keys, k)
	}
	q.keys = keys
	if q.others, _ = m.takenBy(map[string][]string{q.id: keys}, q.id, k); len(q.others) > 0 {
		q.answers = []answer{unbind, both, never}
		if m.canSwap(&q) {
			q.answers = slices.Insert(q.answers, 0, swap)
		}
		m.ask = q
		m.setMode(askMode)
		return nil
	}
	cmd := m.apply(assign{id: q.id, keys: keys})
	m.pick = rec.slot
	return tea.Batch(m.say(style.Neutral, "bound "+r.b.Label+" to "+key.Format(k)), cmd)
}

// turn picks the answer n after this one.
func (m *Model) turn(n int) tea.Cmd {
	all := len(m.ask.answers)
	m.ask.at = (m.ask.at + n + all) % all
	return nil
}

// reply answers the question.
func (m *Model) reply(a answer) tea.Cmd {
	q := m.ask
	m.cancel()
	label := m.byID[q.id].b.Label
	as := []assign{{id: q.id, keys: q.keys}}
	what := ""
	switch a {
	case swap:
		other := m.byID[q.others[0]]
		as = append(as, assign{id: other.b.ID, keys: replaced(other.keys, q.key, q.old)})
		what = "swapped " + label + " with " + other.b.Label
	case unbind:
		for _, id := range q.others {
			as = append(as, assign{id: id, keys: without(m.byID[id].keys, q.key)})
		}
		what = "bound " + label + " to " + key.Format(q.key) + " instead"
	case both:
		what = "bound " + label + " to " + key.Format(q.key) + " too"
	case never:
		return nil
	}
	cmd := m.apply(as...)
	m.pick = index(q.keys, q.key)
	return tea.Batch(m.say(style.Neutral, what), cmd)
}
