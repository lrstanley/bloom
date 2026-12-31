// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package tall scrolls the body of a petal that can be taller than the room it
// has, such as the text of a dialog.
package tall

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// least is the fewest rows of a longer body that show before the petal gives up
// its blank lines for more.
const least = 3

// Body is how far a petal's body is scrolled, and how much of it the last
// layout showed. The zero value is at the top.
type Body struct {
	offset int
	rows   int // how many rows the body has
	// view is the context of the space the body shows in. Once the layout is
	// done, it holds the final size.
	view *bloom.Context
	seen bloom.FocusSession // the focus that the body was last scrolled to
}

// height returns how many rows of the body show.
func (b *Body) height() int {
	if b.view == nil {
		return 0
	}
	return b.view.Height()
}

// most returns how far the body can scroll.
func (b *Body) most() int { return max(b.rows-b.height(), 0) }

// scrolls reports whether the body is taller than the space it shows in.
func (b *Body) scrolls() bool { return b.most() > 0 }

// to scrolls to row y, or as near as it can.
func (b *Body) to(y int) tea.Cmd {
	b.offset = max(min(y, b.most()), 0)
	return nil
}

// By scrolls by n rows.
func (b *Body) By(n int) tea.Cmd { return b.to(min(b.offset, b.most()) + n) }

// Follow scrolls to the node with the focus after the focus has moved, if that node
// is in the body. id is that of the body's scroll, and frame is the one on screen. A
// nil focus is on nothing.
func (b *Body) Follow(focus *bloom.Focus, frame *bloom.Frame, id bloom.ID) {
	if focus == nil || focus.Holds(b.seen) {
		return
	}
	if at, ok := frame.Reveal(id, focus.Current()); ok {
		b.offset = at.Y
	}
	// Right after the petal opens, the frame on screen doesn't have the node yet.
	if _, drawn := frame.Rect(focus.Current()); drawn {
		b.seen = focus.Session()
	}
}

// Clear forgets the last layout. Call it before one that may have no body.
func (b *Body) Clear() { b.rows, b.view = 0, nil }

// Handlers returns handlers that scroll by a row and by a page, while the body
// scrolls.
func (b *Body) Handlers(up, down, pageUp, pageDown key.Binding) []key.Handler {
	page := func() int { return max(b.height()-1, 1) }
	return []key.Handler{
		key.Do(up, func() tea.Cmd { return b.By(-1) }).When(b.scrolls),
		key.Do(down, func() tea.Cmd { return b.By(1) }).When(b.scrolls),
		key.Do(pageUp, func() tea.Cmd { return b.By(-page()) }).When(b.scrolls),
		key.Do(pageDown, func() tea.Cmd { return b.By(page()) }).When(b.scrolls),
	}
}

// Layout returns a slot for a column, with child, which is rows tall, in a scroll
// with the given ID. A column of padR cells goes after it, with the scrollbar at
// its end. room is how many rows the rest of the petal leaves for it.
func (b *Body) Layout(id bloom.ID, child bloom.Child, rows, room, padR int, bar, hover bloom.ScrollbarStyle) bloom.SlotNode {
	return bloom.Fill(bloom.LayoutFunc(func(view bloom.Context) bloom.Child {
		b.rows, b.view = rows, &view
		// The offset can be past the end, because the screen has grown or the
		// body has changed since.
		off := min(b.offset, b.most())
		return bloom.Row(
			bloom.Fill(bloom.Scroll(child, off).ID(id)),
			bloom.Fixed(padR-1, nil),
			bloom.Fixed(1, bloom.ScrollbarOf(id).Style(bar).HoverStyle(hover).OnScroll(b.to)),
		)
	})).Min(max(min(rows, least, room), 0))
}
