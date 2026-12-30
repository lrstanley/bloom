// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/styled"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// side is one of the two lists.
type side int

const (
	available side = iota
	chosen
	sides
)

// action is what one of the buttons between the lists does.
type action int

const (
	add action = iota
	addAll
	remove
	removeAll
	actions
)

// from returns the side that a moves items out of.
func (a action) from() side {
	if a == remove || a == removeAll {
		return chosen
	}
	return available
}

// all reports whether a moves every item its side shows.
func (a action) all() bool { return a == addAll || a == removeAll }

// Model is a transfer list: the items of a [list.Source] in two lists, those
// that are available and those that are chosen, with buttons between them that
// move items across. Make one with [New].
type Model struct {
	id  bloom.ID
	src list.Source

	// all reads the source as a collection does, which says what the key of an
	// item is, and which items are headings and separators. at is where each
	// key is in the source.
	all collection.Source
	at  map[string]int

	// value is the keys of the chosen items, in order. It can have keys that
	// the source has no item for, until the user changes it.
	value []string
	// shown is those that have an item, in the order they're shown. split keeps
	// it up to date.
	shown    []string
	bySource bool // the chosen side has the order of the source

	lists   [sides]*list.Model
	buttons [actions]*control.Button

	styles     styled.Styles[Styles]
	drawn      *Styles // the styles of the last layout, which the parts are drawn with
	look       list.Look
	density    list.Density
	unboxed    bool
	stackBelow int
	keys       key.Keys[KeyMap]

	focus   *bloom.Focus
	focused bool
	// active is the side that has the keys, in the focus session activeIn. In
	// any other session, it's the available side.
	active   side
	activeIn bloom.FocusSession

	onChange func(ChangeMsg) tea.Cmd
}

// ChangeMsg is sent when the user moves items across, or changes the order of
// the chosen ones, unless [Model.OnChange] is set.
type ChangeMsg struct {
	// ID is the transfer list's ID.
	ID bloom.ID
	// Value is the keys of the chosen items, as [Model.Value] returns them.
	Value []string
}

// defaultStackBelow is the default of [Model.StackBelow]. A side then has at
// least 20 cells for its rows.
const defaultStackBelow = 54

// New returns a transfer list of the items of src, all of them available. It
// starts focused, on the available side.
func New(src list.Source) *Model {
	m := &Model{
		stackBelow: defaultStackBelow,
		keys:       key.NewKeys(DefaultKeyMap()),
		focused:    true,
	}
	m.styles = styled.New(func(sc style.Scope) Styles {
		st := StylesFor(sc, m.look, m.density)
		if m.unboxed {
			st.List.Frame, st.List.FrameFocused = lipgloss.NewStyle(), lipgloss.NewStyle()
		}
		return st
	})
	st := m.styles.Get()
	m.drawn = &st

	for s := range sides {
		m.lists[s] = list.New(nil).
			Selection(list.SelectMultiple).HideCount(true).
			RowKeyMap(rowKeys(s)).
			StylesFunc(func(style.Scope) list.Styles { return m.drawn.List }).
			OnMove(func(list.Event) tea.Cmd { return nil }).
			OnSelect(func(list.SelectMsg) tea.Cmd { return nil }).
			OnActivate(func(e list.Event) tea.Cmd { return m.move(s, []string{e.Key}) })
	}
	m.lists[available].Empty("Nothing left", "")
	m.lists[chosen].Empty("Nothing chosen", "").
		Collection().Movable(true).OnDrop(m.dropped)

	for a := range actions {
		m.buttons[a] = control.NewButton("").
			StylesFunc(func(style.Scope) control.ButtonStyles {
				if a.all() {
					return m.drawn.ButtonAll
				}
				return m.drawn.Button
			}).
			OnPress(func() tea.Cmd { return m.run(a) })
	}
	return m.SetID(bloom.NewID("transfer")).Titles("Available", "Chosen").SetSource(src)
}

// ID returns the transfer list's ID. It's the ID of its node in the frame,
// which takes focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID sets the transfer list's ID, in place of the one [New] made. Use it to
// give the transfer list an ID the program knows, for example to focus it with
// [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	for s, name := range [sides]string{"available", "chosen"} {
		m.lists[s].SetID(id.Sub(name))
	}
	for a, name := range [actions]string{"add", "add-all", "remove", "remove-all"} {
		m.buttons[a].SetID(id.Sub(name))
	}
	return m
}

