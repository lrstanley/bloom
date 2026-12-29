// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
)

// Kind is what picking an [Item] does to it.
type Kind uint8

const (
	// Action is an item that only runs.
	Action Kind = iota
	// Check is an item that is on or off, and picking it switches it.
	Check
	// Radio is one of several items next to each other, of which one is on.
	// Picking it turns it on, and the others off. A separator, a heading, or
	// an item of another kind ends the group.
	Radio
)

var kindNames = [...]string{"action", "check", "radio"}

// String returns the kind's name, such as "check".
func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// Item is an item of a menu. [Separator] and [Heading] make the rows between
// items.
type Item struct {
	// ID identifies the item to the program in a [PickMsg]. The menu itself
	// doesn't need it.
	ID string
	// Label is the item's text. Typing its first letters finds the item.
	Label string
	// Icon goes before the label, for example a glyph of an icon font. If any
	// item has one, the labels of the others line up with it.
	Icon string
	// Mnemonic is the letter of the label that picks the item where mnemonics
	// are on, as in a [MenuBar] (see [Model.Mnemonics]). Without it, the item
	// gets the first letter of its label, or another if that's taken.
	Mnemonic string
	// Binding is the item's shortcut, which shows at the right edge. The
	// program binds it as well, so that it works while the menu is closed.
	// While the menu is open, the menu takes the key and picks the item,
	// unless the key types text, which finds items instead.
	Binding key.Binding

	// Status is whether the item can be picked. If it doesn't run (see
	// [feedback.Status.Runs]), the item is dimmed with the status's mark, and
	// the reason shows beside its label. Why is the program's own reason,
	// such as "read-only". Without it, the status's own reason shows.
	Status feedback.Status
	Why    string
	// Danger marks an item that does something destructive.
	Danger bool

	// Kind is what picking the item does to On, which says whether a [Check]
	// or [Radio] item is on.
	Kind Kind
	On   bool

	// Items are the items of a submenu, which the item opens to its side. An
	// item with a submenu isn't picked itself.
	Items []Item

	// Run runs when the item is picked, after the menu has closed, unless
	// [Model.StayOpen] keeps it open. It can open a dialog, for example. Without
	// it, the menu runs [Model.OnPick] or sends a [PickMsg].
	Run func() tea.Cmd

	inert bool // a separator, or a heading if it has a label
}

// Separator returns a line between items.
func Separator() Item { return Item{inert: true} }

// Heading returns a title for the items after it. It can't be picked. As the
// first item, it's the title of the whole menu, and stays in sight as the items
// scroll.
func Heading(text string) Item { return Item{Label: text, inert: true} }

// usable reports whether the item can be picked, or its submenu opened.
func (it *Item) usable() bool { return !it.inert && it.Status.Runs() }

// opens reports whether the item opens a submenu.
func (it *Item) opens() bool { return it.usable() && len(it.Items) > 0 }

// titled returns the title of a menu of items, if it has one, and the items
// after it.
func titled(items []Item) (string, []Item) {
	if len(items) > 0 && items[0].inert && items[0].Label != "" {
		return items[0].Label, items[1:]
	}
	return "", items
}

// PickMsg is sent when an item without [Item.Run] is picked, unless
// [Model.OnPick] is set.
type PickMsg struct {
	// ID is the menu's ID, from [Model.ID].
	ID bloom.ID
	// Item is the item picked. For a [Check] or [Radio] item, On is its new
	// state.
	Item Item
}

// Clone returns a copy of items and their submenus. A menu has its own copy of
// its items, so switching one doesn't change those the program gave it.
func Clone(items []Item) []Item {
	items = slices.Clone(items)
	for i := range items {
		items[i].Items = Clone(items[i].Items)
	}
	return items
}

// Switch switches item i of items as picking it does: a [Check] item turns on
// or off, and a [Radio] item turns on, and the others of its group off. Use it
// for a petal that shows a menu's items in another way.
func Switch(items []Item, i int) {
	switch items[i].Kind {
	case Action:
	case Check:
		items[i].On = !items[i].On
	case Radio:
		first, last := i, i
		for first > 0 && items[first-1].Kind == Radio {
			first--
		}
		for last < len(items)-1 && items[last+1].Kind == Radio {
			last++
		}
		for j := first; j <= last; j++ {
			items[j].On = j == i
		}
	}
}
