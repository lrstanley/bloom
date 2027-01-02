// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Model is a toolbar, or a group of joined buttons. Make one with [New].
type Model struct {
	id      bloom.ID
	tools   []*tool
	more    *control.Button // the » that opens the items that don't fit
	styles  styled.Styles[Styles]
	scratch control.ButtonStyles // of the button being drawn
	look    Look
	tone    style.Tone
	keys    key.Keys[KeyMap]
	lookup  key.Lookup

	focus   *bloom.Focus
	focused bool
	cursor  stop // the part that has the focus while the toolbar does

	menu   *menu.Model // the one menu, which every part opens
	menuAt stop        // the part that opened it last
	folds  int         // how many items were in the » menu when it was filled

	onPress func(PressMsg) tea.Cmd

	frame  func() *bloom.Frame // the frame on screen, as of the last layout
	method ansi.Method         // how the terminal measures text, as of the last layout
}

// tool is an item, with the buttons that draw it.
type tool struct {
	item Item
	key  key.Keys[key.Binding]
	main *control.Button
	menu *control.Button // the ▾ of a split item, or nil
}

// stop is a part of the toolbar that the arrows move to: item i, or the ▾ of a
// split one.
type stop struct {
	i    int
	menu bool
}

// more is the stop of the », and none is no stop.
var more, none = stop{i: -1}, stop{i: -2}

// New returns a toolbar of items, with the default styles and keys.
func New(items ...Item) *Model {
	m := &Model{
		tone: style.Primary,
		keys: key.NewKeys(DefaultKeyMap()),
		menu: menu.New(),
	}
	m.styles = styled.New(func(sc style.Scope) Styles { return StylesFor(sc, m.look, m.tone) })
	m.more = m.newPart(more)
	return m.SetID(bloom.NewID("toolbar")).SetItems(items...)
}

// newPart returns the button at s.
func (m *Model) newPart(s stop) *control.Button {
	return control.NewButton("").OnPress(func() tea.Cmd { return m.pressed(s) })
}

// ID returns the toolbar's ID. It's the ID of its node in the frame, which
// takes focus.
func (m *Model) ID() bloom.ID { return m.id }

// SetID replaces the ID that [New] made. Use it to give the toolbar an ID that
// the program knows, for example to focus it with [bloom.Focus].
func (m *Model) SetID(id bloom.ID) *Model {
	m.id = id
	m.menu.SetID(id.Sub("menu"))
	m.more.SetID(id.Sub("more"))
	for i, t := range m.tools {
		t.setID(id.Sub(i))
	}
	return m
}

func (t *tool) setID(id bloom.ID) {
	t.main.SetID(id)
	if t.menu != nil {
		t.menu.SetID(id.Sub("menu"))
	}
}

// SetItems replaces the items. The toolbar keeps a copy, in which pressing a
// [menu.Check] or [menu.Radio] item changes [Item.On].
func (m *Model) SetItems(items ...Item) *Model {
	m.tools = m.tools[:min(len(m.tools), len(items))]
	for i := len(m.tools); i < len(items); i++ {
		m.tools = append(m.tools, &tool{main: m.newPart(stop{i: i})})
	}
	for i, it := range items {
		m.set(i, it)
	}
	m.refresh()
	return m
}

// set makes it item i.
func (m *Model) set(i int, it Item) {
	t := m.tools[i]
	it.Menu = menu.Clone(it.Menu)
	t.item = it
	t.key = key.NewKeys(it.Binding)
	if m.lookup != nil {
		t.key.Use(m.lookup)
	}
	if it.splits() && t.menu == nil {
		t.menu = m.newPart(stop{i: i, menu: true})
	}
	t.setID(m.id.Sub(i))
	why := feedback.Tip(it.Status, it.Why)
	if why != "" {
		// The label may not be on screen, so the tooltip says what can't run.
		why = it.name() + ": " + why
	}
	t.main.Status(it.Status, why)
}

// Items returns the items as they are now, with the [menu.Check] and
// [menu.Radio] items as the user left them.
func (m *Model) Items() []Item {
	items := make([]Item, len(m.tools))
	for i, t := range m.tools {
		items[i] = t.item
		items[i].Menu = menu.Clone(t.item.Menu)
	}
	return items
}

// find returns the index of the item with the given ID, or -1.
func (m *Model) find(id string) int {
	return slices.IndexFunc(m.tools, func(t *tool) bool { return id != "" && t.item.ID == id })
}

