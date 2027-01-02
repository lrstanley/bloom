// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"image"
	"slices"
	"strconv"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/internal/typeahead"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// hoverDelay is how long the pointer rests on an item before its submenu
	// opens, or before another item's submenu closes. The pointer can
	// therefore cross other items on its way into a submenu.
	hoverDelay = 200 * time.Millisecond
	// redrawSlack is added to the wait for typed letters to expire, so that
	// they have when the frame is drawn.
	redrawSlack = 50 * time.Millisecond
)

// Model is a menu, with its submenus. Make one with [New], and lay it out
// with [Model.Area] or [Model.Attach].
type Model struct {
	id      bloom.ID
	items   []Item
	itemsFn func() []Item

	styles  styled.Styles[Styles]
	look    Look
	border  Frame
	density Density
	drawn   Styles // the styles of the layout drawn last
	keys    key.Keys[KeyMap]

	focus    *bloom.Focus
	side     bloom.Direction
	align    bloom.Align
	stayOpen bool
	letters  bool     // mnemonics are on
	bar      *MenuBar // the bar whose menus it shows, or nil
	decorate func(bloom.LayerNode) bloom.LayerNode
	keyRect  func(*bloom.Frame) (image.Rectangle, bool)
	onPick   func(PickMsg) tea.Cmd

	float  *overlay.Float // the first level's
	none   *overlay.Float // stands in for a submenu's while there is none
	placed bool           // it was opened at a place in what it's laid out over
	levels []*level       // the menu and its open submenus; used only while open
	lit    int            // how many of the levels, from the first, have a highlight
	typed  typeahead.Buffer
	hover  hover
	method ansi.Method // how the terminal measures text, as of the last layout

	frame func() *bloom.Frame // the frame on screen, as of the last layout
	now   func() time.Time
	after func(time.Duration, tea.Msg) tea.Cmd
}

// level is an open menu or submenu.
type level struct {
	title string
	items []Item  // without the title
	marks []mark  // where the letters of the items are, with mnemonics
	from  int     // the item of the level before that opened it
	cols  columns // as of the last layout
	rows  *collection.Model
	float *overlay.Float
}

// hover is an item that the pointer has moved onto, and whose submenu is
// about to open.
type hover struct {
	seq int
	on  *level
	at  int
}

// hoverMsg says that the pointer has rested on an item for [hoverDelay].
type hoverMsg struct {
	id  bloom.ID
	seq int
}

// refreshMsg has an open menu read its items again.
type refreshMsg struct{ id bloom.ID }

// New returns a closed menu of items, with the default styles and keys.
func New(items ...Item) *Model {
	m := &Model{
		keys:  key.NewKeys(DefaultKeyMap()),
		side:  bloom.Bottom,
		align: bloom.Start,
		now:   time.Now,
		after: func(d time.Duration, msg tea.Msg) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return msg })
		},
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, m.border, m.density) })
	m.float, m.none = m.newFloat(""), overlay.New(nil, "")
	return m.SetID(bloom.NewID("menu")).SetItems(items...)
}

// newFloat returns a float for a level, placed against anchor.
func (m *Model) newFloat(anchor bloom.ID) *overlay.Float {
	return overlay.New(nil, anchor).
		StylesFunc(func(style.Scope) overlay.Styles { return m.drawn.Float }).
		Decorate(func(l bloom.LayerNode) bloom.LayerNode {
			if m.decorate != nil {
				return m.decorate(l)
			}
			return l
		})
}

// ID returns the menu's ID. The [overlay.ClosedMsg] it sends when it closes
// has this ID.
func (m *Model) ID() bloom.ID { return m.id }

// SetID replaces the ID that [New] made.
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.float.SetID(id).Anchor(m.base())
	return m
}

// base returns the ID of the node the menu is laid out over.
func (m *Model) base() bloom.ID { return m.id.Sub("base") }

// SetItems replaces the items. The menu keeps a copy, in which picking a
// [Check] or [Radio] item changes [Item.On]. If the menu is open, it stays
// open, with the highlight on the same row.
func (m *Model) SetItems(items ...Item) *Model {
	m.itemsFn = nil
	m.items = Clone(items)
	m.relevel()
	return m
}

