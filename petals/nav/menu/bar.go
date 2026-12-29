// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
)

// MenuBar is a row of titles, such as File and Edit, each of which opens a
// menu. Make one with [NewMenuBar]. It's as wide as the room it's given, and
// one line tall.
type MenuBar struct { //nolint:revive // menu.Bar is a Look
	items     []Item
	itemsFn   func() []Item
	marks     []mark
	end       string
	shortcuts bool

	styles styled.Styles[MenuBarStyles]
	look   MenuBarLook
	keys   key.Keys[MenuBarKeyMap]
	focus  *bloom.Focus
	held   bloom.FocusSession // the focus when the bar was activated

	menu *Model // the one menu, which every title opens
	on   bool   // the bar was activated, so it takes keys while no menu is open
	at   int    // the title that is highlighted, or whose menu is open
	over bool   // the pointer opened that menu by moving onto its title

	pointed bloom.ID // the title under the pointer, or ""

	// tapped is whether the Tap key went down and nothing has happened since.
	tapped bool
}

// more is the index of the title that opens those that don't fit.
const more = -1

// NewMenuBar returns a menu bar with a title for each of items, and the default
// styles and keys. The [Item.Items] of a title are its menu. One without any is
// a button, which is picked as an item of a menu is.
func NewMenuBar(items ...Item) *MenuBar {
	b := &MenuBar{keys: key.NewKeys(DefaultMenuBarKeyMap()), menu: New().Mnemonics(true)}
	b.styles = styled.New(func(sc style.Scope) MenuBarStyles { return MenuBarStylesFor(sc, b.look) })
	b.menu.bar = b
	b.menu.float.OnDismiss(func(r overlay.Reason) bool {
		// Esc goes back to the bar, if the menu was opened from there.
		b.on = b.on && r == overlay.Escape
		return true
	})
	return b.SetID(bloom.NewID("menubar")).SetItems(items...)
}

// ID returns the bar's ID. Its menus have this ID too, in each [PickMsg] and
// [overlay.ClosedMsg] they send.
func (b *MenuBar) ID() bloom.ID { return b.menu.ID() }

// SetID replaces the ID that [NewMenuBar] made.
func (b *MenuBar) SetID(id bloom.ID) *MenuBar { b.menu.SetID(id); return b }

// title returns the ID of the node of title i.
func (b *MenuBar) title(i int) bloom.ID {
	if i == more {
		return b.ID().Sub("more")
	}
	return b.ID().Sub("title").Sub(i)
}

// SetItems replaces the titles and their menus. The bar keeps a copy, in which
// picking a [Check] or [Radio] item changes [Item.On]. An open menu stays open.
func (b *MenuBar) SetItems(items ...Item) *MenuBar {
	b.itemsFn, b.menu.itemsFn = nil, nil
	b.take(items)
	b.menu.items = b.under(b.at)
	b.menu.relevel()
	return b
}

// ItemsFunc sets fn to return the titles and their menus, for those that depend
// on the program's state, such as on what's selected. The bar calls fn now, each
// time it's drawn with no menu open, and when one of its menus or shortcuts is
// used, so fn should be quick.
func (b *MenuBar) ItemsFunc(fn func() []Item) *MenuBar {
	b.itemsFn = fn
	b.menu.itemsFn = func() []Item { b.read(); return b.under(b.at) }
	b.read()
	b.menu.items = b.under(b.at)
	b.menu.relevel()
	return b
}

// Items returns the titles as they are now, with the [Check] and [Radio] items
// of their menus as the user left them.
func (b *MenuBar) Items() []Item { return Clone(b.items) }

// take makes a copy of items the bar's own.
func (b *MenuBar) take(items []Item) {
	b.items = slices.DeleteFunc(Clone(items), func(it Item) bool { return it.inert })
	b.marks = marksOf(b.items)
}

// read has [MenuBar.ItemsFunc] return the items again.
func (b *MenuBar) read() {
	if b.itemsFn != nil {
		b.take(b.itemsFn())
	}
}

// End sets text to show at the right end of the bar, such as the name of the
// open file. It's left out where there's no room for it.
func (b *MenuBar) End(text string) *MenuBar { b.end = text; return b }

// Shortcuts sets whether the bar binds the shortcuts of its items, those of
// submenus too, so that they work while no menu is open. By default it
// doesn't, and the program binds them.
func (b *MenuBar) Shortcuts(bind bool) *MenuBar { b.shortcuts = bind; return b }

// Menu returns the menu that the titles open. Use it to set how the menu looks,
// for example with [Model.Look], and what a pick does, with [Model.OnPick] and
// [Model.StayOpen]. The bar sets its items, and opens it.
func (b *MenuBar) Menu() *Model { return b.menu }

