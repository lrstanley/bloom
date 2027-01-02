// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/hosted"
	"bloomfx.dev/petals/internal/plural"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// together is how soon after another a change to the same setting is undone along with
// it, so that holding a key down is one change.
const together = time.Second

// noteFor is how long it shows that something was done.
const noteFor = 2 * time.Second

// delta is how a setting changed.
type delta struct {
	r              *Row
	was, now       hosted.Value
	wasSet, nowSet bool
}

// step is what's undone at once.
type step []delta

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

// moved runs after the cursor moved.
func (m *Model) moved() tea.Cmd {
	var cmd tea.Cmd
	if m.edit != nil && m.edit.r != m.current() {
		cmd = m.endEdit(true)
	}
	if m.arrange.paged() && m.filtered() {
		if s := m.section(); s != m.page && m.part != pagesPart {
			m.page = s
			m.syncPages(m.shownPages())
		}
	}
	return cmd
}

// Change changes the setting under the cursor as its [KeyMap] key does: it flips
// a toggle, goes to the next option of a choice, presses a button, opens a select, and
// starts an edit of anything that's typed. On a category, it folds or unfolds it.
func (m *Model) Change() tea.Cmd {
	e := m.at()
	switch {
	case m.edit != nil || e == nil:
		return nil
	case e.kind == headerEntry:
		e.sec.closed = !e.sec.closed
		m.refresh()
		return nil
	case e.row.disabled():
		return m.refuse(e.row)
	}
	r := e.row
	var cmd tea.Cmd
	switch c := r.c; {
	case c.Flip != nil:
		cmd = c.Flip()
	case c.Press != nil:
		cmd = c.Press()
	case c.Open == nil && c.StepBy != nil && c.Picks != nil:
		cmd = m.next(r)
	default:
		return m.begin(r)
	}
	return tea.Batch(cmd, m.pull(r))
}

func (m *Model) refuse(r *Row) tea.Cmd {
	if r.why == "" {
		return nil
	}
	return m.say(style.Warning, r.label+" is "+r.why)
}

// Step changes the setting under the cursor by n steps, as its left and right keys do. It
// reports false if the setting has no steps, as text has none.
func (m *Model) Step(n int) (tea.Cmd, bool) {
	r := m.current()
	if r == nil || m.edit != nil || n == 0 {
		return nil, false
	}
	c := r.c
	on, isBool := c.Value().V.(bool)
	switch {
	case c.Press != nil || c.StepBy == nil && c.Flip == nil:
		return nil, false
	case r.disabled():
		return m.refuse(r), true
	}
	var cmd tea.Cmd
	switch {
	case c.StepBy != nil:
		cmd = c.StepBy(n)
	case isBool:
		if on != (n > 0) {
			cmd = c.Flip()
		}
	default:
		cmd = c.Flip()
	}
	return tea.Batch(cmd, m.pull(r)), true
}

// next picks the option after this one, and the first after the last.
func (m *Model) next(r *Row) tea.Cmd {
	was := r.c.Value()
	cmd := r.c.StepBy(1)
	if r.c.Value().Equal(was) {
		cmd = tea.Batch(cmd, r.c.StepBy(1-r.c.Picks()))
	}
	return cmd
}

// begin gives the keys to the control of r, until the edit ends.
func (m *Model) begin(r *Row) tea.Cmd {
	m.setPart(rowsPart)
	m.edit = &edit{r: r, was: r.c.Value()}
	cmd := r.c.Focus()
	if r.c.Open != nil {
		cmd = tea.Batch(cmd, r.c.Open())
		m.edit.opened = r.c.IsOpen != nil && r.c.IsOpen()
		if !m.edit.opened && !r.c.Types {
			cmd = tea.Batch(cmd, m.endEdit(false)) // it says why it doesn't open
		}
	}
	m.applyKeys()
	return cmd
}

// Editing reports whether a setting is being edited, so that its control has the keys.
func (m *Model) Editing() bool { return m.edit != nil }

// submitted ends the edit of r, once its control was given enter and has nothing against
// the value.
func (m *Model) submitted(r *Row) tea.Cmd {
	if m.edit == nil || m.edit.r != r {
		return nil
	}
	return m.endEdit(true)
}

// endEdit takes the keys back from the control. It keeps the new value if keep is set and
// the control has nothing against it, and otherwise puts back the one from before.
func (m *Model) endEdit(keep bool) tea.Cmd {
	ed := m.edit
	if ed == nil {
		return nil
	}
	m.edit = nil
	m.applyKeys()
	c := ed.r.c
	var cmd tea.Cmd
	if c.Blur != nil {
		cmd = c.Blur()
	}
	if keep && (c.Err == nil || c.Err() == nil) {
		return tea.Batch(cmd, m.pull(ed.r))
	}
	c.SetValue(ed.was)
	if c.HideErr != nil {
		c.HideErr()
	}
	return cmd
}

