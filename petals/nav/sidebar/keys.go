// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"slices"
	"strconv"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/jump"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the keys of a [Sidebar]. Rail, Close, Prev, Next and Jump work wherever the
// focus is, unless something else takes the key first, such as a text input typing a
// digit. The other keys work only while the sidebar has focus.
type KeyMap struct {
	// Rail folds the sidebar to the rail, or unfolds it. Where there's no room for the
	// sidebar, it shows over the page instead, and Close hides it again.
	Rail, Close key.Binding
	// Prev and Next go to the page before or after the current one, and around at
	// either end.
	Prev, Next key.Binding
	// Jump goes to one of the first nine pages that aren't in a branch and have no
	// [Item.Key], with a binding for each. Each page shows its key. Help lists them as a
	// single entry, in place of the first.
	Jump [9]key.Binding

	// Up and Down move to the item before or after. At either end, they leave the key
	// to the nodes around the sidebar. First and Last move to the first or last item.
	Up, Down, First, Last key.Binding
	// Go goes to the page, or opens or closes a branch.
	Go key.Binding
	// Expand opens the branch, or moves into it if it's open. Collapse closes it, or
	// moves to the branch that the item is in.
	Expand, Collapse key.Binding
	// Narrower and Wider resize the sidebar. The narrowest folds to the rail.
	Narrower, Wider key.Binding
	// Filter opens the filter for typing, and ClearFilter clears it and closes it (see
	// [Sidebar.Filterable]).
	Filter, ClearFilter key.Binding
	// Menu opens the menu of the item (see [Sidebar.OnContext]).
	Menu key.Binding
}

// DefaultKeyMap returns the default keys of a [Sidebar]. Wherever the focus is, ctrl+b
// folds it to the rail, alt+up and alt+down go to the page before or after, and 1 to 9 go
// to one of the first nine. While the sidebar has focus, the arrows and h, j, k and l
// move and open branches, enter and space go, and shift+left and shift+right resize. The
// slash opens the filter, and esc clears it.
func DefaultKeyMap() KeyMap {
	km := KeyMap{
		Rail:  key.New("sidebar.rail", "sidebar", "ctrl+b"),
		Close: key.New("sidebar.close", "close", "esc"),
		Prev:  key.New("sidebar.prev", "previous page", "alt+up").WithSecondary(),
		Next:  key.New("sidebar.next", "next page", "alt+down").WithSecondary(),

		Up:       key.New("sidebar.up", "up", "up", "k").WithHelp("↑/k").WithGroup("move").WithOrder(-1),
		Down:     key.New("sidebar.down", "down", "down", "j").WithHelp("↓/j").WithGroup("move").WithOrder(-1),
		First:    key.New("sidebar.first", "first", "home").WithSecondary(),
		Last:     key.New("sidebar.last", "last", "end").WithSecondary(),
		Go:       key.New("sidebar.go", "go", "enter", "space").WithHelp("enter"),
		Expand:   key.New("sidebar.expand", "open", "right", "l").WithHelp("→/l").WithSecondary(),
		Collapse: key.New("sidebar.collapse", "close", "left", "h").WithHelp("←/h").WithSecondary(),
		Narrower: key.New("sidebar.narrower", "narrower", "shift+left", "H").WithSecondary(),
		Wider:    key.New("sidebar.wider", "wider", "shift+right", "L").WithSecondary(),

		Filter:      key.New("sidebar.filter", "filter", "/"),
		ClearFilter: key.New("sidebar.clear-filter", "clear filter", "esc"),
		Menu:        key.New("sidebar.menu", "menu", "menu", "shift+f10").WithHelp("shift+f10").WithSecondary(),
	}
	for i := range km.Jump {
		n := strconv.Itoa(i + 1)
		km.Jump[i] = key.New("sidebar.jump-"+n, "go to page "+n, n).WithSecondary()
	}
	return km
}

// Registered so that a [key.Map] knows the sidebar's IDs.
var _ = key.Register(DefaultKeyMap())

// stride is how many cells a key makes the sidebar wider or narrower.
const stride = 2

