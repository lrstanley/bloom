// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"fmt"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/redraw"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// Crumb is one level of a [Breadcrumbs], with a value of type T.
type Crumb[T comparable] struct {
	// Value is the place the crumb stands for, such as the path of
	// a directory.
	Value T
	// Label names the crumb. If it's empty, the crumb shows its value as
	// fmt.Sprint prints it.
	Label string
	// Icon goes before the label, for example a glyph of an icon font.
	Icon string
	// Siblings returns the places the user can switch to at this level,
	// usually with the crumb itself among them, which is marked. It puts a
	// "▾" after the label, and runs each time the menu opens. It runs in
	// the program's Update, so it must not block. While the crumb is folded
	// into the "…", its siblings can't be listed.
	Siblings func() []Crumb[T]
	// Disabled shows the crumb, but it can't be gone to. Why is its tooltip,
	// such as "needs admin". A click on it lists its siblings, if it has any.
	Disabled bool
	Why      string
}

// name returns the crumb's label, or its value if it has no label.
func (c *Crumb[T]) name() string {
	if c.Label != "" {
		return c.Label
	}
	return fmt.Sprint(c.Value)
}

// CrumbMsg says that the user wants to go somewhere: up to a level of the
// path, or to a sibling of one. The breadcrumbs send it when
// [Breadcrumbs.OnGo] isn't set.
type CrumbMsg[T comparable] struct {
	// ID is the ID of the [Breadcrumbs].
	ID bloom.ID
	// Index is the level to go to, and Value is the place there. The new path
	// is the crumbs before Index, and then Value.
	Index int
	Value T
}

// Breadcrumbs is one row that shows where the user is in a hierarchy, with a
// crumb for each level, from the root to the current place. Make one with
// [NewBreadcrumbs].
type Breadcrumbs[T comparable] struct {
	id     bloom.ID
	crumbs []Crumb[T]
	styles styled.Styles[BreadcrumbsStyles]
	look   BreadcrumbsLook
	tone   style.Tone
	keys   key.Keys[BreadcrumbsKeyMap]

	focus   *bloom.Focus
	focused bool
	cursor  int // the crumb that has the focus while the breadcrumbs do, or folded or unset

	menu   *menu.Model // the one menu, which the "…" and every "▾" open
	menuAt int         // the crumb that opened it last, or folded
	folds  []int       // the crumbs in the menu of the "…", as of when it was filled

	hover crumbPart
	onGo  func(CrumbMsg[T]) tea.Cmd

	frame func() *bloom.Frame // the frame on screen, as of the last layout
}

// folded stands for the "…" in place of the index of a crumb, and unset for
// no crumb.
const folded, unset = -1, -2

// crumbPart is the part of the breadcrumbs under the pointer: crumb i, or
// its "▾".
type crumbPart struct {
	i    int
	down bool
}

// NewBreadcrumbs returns breadcrumbs with the default styles and keys. The
// first crumb is the root, and the last is the current place.
func NewBreadcrumbs[T comparable](crumbs ...Crumb[T]) *Breadcrumbs[T] {
	b := &Breadcrumbs[T]{
		crumbs: crumbs,
		tone:   style.Primary,
		keys:   key.NewKeys(DefaultBreadcrumbsKeyMap()),
		cursor: unset,
		menu:   menu.New(),
		menuAt: unset,
		hover:  crumbPart{i: unset},
	}
	b.styles = styled.New(func(sc style.Scope) BreadcrumbsStyles { return BreadcrumbsStylesFor(sc, b.look, b.tone) })
	return b.SetID(bloom.NewID("breadcrumbs"))
}

// ID returns the breadcrumbs' ID. It is the ID of their node in the frame,
// which takes focus.
func (b *Breadcrumbs[T]) ID() bloom.ID { return b.id }

// SetID replaces the ID that [NewBreadcrumbs] made. Use it to give the
// breadcrumbs an ID that the program knows, for example to focus them
// through [bloom.Focus].
func (b *Breadcrumbs[T]) SetID(id bloom.ID) *Breadcrumbs[T] {
	b.id = id
	b.menu.SetID(id.Sub("menu"))
	return b
}

// SetCrumbs replaces the path. If the values differ, an open menu closes.
// It's cheap, so a program can call it in View, with the path as it is now.
func (b *Breadcrumbs[T]) SetCrumbs(crumbs ...Crumb[T]) *Breadcrumbs[T] {
	same := slices.EqualFunc(b.crumbs, crumbs, func(x, y Crumb[T]) bool { return x.Value == y.Value })
	b.crumbs = crumbs
	if !same {
		b.cursor, b.hover = unset, crumbPart{i: unset}
		if b.menu.IsOpen() {
			b.menu.SetItems() // which closes it
		}
	}
	return b
}

