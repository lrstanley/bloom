// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"fmt"
	"slices"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// Item is an item of a [Sidebar], with a value of type T. It's a page that the user can
// go to, or with [Item.Items], a branch that opens to show more items.
type Item[T comparable] struct {
	// Value is what the item stands for, such as the page it shows. Each item needs a
	// value of its own, and so does a branch.
	Value T
	// Label names the item. If it's empty, the item shows its value as fmt.Sprint prints
	// it.
	Label string
	// Icon goes before the label, and is all that the rail shows. Without one, the rail
	// shows the first letter of the label.
	Icon string
	// Badge is short text at the end of the row, such as a count of what's unread, drawn
	// in Tone. The rail has room for a single digit, and shows a dot for anything else.
	// So does a sidebar that's too narrow for the badge.
	Badge string
	Tone  style.Tone
	// Key goes to the page wherever the focus is. Without one, the first nine pages that
	// aren't in a branch get the keys of [KeyMap.Jump].
	Key key.Binding

	// Run makes the item an action rather than a page, such as "New project…" or "Log out".
	// Going to it runs this, and the current page stays.
	Run func() tea.Cmd
	// Actions are buttons at the end of its row.
	Actions []Action
	// Draw draws the item in place of its icon, label, badge and key, as tall as it likes.
	// The sidebar still draws the fill and the bar, and takes the clicks and the keys. In
	// the rail there's room for an icon. If Draw returns nil, the item is drawn as usual.
	// Set Label as well, for the filter, menus and tooltips.
	Draw Draw
	// Terms is more text that the filter finds the item by.
	Terms string

	// Items makes the item a branch, with these under it.
	Items []Item[T]
	// Page makes a branch a page too. Without it, going to the branch only opens it.
	Page bool
	// Open is whether the branch is open when the sidebar first gets it. After that, the
	// user and [Sidebar.Expand] open it.
	Open bool

	// Tip is the item's tooltip.
	Tip string
	// Disabled shows the item, but it can't be gone to, and the keys skip it. Why is its
	// tooltip, such as "needs admin".
	Disabled bool
	Why      string

	// still is set for an item that's only looked at: what block draws, or the label.
	still bool
	block Draw
}

// Section is a group of items under a header.
type Section[T comparable] struct {
	// Title is the header. Without one, only a gap sets the section apart. Sections with
	// one need different ones.
	Title string
	Items []Item[T]
	// Above shows content of the program's over the header, and Below under the items.
	// For content among the items, use a [Block].
	Above, Below Draw
	// Actions are buttons at the end of the header.
	Actions []Action

	// Foldable lets the user close the section, with a click on its header. Closed is
	// whether it's closed when the sidebar first gets it. After that, the user and
	// [Sidebar.OpenSection] close it.
	Foldable, Closed bool
	// Peek is how many items show at first. A row under them says how many more there are,
	// and shows them. The current page always shows. The rail opens a menu of the others.
	// The default of 0 shows them all.
	Peek int

	// Bottom keeps the section at the bottom of the sidebar, under the ones that
	// scroll. Where the sidebar is too short for that, it scrolls with them.
	Bottom bool

	key string // what tells it apart from the others
}

// name returns the item's label, or its value if it has no label.
func (it *Item[T]) name() string {
	if it.Label != "" {
		return it.Label
	}
	return fmt.Sprint(it.Value)
}

// stop reports whether the keys can be on the item.
func (it *Item[T]) stop() bool { return !it.still && !it.Disabled }

// branch reports whether there are items under the item.
func (it *Item[T]) branch() bool { return len(it.Items) > 0 }

// page reports whether the item is a page that can be gone to.
func (it *Item[T]) page() bool { return !it.still && (it.Page || !it.branch()) && !it.runs() }

// runs reports whether the item is an action.
func (it *Item[T]) runs() bool { return it.Run != nil && !it.branch() }

// holds reports whether the item with value v is under this one.
func (it *Item[T]) holds(v T) bool {
	return slices.ContainsFunc(it.Items, func(in Item[T]) bool { return in.has(v) })
}

// has reports whether the item is the one with value v, or holds it.
func (it *Item[T]) has(v T) bool { return !it.still && (it.Value == v || it.holds(v)) }

// cloneItems returns a copy of items, and of those under them.
func cloneItems[T comparable](items []Item[T]) []Item[T] {
	items = slices.Clone(items)
	for i := range items {
		items[i].Items = cloneItems(items[i].Items)
	}
	return items
}

// walk calls fn with each of items and those under them, from the top, and with the
// branches they're in. It leaves out those that are only looked at. It stops once fn
// returns false, and reports whether it didn't.
func walk[T comparable](items []Item[T], in []*Item[T], fn func(it *Item[T], in []*Item[T]) bool) bool {
	for i := range items {
		it := &items[i]
		if it.still {
			continue
		}
		if !fn(it, in) || it.branch() && !walk(it.Items, append(slices.Clip(in), it), fn) {
			return false
		}
	}
	return true
}