// SetSource replaces the items. The chosen items stay chosen, by their keys. A
// key that has no item is left out of [Model.Value], but if the user changes
// nothing until there is one, that item is chosen. The items can therefore be
// loaded after [Model.SetValue].
//
// Call it again when items are added, removed or moved in src. Other changes to
// them show without it.
func (m *Model) SetSource(src list.Source) *Model {
	m.src = src
	if src == nil {
		m.src = list.Items(nil)
	}
	m.all = list.New(m.src).Collection().Source()
	n := m.all.Len()
	m.at = make(map[string]int, n)
	for i := range n {
		if it := m.all.Item(i); !it.Inert {
			m.at[keyOf(&it)] = i
		}
	}
	return m.split()
}

// keyOf returns the key of an item as a collection reads it.
func keyOf(it *collection.Item) string {
	if it.Key != "" {
		return it.Key
	}
	return it.Text
}

// Source returns the items, both those available and those chosen.
func (m *Model) Source() list.Source { return m.src }

// Value returns the keys of the chosen items, in the order they're shown. If
// there are none, it's nil, so that a form's required field is missing.
func (m *Model) Value() []string { return slices.Clone(m.shown) }

// SetValue chooses the items with the given keys, in that order, and no others.
// It can choose disabled items, which the user then can't take back. It doesn't
// run [Model.OnChange].
func (m *Model) SetValue(keys []string) *Model {
	m.value = make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			m.value = append(m.value, k)
		}
	}
	return m.split()
}

// split gives each list its items: the chosen ones to one, and the rest to the
// other.
func (m *Model) split() *Model {
	m.shown = nil
	picked := make(map[int]struct{}, len(m.value))
	for _, k := range m.value {
		if i, ok := m.at[k]; ok {
			m.shown = append(m.shown, k)
			picked[i] = struct{}{}
		}
	}
	if m.bySource {
		slices.SortFunc(m.shown, func(a, b string) int { return m.at[a] - m.at[b] })
	}
	in := func(want bool) func(int) bool {
		return func(i int) bool { _, ok := picked[i]; return ok == want }
	}
	m.lists[available].SetSource(grouped(m.src, m.all, in(false)))
	if m.bySource {
		m.lists[chosen].SetSource(grouped(m.src, m.all, in(true)))
	} else {
		m.lists[chosen].SetSource(ordered(m.src, m.at, m.shown))
	}
	return m
}

// SourceOrder sets whether the chosen items are in the order of the source,
// under its headings. By default, they're in the order they were chosen in,
// without headings, and the user can move them up and down.
func (m *Model) SourceOrder(enabled bool) *Model {
	m.bySource = enabled
	m.lists[chosen].Collection().Movable(!enabled)
	return m.split()
}

// Titles sets the titles of the two sides. The default is "Available" and
// "Chosen".
func (m *Model) Titles(available, chosen string) *Model {
	for s, title := range [sides]string{available, chosen} {
		m.lists[s].Title(title)
	}
	return m
}

// Available returns the list of the items that aren't chosen. Use it for what
// the transfer list has no method for, for example [list.Model.DetailLines],
// [list.Model.Matcher] or the text when it's [list.Model.Empty].
//
// The transfer list sets the list's source, selection mode, styles and focus
// itself, and what happens when an item is activated.
func (m *Model) Available() *list.Model { return m.lists[available] }

// Chosen returns the list of the chosen items, to use as [Model.Available].
func (m *Model) Chosen() *list.Model { return m.lists[chosen] }

// OnChange sets fn to run when the user moves items across, or changes the
// order of the chosen ones. Without it, the transfer list sends a [ChangeMsg].
func (m *Model) OnChange(fn func(ChangeMsg) tea.Cmd) *Model { m.onChange = fn; return m }

// StackBelow sets the width, in cells, below which the two sides go one above
// the other, with the buttons in a row between them. The default is 54. Zero
// always puts them side by side.
func (m *Model) StackBelow(cells int) *Model { m.stackBelow = max(cells, 0); return m }

// Look sets how the lists mark the row under the cursor. The default is
// [list.Bar].
func (m *Model) Look(l list.Look) *Model { m.look = l; return m.restyle() }

// Density sets how much room the rows take. The default is [list.Compact].
func (m *Model) Density(d list.Density) *Model { m.density = d; return m.restyle() }

func (m *Model) restyle() *Model { m.styles.Reset(); return m }

// Boxed sets whether each list is in a box, with its title and count on the top
// border. It's on by default. Without it, they go on a line above the rows.
func (m *Model) Boxed(enabled bool) *Model { m.unboxed = !enabled; return m.restyle() }

