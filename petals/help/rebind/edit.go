// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/plural"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// noteFor is how long it shows that something was done.
const noteFor = 2 * time.Second

// savingAfter is how long a save takes before it shows, so that a quick one doesn't flash.
const savingAfter = 300 * time.Millisecond

// note says for a moment what was done.
type note struct {
	text  string
	tone  style.Tone
	until time.Time
}

func (m *Model) say(tone style.Tone, text string) tea.Cmd {
	m.note = note{text: text, tone: tone, until: m.now().Add(noteFor)}
	return redraw.After(noteFor)
}

// assign is the keys a binding gets. Its default ones take it out of the keymap.
type assign struct {
	id   string
	keys []string
}

// override is what the keymap has for a binding, if it has something.
type override struct {
	keys []string
	set  bool
}

// delta is how a binding changed.
type delta struct {
	r        *row
	was, now override
}

// step is what's undone at once.
type step []delta

// apply rebinds bindings as one change.
func (m *Model) apply(as ...assign) tea.Cmd {
	var ds step
	for _, a := range as {
		r := m.byID[a.id]
		d := delta{r: r, was: r.override(), now: override{keys: a.keys, set: !slices.Equal(a.keys, r.b.Keys)}}
		if d.now.set != d.was.set || !slices.Equal(a.keys, r.keys) {
			ds = append(ds, d)
		}
	}
	if len(ds) == 0 {
		return nil
	}
	m.done, m.undone = append(m.done, ds), nil
	return m.put(ds)
}

// override returns what the keymap has for r.
func (r *row) override() override { return override{keys: r.keys, set: r.set} }

// put gives the bindings of ds their new keys, tells the program, and saves.
func (m *Model) put(ds step) tea.Cmd {
	over := m.km.Overrides()
	msg := ChangeMsg{ID: m.id, Changes: make([]Change, len(ds))}
	for i, d := range ds {
		c := Change{ID: d.r.b.ID, Was: slices.Clone(d.r.keys), Unset: !d.now.set}
		if d.now.set {
			over[c.ID] = d.now.keys
			c.Keys = slices.Clone(d.now.keys)
		} else {
			delete(over, c.ID)
			c.Keys = slices.Clone(d.r.b.Keys)
		}
		msg.Changes[i] = c
	}
	_ = m.km.Set(over) //nolint:errcheck // a conflict shows, and the keys are valid
	if m.query != "" {
		// What was found by its key stays once that changed.
		m.stay = map[string]bool{}
		for _, e := range m.entries {
			if e.row != nil {
				m.stay[e.row.b.ID] = true
			}
		}
	}
	m.reread()
	m.applyKeys() // one of them may be the list's
	cmd := m.save()
	if m.onChange != nil {
		return tea.Batch(m.onChange(msg), cmd)
	}
	return tea.Batch(func() tea.Msg { return msg }, cmd)
}

// Remove takes the picked key from the binding under the cursor, as its [KeyMap] key does.
func (m *Model) Remove() tea.Cmd {
	r := m.current()
	if r == nil || m.pick >= len(r.keys) {
		return nil
	}
	at := m.pick
	gone := r.keys[at]
	m.cancel()
	cmd := m.apply(assign{id: r.b.ID, keys: slices.Delete(slices.Clone(r.keys), at, at+1)})
	m.pick = min(at, max(len(r.keys)-1, 0))
	what := "took " + key.Format(gone) + " from " + r.b.Label
	if len(r.keys) == 0 {
		what = "turned " + r.b.Label + " off"
	}
	return tea.Batch(m.say(style.Neutral, what), cmd)
}

// Reset gives the bindings with the given IDs their default keys. It's undone as one change.
func (m *Model) Reset(ids ...string) tea.Cmd {
	rows := make([]*row, 0, len(ids))
	for _, id := range ids {
		if r := m.byID[id]; r != nil {
			rows = append(rows, r)
		}
	}
	return m.reset(rows, "")
}

// ResetAll gives every binding that's listed its default keys.
func (m *Model) ResetAll() tea.Cmd { return m.reset(m.rows, "every key") }

// reset takes those of rows out of the keymap that are in it. what says what they are, if
// there's more than one. Without it, they're counted.
func (m *Model) reset(rows []*row, what string) tea.Cmd {
	m.cancel()
	var as []assign
	for _, r := range rows {
		if r.set {
			as = append(as, assign{id: r.b.ID, keys: r.b.Keys})
		}
	}
	switch {
	case len(as) == 0:
		return nil
	case len(as) == 1:
		what = m.byID[as[0].id].b.Label
	case what == "":
		what = plural.Of(len(as), "binding")
	}
	cmd := m.apply(as...)
	return tea.Batch(m.say(style.Neutral, "reset "+what), cmd)
}