// pull takes in a value that the user changed.
func (m *Model) pull(r *Row) tea.Cmd {
	if !r.c.HasValue() {
		return nil
	}
	v := r.c.Value()
	if v.Equal(r.last) {
		return nil
	}
	d := delta{r: r, was: r.last, wasSet: r.set, now: v, nowSet: true}
	if m.dropSame && v.Equal(r.def) {
		d.nowSet = false
	}
	r.last, r.set = v, d.nowSet
	if !r.store() {
		r.put(d.was, d.wasSet)
		r.err = hosted.ErrRange
		return nil
	}
	now := m.now()
	if n := len(m.done); n > 0 && len(m.undone) == 0 && len(m.done[n-1]) == 1 && m.done[n-1][0].r == r &&
		m.done[n-1][0].nowSet && now.Sub(m.stepped) < together {
		m.done[n-1][0].now, m.done[n-1][0].nowSet = d.now, d.nowSet
	} else {
		m.done = append(m.done, step{d})
	}
	m.undone, m.stepped = nil, now
	return m.report(step{d})
}

// report tells the program about changes, and saves them.
func (m *Model) report(ds step) tea.Cmd {
	msg := ChangeMsg{ID: m.id, Changes: make([]Change, len(ds))}
	for i, d := range ds {
		r := d.r
		r.err = nil
		c := Change{Key: r.key, Value: r.value(), Unset: !r.set}
		c.Was = d.was.V
		if r.bound != nil {
			c.Was = r.bound.Convert(d.was)
		}
		msg.Changes[i] = c
	}
	cmd := m.queue(msg.Changes)
	m.refresh()
	if m.onChange != nil {
		return tea.Batch(m.onChange(msg), cmd)
	}
	return tea.Batch(func() tea.Msg { return msg }, cmd)
}

// Reset unsets the settings with the given keys, as a click on their marks does. Each
// then has its default, and the program is told to take it out of its file (see
// [Change.Unset]). It's undone as one change.
func (m *Model) Reset(keys ...string) tea.Cmd {
	rows := make([]*Row, 0, len(keys))
	for _, k := range keys {
		if r := m.byKey[k]; r != nil {
			rows = append(rows, r)
		}
	}
	return m.reset(rows, "")
}

// ResetAll unsets every setting, as [Model.Reset] does. One that's [Row.Locked] stays as
// it is.
func (m *Model) ResetAll() tea.Cmd { return m.reset(m.rows, "every setting") }

// reset unsets those of rows that are set. what says what they are, if there's more than
// one.
func (m *Model) reset(rows []*Row, what string) tea.Cmd {
	cmd := m.endEdit(m.edit != nil && !slices.Contains(rows, m.edit.r))
	var ds step
	for _, r := range rows {
		if !r.set || r.disabled() {
			continue
		}
		d := delta{r: r, was: r.last, wasSet: true, now: r.def}
		r.put(r.def, false)
		ds = append(ds, d)
	}
	if len(ds) == 0 {
		return cmd
	}
	m.done, m.undone, m.stepped = append(m.done, ds), nil, time.Time{}
	switch {
	case len(ds) == 1:
		what = ds[0].r.label
	case what == "":
		what = plural.Of(len(ds), "setting")
	}
	return tea.Batch(cmd, m.say(style.Neutral, "reset "+what), m.report(ds))
}

// resetHere resets what's under the cursor.
func (m *Model) resetHere() tea.Cmd {
	e := m.at()
	switch {
	case e == nil:
		return nil
	case e.kind == headerEntry:
		return m.reset(e.sec.rows, e.sec.title)
	case e.row.set && e.row.disabled():
		return m.refuse(e.row)
	}
	return m.reset([]*Row{e.row}, "")
}

// Undo takes back the last change or reset, including whether the setting was set. It moves
// the cursor there.
func (m *Model) Undo() tea.Cmd {
	cmd := m.endEdit(true)
	n := len(m.done)
	if n == 0 {
		return cmd
	}
	ds := m.done[n-1]
	m.done, m.undone = m.done[:n-1], append(m.undone, ds)
	back := make(step, len(ds))
	for i, d := range ds {
		back[i] = delta{r: d.r, was: d.now, wasSet: d.nowSet, now: d.was, nowSet: d.wasSet}
	}
	return tea.Batch(cmd, m.replay(back, "undid "))
}