// Styles sets how the transfer list looks, whatever the theme. It replaces the
// styles of [Model.Look], [Model.Density] and [Model.Boxed].
func (m *Model) Styles(s Styles) *Model { m.styles.Set(s); return m }

// StylesFunc sets fn to return the transfer list's styles, in place of those of
// [Model.Look], [Model.Density] and [Model.Boxed]. The scope passed to fn is for
// the theme and the layer the transfer list is drawn on (see
// [bloom.Context.Theme]). fn runs each time it's drawn, so if the styles are
// slow to make, keep them until what they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys that move items across and switch sides. For the keys
// that move the cursor and mark items, use [list.Model.RowKeyMap] with
// [Model.Available] and [Model.Chosen].
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the transfer list look up its keys by ID in lk, for example in
// the user's keymap. This covers its [KeyMap] and the keys of both lists.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.keys.Use(lk)
	for _, l := range m.lists {
		l.Rebind(lk)
	}
	return m
}

// FocusFrom makes the transfer list take its focus from f, the model's focus.
// The transfer list is focused while f has its ID, and with [bloom.WithFocus],
// tab and a click can focus it. Tab goes on from the available side to the
// chosen one, and only then to the next node. When the keys bring the focus
// back, it's on the available side again.
//
// Without FocusFrom, the transfer list keeps its own focus, which
// [Model.Focus], [Model.Blur] and a click change.
func (m *Model) FocusFrom(f *bloom.Focus) *Model { m.focus = f; return m }

// Focus focuses the transfer list, on the available side unless it already has
// the focus.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	if !m.focused {
		m.focused, m.active = true, available
	}
	return nil
}

// Blur takes the focus from the transfer list.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the transfer list has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// side returns the side that the keys work on.
func (m *Model) side() side {
	if m.focus != nil && !m.focus.Holds(m.activeIn) {
		return available
	}
	return m.active
}

// goTo has the keys work on side s, until the focus leaves. A filter that is
// open for typing on the other side is applied.
func (m *Model) goTo(s side) {
	if at := m.side(); at != s {
		m.lists[at].ApplyFilter()
	}
	m.active = s
	if m.focus != nil {
		m.activeIn = m.focus.Session()
	}
	m.sync()
}

// clicked moves the focus to side s, where the mouse button went down. With the
// model's focus, the Root has focused the transfer list by then.
func (m *Model) clicked(s side) {
	if m.focus == nil {
		m.focused = true
	}
	m.goTo(s)
}

// sync brings the parts up to date with the transfer list: which list has the
// keys, and which buttons can be pressed.
func (m *Model) sync() {
	focused, at := m.Focused(), m.side()
	for s, l := range m.lists {
		if focused && side(s) == at {
			l.Focus()
		} else {
			l.Blur()
		}
	}
	for a, b := range m.buttons {
		b.Disabled(!m.ready(action(a)))
	}
}

// scan is how many rows [Model.ready] looks through for one that can move. It
// runs for every frame and message, so it can't look through all of a long list.
const scan = 200

// ready reports whether the button of a can be pressed. A button that moves
// the marked items needs some. One that moves every item needs one that isn't
// disabled, or more rows than are worth looking through.
func (m *Model) ready(a action) bool {
	rows := m.lists[a.from()].Collection()
	if !a.all() {
		return rows.SelectedLen() > 0
	}
	for j := range min(rows.Len(), scan) {
		if it := rows.Row(j).Item; !it.Inert && !it.Disabled {
			return true
		}
	}
	return rows.Len() > scan
}

// can reports whether the key of a moves anything. With nothing marked, it
// moves the item under the cursor, if its side has the focus.
func (m *Model) can(a action) bool {
	if m.ready(a) {
		return true
	}
	if a.all() || m.side() != a.from() {
		return false
	}
	it, _, ok := m.lists[a.from()].Cursor()
	return ok && !it.Disabled
}

// press does what the key of a does, while m.can(a). If the button of a does the
// same, it's pressed, so that it's drawn pressed for a moment.
func (m *Model) press(a action) tea.Cmd {
	m.sync()
	if m.ready(a) {
		return m.buttons[a].Press()
	}
	_, k, _ := m.lists[a.from()].Cursor()
	return m.move(a.from(), []string{k})
}