// resetHere resets what's under the cursor.
func (m *Model) resetHere() tea.Cmd {
	e := m.at()
	switch {
	case e == nil:
		return nil
	case e.row == nil:
		return m.reset(e.g.rows, e.g.title)
	}
	return m.reset([]*row{e.row}, "")
}

// Undo takes back the last change or reset. It moves the cursor there, if it's shown.
func (m *Model) Undo() tea.Cmd {
	m.cancel()
	n := len(m.done)
	if n == 0 {
		return nil
	}
	ds := m.done[n-1]
	m.done, m.undone = m.done[:n-1], append(m.undone, ds)
	back := make(step, len(ds))
	for i, d := range ds {
		back[i] = delta{r: d.r, was: d.now, now: d.was}
	}
	return m.replay(back, "undid ")
}

// Redo does again what was undone last.
func (m *Model) Redo() tea.Cmd {
	m.cancel()
	n := len(m.undone)
	if n == 0 {
		return nil
	}
	ds := m.undone[n-1]
	m.undone, m.done = m.undone[:n-1], append(m.done, ds)
	return m.replay(ds, "redid ")
}

func (m *Model) replay(ds step, did string) tea.Cmd {
	cmd := m.put(ds)
	m.SetCursor(ds[0].r.b.ID)
	what := ds[0].r.b.Label
	if len(ds) > 1 {
		what = plural.Of(len(ds), "binding")
	}
	return tea.Batch(m.say(style.Neutral, did+what), cmd)
}

// saver saves the keymap with the program's function, one save at a time.
type saver struct {
	fn    func(overrides map[string][]string) error
	busy  bool
	again bool // something changed since the save in progress began
	since time.Time
	why   error // the last save failed
}

// savedMsg is how a save went.
type savedMsg struct {
	m   *Model
	err error
}

// SaveWith sets fn to save the user's keys, for example to the program's config file. It gets
// all that aren't the default ones, by ID, as [key.NewMap] takes them. It runs after each
// change, in a command, so it can take its time and mustn't touch the model. Only one runs at
// a time.
//
//	m.SaveWith(func(overrides map[string][]string) error {
//		file.Keys = overrides
//		return file.Write()
//	})
//
// The editor shows that they were saved, or why not. They're then saved with the next
// change, or by [Model.Retry].
//
// [key.NewMap]: https://pkg.go.dev/bloomfx.dev/bloom/key#NewMap
func (m *Model) SaveWith(fn func(overrides map[string][]string) error) *Model { m.fn = fn; return m }

func (m *Model) save() tea.Cmd {
	switch {
	case m.fn == nil:
		return nil
	case m.busy:
		m.again = true
		return nil
	}
	m.busy, m.again, m.since, m.why = true, false, m.now(), nil
	fn, over := m.fn, m.km.Overrides()
	return tea.Batch(redraw.After(savingAfter), func() tea.Msg { return savedMsg{m: m, err: fn(over)} })
}

// saved takes in how a save went.
func (m *Model) saved(err error) tea.Cmd {
	m.busy, m.why = false, err
	switch {
	case m.again:
		return m.save()
	case err != nil:
		return nil
	}
	return m.say(style.Success, "saved")
}

// Retry saves again what couldn't be saved.
func (m *Model) Retry() tea.Cmd {
	if m.busy || m.why == nil {
		return nil
	}
	return m.save()
}

// IsSaving reports whether a save is in progress.
func (m *Model) IsSaving() bool { return m.busy }

func (m *Model) fold(g *group, closed bool) tea.Cmd {
	if g.closed != closed && !m.filtered() {
		g.closed = closed
		m.refresh()
	}
	return nil
}

// step picks the key n after this one, or folds and unfolds a widget.
func (m *Model) step(n int) tea.Cmd {
	if e := m.at(); e != nil && e.row == nil {
		return m.fold(e.g, n < 0)
	}
	m.pick += n
	m.keepPick()
	return nil
}