// Crumbs returns the path, from the root to the current place.
func (b *Breadcrumbs[T]) Crumbs() []Crumb[T] { return b.crumbs }

// OnGo sets fn to run when the user picks a crumb or a sibling of one.
// Without it, the breadcrumbs send a [CrumbMsg]. The path stays as it is until
// the program replaces it with [Breadcrumbs.SetCrumbs].
func (b *Breadcrumbs[T]) OnGo(fn func(CrumbMsg[T]) tea.Cmd) *Breadcrumbs[T] { b.onGo = fn; return b }

// Menu returns the menu that lists a crumb's siblings, and the crumbs that
// don't fit. Use it to set how the menu looks, for example with
// [menu.Model.Look]. The breadcrumbs set its items.
func (b *Breadcrumbs[T]) Menu() *menu.Model { return b.menu }

// Look sets what goes between the crumbs. The default is [CrumbChevron].
func (b *Breadcrumbs[T]) Look(l BreadcrumbsLook) *Breadcrumbs[T] { b.look = l; return b.restyle() }

// Tone sets the tone of the crumb under the pointer, and of the one with the
// focus. The default is [style.Primary].
func (b *Breadcrumbs[T]) Tone(t style.Tone) *Breadcrumbs[T] { b.tone = t; return b.restyle() }

func (b *Breadcrumbs[T]) restyle() *Breadcrumbs[T] { b.styles.Reset(); return b }

// Styles sets how the breadcrumbs look, whatever the theme. It replaces the
// styles that [Breadcrumbs.Look] and [Breadcrumbs.Tone] give.
func (b *Breadcrumbs[T]) Styles(s BreadcrumbsStyles) *Breadcrumbs[T] { b.styles.Set(s); return b }

// StylesFunc sets fn to return the styles for the theme and layer the
// breadcrumbs are drawn on (see [bloom.Context.Theme]). It replaces the styles
// that [Breadcrumbs.Look] and [Breadcrumbs.Tone] give. fn runs each time the
// breadcrumbs are drawn, so cache styles that are slow to make until what
// they're made from changes.
func (b *Breadcrumbs[T]) StylesFunc(fn func(sc style.Scope) BreadcrumbsStyles) *Breadcrumbs[T] {
	b.styles.Func(fn)
	return b
}

// KeyMap sets the keys the breadcrumbs handle while they have focus.
func (b *Breadcrumbs[T]) KeyMap(km BreadcrumbsKeyMap) *Breadcrumbs[T] { b.keys.Set(km); return b }

// Rebind makes the breadcrumbs take their keys, and those of their menu, from
// lk, such as the user's keymap, by the IDs of their [BreadcrumbsKeyMap].
func (b *Breadcrumbs[T]) Rebind(lk key.Lookup) *Breadcrumbs[T] {
	b.keys.Use(lk)
	b.menu.Rebind(lk)
	return b
}

// FocusFrom makes the breadcrumbs take focus from f, the model's focus. They
// are one stop for the tab key, and the arrows move between the crumbs. An
// open menu closes when the focus moves.
//
// Without FocusFrom, the breadcrumbs keep their own focus, which only
// [Breadcrumbs.Focus] and [Breadcrumbs.Blur] change.
func (b *Breadcrumbs[T]) FocusFrom(f *bloom.Focus) *Breadcrumbs[T] {
	b.focus = f
	b.menu.FocusFrom(f)
	return b
}

// Focus focuses the breadcrumbs, on the crumb that had the focus last. After
// the path changes, that is the last crumb that does something.
func (b *Breadcrumbs[T]) Focus() tea.Cmd {
	if b.focus != nil {
		b.focus.Set(b.id)
	}
	b.focused = true
	return nil
}

// Blur removes the focus from the breadcrumbs.
func (b *Breadcrumbs[T]) Blur() {
	if b.focus != nil && b.focus.Is(b.id) {
		b.focus.Clear()
	}
	b.focused = false
}

// Focused reports whether the breadcrumbs have focus.
func (b *Breadcrumbs[T]) Focused() bool {
	if b.focus != nil {
		return b.focus.Is(b.id)
	}
	return b.focused
}

// last returns the index of the current place, or -1 with no crumbs.
func (b *Breadcrumbs[T]) last() int { return len(b.crumbs) - 1 }

// Go goes to crumb i as a click on it does, which runs [Breadcrumbs.OnGo]. It
// does nothing if the crumb is disabled, or is the current place.
func (b *Breadcrumbs[T]) Go(i int) tea.Cmd {
	if !b.links(i) {
		return nil
	}
	return b.goTo(i, b.crumbs[i].Value)
}