// run does what the button of a does.
func (m *Model) run(a action) tea.Cmd {
	l := m.lists[a.from()]
	if !a.all() {
		return m.move(a.from(), l.Selected())
	}
	rows := l.Collection()
	keys := make([]string, 0, rows.Len())
	for j := range rows.Len() {
		if r := rows.Row(j); !r.Item.Inert {
			keys = append(keys, r.Key)
		}
	}
	return m.move(a.from(), keys)
}

// Add chooses the items with the given keys for the user, and sends the change.
// They go after the items already chosen, in the order of the source. Items
// that are disabled or already chosen stay where they are.
func (m *Model) Add(keys ...string) tea.Cmd { return m.move(available, keys) }

// Remove takes the items with the given keys back from the chosen ones for the
// user, and sends the change. Disabled items stay where they are.
func (m *Model) Remove(keys ...string) tea.Cmd { return m.move(chosen, keys) }

// move moves the items with the given keys out of side from. The cursor of the
// other side goes to the first of them. If the item under the cursor moves, the
// cursor goes to the next one that stays.
func (m *Model) move(from side, keys []string) tea.Cmd {
	value := m.Value()
	picked := make(map[string]struct{}, len(value))
	for _, k := range value {
		picked[k] = struct{}{}
	}
	moving := make([]int, 0, len(keys))
	for _, k := range keys {
		i, ok := m.at[k]
		if _, in := picked[k]; !ok || in != (from == chosen) || m.all.Item(i).Disabled {
			continue
		}
		moving = append(moving, i)
	}
	if len(moving) == 0 {
		return nil
	}
	slices.Sort(moving)
	moving = slices.Compact(moving)
	moved := make([]string, len(moving))
	for n, i := range moving {
		it := m.all.Item(i)
		moved[n] = keyOf(&it)
		delete(picked, moved[n])
	}
	if from == available {
		m.value = slices.Concat(value, moved)
	} else {
		m.value = slices.DeleteFunc(value, func(k string) bool { _, in := picked[k]; return !in })
	}
	next := m.beside(from, moved)
	m.split()
	m.lists[1-from].SetCursor(moved[0])
	m.lists[from].SetCursor(next)
	return m.changed()
}

// beside returns the key of the item that takes the cursor of side s once the
// items with keys ks leave it: the one under the cursor, the first after it that
// stays, or the last before it.
func (m *Model) beside(s side, ks []string) string {
	rows := m.lists[s].Collection()
	at, ok := rows.Cursor()
	if !ok {
		return ""
	}
	gone := make(map[string]struct{}, len(ks))
	for _, k := range ks {
		gone[k] = struct{}{}
	}
	stays := func(j int) (string, bool) {
		r := rows.Row(j)
		_, moved := gone[r.Key]
		return r.Key, !moved && !r.Item.Inert
	}
	for j := at.At; j < rows.Len(); j++ {
		if k, stay := stays(j); stay {
			return k
		}
	}
	for j := at.At - 1; j >= 0; j-- {
		if k, stay := stays(j); stay {
			return k
		}
	}
	return ""
}

// dropped puts chosen items in another place, where a drag or the keys moved
// them.
func (m *Model) dropped(msg collection.DropMsg) tea.Cmd {
	was := m.Value()
	moving := make(map[string]struct{}, len(msg.Keys))
	for _, k := range msg.Keys {
		moving[k] = struct{}{}
	}
	value := slices.DeleteFunc(slices.Clone(was), func(k string) bool { _, ok := moving[k]; return ok })
	to := slices.Index(value, msg.Before)
	if to < 0 {
		to = len(value)
	}
	value = slices.Insert(value, to, msg.Keys...)
	if slices.Equal(value, was) {
		return nil
	}
	m.value = value
	m.split()
	return m.changed()
}

func (m *Model) changed() tea.Cmd {
	msg := ChangeMsg{ID: m.id, Value: m.Value()}
	if m.onChange != nil {
		return m.onChange(msg)
	}
	return func() tea.Msg { return msg }
}

// Update handles a message, and reports whether it used it. f is the frame on
// screen. The only messages it uses are text that the terminal pastes into an
// open filter, so pass it every message. It ignores key presses, which reach
// the transfer list's node through [bloom.Root.Update], or [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	m.sync()
	return m.lists[m.side()].Update(msg, f)
}

// HandleKey handles key press k while the transfer list has focus, as [key.Run]
// does, and reports whether it used it. f is the frame on screen. It's for a
// program that routes keys itself rather than with [bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	m.sync()
	if cmd, used := m.lists[m.side()].HandleKey(k, f); used {
		return cmd, true
	}
	return key.Run(k, m.handlers()...)
}