// ItemsFunc sets fn to return the items each time the menu opens, for a menu
// that depends on the program's state, such as on what's selected. If the
// menu stays open after a pick (see [Model.StayOpen]), fn is called again.
func (m *Model) ItemsFunc(fn func() []Item) *Model { m.itemsFn = fn; return m }

// Items returns the items as they are now, with the [Check] and [Radio] items
// as the user left them.
func (m *Model) Items() []Item { return Clone(m.items) }

// StayOpen sets whether the menu stays open when a [Check] or [Radio] item is
// picked, so that several can be switched at once. By default, every pick
// closes the menu.
func (m *Model) StayOpen(on bool) *Model { m.stayOpen = on; return m }

// Mnemonics sets whether one letter of each label is underlined, and picks the
// item when typed. Typing then doesn't find items by their first letters. It's
// off by default, except in a [MenuBar]. [Item.Mnemonic] sets the letter.
func (m *Model) Mnemonics(on bool) *Model {
	m.letters = on
	m.relevel()
	return m
}

// OnPick sets fn to run when an item without [Item.Run] is picked. Without
// it, the menu sends a [PickMsg].
func (m *Model) OnPick(fn func(PickMsg) tea.Cmd) *Model { m.onPick = fn; return m }

// Side sets where the menu of a [Model.Attach] opens: the side of the node
// it's attached to, and how it lines up along that side. The default is below
// the node, from its left edge. On a side without enough room, the menu opens
// on the other.
func (m *Model) Side(side bloom.Direction, align bloom.Align) *Model {
	m.side, m.align = side, align
	return m
}

// KeyRect sets fn to return what the [KeyMap] Open key opens the menu of a
// [Model.Area] for, as a rectangle on screen. f is the frame on screen. The
// menu opens below the rectangle, or above it where there's no room. For the
// row under a list's cursor, fn is [collection.Model.CursorRect]:
//
//	m.menu.KeyRect(m.files.Collection().CursorRect)
//
// Without fn, or when it returns false, the menu opens below the focused node
// if that is in the area and one line tall. Otherwise it opens at the top left
// of the focused node, or of the area.
func (m *Model) KeyRect(fn func(f *bloom.Frame) (image.Rectangle, bool)) *Model {
	m.keyRect = fn
	return m
}

// Decorate sets fn to change the layer of the menu, and of each submenu, each
// time it is built, for example to add a shadow. See
// [overlay.Float.Decorate].
func (m *Model) Decorate(fn func(bloom.LayerNode) bloom.LayerNode) *Model { m.decorate = fn; return m }

// FocusFrom gives the menu the model's focus. The menu doesn't take the
// focus, but closes when the focus moves, for example with tab. The
// [KeyMap] Open key then opens the menu of a [Model.Area] only while the
// focus is in that area, or on nothing.
func (m *Model) FocusFrom(f *bloom.Focus) *Model {
	m.focus = f
	m.float.Focus(f)
	return m
}

// Look sets how the highlighted item is marked. The default is [Bar].
func (m *Model) Look(l Look) *Model {
	m.look = l
	m.styles.Reset()
	return m
}

// Frame sets how the menu is set apart from what's under it. The default is
// [Borderless].
func (m *Model) Frame(f Frame) *Model {
	m.border = f
	m.styles.Reset()
	return m
}

// Density sets how much space the menu has around its items. The default is
// [Normal].
func (m *Model) Density(d Density) *Model {
	m.density = d
	m.styles.Reset()
	return m
}

// Styles sets how the menu looks, whatever the theme. It replaces the styles
// of [Model.Look], [Model.Frame] and [Model.Density].
func (m *Model) Styles(st Styles) *Model { m.styles.Set(st); return m }

// StylesFunc sets fn to return the menu's styles, in place of those of
// [Model.Look], [Model.Frame] and [Model.Density]. The scope passed to fn is
// for the theme and the layer that the menu is laid out on. fn runs each time
// the menu is drawn, so if the styles are slow to make, keep them until what
// they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the menu's keys.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the menu look up its keys by ID in lk, for example in the
// user's keymap. The shortcuts of items are the program's own bindings, so
// they aren't looked up.
func (m *Model) Rebind(lk key.Lookup) *Model { m.keys.Use(lk); return m }

