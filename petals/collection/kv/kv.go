// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package kv

import (
	"slices"
	"time"

	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

const (
	// revealFor is how long a secret stays revealed by default.
	revealFor = 10 * time.Second
	// countdownFrom is how long before a revealed secret hides again that the
	// row starts to count down to it.
	countdownFrom = 10 * time.Second
	// columnWidth is the least width of a column by default, where there's more
	// than one.
	columnWidth = 28
)

// Model is a list of labels, each with its value beside it. Make one with [New].
type Model struct {
	id     bloom.ID
	items  []Item
	styles styled.Styles[Styles]
	look   Look
	keys   key.Keys[KeyMap]

	columns, columnWidth, labelWidth int
	wrap, noCopy, noReveal           bool

	focus   *bloom.Focus
	focused bool
	cursor  int // the item under the cursor, or a heading or past the end for the first item
	column  int // the column that Up and Down keep to
	hovered int // the item under the pointer, or -1

	onCopy      func(k, value string) tea.Cmd
	copied      string // the key of the item copied last
	copiedUntil time.Time

	revealFor time.Duration
	revealed  map[string]time.Time // when each revealed secret hides again, by key

	now func() time.Time
}

// New returns a list of items, with the default styles and keys.
func New(items ...Item) *Model {
	m := &Model{
		id:          bloom.NewID("kv"),
		keys:        key.NewKeys(DefaultKeyMap()),
		columns:     1,
		columnWidth: columnWidth,
		hovered:     -1,
		revealFor:   revealFor,
		revealed:    make(map[string]time.Time),
		now:         time.Now,
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look) })
	return m.OnCopy(nil).SetItems(items...)
}

// ID returns the list's ID. It's the ID of the list's node in the frame, which
// takes focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the list's ID, replacing the one [New] made. Use it to give the
// list an ID that the program can focus with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.id = id; return m }

// ItemID returns the ID of the node of the item with key k, or "" if there's
// none. In a [bloom.Scroll], use it with [bloom.Frame.Reveal] to keep the
// cursor's item in sight.
func (m *Model) ItemID(k string) bloom.ID {
	if i := m.index(k); i >= 0 {
		return m.id.Sub(i)
	}
	return ""
}

// SetItems replaces the items, for example each time a value changes. The cursor
// stays on the item with its key. A secret stays revealed only if its value is
// still the same.
func (m *Model) SetItems(items ...Item) *Model {
	was, at := m.items, m.at()
	m.items = make([]Item, len(items))
	for i := range items {
		m.items[i] = clean(items[i])
	}
	for k := range m.revealed {
		i := m.index(k)
		j := index(was, k)
		if i < 0 || j < 0 || !m.items[i].Secret || m.items[i].Value != was[j].Value {
			delete(m.revealed, k)
		}
	}
	if at >= 0 {
		if i := m.index(was[at].Key); i >= 0 {
			m.cursor = i
		}
	}
	return m
}

// index returns the position of the item with key k, or -1.
func (m *Model) index(k string) int { return index(m.items, k) }

func index(items []Item, k string) int {
	return slices.IndexFunc(items, func(it Item) bool { return !it.heading && it.Key == k })
}

// Look sets how the labels are lined up. The default is [LabelsLeft].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Styles sets how the list looks, whatever the theme. It replaces the styles of
// its [Model.Look].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the list's styles, in place of those of its
// [Model.Look]. The scope passed to fn is for the theme and the layer the list is
// drawn on (see [bloom.Context.Theme]).
//
// fn runs each time the list is drawn. If the styles are slow to make, keep them
// until what they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the keys the list handles while it has focus.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the list look up the keys of its [KeyMap] by ID in lk, for
// example in the user's keymap.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// Columns sets the most columns that the items are in. There are as many as have
// room (see [Model.ColumnWidth]), so a list with two has one in a narrow pane.
// The default is 1.
//
// The items of a group go down the first column, and then down the next.
func (m *Model) Columns(n int) *Model { m.columns = max(n, 1); return m }

// ColumnWidth sets how many cells wide a column is at least, where there's more
// than one. The default is 28.
func (m *Model) ColumnWidth(cells int) *Model { m.columnWidth = max(cells, 1); return m }