// FocusFrom gives the bar the model's focus. The bar doesn't take the focus,
// but a menu closes, and the bar is left, when the focus moves.
func (b *MenuBar) FocusFrom(f *bloom.Focus) *MenuBar {
	b.focus = f
	b.menu.FocusFrom(f)
	return b
}

// Look sets how the bar is drawn. The default is [MenuBarFlat].
func (b *MenuBar) Look(l MenuBarLook) *MenuBar {
	b.look = l
	b.styles.Reset()
	return b
}

// Styles sets how the bar looks, whatever the theme. It replaces the styles of
// [MenuBar.Look]. Those of its menus are separate: see [MenuBar.Menu].
func (b *MenuBar) Styles(st MenuBarStyles) *MenuBar { b.styles.Set(st); return b }

// StylesFunc sets fn to return the bar's styles, in place of those of
// [MenuBar.Look]. The scope passed to fn is for the theme and the layer that
// the bar is laid out on. fn runs each time the bar is drawn, so if the styles
// are slow to make, keep them until what they're made from changes.
func (b *MenuBar) StylesFunc(fn func(sc style.Scope) MenuBarStyles) *MenuBar {
	b.styles.Func(fn)
	return b
}

// KeyMap sets the bar's keys. Those of its menus are separate: see
// [MenuBar.Menu].
func (b *MenuBar) KeyMap(km MenuBarKeyMap) *MenuBar { b.keys.Set(km); return b }

// Rebind makes the bar and its menus look up their keys by ID in lk, for
// example in the user's keymap. The shortcuts of items are the program's own
// bindings, so they aren't looked up.
func (b *MenuBar) Rebind(lk key.Lookup) *MenuBar {
	b.keys.Use(lk)
	b.menu.Rebind(lk)
	return b
}

// km returns the bar's keys, as the user's keymap has them now.
func (b *MenuBar) km() *MenuBarKeyMap {
	b.keys.Sync()
	return b.keys.Get()
}

// Active reports whether the bar has the keyboard: whether the user activated
// it, or one of its menus is open.
func (b *MenuBar) Active() bool { return b.waits() || b.menu.IsOpen() }

// waits reports whether the bar takes keys itself, because the user activated
// it and no menu is open.
func (b *MenuBar) waits() bool { return b.on && !b.menu.IsOpen() && len(b.items) > 0 }

// Activate highlights the first title, and has the bar take keys until the user
// leaves it. It does nothing if the bar is active.
func (b *MenuBar) Activate() tea.Cmd {
	if b.Active() {
		return nil
	}
	if stops := b.stops(false); len(stops) > 0 {
		b.on, b.at = true, stops[0]
		if b.focus != nil {
			b.held = b.focus.Session()
		}
	}
	return nil
}

// Leave closes an open menu without picking, and gives the keyboard back to the
// program.
func (b *MenuBar) Leave() tea.Cmd {
	b.on = false
	return b.menu.Close()
}

func (b *MenuBar) toggle() tea.Cmd {
	if b.Active() {
		return b.Leave()
	}
	return b.Activate()
}

// shown returns how many titles are on screen. The rest are in the menu of the
// » after them. Before the first frame, every title counts as shown.
func (b *MenuBar) shown() int {
	f := b.menu.screen()
	if f == nil {
		return len(b.items)
	}
	if _, ok := f.Rect(b.menu.base()); !ok {
		return len(b.items)
	}
	for i := range b.items {
		if _, ok := f.Rect(b.title(i)); !ok {
			return i
		}
	}
	return len(b.items)
}

// place returns the title on screen that stands for title i, given how many are
// shown: the » for one that isn't. It returns the first title if there's no
// title i now.
func (b *MenuBar) place(i, shown int) int {
	switch folded := shown < len(b.items); {
	case folded && (i == more || i >= shown):
		return more
	case i == more, i >= len(b.items):
		return 0
	}
	return i
}

// stops returns the titles on screen that the arrows go to. With menus set,
// those are only the ones that open a menu.
func (b *MenuBar) stops(menus bool) []int {
	var stops []int
	n := b.shown()
	for i := range b.items[:n] {
		if it := &b.items[i]; it.opens() || it.usable() && !menus {
			stops = append(stops, i)
		}
	}
	if n < len(b.items) {
		stops = append(stops, more)
	}
	return stops
}

// next returns the title dir titles on from the current one among stops,
// going around at the ends.
func (b *MenuBar) next(stops []int, dir int) int {
	at := b.place(b.at, b.shown())
	i := slices.Index(stops, at)
	if i < 0 && dir < 0 {
		i = 0
	}
	return stops[(i+dir+len(stops))%len(stops)]
}

// move moves the highlight dir titles on.
func (b *MenuBar) move(dir int) tea.Cmd {
	if stops := b.stops(false); len(stops) > 0 {
		b.at = b.next(stops, dir)
	}
	return nil
}

