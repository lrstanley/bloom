// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package list

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
)

// Source gives a list its items: how many there are, and each of them. Items
// are read only when they're needed, for example those in sight, or every
// item while a filter runs. A source can therefore hold far more than is
// ever built at once.
//
// [Items] is a source of items as they are, [Strings] makes one from plain
// text, and [Of] makes one from any values.
type Source interface {
	// Len returns how many items there are.
	Len() int
	// Item returns item i, for i from 0 to Len()-1.
	Item(i int) Item
}

// Item is a row of a list. It is an item to move to and pick, the [Heading]
// of a group, or a [Separator].
type Item struct {
	// Key identifies the item. It must be unique in the list, and the same
	// each time the source is read, so that the cursor and the selection
	// stay with the item when the items are replaced. If it's empty, Title
	// is the key.
	Key string
	// Title names the item, in plain text without styles. It shows first in
	// the row, and it's what a filter matches and typing ahead finds.
	Title string
	// Detail describes the item. It shows beside the title, or wrapped under
	// it in a list with [Model.DetailLines].
	Detail string
	// Hint goes at the right edge of the row. It can be a key for the item
	// or a version, for example.
	Hint string
	// Badge is a short label after the title, for example "new". It is drawn
	// in Tone.
	Badge string
	Tone  style.Tone

	// Disabled items show, and the cursor can rest on them, but they can't
	// be activated or selected. Reason says why, and shows in place of the
	// detail.
	Disabled bool
	Reason   string
	// Danger marks an item that does something destructive. Its title is
	// tinted.
	Danger bool

	inert bool
}

// Inert reports whether the item is a [Heading] or a [Separator], which the
// cursor passes over. A separator has no title.
func (it Item) Inert() bool { return it.inert }

// Heading returns the heading of a group of items. The group is the items
// after it, up to the next heading or separator. The cursor passes over it.
// A filter keeps it above the items that match in its group.
func Heading(title string) Item { return Item{Title: title, inert: true} }

// Separator returns a line between groups of items. The cursor passes
// over it, and a filter leaves it out.
func Separator() Item { return Item{inert: true} }

// Items is a source of items as they are.
type Items []Item

// Len implements [Source].
func (s Items) Len() int { return len(s) }

// Item implements [Source].
func (s Items) Item(i int) Item { return s[i] }

// Strings returns a source with an item for each of titles. Each title is
// also its item's key.
func Strings(titles ...string) Items {
	out := make(Items, len(titles))
	for i, t := range titles {
		out[i] = Item{Title: t}
	}
	return out
}

// Of returns a source with an item for each of values. It calls item to make
// each one when it's asked for. The values aren't copied, so a change to
// them shows the next time the list reads them.
func Of[T any](values []T, item func(v T) Item) Source {
	return valueSource[T]{values: values, item: item}
}

type valueSource[T any] struct {
	values []T
	item   func(v T) Item
}

func (s valueSource[T]) Len() int        { return len(s.values) }
func (s valueSource[T]) Item(i int) Item { return s.item(s.values[i]) }

// rows adapts a list's source for the collection under it.
type rows struct{ src Source }

func (r rows) Len() int {
	if r.src == nil {
		return 0
	}
	return r.src.Len()
}

func (r rows) Item(i int) collection.Item {
	it := r.src.Item(i)
	return collection.Item{
		Key: it.Key, Text: it.Title,
		Disabled: it.Disabled, Reason: it.Reason, Danger: it.Danger, Inert: it.inert,
	}
}