// Up goes to the nearest crumb above the current place that isn't disabled.
// Use it for a key that goes up a level wherever the focus is. It does nothing
// at the root.
func (b *Breadcrumbs[T]) Up() tea.Cmd { return b.Go(b.parent()) }

// parent returns the crumb that [Breadcrumbs.Up] goes to, or a negative
// number if there is none.
func (b *Breadcrumbs[T]) parent() int {
	i := b.last() - 1
	for i >= 0 && b.crumbs[i].Disabled {
		i--
	}
	return i
}

// goTo tells the program to go to v at level i.
func (b *Breadcrumbs[T]) goTo(i int, v T) tea.Cmd {
	closed := b.menu.Close()
	msg := CrumbMsg[T]{ID: b.id, Index: i, Value: v}
	if b.onGo != nil {
		return tea.Batch(closed, b.onGo(msg))
	}
	return tea.Batch(closed, func() tea.Msg { return msg })
}

// slot returns the ID of the node of crumb i, or of the "…".
func (b *Breadcrumbs[T]) slot(i int) bloom.ID {
	if i == folded {
		return b.id.Sub("more")
	}
	return b.id.Sub(i)
}

// shows reports whether crumb i, or the "…", is on screen. Before the first
// frame, every crumb is.
func (b *Breadcrumbs[T]) shows(i int) bool {
	var f *bloom.Frame
	if b.frame != nil {
		f = b.frame()
	}
	if f == nil {
		return i != folded
	}
	_, ok := f.Rect(b.slot(i))
	return ok
}

// stops returns the crumbs that the arrows move to, which are those that do
// something, and the "…" in place of those that don't fit. If nothing does
// anything, the current place is the only stop, so that the focus shows.
func (b *Breadcrumbs[T]) stops(shows func(i int) bool) []int {
	var stops []int
	more := false
	for i := range b.crumbs {
		c := &b.crumbs[i]
		switch {
		case !shows(i):
			if !more {
				stops, more = append(stops, folded), true
			}
		case c.Siblings != nil, b.links(i):
			stops = append(stops, i)
		}
	}
	if len(stops) == 0 && len(b.crumbs) > 0 {
		stops = append(stops, b.last())
	}
	return stops
}

// focusIn returns which of stops has the focus: the one it was moved to, or
// the "…" if that one no longer fits. Otherwise it's the last one, or unset if
// there are none.
func (b *Breadcrumbs[T]) focusIn(stops []int) int {
	switch {
	case len(stops) == 0:
		return unset
	case slices.Contains(stops, b.cursor):
		return b.cursor
	case b.cursor >= 0 && b.cursor < b.last() && slices.Contains(stops, folded):
		return folded
	}
	return stops[len(stops)-1]
}

// current returns the stop that has the focus while the breadcrumbs do.
func (b *Breadcrumbs[T]) current() int { return b.focusIn(b.stops(b.shows)) }

// opens reports whether there is a menu to open at crumb i, or at the "…".
func (b *Breadcrumbs[T]) opens(i int) bool {
	return i == folded || i >= 0 && i < len(b.crumbs) && b.crumbs[i].Siblings != nil
}

// links reports whether crumb i can be gone to.
func (b *Breadcrumbs[T]) links(i int) bool {
	return i >= 0 && i < b.last() && !b.crumbs[i].Disabled
}

// press goes to crumb i, or if it can't be gone to, opens its menu.
func (b *Breadcrumbs[T]) press(i int) tea.Cmd {
	if !b.links(i) {
		return b.toggle(i)
	}
	b.cursor = i
	return b.Go(i)
}

// toggle opens the menu of crumb i, or of the "…". If it's open there, it
// closes it.
func (b *Breadcrumbs[T]) toggle(i int) tea.Cmd {
	if !b.opens(i) {
		return nil
	}
	b.cursor = i
	var closed tea.Cmd
	if b.menu.IsOpen() {
		closed = b.menu.Close()
		if b.menuAt == i {
			return closed
		}
	}
	b.menuAt = i
	var items []menu.Item
	if i == folded {
		b.folds = b.hidden()
		items = b.foldedItems()
	} else {
		items = b.siblingItems(i)
	}
	b.menu.SetItems(items...)
	opened := b.menu.Open()
	if i != folded {
		// Start on the crumb itself, to move from there.
		b.menu.Highlight(slices.IndexFunc(items, func(it menu.Item) bool { return it.On }))
	}
	return tea.Batch(closed, opened)
}

// item returns c as an item of the menu, which goes to level i.
func (b *Breadcrumbs[T]) item(i int, c *Crumb[T]) menu.Item {
	it := menu.Item{Label: c.name(), Icon: c.Icon}
	if c.Disabled {
		it.Status, it.Why = feedback.Unavailable, c.Why
	}
	here := i == b.last() && c.Value == b.crumbs[i].Value
	v := c.Value
	it.Run = func() tea.Cmd {
		if here {
			return nil
		}
		return b.goTo(i, v)
	}
	return it
}