// km returns the menu's keys, as the user's keymap has them now.
func (m *Model) km() *KeyMap {
	m.keys.Sync()
	km := m.keys.Get()
	m.float.KeyMap(overlay.KeyMap{Close: km.Close})
	return km
}

// screen returns the frame on screen, or nil before the first.
func (m *Model) screen() *bloom.Frame {
	if m.frame == nil {
		return nil
	}
	return m.frame()
}

// IsOpen reports whether the menu is open.
func (m *Model) IsOpen() bool { return m.float.IsOpen() }

// Open opens the menu beside the node it's laid out over, on its
// [Model.Side], with the first item highlighted. Use it for the menu of a
// button. It does nothing if the menu is open or has no items.
func (m *Model) Open() tea.Cmd {
	if m.IsOpen() {
		return nil
	}
	m.placed = false
	m.float.Anchor(m.base()).Side(m.side, m.align)
	return m.open(true)
}

// Highlight moves the highlight of the open menu to item i of its items, and
// scrolls the menu to it. Call it after [Model.Open], for example to start on
// the value in effect in a menu of choices. It closes any open submenu. It
// does nothing if the menu is closed, or if item i is a [Heading], a
// [Separator] or out of range.
func (m *Model) Highlight(i int) *Model {
	if !m.IsOpen() || i < 0 || i >= len(m.items) || m.items[i].inert {
		return m
	}
	m.cancel()
	m.keep(1)
	// A heading at the top is the menu's title, not one of its rows.
	m.light(0, i-(len(m.items)-len(m.levels[0].items)))
	return m
}

// OpenAt opens the menu with its corner at p, a cell on screen such as
// [bloomfx.dev/bloom/on.Event.Screen], and moves it there if it's open. No
// item is highlighted until the pointer or a key moves onto one. Near an edge
// of the screen, the menu opens to the left of p, or above it. If what the
// menu is laid out over then moves or scrolls, the menu moves with it.
func (m *Model) OpenAt(p image.Point) tea.Cmd {
	return m.openAt(image.Rectangle{Min: p, Max: p}, false)
}

// openAt opens the menu below r, a rectangle on screen, or with its corner at
// r.Min if r is empty. lit is whether the first item is highlighted.
func (m *Model) openAt(r image.Rectangle, lit bool) tea.Cmd {
	var closed tea.Cmd
	if m.IsOpen() {
		closed = m.float.Close()
	}
	side := bloom.Bottom
	if r.Empty() {
		side = bloom.BottomRight
	}
	if f := m.screen(); f != nil {
		if base, ok := f.Rect(m.base()); ok {
			r = r.Sub(base.Min)
		}
	}
	m.placed = true
	m.float.At(r).Side(side, bloom.Start)
	if cmd := m.open(lit); m.IsOpen() {
		return cmd
	}
	return closed // there are no items now
}

// openKey opens or closes the menu of an area, for the [KeyMap] Open key.
func (m *Model) openKey() tea.Cmd {
	if m.IsOpen() {
		return m.Close()
	}
	f := m.screen()
	if f == nil {
		return nil
	}
	if m.keyRect != nil {
		if r, ok := m.keyRect(f); ok {
			return m.openAt(r, true)
		}
	}
	r, _ := f.Rect(m.base())
	if m.focus != nil && !m.focus.Current().IsZero() {
		if at, ok := f.Rect(m.focus.Current()); ok {
			r = at
		}
	}
	if r.Dy() > 1 {
		r.Max = r.Min // there's no telling what in it the menu is for
	}
	return m.openAt(r, true)
}

// keyOpens reports whether the [KeyMap] Open key is for this menu: whether
// the focus is in its area, or on nothing.
func (m *Model) keyOpens() bool {
	if m.focus == nil || m.focus.Current().IsZero() {
		return true
	}
	f := m.screen()
	return f != nil && slices.Contains(f.FocusPath(m.focus.Current()), m.base())
}

// open opens the menu where its float is placed now. lit is whether the first
// item is highlighted.
func (m *Model) open(lit bool) tea.Cmd {
	if m.itemsFn != nil {
		m.items = Clone(m.itemsFn())
	}
	return m.show(lit)
}

