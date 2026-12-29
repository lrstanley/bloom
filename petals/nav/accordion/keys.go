// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package accordion

import (
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// KeyMap is the keys an [Accordion] handles while one of its headers has focus.
type KeyMap struct {
	// Toggle opens the section, or closes it.
	Toggle key.Binding
	// Expand opens the section. If it's open, and an accordion is in it, Expand goes
	// to the first header of that.
	Expand key.Binding
	// Collapse closes the section. If it's closed, and in a section of another
	// accordion, Collapse goes to the header of that section.
	Collapse key.Binding
	// Up and Down go to the header before or after. They work from inside a body
	// too, if what has the focus there leaves them the keys.
	Up, Down key.Binding
	// First and Last go to the first or last header.
	First, Last key.Binding
}

// DefaultKeyMap returns the default keys: enter and space open and close, right and
// left, and l and h, do one of those, and up and down, and k and j, move, as do home
// and end.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Toggle:   key.New("accordion.toggle", "open/close", "enter", "space").WithHelp("enter"),
		Expand:   key.New("accordion.expand", "open", "right", "l").WithHelp("→/l").WithSecondary(),
		Collapse: key.New("accordion.collapse", "close", "left", "h").WithHelp("←/h").WithSecondary(),
		Up:       key.New("accordion.up", "up", "up", "k").WithHelp("↑/k").WithGroup("move").WithOrder(-1),
		Down:     key.New("accordion.down", "down", "down", "j").WithHelp("↓/j").WithGroup("move").WithOrder(-1),
		First:    key.New("accordion.first", "first", "home").WithSecondary(),
		Last:     key.New("accordion.last", "last", "end").WithSecondary(),
	}
}

// Register the keys, so that a [key.Map] knows the accordion's IDs.
var _ = key.Register(DefaultKeyMap())

// headerKeys returns the bindings of the header of s.
func (a *Accordion) headerKeys(s *Section) []key.Handler {
	km := a.keys.Get()
	return []key.Handler{
		key.Do(km.Toggle, s.Toggle),
		key.Do(km.Expand, func() tea.Cmd {
			if !s.IsOpen() {
				return s.Toggle()
			}
			return a.goTo(s.nested().first())
		}).When(func() bool { return !s.IsOpen() || s.nested().first() != nil }),
		key.Do(km.Collapse, s.Toggle).When(s.IsOpen),
		key.Do(km.Up, func() tea.Cmd { return a.goTo(a.before(s)) }),
		key.Do(km.Down, func() tea.Cmd {
			if in := s.nested().first(); in != nil {
				return a.goTo(in)
			}
			return a.goTo(a.after(s))
		}),
		key.Do(km.First, func() tea.Cmd { return a.goTo(a.first()) }),
		key.Do(km.Last, func() tea.Cmd { return a.goTo(a.last()) }),
	}
}

// bodyKeys returns the bindings of the body of s, for the keys that what has the
// focus in there doesn't use.
func (a *Accordion) bodyKeys(s *Section) []key.Handler {
	km := a.keys.Get()
	// The body can't take focus, so without this it would take keys wherever the
	// focus is.
	in := func() bool { return a.within(s) }
	nested := func() bool { return s.nested() != nil && s.nested().Focused() }
	return []key.Handler{
		key.Do(km.Collapse, func() tea.Cmd { return a.goTo(s) }).When(func() bool { return !s.disabled && nested() }),
		key.Do(km.Up, func() tea.Cmd {
			if s.disabled {
				return a.goTo(a.before(s))
			}
			return a.goTo(s)
		}).When(in),
		key.Do(km.Down, func() tea.Cmd { return a.goTo(a.after(s)) }).When(in),
	}
}

// goTo focuses the header of s, which can be in an accordion inside this one. If s
// is nil, it leaves the key to the nodes around the accordion.
func (a *Accordion) goTo(s *Section) tea.Cmd {
	switch {
	case s == nil:
		return on.Pass
	case a.focus != nil:
		a.focus.Set(s.id)
	default:
		a.at = s
	}
	return nil
}

// first returns the first section shown whose header can take the focus, or nil. It
// looks in the accordions inside this one too, as last, before and after do.
func (a *Accordion) first() *Section {
	if a == nil {
		return nil
	}
	return a.from(0)
}

func (a *Accordion) last() *Section {
	if a == nil {
		return nil
	}
	return a.upTo(len(a.sections))
}

// before returns the section whose header is above that of s, and after the one
// below everything in s.
func (a *Accordion) before(s *Section) *Section { return a.upTo(a.index(s)) }

func (a *Accordion) after(s *Section) *Section { return a.from(a.index(s) + 1) }

// from returns the first section to go to from section i on, and upTo the last one
// before section i.
func (a *Accordion) from(i int) *Section {
	for ; i < len(a.sections); i++ {
		s := a.sections[i]
		if !s.disabled {
			return s
		}
		if in := s.nested().first(); in != nil {
			return in
		}
	}
	return nil
}

func (a *Accordion) upTo(i int) *Section {
	for i--; i >= 0; i-- {
		s := a.sections[i]
		if in := s.nested().last(); in != nil {
			return in
		}
		if !s.disabled {
			return s
		}
	}
	return nil
}
