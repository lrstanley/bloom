// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strconv"

	"bloomfx.dev/bloom/key"
)

// TabsKeyMap is the keys of [Tabs]. Prev, Next, Jump and Close are bound on
// the node around the tabs, so they work wherever the focus is, unless
// something else takes the key first, such as a text input typing a digit.
// The other keys work only while the tabs have focus. For the tabs to take
// the model's focus, use [Tabs.FocusFrom].
type TabsKeyMap struct {
	// Prev and Next switch to the tab before or after the active one. They
	// skip disabled tabs, and wrap around at either end.
	Prev, Next key.Binding
	// Jump switches to one of the first nine tabs, with a binding for each,
	// such as 1 for the first. Help lists them as a single entry, in place
	// of the first binding.
	Jump [9]key.Binding
	// Close asks to close the active tab, while it's closable (see
	// [Tab.Closable]).
	Close key.Binding

	// Left and Right switch to the tab before or after while the tabs have
	// focus and are laid out across. Up and Down do the same for tabs laid
	// out down, as [Vertical] tabs are. At the first or last tab, they leave
	// the key to the nodes around the tabs.
	Left, Right, Up, Down key.Binding
	// First and Last switch to the first or last tab that isn't disabled,
	// while the tabs have focus.
	First, Last key.Binding
}

// DefaultTabsKeyMap returns the default keys of [Tabs]. Wherever the focus
// is, [ and ] switch to the tab before or after, 1 to 9 switch to one of the
// first nine, and ctrl+w closes the active one. While the tabs have focus,
// the arrows, h, j, k, l, home and end switch tabs too.
func DefaultTabsKeyMap() TabsKeyMap {
	km := TabsKeyMap{
		Prev:  key.New("tabs.prev", "previous tab", "[").WithGroup("switch tab"),
		Next:  key.New("tabs.next", "next tab", "]").WithGroup("switch tab"),
		Close: key.New("tabs.close", "close tab", "ctrl+w").WithSecondary(),

		Left:  key.New("tabs.left", "previous tab", "left", "h").WithHelp("←/h").WithGroup("switch tab").WithOrder(-1),
		Right: key.New("tabs.right", "next tab", "right", "l").WithHelp("→/l").WithGroup("switch tab").WithOrder(-1),
		Up:    key.New("tabs.up", "previous tab", "up", "k").WithHelp("↑/k").WithGroup("switch tab").WithOrder(-1),
		Down:  key.New("tabs.down", "next tab", "down", "j").WithHelp("↓/j").WithGroup("switch tab").WithOrder(-1),
		First: key.New("tabs.first", "first tab", "home").WithSecondary(),
		Last:  key.New("tabs.last", "last tab", "end").WithSecondary(),
	}
	for i := range km.Jump {
		n := strconv.Itoa(i + 1)
		km.Jump[i] = key.New("tabs.jump-"+n, "go to tab "+n, n).WithSecondary()
	}
	return km
}

// FocusedOnly returns km with Prev, Next, Jump and Close turned off, which
// are the keys that work wherever the focus is. Use it for tabs that should
// leave those keys to others, such as the tabs within a page. The tabs are
// then switched with the mouse, and with the arrows while they have focus.
//
// To turn a key back on, clear its Disabled field. For example, this binds
// Next to another key, to cycle through the tabs:
//
//	km := nav.DefaultTabsKeyMap().FocusedOnly()
//	km.Next = km.Next.WithKeys("tab").WithDisabled(false)
func (km TabsKeyMap) FocusedOnly() TabsKeyMap {
	km.Prev.Disabled, km.Next.Disabled, km.Close.Disabled = true, true, true
	for i := range km.Jump {
		km.Jump[i].Disabled = true
	}
	return km
}

// Registered so that a [key.Map] knows the tabs' IDs.
var _ = key.Register(DefaultTabsKeyMap())

// BreadcrumbsKeyMap is the keys of [Breadcrumbs], which work while they have
// focus. For the breadcrumbs to take the model's focus, use
// [Breadcrumbs.FocusFrom].
type BreadcrumbsKeyMap struct {
	// Left and Right move to the crumb before or after. They stop at the "…",
	// and skip crumbs that do nothing. At either end, they leave the key to the
	// nodes around the breadcrumbs.
	Left, Right key.Binding
	// First and Last move to the first or last crumb.
	First, Last key.Binding
	// Go goes to the crumb. On the "…" and on the current place, it opens
	// the menu.
	Go key.Binding
	// Menu opens the menu of the crumb's siblings, or of the "…". On a crumb
	// without siblings, it leaves the key to the nodes around the breadcrumbs.
	Menu key.Binding
	// Up goes up a level from the current place. See [Breadcrumbs.Up] for a
	// key that does so wherever the focus is.
	Up key.Binding
}