// jumps returns the pages that the keys of [KeyMap.Jump] go to.
func (s *Sidebar[T]) jumps() []*Item[T] {
	var pages []*Item[T]
	s.each(func(it *Item[T], in []*Item[T]) bool {
		if len(in) == 0 && it.page() && len(it.Key.Keys) == 0 {
			pages = append(pages, it)
		}
		return len(pages) < len(KeyMap{}.Jump)
	})
	return pages
}

// resolve returns b, the key of an item or an action, as the user has it.
func (s *Sidebar[T]) resolve(b key.Binding) key.Binding {
	if s.lookup == nil || b.ID == "" {
		return b
	}
	return s.lookup.Resolve(b)
}

// hints returns the key that goes to each page that has one.
func (s *Sidebar[T]) hints() map[T]string {
	hints, numbers := map[T]string{}, s.keys.Get().Jump
	add := func(it *Item[T], b key.Binding) {
		if b.Enabled() && !b.Hidden && !it.Disabled {
			hints[it.Value] = b.HelpKey()
		}
	}
	for i, it := range s.jumps() {
		add(it, numbers[i])
	}
	s.each(func(it *Item[T], _ []*Item[T]) bool {
		if it.page() || it.runs() {
			add(it, s.resolve(it.Key))
		}
		return true
	})
	return hints
}

// anywhereKeys returns the bindings that work wherever the focus is.
func (s *Sidebar[T]) anywhereKeys() []key.Handler {
	km, pages := s.keys.Get(), s.jumps()
	hs := []key.Handler{
		key.Do(km.Close, s.closePeek).When(func() bool { return s.peek.on }),
		key.Do(km.Rail, s.ToggleRail),
		key.Do(km.Prev, s.Prev),
		key.Do(km.Next, s.Next),
	}
	hs = append(hs, jump.Handlers(km.Jump[:], len(pages), "go to page", func(i int) tea.Cmd {
		return s.Go(pages[i].Value)
	})...)
	s.each(func(it *Item[T], _ []*Item[T]) bool {
		if b := s.resolve(it.Key); (it.page() || it.runs()) && b.Enabled() {
			if b.Label == "" {
				b.Label = it.name()
			}
			hs = append(hs, key.Do(b, func() tea.Cmd { return s.Go(it.Value) }).When(func() bool { return !it.Disabled }))
		}
		return true
	})
	return hs
}

// focusedKeys returns the bindings that work while the sidebar has focus, with the keys on
// row r, if ok.
func (s *Sidebar[T]) focusedKeys(r *row[T], ok bool) []key.Handler {
	km := s.keys.Get()
	resize := func(by int) func() tea.Cmd { return func() tea.Cmd { return s.step(by)() } }
	can := func(by int) func() bool { return func() bool { return !s.peek.on && s.step(by) != nil } }
	hs := append(s.filterKeys(),
		key.Do(km.Up, func() tea.Cmd { return s.move(-1) }),
		key.Do(km.Down, func() tea.Cmd { return s.move(1) }),
		key.Do(km.First, func() tea.Cmd { return s.end(false) }),
		key.Do(km.Last, func() tea.Cmd { return s.end(true) }),
		key.Do(km.Go, func() tea.Cmd {
			if cur, found := s.current(); found {
				return s.press(&cur)
			}
			return nil
		}),
		key.Do(km.Expand, s.expand),
		key.Do(km.Collapse, s.collapse),
		key.Do(km.Narrower, resize(-stride)).When(can(-stride)),
		key.Do(km.Wider, resize(stride)).When(can(stride)),
		key.Do(km.Menu, s.contextKey).When(func() bool { return s.onContext != nil }),
	)
	if ok {
		hs = append(hs, s.actionKeys(r)...)
	}
	for i := range hs {
		// They aren't for what the program shows among the items while that has the focus.
		when := hs[i].Active
		hs[i] = hs[i].When(func() bool { return s.Focused() && when() })
	}
	return hs
}

// moveTo moves the keys to the row at a.
func (s *Sidebar[T]) moveTo(a at[T]) { s.cursor, s.moved, s.scrolled = a, true, false }