// Edit changes the item with the given [Item.ID] with fn, for example to give
// a split button another main action. It does nothing if there is no such item.
func (m *Model) Edit(id string, fn func(*Item)) *Model {
	if i := m.find(id); i >= 0 {
		it := m.tools[i].item
		fn(&it)
		m.set(i, it)
		m.refresh()
	}
	return m
}

// On reports whether the item with the given [Item.ID] is on.
func (m *Model) On(id string) bool {
	i := m.find(id)
	return i >= 0 && m.tools[i].item.On
}

// SetOn turns the item with the given [Item.ID] on or off, without running
// anything. Turning on a [menu.Radio] item turns off the others of its group.
func (m *Model) SetOn(id string, on bool) *Model {
	i := m.find(id)
	if i < 0 {
		return m
	}
	if on && m.tools[i].item.Kind == menu.Radio {
		m.flip(i)
	}
	m.tools[i].item.On = on
	m.refresh()
	return m
}

// OnPress sets fn to run when an item without [Item.Run] is pressed. Without
// it, the toolbar sends a [PressMsg].
func (m *Model) OnPress(fn func(PressMsg) tea.Cmd) *Model { m.onPress = fn; return m }

// Menu returns the menu that the items and the » open. Use it to set how the
// menu looks, for example with [menu.Model.Look]. The toolbar sets its items.
func (m *Model) Menu() *menu.Model { return m.menu }

// Look sets how the items are drawn and joined. The default is [Outline].
func (m *Model) Look(l Look) *Model { m.look = l; return m.restyle() }

// Tone sets the tone of the items that are on, and of the actions in the
// [Solid] look. The default is [style.Primary].
func (m *Model) Tone(t style.Tone) *Model { m.tone = t; return m.restyle() }

func (m *Model) restyle() *Model { m.styles.Reset(); return m }

// Styles sets how the toolbar looks, whatever the theme. It replaces the
// styles of [Model.Look] and [Model.Tone].
func (m *Model) Styles(st Styles) *Model { m.styles.Set(st); return m }

// StylesFunc sets fn to return the toolbar's styles, in place of those of
// [Model.Look] and [Model.Tone]. The scope passed to fn is for the theme and
// the layer the toolbar is drawn on (see [bloom.Context.Theme]). fn runs each
// time the toolbar is drawn, so if the styles are slow to make, keep them
// until what they're made from changes.
func (m *Model) StylesFunc(fn func(sc style.Scope) Styles) *Model {
	m.styles.Func(fn)
	return m
}

// KeyMap sets the keys the toolbar handles while it has focus.
func (m *Model) KeyMap(km KeyMap) *Model { m.keys.Set(km); return m }

// Rebind makes the toolbar look up its keys by ID in lk, for example in the
// user's keymap. This covers its [KeyMap], the key of each item, and the keys
// of its menu.
func (m *Model) Rebind(lk key.Lookup) *Model {
	m.lookup = lk
	m.keys.Use(lk)
	m.menu.Rebind(lk)
	for _, t := range m.tools {
		t.key.Use(lk)
	}
	return m
}

// FocusFrom makes the toolbar take its focus from f, the model's focus. The
// toolbar is one stop for tab. It's focused while f has its ID, and with
// [bloom.WithFocus], tab and a click can focus it. An open menu closes when the
// focus moves.
//
// Without FocusFrom, the toolbar keeps its own focus, which only [Model.Focus]
// and [Model.Blur] change.
func (m *Model) FocusFrom(f *bloom.Focus) *Model {
	m.focus = f
	m.menu.FocusFrom(f)
	return m
}

// Focus focuses the toolbar, on the item that had the focus last.
func (m *Model) Focus() tea.Cmd {
	if m.focus != nil {
		m.focus.Set(m.id)
	}
	m.focused = true
	return nil
}

// Blur takes the focus from the toolbar.
func (m *Model) Blur() {
	if m.focus != nil && m.focus.Is(m.id) {
		m.focus.Clear()
	}
	m.focused = false
}

// Focused reports whether the toolbar has focus.
func (m *Model) Focused() bool {
	if m.focus != nil {
		return m.focus.Is(m.id)
	}
	return m.focused
}

// part returns the button at s.
func (m *Model) part(s stop) *control.Button {
	switch {
	case s == more:
		return m.more
	case s.menu:
		return m.tools[s.i].menu
	}
	return m.tools[s.i].main
}

// shows reports whether the button at s is on screen. Before the first frame,
// every item is.
func (m *Model) shows(s stop) bool {
	var f *bloom.Frame
	if m.frame != nil {
		f = m.frame()
	}
	if f == nil {
		return s != more
	}
	_, ok := f.Rect(m.part(s).ID())
	return ok
}

