// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package barlist

import (
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// MoveMsg is sent when the user moves the cursor to another item, unless [Model.OnMove] is
// set.
type MoveMsg struct {
	Ranked

	// ID is the ID of the bar list.
	ID bloom.ID
}

// ActivateMsg is sent when the user opens an item, with a click or with enter, unless
// [Model.OnActivate] is set.
type ActivateMsg struct {
	Ranked

	// ID is the ID of the bar list.
	ID bloom.ID
}

// ExpandMsg is sent when the user shows all of the items, or only the top ones again,
// unless [Model.OnExpand] is set.
type ExpandMsg struct {
	// ID is the ID of the bar list, and Expanded whether it shows all of its items.
	ID       bloom.ID
	Expanded bool
}

// Model ranks items by a value, with a bar for each. Make one with [New].
//
// While the pointer is over it, no item changes its rank, so that a click opens the one
// that was aimed at. [Model.Set] then only changes the values, takes away items that are
// gone, and puts new ones at the end. The items are sorted again once the pointer leaves.
type Model struct {
	rows   *collection.Model
	keys   key.Keys[KeyMap]
	styles styled.Styles[Styles]
	look   Look
	tone   style.Tone

	entries []entry // in the order they're shown in
	order   Order
	top     int // how many show at first, or 0 for all
	all     bool
	most    float64    // the value of the longest bar, or 0 for the largest one
	below   style.Tone // of items below zero
	// sides is how far the bars go each way, and wasSides what it was before the glide.
	sides, wasSides sides
	format          func(float64) string
	unranked        bool

	// labels and values are how wide those that show are, and tones which tones they have.
	labels, values int
	tones          [8]bool
	method         ansi.Method // how the terminal measures text, as of the last layout

	over  bool // the pointer is over the list, so the ranks hold
	since time.Time
	now   func() time.Time

	focus *bloom.Focus
	// placed is whether the cursor was put somewhere, and so shows without focus.
	placed bool

	onMove     func(MoveMsg) tea.Cmd
	onActivate func(ActivateMsg) tea.Cmd
	onExpand   func(ExpandMsg) tea.Cmd

	// These are of the last layout.
	drawn drawn
	frame func() *bloom.Frame
}

// New returns a bar list of items, with the largest value first.
func New(items ...Item) *Model {
	m := &Model{keys: key.NewKeys(DefaultKeyMap()), tone: style.Primary, format: Number, now: time.Now}
	m.rows = collection.New(rows{m}).SetID(bloom.NewID("barlist")).Empty("No data").
		Free(true).Drag(false).Render(m.row).
		StylesFunc(func(style.Scope) collection.Styles { return m.drawn.styles.Rows }).
		OnMove(func(e collection.Event) tea.Cmd { return m.moved(e.Index) }).
		OnActivate(func(e collection.Event) tea.Cmd { return m.opened(e.Index) })
	m.rows.Blur()
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, m.tone) })
	return m.Set(items...)
}

// ID returns the bar list's ID. It's the ID of its node in the frame, which takes focus.
func (m *Model) ID() bloom.ID { return m.rows.ID() }

// SetID sets the bar list's ID, in place of the one it was made with. Use it to give the
// list an ID the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model { m.rows.SetID(id); return m }

// ListID returns the ID of the [bloom.List] that holds the rows, for use with
// [bloom.Frame.List].
func (m *Model) ListID() bloom.ID { return m.rows.ListID() }

// Look sets how the rows are laid out. The default is [Columns].
func (m *Model) Look(l Look) *Model { m.look = l; m.styles.Reset(); return m }

// Tone sets the tone of the bars of items without one. The default is [style.Primary].
func (m *Model) Tone(t style.Tone) *Model { m.tone = t; m.styles.Reset(); return m }

// Below sets the tone of the bars below zero, such as [style.Danger] for losses. Items with
// a tone of their own keep that. The default is [style.Neutral], which is the same one as
// those above it.
func (m *Model) Below(t style.Tone) *Model { m.below = t; return m }

// Order sets how the items are sorted. The default is [Descending].
func (m *Model) Order(o Order) *Model { m.order = o; m.sort(nil); return m }

// Top shows only the first n items, with a row under them that shows all. With zero, the
// default, all of them show.
func (m *Model) Top(n int) *Model { m.top = max(n, 0); m.load(); return m }

// SetExpanded sets whether all items show, or only those of [Model.Top]. It doesn't send an
// [ExpandMsg].
func (m *Model) SetExpanded(all bool) *Model {
	if all != m.all {
		m.all = all
		m.load()
	}
	return m
}

// Expanded reports whether all items show, rather than only those of [Model.Top].
func (m *Model) Expanded() bool { return m.all || !m.folds() }

// Max sets the value whose bar is as long as there's room for, such as 100 for percentages.
// With zero, the default, that's the largest value there is, or the one the farthest below
// zero if that's farther.
func (m *Model) Max(v float64) *Model {
	m.most, m.since = max(v, 0), time.Time{}
	m.measure()
	return m
}

// Format sets fn to write the values, for example with a unit. The default is [Number].
func (m *Model) Format(fn func(v float64) string) *Model {
	if m.format = fn; fn == nil {
		m.format = Number
	}
	m.load()
	return m
}

// Ranks sets whether each row starts with its rank. It's on by default.
func (m *Model) Ranks(show bool) *Model { m.unranked = !show; return m }

