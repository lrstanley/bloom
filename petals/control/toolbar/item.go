// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package toolbar

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/nav/menu"
	tea "charm.land/bubbletea/v2"
)

// Item is a tool of a toolbar. [Separator] makes the space between groups of
// them.
type Item struct {
	// ID identifies the item to the program, in a [PressMsg] and for methods
	// such as [Model.On]. An item that needs neither can go without.
	ID string
	// Label names the item. In the [Icons] look it's shown only in the item's
	// tooltip, unless the item has no Icon.
	Label string
	// Icon goes before the label, or stands in for it in the [Icons] look. It
	// can be any short text, such as "B" for bold.
	Icon string
	// Attr is added to how the item is drawn, for an item that shows what it
	// does. For example, [style.Italic] draws the "I" that makes text italic.
	Attr style.Attr
	// Tip is the item's tooltip, in place of its label. The key of Binding
	// follows either one.
	Tip string

	// Binding presses the item from anywhere, even while the item is folded
	// into the » menu. The toolbar binds it, in the way that
	// [bloomfx.dev/petals/control.Button.Key] does. Its tooltip shows the key.
	Binding key.Binding

	// Status is whether the item can be pressed. If it doesn't run (see
	// [feedback.Status.Runs]), the item is dimmed with the status's mark, and
	// its tooltip gives the reason. Why is the program's own reason, such as
	// "read-only". Without it, the status's own reason shows.
	Status feedback.Status
	Why    string
	// Danger marks an item that does something destructive.
	Danger bool

	// Kind is what pressing the item does to On. A [menu.Check] item stays
	// pressed until it's pressed again. Of several [menu.Radio] items next to
	// each other, one is on. A separator, or an item of another kind, ends the
	// group.
	Kind menu.Kind
	On   bool

	// Menu is a menu that the item opens when it's pressed. With Split, the
	// item presses as usual, and a ▾ beside it opens the menu instead, for
	// alternatives to the main action.
	Menu  []menu.Item
	Split bool

	// Run runs when the item is pressed. Without it, the toolbar runs
	// [Model.OnPress] or sends a [PressMsg]. An item that opens a menu runs
	// nothing itself.
	Run func() tea.Cmd

	separator bool
}

// Separator returns a break between two groups of items. In the [Icons] look
// it's a line. In the joined looks, each group is a control of its own.
func Separator() Item { return Item{separator: true} }

// name returns what to call the item in text.
func (it *Item) name() string {
	if it.Label != "" {
		return it.Label
	}
	return it.Icon
}

// opens reports whether pressing the item opens its menu.
func (it *Item) opens() bool { return len(it.Menu) > 0 && !it.Split }

// splits reports whether the item has a ▾ of its own.
func (it *Item) splits() bool { return len(it.Menu) > 0 && it.Split }

// PressMsg is sent when an item without [Item.Run] is pressed, unless
// [Model.OnPress] is set.
//
// An item of an [Item.Menu] without a Run of its own sends a [menu.PickMsg]
// instead.
type PressMsg struct {
	// ID is the toolbar's ID, from [Model.ID].
	ID bloom.ID
	// Item is the item pressed. For a [menu.Check] or [menu.Radio] item, On is
	// its new state.
	Item Item
}