// siblingItems returns the menu of the siblings of crumb i, with a check at
// the crumb itself.
func (b *Breadcrumbs[T]) siblingItems(i int) []menu.Item {
	sibs := b.crumbs[i].Siblings()
	items := make([]menu.Item, len(sibs))
	for j := range sibs {
		items[j] = b.item(i, &sibs[j])
		items[j].Kind, items[j].On = menu.Check, sibs[j].Value == b.crumbs[i].Value
	}
	return items
}

// hidden returns the crumbs that don't fit, which the "…" stands for.
func (b *Breadcrumbs[T]) hidden() []int {
	var is []int
	for i := range b.crumbs {
		if !b.shows(i) {
			is = append(is, i)
		}
	}
	return is
}

// foldedItems returns the menu of the "…", with the crumbs in b.folds.
func (b *Breadcrumbs[T]) foldedItems() []menu.Item {
	items := make([]menu.Item, len(b.folds))
	for j, i := range b.folds {
		items[j] = b.item(i, &b.crumbs[i])
	}
	return items
}

// Update closes the open menu when its crumb leaves the screen, or when the
// focus moves (see [Breadcrumbs.FocusFrom]). f is the frame on screen. It
// reports whether it used msg.
//
// Pass it every message after [bloom.Root.Update] has handled it. Update
// ignores key presses, which reach the breadcrumbs through the Root, or
// through [Breadcrumbs.HandleKey].
func (b *Breadcrumbs[T]) Update(msg tea.Msg, f *bloom.Frame) (tea.Cmd, bool) {
	if b.menu.IsOpen() && b.menuAt == folded && b.shows(folded) {
		// If other crumbs fit now, the menu has other items.
		if is := b.hidden(); !slices.Equal(is, b.folds) {
			b.folds = is
			b.menu.SetItems(b.foldedItems()...)
		}
	}
	cmd, used := b.menu.Update(msg, f)
	if _, ok := msg.(tea.WindowSizeMsg); ok && b.menu.IsOpen() {
		// f is still the frame before the resize. Update the menu again once
		// the frame shows which crumbs fit now.
		cmd = tea.Batch(cmd, redraw.After(0))
	}
	return cmd, used
}

// HandleKey gives k to the open menu, or to the breadcrumbs if they have
// focus, and reports whether one of them used it. f is the frame on screen.
// It's for a program that routes keys itself. With [bloom.Root.Update], the
// Root gives the breadcrumbs their keys.
func (b *Breadcrumbs[T]) HandleKey(k tea.KeyPressMsg, f *bloom.Frame) (tea.Cmd, bool) {
	if f != nil {
		b.frame = func() *bloom.Frame { return f }
	}
	if cmd, used := b.menu.HandleKey(k, f); used {
		return cmd, true
	}
	if !b.Focused() {
		return nil, false
	}
	return key.Run(k, b.handlers()...)
}

// handlers returns the bindings that work while the breadcrumbs have focus.
func (b *Breadcrumbs[T]) handlers() []key.Handler {
	km := b.keys.Get()
	return []key.Handler{
		key.Do(km.Left, func() tea.Cmd { return b.move(-1) }),
		key.Do(km.Right, func() tea.Cmd { return b.move(1) }),
		key.Do(km.First, func() tea.Cmd { return b.end(1) }),
		key.Do(km.Last, func() tea.Cmd { return b.end(-1) }),
		key.Do(km.Go, func() tea.Cmd { return b.press(b.current()) }),
		key.Do(km.Menu, func() tea.Cmd { return b.toggle(b.current()) }).
			When(func() bool { return b.opens(b.current()) }),
		key.Do(km.Up, b.Up).When(func() bool { return b.parent() >= 0 }),
	}
}

// move moves the focus to the next stop in direction dir. If there is none,
// it leaves the key to the nodes around the breadcrumbs.
func (b *Breadcrumbs[T]) move(dir int) tea.Cmd {
	stops := b.stops(b.shows)
	i := slices.Index(stops, b.focusIn(stops)) + dir
	if i < 0 || i >= len(stops) {
		return on.Pass
	}
	b.cursor = stops[i]
	return nil
}

// end moves the focus to the first stop for dir 1, or to the last for -1.
func (b *Breadcrumbs[T]) end(dir int) tea.Cmd {
	stops := b.stops(b.shows)
	switch {
	case len(stops) == 0:
	case dir > 0:
		b.cursor = stops[0]
	default:
		b.cursor = stops[len(stops)-1]
	}
	return nil
}