// show opens the menu with the items it has, or has the open menu show them.
func (m *Model) show(lit bool) tea.Cmd {
	if len(m.items) == 0 {
		return nil
	}
	m.cancel()
	m.levels, m.lit = []*level{m.newLevel(m.items, 0, m.float)}, pick(lit, 1, 0)
	return m.float.Open()
}

// Toggle opens the menu as [Model.Open] does, or closes it if it's open. It's
// what the button of a [Model.Attach] does when pressed.
func (m *Model) Toggle() tea.Cmd {
	if m.IsOpen() {
		return m.Close()
	}
	return m.Open()
}

// Close closes the menu and its submenus without picking.
func (m *Model) Close() tea.Cmd { return m.float.Close() }

// newLevel returns a level of items, opened by item from of the level before.
func (m *Model) newLevel(items []Item, from int, float *overlay.Float) *level {
	l := &level{from: from, float: float}
	m.fill(l, items)
	l.rows = collection.New(source{m, l}).SetID(float.ID().Sub("rows")).
		HideScrollbar(true).Wrap(true).Free(true).Drag(false).
		KeyMap(collection.KeyMap{}). // the menu handles the keys
		Render(func(r collection.Row) bloom.Child { return m.row(l, r) }).
		StylesFunc(func(style.Scope) collection.Styles { return m.rowStyles(l) }).
		OnMove(func(collection.Event) tea.Cmd { return nil }).
		OnActivate(func(e collection.Event) tea.Cmd { return m.pick(slices.Index(m.levels, l), e.Index, false) })
	return l
}

// fill gives l its items.
func (m *Model) fill(l *level, items []Item) {
	l.title, l.items = titled(items)
	l.marks = nil
	if m.letters {
		l.marks = marksOf(l.items)
	}
}

// row returns the ID of the row of item j.
func (l *level) row(j int) bloom.ID { return l.float.ID().Sub(j) }

// cursor returns the item under the cursor, or -1 if there is none.
func (l *level) cursor() int {
	if r, ok := l.rows.Cursor(); ok {
		return r.Index
	}
	return -1
}

// light highlights item j of level i, and in the levels before it, the items
// that lead there. The levels after it have no highlight then.
func (m *Model) light(i, j int) {
	m.lit = i + 1
	for ; i >= 0; i-- {
		l := m.levels[i]
		l.rows.SetCursor(strconv.Itoa(j))
		j = l.from
	}
}

// keep closes the submenus after the first n levels.
func (m *Model) keep(n int) { m.levels, m.lit = m.levels[:n], min(m.lit, n) }

// active returns the index of the level that keys go to, which is the deepest
// one with a highlight. A submenu opened by the pointer has none until the
// pointer or a key moves into it.
func (m *Model) active() int { return max(m.lit-1, 0) }

// settle returns the level that keys go to, for a key that moves its
// highlight. It closes the submenus after it, and forgets the letters typed.
func (m *Model) settle() *level {
	m.cancel()
	m.keep(m.active() + 1)
	return m.levels[len(m.levels)-1]
}

// cancel forgets the letters typed and the item the pointer rests on, when
// something else happens.
func (m *Model) cancel() {
	m.typed = typeahead.Buffer{}
	m.leave()
}

// leave forgets the item the pointer rests on, so that its submenu doesn't
// open.
func (m *Model) leave() { m.hover = hover{seq: m.hover.seq + 1} }

// relevel gives the open levels their items after the items were replaced. A
// submenu whose item no longer opens one closes, and so does a menu without
// items.
func (m *Model) relevel() tea.Cmd {
	if !m.IsOpen() {
		return nil
	}
	m.leave() // the pointer may be on another item now
	if len(m.items) == 0 {
		return m.float.Close()
	}
	items := m.items
	for i, l := range m.levels {
		if i > 0 {
			if l.from >= len(items) || !items[l.from].opens() {
				m.keep(i)
				return nil
			}
			items = items[l.from].Items
		}
		m.fill(l, items)
		items = l.items
		l.rows.SetSource(source{m, l})
	}
	return nil
}

// refresh gives an open menu the items that [Model.ItemsFunc] returns now.
func (m *Model) refresh() tea.Cmd {
	if m.itemsFn == nil || !m.IsOpen() {
		return nil
	}
	m.items = Clone(m.itemsFn())
	return m.relevel()
}