// EmptyText sets what the list says without items. The default is "No data".
func (m *Model) EmptyText(s string) *Model { m.rows.Empty(s); return m }

// Wrap sets whether moving one row past either end goes around to the other end.
func (m *Model) Wrap(on bool) *Model { m.rows.Wrap(on); return m }

// Styles sets how the list looks, whatever the theme. It replaces the styles of its
// [Model.Look] and [Model.Tone].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the list's styles, in place of those of its [Model.Look] and
// [Model.Tone]. The scope passed to fn is for the theme and the layer the list is drawn on
// (see [bloom.Context.Theme]).
//
// fn runs each time the list is drawn. If the styles are slow to make, keep them until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model { m.styles.Func(fn); return m }

// KeyMap sets the list's own keys.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// RowKeyMap sets the keys that move the cursor and open the item under it.
func (m *Model) RowKeyMap(km collection.KeyMap) *Model { m.rows.KeyMap(km); return m }

// Rebind makes the list look up its keys by ID in lk, for example in the user's keymap.
// That's both the list's own and those of the rows.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); m.rows.Rebind(lk); return m }

// Keys adds the program's own bindings to the list's node, after those of the rows. They
// work while the list has focus.
func (m *Model) Keys(hs ...key.Handler) *Model { m.rows.Keys(hs...); return m }

// OnMove sets fn to run when the user moves the cursor to another item. Without it, the list
// sends a [MoveMsg].
func (m *Model) OnMove(fn func(MoveMsg) tea.Cmd) *Model { m.onMove = fn; return m }

// OnActivate sets fn to run when the user opens an item, for example to show what's behind
// its value. Without it, the list sends an [ActivateMsg].
func (m *Model) OnActivate(fn func(ActivateMsg) tea.Cmd) *Model { m.onActivate = fn; return m }

// OnExpand sets fn to run when the user shows all of the items, or only the top ones again.
// Without it, the list sends an [ExpandMsg].
func (m *Model) OnExpand(fn func(ExpandMsg) tea.Cmd) *Model { m.onExpand = fn; return m }

// Cursor returns the item under the cursor. It reports false if there are no items, or if
// the cursor is on the row that shows all of them.
func (m *Model) Cursor() (Ranked, bool) {
	r, ok := m.rows.Cursor()
	if !ok {
		return Ranked{}, false
	}
	return m.ranked(r.Index)
}

// SetCursor moves the cursor to the item with key k, and reports whether it shows. If it
// doesn't, the cursor stays. It doesn't send a [MoveMsg].
func (m *Model) SetCursor(k string) bool {
	ok := m.rows.SetCursor(k)
	m.placed = m.placed || ok
	return ok
}

// FocusFrom makes the list take its focus from f, the model's focus. The list is then
// focused while f has its ID, and with [bloom.WithFocus], tab and a click can focus it.
//
// Without FocusFrom, the list keeps its own focus, which [Model.Focus], [Model.Blur] and a
// click change. If a node around it can take the model's focus, the list is then drawn
// focused only while the nearest such node has that focus (see [bloom.Context.Focus]).
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; m.rows.FocusFrom(f); return m }

// Focus focuses the list.
func (m *Model) Focus() tea.Cmd { return m.rows.Focus() }

// Blur takes the focus from the list.
func (m *Model) Blur() { m.rows.Blur() }

// Focused reports whether the list has focus.
func (m *Model) Focused() bool { return m.rows.Focused() }

// HandleKey handles key press k with the list's keys, as [key.Run] does, and reports whether
// it used it. f is the frame on screen. It's for a program that routes keys itself rather
// than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if cmd, ok := m.rows.HandleKey(k, f); ok {
		return cmd, true
	}
	return key.Run(k, m.expander())
}

func (m *Model) expander() key.Handler {
	return key.Do(m.keys.Get().All, func() tea.Cmd { return m.expand(!m.all) }).When(m.folds)
}

// moved is called when the cursor moved to row i.
func (m *Model) moved(i int) tea.Cmd {
	m.touch()
	it, ok := m.ranked(i)
	if !ok {
		return nil
	}
	return tell(m.onMove, MoveMsg{Ranked: it, ID: m.ID()})
}

// opened is called when row i is activated.
func (m *Model) opened(i int) tea.Cmd {
	m.touch()
	it, ok := m.ranked(i)
	if !ok {
		return m.expand(!m.all)
	}
	return tell(m.onActivate, ActivateMsg{Ranked: it, ID: m.ID()})
}

// touch is called when the user moved the cursor or opened a row. A list that keeps its own
// focus then takes it, as only the mouse gets to the rows without it.
func (m *Model) touch() {
	m.placed = true
	if m.focus == nil {
		m.rows.Focus()
	}
}

// expand shows all items, or only the top ones. From the row that does so, the cursor goes
// on to the first item that's new, and back again.
func (m *Model) expand(all bool) tea.Cmd {
	r, ok := m.rows.Cursor()
	on := ok && r.Key == allKey
	m.SetExpanded(all)
	switch {
	case on && all:
		m.rows.SetCursor(m.entries[m.top].key())
	case on:
		m.rows.SetCursor(allKey)
	}
	return tell(m.onExpand, ExpandMsg{ID: m.ID(), Expanded: all})
}

// tell runs fn, or without one sends msg.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}