// Redo does again what was undone last.
func (m *Model) Redo() tea.Cmd {
	n := len(m.undone)
	if n == 0 || m.edit != nil {
		return nil
	}
	ds := m.undone[n-1]
	m.undone, m.done = m.undone[:n-1], append(m.done, ds)
	return m.replay(ds, "redid ")
}

func (m *Model) replay(ds step, did string) tea.Cmd {
	for _, d := range ds {
		d.r.put(d.now, d.nowSet)
	}
	m.stepped = time.Time{}
	what := ds[0].r.label
	if len(ds) > 1 {
		what = plural.Of(len(ds), "setting")
	}
	cmd := m.report(ds)
	if r := ds[0].r; r.shown() {
		m.showRow(r)
		m.list.SetCursor(r.key)
	}
	return tea.Batch(m.say(style.Neutral, did+what), cmd)
}

// less steps back, folds a category, or goes to the category from a setting without steps.
func (m *Model) less(split bool) tea.Cmd {
	e := m.at()
	if e == nil {
		return nil
	}
	if e.kind == headerEntry {
		return m.fold(e.sec, true)
	}
	if cmd, ok := m.Step(-1); ok {
		return cmd
	}
	switch s := e.row.sec.root(); {
	case split:
		return m.setPart(pagesPart)
	case m.arrange == Sections && s != nil && m.list.SetCursor(s.key):
		return m.moved()
	}
	return nil
}

// more steps on, or unfolds a category.
func (m *Model) more() tea.Cmd {
	e := m.at()
	if e == nil {
		return nil
	}
	if e.kind == headerEntry {
		return m.fold(e.sec, false)
	}
	cmd, _ := m.Step(1)
	return cmd
}

func (m *Model) fold(s *Section, folded bool) tea.Cmd {
	if s.closed != folded && !m.filtered() {
		s.closed = folded
		m.refresh()
	}
	return nil
}

// handlers returns the inspector's key handlers.
// split is whether the categories are beside the settings, rather than in tabs.
func (m *Model) handlers(split bool) []key.Handler {
	km := m.keys.Get()
	onRows := func() bool { return m.part == rowsPart && m.edit == nil }
	onPages := func() bool { return m.part == pagesPart }
	idle := func() bool { return m.part != searchPart && m.edit == nil }
	typing := func() bool { return m.part == searchPart }
	editing := func() bool { return m.edit != nil }
	do := func(b key.Binding, fn func() tea.Cmd, when func() bool) key.Handler { return key.Do(b, fn).When(when) }
	none := func(fn func()) func() tea.Cmd { return func() tea.Cmd { fn(); return nil } }
	toRows := func() tea.Cmd { return m.setPart(rowsPart) }

	hs := []key.Handler{
		// An open menu takes the key first, to close.
		do(km.Cancel, func() tea.Cmd { return m.endEdit(false) }, func() bool {
			return m.edit != nil && (m.edit.r.c.IsOpen == nil || !m.edit.r.c.IsOpen())
		}),
		do(km.Commit, func() tea.Cmd { return m.endEdit(true) }, editing),
		do(km.Commit, toRows, typing),
		do(km.Change, m.Change, onRows),
		do(km.Change, toRows, onPages),
		do(km.More, toRows, onPages),
		do(km.Less, func() tea.Cmd { return m.less(split) }, onRows),
		do(km.More, m.more, onRows),
		do(km.Reset, m.resetHere, func() bool { return onRows() && m.resettable() }),
		do(km.Undo, m.Undo, func() bool { return idle() && len(m.done) > 0 }),
		do(km.Redo, m.Redo, func() bool { return idle() && len(m.undone) > 0 }),
		do(km.Retry, m.Retry, func() bool { return len(m.failed) > 0 }),
		do(km.Search, m.OpenSearch, func() bool { return m.searchable && m.part != searchPart && m.edit == nil }),
		do(km.ClearSearch, m.ClearSearch, func() bool { return m.edit == nil && (typing() || m.filtered()) }),
		do(km.Modified, none(func() { m.OnlyModified(!m.only) }), func() bool { return idle() && (m.only || m.anySet()) }),
		do(km.NextCategory, func() tea.Cmd { return m.stepPage(1) }, idle),
		do(km.PrevCategory, func() tea.Cmd { return m.stepPage(-1) }, idle),
		do(km.NextPane, toRows, func() bool { return split && onPages() }),
		do(km.PrevPane, func() tea.Cmd { return m.setPart(pagesPart) },
			func() bool { return split && m.part == rowsPart }),
	}
	return append(hs, m.extra...)
}

func (m *Model) anySet() bool {
	for _, r := range m.rows {
		if r.set {
			return true
		}
	}
	return false
}

// resettable reports whether there's something to reset under the cursor.
func (m *Model) resettable() bool {
	e := m.at()
	switch {
	case e == nil:
		return false
	case e.kind == headerEntry:
		return e.sec.set() > 0
	}
	return e.row.set
}