// stops returns the parts on screen that the arrows move to.
func (m *Model) stops() []stop {
	var stops []stop
	add := func(s stop) {
		if m.shows(s) {
			stops = append(stops, s)
		}
	}
	for i, t := range m.tools {
		if t.item.separator {
			continue
		}
		add(stop{i: i})
		if t.item.splits() {
			add(stop{i: i, menu: true})
		}
	}
	add(more)
	return stops
}

// current returns the part that has the focus while the toolbar does, or none
// if there are no items.
func (m *Model) current() stop { return m.focusIn(m.stops()) }

// focusIn returns which of stops has the focus: the one it was moved to, or
// the » if the item of that one is folded. If the item is gone, or no longer
// split, the first one has it.
func (m *Model) focusIn(stops []stop) stop {
	at := m.cursor
	switch {
	case len(stops) == 0:
		return none
	case slices.Contains(stops, at):
		return at
	case at.i >= 0 && at.i < len(m.tools) && !m.tools[at.i].item.separator &&
		!slices.Contains(stops, stop{i: at.i}) && slices.Contains(stops, more):
		return more
	}
	return stops[0]
}

// pressAt presses the button at s, as a click on it does.
func (m *Model) pressAt(s stop) tea.Cmd {
	if s == none {
		return nil
	}
	return m.part(s).Press()
}

// pressKey presses item i for its own key. An item that opens a menu, and is
// folded into the », opens that instead. So does one that can't run, to show
// the reason.
func (m *Model) pressKey(i int) tea.Cmd {
	s, it := stop{i: i}, &m.tools[i].item
	if (it.opens() || !it.Status.Runs()) && !m.shows(s) {
		s = more
	}
	at := m.cursor
	cmd := m.pressAt(s)
	m.cursor = at // a key that works from anywhere doesn't move the focus
	return cmd
}

// pressed runs what the button at s does, which is to open a menu, or to run
// an item.
func (m *Model) pressed(s stop) tea.Cmd {
	if m.shows(s) {
		m.cursor = s
	}
	if s == more || s.menu || m.tools[s.i].item.opens() {
		return m.openMenu(s)
	}
	return m.run(s.i)
}

// run switches item i, if it can be on, and runs it.
func (m *Model) run(i int) tea.Cmd {
	m.flip(i)
	it := m.tools[i].item
	msg := PressMsg{ID: m.id, Item: it}
	switch {
	case it.Run != nil:
		return it.Run()
	case m.onPress != nil:
		return m.onPress(msg)
	}
	return func() tea.Msg { return msg }
}

// flip switches item i as pressing it does.
func (m *Model) flip(i int) {
	items := make([]menu.Item, len(m.tools))
	for j, t := range m.tools {
		items[j] = menu.Item{Kind: t.item.Kind, On: t.item.On}
	}
	menu.Switch(items, i)
	for j, t := range m.tools {
		t.item.On = items[j].On
	}
}

// Update closes an open menu when its item leaves the screen, or when the
// focus moves (see [Model.FocusFrom]), and opens submenus as the pointer rests
// on them. f is the frame on screen. It reports whether it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it. A toolbar
// whose items have no menus, and all fit, doesn't need Update. Update ignores
// key presses, which reach the toolbar through the Root, or through
// [Model.HandleKey].
func (m *Model) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if m.menu.IsOpen() && m.menuAt == more && m.folds != m.hidden() {
		m.refresh() // the toolbar has another width
	}
	cmd, used := m.menu.Update(msg, f)
	if _, ok := msg.(tea.WindowSizeMsg); ok && m.menu.IsOpen() {
		// f is still the frame before the resize. Update the menu again once
		// the frame shows which items fit now.
		cmd = tea.Batch(cmd, redraw.After(0))
	}
	return cmd, used
}

// HandleKey gives k to the open menu, to the toolbar if it has focus, and to
// the items' own keys. It reports whether one of them used it. f is the frame
// on screen. It's for a program that routes keys itself. With
// [bloom.Root.Update], the Root gives the toolbar its keys.
func (m *Model) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if f != nil {
		m.frame = func() *bloom.Frame { return f }
	}
	if cmd, used := m.menu.HandleKey(k, f); used {
		return cmd, true
	}
	var hs []key.Handler
	if m.Focused() {
		hs = m.focusKeys()
	}
	return key.Run(k, append(hs, m.itemKeys()...)...)
}
