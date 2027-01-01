// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package handle resizes something by its edge, such as the divider between two panes.
// The edge can be dragged, and moved with keys while it has focus.
package handle

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// BigStep is how many cells the keys for a big step move an edge.
const BigStep = 5

// All is more cells than any edge can move. [Edge.Step] gets it, or its negative, for
// the keys that go to the largest and the smallest size.
const All = 1 << 20

// Handle is the state of an edge that the pointer can be on. The zero value is ready
// to use.
type Handle struct {
	hovered, held bool
	from          int // the size as the drag began
	size          int // the size the pointer is at
	moved         bool
}

// Hovered reports whether the pointer is on the edge.
func (h *Handle) Hovered() bool { return h.hovered }

// Held reports whether the edge is being dragged.
func (h *Handle) Held() bool { return h.held }

// Edge is what an edge resizes.
type Edge struct {
	// Down is set for an edge that moves up and down, so the size is a height.
	Down bool
	// Before is set for an edge that's left of what it resizes, or above it, such as
	// that of a panel on the right of the screen. Moving it left makes the panel wider.
	Before bool

	// Size returns the size now, as it's drawn.
	Size func() int
	// Drag resizes to size, which puts the edge under the pointer. The size isn't
	// limited, and can be negative. done is set once the button comes up, unless the
	// pointer never moved along the edge's axis.
	Drag func(size int, done bool) tea.Cmd
	// Cancel puts back what Drag changed. It runs when a drag that moved is canceled, in
	// place of the Drag with done set.
	Cancel func() tea.Cmd
	// Reset goes back to the size it started with.
	Reset func() tea.Cmd

	// Step returns what makes the size by cells larger, or smaller if by is negative.
	// It returns nil if the size can't change that way. Only [Edge.Keys] uses it.
	Step func(by int) func() tea.Cmd
}

// Mouse returns the handlers for the node that the edge is drawn in. A drag resizes, and
// a double click resets.
func (h *Handle) Mouse(e Edge) []on.Handler {
	return []on.Handler{
		on.Hover(func(over bool) tea.Cmd { h.hovered = over; return nil }),
		on.Drag(func(ev on.Event) tea.Cmd { return h.drag(e, ev) }),
		on.DoubleClick(e.Reset),
	}
}

func (h *Handle) drag(e Edge, ev on.Event) tea.Cmd {
	if ev.Canceled {
		moved := h.held && h.moved
		h.held = false
		if !moved {
			return nil
		}
		return e.Cancel()
	}
	if !h.held {
		size := e.Size()
		h.held, h.moved, h.from, h.size = true, false, size, size
	}
	by := ev.Screen.Sub(ev.Start)
	size := h.from + e.sign()*by.X
	if e.Down {
		size = h.from + e.sign()*by.Y
	}
	if size == h.size && !ev.Done {
		return nil
	}
	h.moved = h.moved || size != h.size
	h.size = size
	h.held = !ev.Done
	if !h.moved {
		return nil // a click
	}
	return e.Drag(h.size, ev.Done)
}

// sign returns how much larger the size gets as the edge moves a cell right or down.
func (e Edge) sign() int {
	if e.Before {
		return -1
	}
	return 1
}

// Keys are the bindings that move an edge.
type Keys struct {
	// Left and Right move an edge a cell, and Up and Down one that's [Edge.Down].
	Left, Right, Up, Down key.Binding
	// Back moves the edge [BigStep] cells left or up, and Forward right or down.
	Back, Forward key.Binding
	// Min and Max go to the smallest and largest size.
	Min, Max key.Binding
	// Reset goes back to the size it started with.
	Reset key.Binding
}

// Keys returns the handlers of k. A key that can't move the edge is left to the nodes
// around it, and out of help.
func (e Edge) Keys(k Keys) []key.Handler {
	step := func(b key.Binding, by int) key.Handler {
		return key.Do(b, func() tea.Cmd { return e.Step(by)() }).When(func() bool { return e.Step(by) != nil })
	}
	back, forward := k.Left, k.Right
	if e.Down {
		back, forward = k.Up, k.Down
	}
	s := e.sign()
	return []key.Handler{
		step(back, -s), step(forward, s),
		step(k.Back, -s*BigStep), step(k.Forward, s*BigStep),
		step(k.Min, -All), step(k.Max, All),
		key.Do(k.Reset, e.Reset),
	}
}

// Line is an edge as it's drawn: a line one cell thick, with a grip in its middle.
type Line struct {
	// Down is set for an edge that moves up and down, so the line goes across.
	Down bool
	// Line is a cell of the line, and Grip one of the grip.
	Line, Grip string
	// GripLen is how many cells long the grip is, or 0 for none. Without a cell of
	// line on either side of it, there's no grip.
	GripLen int
	// Start and End go on the line, at either end of it, such as a title. The grip is in
	// the middle of what they leave. They can be nil.
	Start, End bloom.Child
	// Corners are the first and the last cell of the line, where it's a side of a box. An
	// empty one is a cell of the line.
	Corners [2]string

	LineStyle, GripStyle lipgloss.Style
}

// Layout implements [bloom.Child].
func (l Line) Layout(ctx bloom.Context) bloom.Child {
	rule, length := bloom.Rule(lipgloss.Border{Top: l.Line, Left: l.Line}).Style(l.LineStyle), ctx.Width
	if !l.Down {
		rule, length = rule.Vertical(), ctx.Height
	}
	// End is placed first, so that a long Start leaves it its room.
	rule = rule.Ends(l.Corners[0], l.Corners[1]).Place(bloom.End, l.End).Place(bloom.Start, l.Start)
	need := l.GripLen + 2
	for _, c := range l.Corners {
		need += min(len(c), 1)
	}
	if l.GripLen <= 0 || length() < need {
		return rule
	}
	return rule.Place(bloom.Center, bloom.Text(strings.Repeat(l.Grip, l.GripLen)).Style(l.GripStyle).NoWrap())
}
