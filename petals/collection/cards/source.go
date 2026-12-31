// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package cards

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
)

// Source gives the cards their items: how many there are, and each of them.
// Items are read only when they're needed, for example those in sight, or
// every item while a filter runs.
//
// [Items] is a source of items as they are, and [Of] makes one from any
// values.
type Source interface {
	// Len returns how many items there are.
	Len() int
	// Item returns item i, for i from 0 to Len()-1.
	Item(i int) Item
}

// Item is what a card shows. It can also be the [Heading] of a group, or a
// [Separator], which have a line of their own.
type Item struct {
	// Key identifies the item. It must be unique, and the same each time the
	// source is read, so that the cursor and the selection stay with the item
	// when the items are replaced. If it's empty, Title is the key.
	Key string
	// Title names the item, in plain text without styles. It's what a filter
	// matches. If it doesn't fit, it's cut with "…".
	Title string
	// Meta describes the item, for example where it runs and how big it is.
	// It goes under the title, wrapped at words to as many lines as
	// [Model.MetaLines] allows. The [Compact] look leaves it out.
	Meta string
	// Badges are short labels, such as the item's status. They go under the
	// meta, or at the end of the title's line in the [Compact] look. Those
	// that don't fit are left out.
	Badges []Badge

	// Disabled items show, and the cursor can rest on them, but they can't be
	// activated or selected, and their actions don't run. Reason says why, and
	// shows in place of the meta.
	Disabled bool
	Reason   string
	// Danger marks an item that needs care. Its title is tinted.
	Danger bool

	inert bool
}

// Badge is a short label on a card, such as "● running".
type Badge struct {
	// Text is the label, and Tone is what it's drawn in. The zero Tone is
	// [style.Neutral].
	Text string
	Tone style.Tone
}

// Inert reports whether the item is a [Heading] or a [Separator], which the
// cursor passes over. A separator has no title.
func (it Item) Inert() bool { return it.inert }

// Heading returns the heading of a group of items. The group is the items
// after it, up to the next heading or separator. Its cards start on a new line.
// A filter keeps the heading above the items that match in its group.
func Heading(title string) Item { return Item{Title: title, inert: true} }

// Separator returns a line between groups of items. A filter leaves it out.
func Separator() Item { return Item{inert: true} }

// Items is a source of items as they are.
type Items []Item

// Len implements [Source].
func (s Items) Len() int { return len(s) }

// Item implements [Source].
func (s Items) Item(i int) Item { return s[i] }

// Of returns a source with an item for each of values. It calls item to make
// each one when it's asked for. The values aren't copied, so a change to them
// shows the next time the cards are drawn.
func Of[T any](values []T, item func(v T) Item) Source {
	return valueSource[T]{values: values, item: item}
}

type valueSource[T any] struct {
	values []T
	item   func(v T) Item
}

func (s valueSource[T]) Len() int        { return len(s.values) }
func (s valueSource[T]) Item(i int) Item { return s.item(s.values[i]) }

// rows adapts a source for the collection under the cards.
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