// DefaultBreadcrumbsKeyMap returns the default keys of [Breadcrumbs]: left and
// right, or h and l, to move, home and end for the first and last crumb, enter
// and space to go to one, down to open its siblings, and backspace to go up
// a level.
func DefaultBreadcrumbsKeyMap() BreadcrumbsKeyMap {
	return BreadcrumbsKeyMap{
		Left:  key.New("breadcrumbs.left", "previous crumb", "left", "h").WithHelp("←/h").WithGroup("move").WithOrder(-1),
		Right: key.New("breadcrumbs.right", "next crumb", "right", "l").WithHelp("→/l").WithGroup("move").WithOrder(-1),
		First: key.New("breadcrumbs.first", "first crumb", "home").WithSecondary(),
		Last:  key.New("breadcrumbs.last", "last crumb", "end").WithSecondary(),
		Go:    key.New("breadcrumbs.go", "go", "enter", "space"),
		Menu:  key.New("breadcrumbs.menu", "open menu", "down").WithHelp("↓"),
		Up:    key.New("breadcrumbs.up", "up a level", "backspace"),
	}
}

// Registered so that a [key.Map] knows the breadcrumbs' IDs.
var _ = key.Register(DefaultBreadcrumbsKeyMap())

// StepperKeyMap is the keys of a [Stepper], which work while it has focus. For
// the stepper to take the model's focus, use [Stepper.FocusFrom].
type StepperKeyMap struct {
	// Left and Right go to the step before or after the current one, if the
	// user can go there. Up and Down do the same for steps laid out down, as
	// with [StepperVertical]. Otherwise they leave the key to the nodes around
	// the stepper.
	Left, Right, Up, Down key.Binding
	// First goes to the first step, and Last as far forward as the user can go.
	First, Last key.Binding
}

// DefaultStepperKeyMap returns the default keys of a [Stepper]: the arrows, or h,
// j, k and l, for the step before or after, and home and end for the first and
// last one.
func DefaultStepperKeyMap() StepperKeyMap {
	return StepperKeyMap{
		Left:  key.New("stepper.left", "previous step", "left", "h").WithHelp("←/h").WithGroup("switch step").WithOrder(-1),
		Right: key.New("stepper.right", "next step", "right", "l").WithHelp("→/l").WithGroup("switch step").WithOrder(-1),
		Up:    key.New("stepper.up", "previous step", "up", "k").WithHelp("↑/k").WithGroup("switch step").WithOrder(-1),
		Down:  key.New("stepper.down", "next step", "down", "j").WithHelp("↓/j").WithGroup("switch step").WithOrder(-1),
		First: key.New("stepper.first", "first step", "home").WithSecondary(),
		Last:  key.New("stepper.last", "last step", "end").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the stepper's IDs.
var _ = key.Register(DefaultStepperKeyMap())

// PaginatorKeyMap is the keys of a [Paginator]. Prev, Next and Jump are bound on the
// node around the paginator, so they work wherever the focus is, unless something
// else takes the key first, such as a text input typing a letter. The other keys
// work only while the paginator has focus. For it to take the model's focus, use
// [Paginator.FocusFrom].
type PaginatorKeyMap struct {
	// Prev and Next go to the page before or after the current one. Where there is
	// none, they leave the key to the nodes around the paginator.
	Prev, Next key.Binding
	// Jump opens the field for the number of the page to go to, and Cancel closes
	// it. Submit of [input.TextKeyMap] goes to the page.
	Jump, Cancel key.Binding

	// Left and Right go to the page before or after the current one, and First and
	// Last to the first or last one, while the paginator has focus.
	Left, Right, First, Last key.Binding
}

// DefaultPaginatorKeyMap returns the default keys of a [Paginator]. Wherever the
// focus is, p and n go to the page before or after, and g asks for the number of
// one. While the paginator has focus, the arrows, h and l, home and end turn the
// pages too. Esc closes the field for the number.
func DefaultPaginatorKeyMap() PaginatorKeyMap {
	return PaginatorKeyMap{
		Prev:   key.New("paginator.prev", "previous page", "p").WithGroup("turn page"),
		Next:   key.New("paginator.next", "next page", "n").WithGroup("turn page"),
		Jump:   key.New("paginator.jump", "go to page", "g"),
		Cancel: key.New("paginator.cancel", "cancel", "esc"),

		Left:  key.New("paginator.left", "previous page", "left", "h").WithHelp("←/h").WithGroup("turn page").WithOrder(-1),
		Right: key.New("paginator.right", "next page", "right", "l").WithHelp("→/l").WithGroup("turn page").WithOrder(-1),
		First: key.New("paginator.first", "first page", "home").WithSecondary(),
		Last:  key.New("paginator.last", "last page", "end").WithSecondary(),
	}
}

// FocusedOnly returns km with Prev, Next and Jump turned off, which are the keys
// that work wherever the focus is. Use it for a paginator that should leave those
// keys to others, for example one of two on the same page.
func (km PaginatorKeyMap) FocusedOnly() PaginatorKeyMap {
	km.Prev.Disabled, km.Next.Disabled, km.Jump.Disabled = true, true, true
	return km
}

// Registered so that a [key.Map] knows the paginator's IDs.
var _ = key.Register(DefaultPaginatorKeyMap())