// LabelWidth sets how many cells wide the labels are, if they're narrower than
// that, so that the values of several lists line up. Labels take at most two
// fifths of their column.
func (m *Model) LabelWidth(cells int) *Model { m.labelWidth = cells; return m }

// Wrap sets whether values wrap onto as many lines as they need, as with
// [Item.Wrap] for each item. The default is to cut them with "…". The whole value
// is then in a tooltip, in a program with tooltips on (see
// [bloom.WithTooltips]).
func (m *Model) Wrap(wrap bool) *Model { m.wrap = wrap; return m }

// Copyable sets whether a value can be copied, with a click or the [KeyMap] Copy
// key. The default is true. A list whose values can be neither copied nor
// revealed only shows them, and doesn't take focus.
func (m *Model) Copyable(copyable bool) *Model { m.noCopy = !copyable; return m }

// Revealable sets whether the user can reveal a secret, with a button after it or
// the [KeyMap] Reveal key. The default is true.
func (m *Model) Revealable(revealable bool) *Model {
	m.noReveal = !revealable
	if m.noReveal {
		clear(m.revealed)
	}
	return m
}

// RevealFor sets how long a revealed secret shows before it's hidden again. The
// default is 10 seconds. With zero, it shows until it's hidden.
func (m *Model) RevealFor(d time.Duration) *Model { m.revealFor = max(d, 0); return m }

// OnCopy sets what copying does with the value of the item with key k. The
// default puts it on the terminal's clipboard with OSC 52. A program can use its
// own function to write to the system's clipboard too, for example, or to log
// what was copied.
//
// The default does its work with a message of Bubble Tea's own, which holds the
// value and passes through the program's Update.
func (m *Model) OnCopy(fn func(k, value string) tea.Cmd) *Model {
	if fn == nil {
		fn = func(_, value string) tea.Cmd { return tea.SetClipboard(value) }
	}
	m.onCopy = fn
	return m
}