// move moves the keys to the row by places after this one. If there is none, it leaves the
// key to the nodes around the sidebar.
func (s *Sidebar[T]) move(by int) tea.Cmd {
	stops := s.stops()
	r, ok := s.current()
	if !ok {
		return on.Pass
	}
	i := slices.IndexFunc(stops, func(o row[T]) bool { return o.at() == r.at() }) + by
	if i < 0 || i >= len(stops) {
		return on.Pass
	}
	s.moveTo(stops[i].at())
	return nil
}

func (s *Sidebar[T]) end(last bool) tea.Cmd {
	stops := s.stops()
	switch {
	case len(stops) == 0:
	case last:
		s.moveTo(stops[len(stops)-1].at())
	default:
		s.moveTo(stops[0].at())
	}
	return nil
}

// press does what a click on the row does: it goes to the page, opens or closes a branch or
// a section, or in the rail, opens the menu of one.
func (s *Sidebar[T]) press(r *row[T]) tea.Cmd {
	s.moveTo(r.at())
	it := r.item
	switch {
	case r.kind == headerRow:
		return s.OpenSection(r.sec.Title, !s.IsSectionOpen(r.sec.Title))
	case r.kind == moreRow, r.kind == lessRow:
		return s.pressMore(r)
	case it == nil || it.Disabled:
		return nil
	case it.branch() && s.folded():
		return s.flyout(r)
	case it.page() && it.branch() && (!s.chosen || s.value != it.Value):
		return tea.Batch(s.Expand(it.Value), s.Go(it.Value))
	case it.branch():
		return s.toggle(it)
	}
	return s.Go(it.Value)
}

// toggle opens or closes the branch it. One that the filter shows open is opened for good.
func (s *Sidebar[T]) toggle(it *Item[T]) tea.Cmd {
	if it.Disabled {
		return nil
	}
	s.moveTo(onItem(it.Value))
	if s.Filtered() {
		s.unfilter()
		found, in := s.find(it.Value)
		return tea.Batch(s.reveal(found, in, s.styles.Get().Fold), s.Expand(it.Value))
	}
	return s.Toggle(it.Value)
}

// expand opens the branch or the section that the keys are on, or moves them to the first
// item in it.
func (s *Sidebar[T]) expand() tea.Cmd {
	r, ok := s.current()
	if !ok {
		return on.Pass
	}
	it, items := r.item, r.sec.Items
	switch {
	case r.kind == headerRow && !s.IsSectionOpen(r.sec.Title):
		return s.OpenSection(r.sec.Title, true)
	case r.kind == moreRow:
		return s.pressMore(&r)
	case r.kind == headerRow:
	case it == nil || !it.branch():
		return on.Pass
	case s.folded():
		return s.flyout(&r)
	case !s.IsOpen(it.Value) && !s.Filtered():
		return s.Expand(it.Value)
	default:
		items = it.Items
	}
	if i := slices.IndexFunc(items, func(in Item[T]) bool {
		return in.stop() && (!s.Filtered() || s.filter.shows(in.Value))
	}); i >= 0 {
		s.moveTo(onItem(items[i].Value))
		return nil
	}
	return on.Pass
}

// collapse closes the branch or the section that the keys are on, or moves them to the one
// around it.
func (s *Sidebar[T]) collapse() tea.Cmd {
	r, ok := s.current()
	if !ok || s.folded() {
		return on.Pass
	}
	switch it := r.item; {
	case r.folds && s.IsSectionOpen(r.sec.Title):
		s.moveTo(r.at())
		return s.OpenSection(r.sec.Title, false)
	case r.kind == lessRow:
		return s.pressMore(&r)
	case it == nil:
	case it.branch() && s.IsOpen(it.Value):
		s.moveTo(r.at())
		return s.Collapse(it.Value)
	default:
		if _, in := s.find(it.Value); len(in) > 0 {
			if over := in[len(in)-1]; !over.Disabled {
				s.moveTo(onItem(over.Value))
				return nil
			}
		}
	}
	if r.kind != headerRow && r.sec.Foldable && !s.Filtered() {
		s.moveTo(at[T]{sec: r.sec.key})
		return nil
	}
	return on.Pass
}