// openSub opens the submenu of item j of level i, if it has one. lit is
// whether its first item is highlighted.
func (m *Model) openSub(i, j int, lit bool) {
	m.cancel()
	l := m.levels[i]
	if i+1 < len(m.levels) && m.levels[i+1].from == j {
		m.keep(i + 2)
		if lit {
			m.lit = i + 2
		}
		return
	}
	m.keep(i + 1)
	if j < 0 || !l.items[j].opens() {
		return
	}
	float := m.newFloat(l.row(j)).SetID(l.row(j).Sub("menu")).
		Side(bloom.Right, bloom.Start).
		KeyMap(overlay.KeyMap{}).
		// The menu's own float closes for a click outside all of it.
		OnDismiss(func(overlay.Reason) bool { return false })
	float.Open()
	m.levels = append(m.levels, m.newLevel(l.items[j].Items, j, float))
	if lit {
		m.lit = i + 2
	}
}

// pick picks item j of level i for the user, or opens its submenu. byKey is
// whether a key did it.
func (m *Model) pick(i, j int, byKey bool) tea.Cmd {
	if i < 0 || j < 0 || !m.IsOpen() || !m.levels[i].items[j].usable() {
		return nil
	}
	l := m.levels[i]
	m.light(i, j)
	if len(l.items[j].Items) > 0 {
		m.openSub(i, j, byKey)
		return nil
	}
	m.cancel()
	Switch(l.items, j)
	it := l.items[j]
	var closed tea.Cmd
	if !m.stayOpen || it.Kind == Action {
		closed = m.float.Close()
		if m.bar != nil {
			m.bar.on = false
		}
	}
	ran, sent := m.run(it)
	if sent {
		// Update reads the items again, once the program has the message.
		return tea.Batch(closed, ran)
	}
	if m.stayOpen && it.Kind != Action {
		closed = m.refresh()
	}
	return tea.Batch(closed, ran)
}

// run does what picking it does. sent is whether that is only to send a
// [PickMsg].
func (m *Model) run(it Item) (cmd tea.Cmd, sent bool) {
	msg := PickMsg{ID: m.id, Item: it}
	switch {
	case it.Run != nil:
		return it.Run(), false
	case m.onPick != nil:
		return m.onPick(msg), false
	}
	return func() tea.Msg { return msg }, true
}

// hovered highlights item j of l, which the pointer moved onto. If that
// changes which submenu should be open, it waits for the pointer to rest.
func (m *Model) hovered(l *level, j int) tea.Cmd {
	i := slices.Index(m.levels, l)
	if i < 0 || !m.IsOpen() || j >= len(l.items) {
		return nil
	}
	if m.lit != i+1 || l.cursor() != j {
		m.cancel()
		m.light(i, j)
	}
	open := -1
	if i+1 < len(m.levels) {
		open = m.levels[i+1].from
	}
	waiting := m.hover.on == l && m.hover.at == j
	if waiting || open == j || (open < 0 && !l.items[j].opens()) {
		return nil
	}
	m.leave()
	m.hover.on, m.hover.at = l, j
	return m.after(hoverDelay, hoverMsg{m.id, m.hover.seq})
}

// Update opens and closes submenus as the pointer rests on items, and closes
// the menu when what it's laid out over leaves the screen, or when the focus
// moves (see [Model.FocusFrom]). f is the frame on screen. It reports whether
// it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it. Update
// ignores key presses, which reach the menu through the Root, or through
// [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case hoverMsg:
		if msg.id != m.id {
			break
		}
		if i := slices.Index(m.levels, m.hover.on); msg.seq == m.hover.seq && i >= 0 && m.IsOpen() {
			m.openSub(i, m.hover.at, false)
		}
		return nil, true
	case PickMsg:
		// The program may only be about to handle the message, so read the
		// items again with the next one.
		if msg.ID == m.id && m.itemsFn != nil && m.IsOpen() {
			return func() tea.Msg { return refreshMsg{m.id} }, false
		}
	case refreshMsg:
		if msg.id == m.id {
			return m.refresh(), true
		}
	}
	return m.float.Update(msg, f)
}