// Update handles a message, and reports whether it used it. f is the frame on screen. Pass
// it every message after [bloom.Root.Update] has handled it. It gives the controls their
// messages, takes in what the user changed in them, and keeps what's typed once the focus
// has left.
//
// Update ignores key presses. They reach the inspector's node with Root.Update, or through
// [Model.HandleKey].
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if s, ok := msg.(savedMsg); ok && s.m == m {
		return m.saved(s), true
	}
	if m.part == pagesPart && f != nil && !m.isSplit(f) {
		m.setPart(rowsPart) // the window got too narrow for them
	}
	var cmds []tea.Cmd
	used := false
	took := func(cmd tea.Cmd, ok bool) { cmds, used = append(cmds, cmd), used || ok }
	if m.part == searchPart && m.Focused() {
		took(m.search.Update(msg, f))
	}
	for _, r := range m.rows {
		if r.c.Update != nil {
			took(r.c.Update(msg, f))
		}
	}
	_, released := msg.(tea.MouseReleaseMsg)
	return tea.Batch(append(cmds, m.sync(released))...), used
}

// sync takes in what the user did to the controls. released is set as a mouse button comes
// up.
func (m *Model) sync(released bool) tea.Cmd {
	var cmds []tea.Cmd
	if m.edit != nil && !m.Focused() {
		cmds = append(cmds, m.endEdit(true))
	}
	for _, r := range m.rows {
		if m.edit != nil && m.edit.r == r {
			continue
		}
		if r.c.Focused() {
			// The mouse did that.
			if r.c.Value().Equal(r.last) && (r.c.Types || r.c.Open != nil) {
				cmds = append(cmds, m.adopt(r))
				continue
			}
			if r.c.Blur != nil {
				cmds = append(cmds, r.c.Blur())
			}
		}
		cmds = append(cmds, m.pull(r))
	}
	if ed := m.edit; ed != nil {
		changed := !ed.r.c.Value().Equal(ed.was)
		open := ed.r.c.IsOpen != nil && ed.r.c.IsOpen()
		switch {
		case ed.opened && !open && (changed || !ed.r.c.Types):
			cmds = append(cmds, m.endEdit(true)) // picked, or closed without
		case released && changed && ed.r.c.StepBy != nil:
			cmds = append(cmds, m.endEdit(true)) // the mouse stepped it
		default:
			ed.opened = open
		}
	}
	if m.turned() {
		m.refresh()
	}
	if m.edit != nil && m.edit.r != m.current() {
		cmds = append(cmds, m.endEdit(true)) // it isn't in sight anymore
	}
	return tea.Batch(cmds...)
}

// adopt takes the edit that a click on the control of r began as the one in progress.
func (m *Model) adopt(r *Row) tea.Cmd {
	cmd := m.endEdit(true)
	m.part = rowsPart
	m.edit = &edit{r: r, was: r.last, opened: r.c.IsOpen != nil && r.c.IsOpen()}
	m.list.SetCursor(r.key)
	m.focusParts()
	m.applyKeys()
	return cmd
}

// turned reports whether something is shown now that wasn't, or the other way around,
// because of what When says.
func (m *Model) turned() bool {
	changed := false
	for _, r := range m.rows {
		if on := r.shown(); on != r.was {
			r.was, changed = on, true
		}
	}
	return changed
}

// HandleKey handles key press k, and reports whether it used it. f is the frame on screen.
// It's for a program that routes keys itself rather than with [bloom.Root.Update].
//
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	after := func(cmd tea.Cmd) (tea.Cmd, bool) { return tea.Batch(cmd, m.sync(false)), true }
	if ed := m.edit; ed != nil && ed.r.c.HandleKey != nil && (!m.keys.Get().Cancel.Matches(k) || ed.opened) {
		if cmd, used := ed.r.c.HandleKey(k, f); used {
			return after(cmd)
		}
	}
	if m.part == searchPart {
		if cmd, used := m.search.HandleKey(k, f); used {
			return after(cmd)
		}
	}
	for _, l := range []interface {
		HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool)
	}{m.list, m.pages} {
		if cmd, used := l.HandleKey(k, f); used {
			return after(cmd)
		}
	}
	cmd, used := key.Run(k, m.handlers(m.isSplit(f))...)
	if used {
		return after(cmd)
	}
	return cmd, false
}

// isSplit reports whether the categories are beside the settings in f.
func (m *Model) isSplit(f *bloom.Frame) bool {
	if m.arrange != Split || f == nil {
		return m.arrange == Split
	}
	_, ok := f.Rect(m.pages.ID())
	return ok
}