// handlers returns the editor's key handlers.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	in := func(mds ...mode) func() bool { return func() bool { return slices.Contains(mds, m.mode) } }
	and := func(a, b func() bool) func() bool { return func() bool { return a() && b() } }
	do := func(b key.Binding, fn func() tea.Cmd, when func() bool) key.Handler { return key.Do(b, fn).When(when) }
	none := func(fn func()) func() tea.Cmd { return func() tea.Cmd { fn(); return nil } }

	rows, asked := in(rowsMode), in(askMode)
	taking := in(recordMode, askMode)
	pressed := and(in(recordMode), func() bool { return len(m.rec.strokes) > 0 })
	onKey := and(rows, func() bool { return m.current() != nil })

	hs := []key.Handler{
		key.Captures(key.CaptureAll).When(taking),
		do(km.Cancel, none(m.cancel), in(recordMode, typeMode, askMode)),
		do(km.Keep, m.recorded, pressed),
		do(km.Back, m.back, pressed),
		do(km.Keep, m.typedKey, in(typeMode)),
		do(km.Keep, func() tea.Cmd { return m.reply(m.ask.answers[m.ask.at]) }, asked),
		do(km.Prev, func() tea.Cmd { return m.turn(-1) }, asked),
		do(km.Next, func() tea.Cmd { return m.turn(1) }, asked),
		do(km.Swap, func() tea.Cmd { return m.reply(swap) }, and(asked, func() bool { return m.ask.answers[0] == swap })),
		do(km.Unbind, func() tea.Cmd { return m.reply(unbind) }, asked),
		do(km.Both, func() tea.Cmd { return m.reply(both) }, asked),
		key.Func(m.stroke).When(in(recordMode)),
		key.Swallow().When(taking),

		do(km.Change, m.Change, rows),
		do(km.Keep, none(func() { m.setMode(rowsMode) }), in(searchMode)),
		do(km.Add, m.Add, onKey),
		do(km.Type, m.Type, onKey),
		do(km.Remove, m.Remove, and(rows, func() bool { r := m.current(); return r != nil && m.pick < len(r.keys) })),
		do(km.Prev, func() tea.Cmd { return m.step(-1) }, rows),
		do(km.Next, func() tea.Cmd { return m.step(1) }, rows),
		do(km.Reset, m.resetHere, and(rows, m.resettable)),
		do(km.Undo, m.Undo, and(rows, func() bool { return len(m.done) > 0 })),
		do(km.Redo, m.Redo, and(rows, func() bool { return len(m.undone) > 0 })),
		do(km.Retry, m.Retry, func() bool { return m.why != nil && !m.busy }),
		do(km.Search, m.OpenSearch, rows),
		do(km.ClearSearch, m.ClearSearch, func() bool { return m.mode == searchMode || m.mode == rowsMode && m.filtered() }),
		do(km.Find, m.Find, rows),
		do(km.Modified, none(func() { m.OnlyModified(!m.onlyBound) }), and(rows, func() bool {
			return m.onlyBound || slices.ContainsFunc(m.rows, func(r *row) bool { return r.set })
		})),
		do(km.NextWidget, func() tea.Cmd { return m.stepWidget(1) }, rows),
		do(km.PrevWidget, func() tea.Cmd { return m.stepWidget(-1) }, rows),
		do(km.Conflict, m.nextClash, and(rows, func() bool { return m.clashes > 0 })),
	}
	return append(hs, m.extra...)
}

// resettable reports whether there's something to reset under the cursor.
func (m *Model) resettable() bool {
	e := m.at()
	switch {
	case e == nil:
		return false
	case e.row == nil:
		return e.g.set() > 0
	}
	return e.row.set
}

// set returns how many bindings of g are rebound.
func (g *group) set() int { return countSet(g.rows) }

func countSet(rows []*row) int {
	n := 0
	for _, r := range rows {
		if r.set {
			n++
		}
	}
	return n
}

// Update handles a message, and reports whether it used it. f is the frame on screen. Pass it
// every message after [bloom.Root.Update] has handled it. A recording ends with one of them.
//
// Update ignores key presses. They reach the editor's node with Root.Update, or through
// [Model.HandleKey].
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	m.sync()
	switch msg := msg.(type) {
	case savedMsg:
		if msg.m == m {
			return m.saved(msg.err), true
		}
	case waitedMsg:
		if msg.m != m {
			break
		}
		if m.mode == recordMode && msg.seq == m.rec.seq && len(m.rec.strokes) > 0 {
			return m.recorded(), true
		}
		return nil, true
	}
	if !m.Focused() {
		return nil, false
	}
	switch m.mode {
	case searchMode:
		return m.search.Update(msg, f)
	case typeMode:
		return m.typed.Update(msg, f)
	case rowsMode, recordMode, askMode:
	}
	return nil, false
}

// sync takes in what changed around the editor.
func (m *Model) sync() {
	if !m.Focused() {
		m.cancel()
	}
	if m.km.Version() != m.version {
		m.Load() // the program changed it
	}
}

// HandleKey handles key press k, and reports whether it used it. f is the frame on screen.
// It's for a program that routes keys itself rather than with [bloom.Root.Update].
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	m.sync()
	switch m.mode {
	case searchMode:
		if cmd, used := m.search.HandleKey(k, f); used {
			return cmd, true
		}
	case typeMode:
		if cmd, used := m.typed.HandleKey(k, f); used {
			return cmd, true
		}
	case rowsMode, recordMode, askMode:
	}
	if cmd, used := m.list.HandleKey(k, f); used {
		return cmd, true
	}
	return key.Run(k, m.handlers()...)
}