// FocusFrom makes the list take its focus from f, the model's focus. The list is
// then focused while f has its ID, and with [bloom.WithFocus], tab and a click
// can focus it.
//
// Without FocusFrom, the list keeps its own focus, which [Model.Focus],
// [Model.Blur] and a click change. If a node around the list can take the
// model's focus, the list is then drawn focused only while the nearest such node
// has that focus (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the list, unless there's nothing to do in it (see
// [Model.Copyable]).
func (m *Model) Focus() tea.Cmd {
	if !m.active() {
		return nil
	}
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the list.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the list has focus.
func (m *Model) Focused() bool {
	if !m.active() {
		return false
	}
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// active reports whether there's an item that can be copied or revealed.
func (m *Model) active() bool {
	return slices.ContainsFunc(m.items, func(it Item) bool { return m.copies(&it) || m.reveals(&it) })
}

// copies reports whether it can be copied.
func (m *Model) copies(it *Item) bool { return !m.noCopy && it.copied() != "" }

// reveals reports whether it can be revealed.
func (m *Model) reveals(it *Item) bool { return !m.noReveal && it.Secret && it.Value != "" }

// at returns the item under the cursor, or -1 if there are no items.
func (m *Model) at() int {
	if m.cursor < len(m.items) && !m.items[m.cursor].heading {
		return m.cursor
	}
	return slices.IndexFunc(m.items, func(it Item) bool { return !it.heading })
}

// Cursor returns the item under the cursor. It's false if there are no items.
func (m *Model) Cursor() (Item, bool) {
	if i := m.at(); i >= 0 {
		return m.items[i], true
	}
	return Item{}, false
}

// SetCursor moves the cursor to the item with key k, and reports whether there is
// one.
func (m *Model) SetCursor(k string) bool {
	i := m.index(k)
	if i >= 0 {
		m.cursor = i
	}
	return i >= 0
}

// Copy copies the value of the item with key k, as a click on it does, and the
// row says so for a moment. It doesn't reveal a secret.
func (m *Model) Copy(k string) tea.Cmd {
	i := m.index(k)
	if i < 0 || !m.copies(&m.items[i]) {
		return nil
	}
	m.copied, m.copiedUntil = k, m.now().Add(redraw.TipFor)
	return tea.Batch(m.onCopy(k, m.items[i].copied()), redraw.After(redraw.TipFor))
}

// Revealed reports whether the secret with key k is shown now.
func (m *Model) Revealed(k string) bool {
	until, ok := m.revealed[k]
	return ok && (until.IsZero() || m.now().Before(until))
}

// Reveal shows the secret with key k, until the time set with [Model.RevealFor]
// is up or [Model.Hide] is called. Return the command it gives from the
// program's Update, because it draws the frame that hides the secret again.
func (m *Model) Reveal(k string) tea.Cmd {
	i := m.index(k)
	if i < 0 || !m.reveals(&m.items[i]) {
		return nil
	}
	if m.revealFor <= 0 {
		m.revealed[k] = time.Time{}
		return nil
	}
	m.revealed[k] = m.now().Add(m.revealFor)
	var cmds []tea.Cmd
	for left := time.Duration(0); left < m.revealFor && left <= countdownFrom; left += time.Second {
		cmds = append(cmds, redraw.After(m.revealFor-left))
	}
	return tea.Batch(cmds...)
}

// Hide hides the secret with key k again.
func (m *Model) Hide(k string) { delete(m.revealed, k) }

// toggle reveals the secret with key k, or hides it.
func (m *Model) toggle(k string) tea.Cmd {
	if m.Revealed(k) {
		m.Hide(k)
		return nil
	}
	return m.Reveal(k)
}

// HandleKey handles key press k while the list has focus, as [key.Run] does, and
// reports whether it used it. f is the frame on screen. It's for a program that
// routes keys itself instead of with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	w := 0
	if f != nil {
		r, _ := f.Rect(m.id)
		w = r.Dx()
	}
	return key.Run(k, m.handlers(m.grid(m.styles.Get().ColumnGap, w))...)
}

// handlers returns the handlers of the list's bindings, for a list laid out as g.
func (m *Model) handlers(g grid) []key.Handler {
	km := m.keys.Get()
	item := func(is func(it *Item) bool) func() bool {
		return func() bool { i := m.at(); return i >= 0 && is(&m.items[i]) }
	}
	do := func(b key.Binding, is func(it *Item) bool, fn func(k string) tea.Cmd) key.Handler {
		return key.Do(b, func() tea.Cmd { return fn(m.items[m.at()].Key) }).When(item(is))
	}
	several := func() bool { return g.cols > 1 }
	return []key.Handler{
		key.Do(km.Up, func() tea.Cmd { return m.step(g, -1) }),
		key.Do(km.Down, func() tea.Cmd { return m.step(g, 1) }),
		key.Do(km.Left, func() tea.Cmd { return m.beside(g, -1) }).When(several),
		key.Do(km.Right, func() tea.Cmd { return m.beside(g, 1) }).When(several),
		key.Do(km.First, func() tea.Cmd { m.cursor = 0; return nil }),
		key.Do(km.Last, func() tea.Cmd { m.last(); return nil }),
		do(km.Copy, m.copies, m.Copy),
		do(km.Reveal, m.reveals, m.toggle),
	}
}

// step moves the cursor to the row above, for a dir of -1, or below, for 1. Past
// either end, it leaves the key to the nodes around the list.
func (m *Model) step(g grid, dir int) tea.Cmd {
	row, col, ok := g.find(m.at())
	if !ok {
		return on.Pass
	}
	if n := len(g.rows[row].items); col != min(m.column, n-1) {
		m.column = col // the cursor was moved by something else
	}
	for row += dir; row >= 0 && row < len(g.rows); row += dir {
		if r := g.rows[row]; len(r.items) > 0 {
			m.cursor = r.items[min(m.column, len(r.items)-1)]
			return nil
		}
	}
	return on.Pass
}

// last moves the cursor to the last item.
func (m *Model) last() {
	for i := range m.items {
		if !m.items[i].heading {
			m.cursor = i
		}
	}
}

// beside moves the cursor to the column before, for a dir of -1, or after it, for
// 1. Where there's none, it leaves the key to the nodes around the list.
func (m *Model) beside(g grid, dir int) tea.Cmd {
	row, col, ok := g.find(m.at())
	if !ok || col+dir < 0 || col+dir >= len(g.rows[row].items) {
		return on.Pass
	}
	m.column = col + dir
	m.cursor = g.rows[row].items[m.column]
	return nil
}