// beside has the open menu switch to that of the title dir titles on.
func (b *MenuBar) beside(dir int) tea.Cmd {
	stops := b.stops(true)
	if len(stops) < 2 {
		return nil
	}
	return b.open(b.next(stops, dir), true)
}

// under returns the items of the menu of title i. For the », those are the
// titles that don't fit, with their menus as submenus.
func (b *MenuBar) under(i int) []Item {
	switch {
	case i == more:
		return b.items[b.shown():]
	case i < len(b.items) && b.items[i].opens():
		return b.items[i].Items
	}
	return nil
}

// open opens the menu of title i, or has the open menu switch to it. lit is
// whether the first item is highlighted.
func (b *MenuBar) open(i int, lit bool) tea.Cmd {
	b.read()
	items := b.under(i)
	if len(items) == 0 {
		return nil
	}
	b.at, b.over = i, false
	m := b.menu
	// The menu has the bar's own items, not a copy, so that picking one
	// switches it in the bar.
	m.items, m.placed = items, false
	m.float.Anchor(b.title(i)).Side(bloom.Bottom, bloom.Start)
	return m.show(lit)
}

// press opens the menu of title i, or picks it if it has none.
func (b *MenuBar) press(i int, lit bool) tea.Cmd {
	if i != more {
		if i >= len(b.items) {
			return nil // the items changed since the frame was drawn
		}
		switch it := &b.items[i]; {
		case !it.usable():
			return nil
		case !it.opens():
			return b.pick(b.items, i)
		}
	}
	return b.open(i, lit)
}

// pick picks items[i], a title or an item of a menu, without its menu open.
func (b *MenuBar) pick(items []Item, i int) tea.Cmd {
	closed := b.Leave()
	Switch(items, i)
	cmd, _ := b.menu.run(items[i])
	return tea.Batch(closed, cmd)
}

// pressKey presses title i for its own key. A title that doesn't fit has its
// menu open from the ».
func (b *MenuBar) pressKey(i int) tea.Cmd {
	n := b.shown()
	if b.place(i, n) != more || !b.items[i].opens() {
		return b.press(i, true)
	}
	cmd := b.open(more, true)
	if b.menu.IsOpen() && i-n < len(b.menu.levels[0].items) {
		b.menu.light(0, i-n)
		b.menu.openSub(0, i-n, true)
	}
	return cmd
}

// click is a click on title i, which closes its menu if that's open. The first
// click on a title whose menu the pointer opened leaves that open, since the
// pointer moves onto a title right before the click.
func (b *MenuBar) click(i int) tea.Cmd {
	switch open := b.menu.IsOpen() && b.at == i; {
	case i != more && (i >= len(b.items) || !b.items[i].usable()):
		return on.Pass // to the bar, which closes an open menu
	case open && b.over:
		b.over = false
		return nil
	case open:
		return b.Leave()
	}
	return b.press(i, false)
}

// hovered is the pointer moving onto title i. An open menu switches to it.
func (b *MenuBar) hovered(i int) tea.Cmd {
	if i >= len(b.items) {
		return nil
	}
	opens := i == more || b.items[i].opens()
	switch {
	case b.menu.IsOpen() && b.at != i && opens:
		cmd := b.open(i, false)
		b.over = true
		return cmd
	case b.waits() && (opens || b.items[i].usable()):
		b.at = i
	}
	return nil
}

// Update opens submenus as the pointer rests on them, and leaves the bar when
// the focus moves (see [MenuBar.FocusFrom]). In a terminal that reports it, the
// [MenuBarKeyMap] Tap key let go activates the bar. f is the frame on screen.
// It reports whether it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it. Update ignores
// key presses, which reach the bar through the Root, or through
// [MenuBar.HandleKey].
func (b *MenuBar) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if b.waits() && b.focus != nil && !b.focus.Holds(b.held) {
		b.on = false
	}
	switch msg := msg.(type) {
	case tea.KeyReleaseMsg:
		if b.tapped && b.km().Tap.Matches(tea.KeyPressMsg(msg)) {
			b.tapped = false
			return b.toggle(), true
		}
	case tea.KeyPressMsg:
		b.tapped = b.tapped && b.km().Tap.Matches(msg)
	case tea.MouseClickMsg, tea.MouseWheelMsg, tea.BlurMsg:
		b.tapped = false // alt was held for that
	}
	var closed tea.Cmd
	if b.menu.IsOpen() && b.at == more && len(b.menu.items) != len(b.items)-b.shown() {
		b.menu.items = b.under(more) // the bar has another width
		closed = b.menu.relevel()    // it closes if every title fits
	}
	cmd, used := b.menu.Update(msg, f)
	cmd = tea.Batch(closed, cmd)
	if _, ok := msg.(tea.WindowSizeMsg); ok && b.menu.IsOpen() {
		// f is still the frame before the resize. Update again once the frame
		// shows which titles fit now.
		cmd = tea.Batch(cmd, redraw.After(0))
	}
	return cmd, used
}
