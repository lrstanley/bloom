// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// Styles is how a [Float] is drawn, and how it appears and goes. Make them
// from a theme with [DefaultStyles].
type Styles struct {
	// Box is the box around the float's content. By default it is the
	// overlay layer's fill, with a line only if the shade can't set it
	// apart, as for menus and lists over the page. If the content draws its
	// own box, set Box to a plain style. An example is a list whose edge
	// facing its field is open.
	Box lipgloss.Style
	// Framed is the box of a float with an arrow. Its line always shows, so
	// that the arrow has a line to sit on and point from.
	Framed lipgloss.Style
	// Arrow holds the glyphs of the arrow, which is drawn on the line of
	// Framed that faces the float's anchor. See [ArrowFor].
	Arrow bloom.Arrow
	// Open is how the float appears, and Close is how it goes. The zero
	// value of either is instant.
	Open, Close style.Transition
}

// DefaultStyles returns the styles for a float in the theme t. It has a box
// on the [style.Overlay] layer, an arrow of tees that join the theme's line,
// and the motion of a popup, which only fades.
func DefaultStyles(t *style.Theme) Styles {
	sc := t.On(style.Overlay)
	return Styles{
		Box:    sc.Box(style.Idle),
		Framed: sc.Frame(style.Neutral, style.Idle),
		Arrow:  ArrowFor(t.Border()),
		Open:   t.Motion(style.MotionPopup),
		Close:  t.Motion(style.MotionClose),
	}
}

// PopoverLook is how a [Popover] is set apart from what's under it.
type PopoverLook uint8

const (
	// Bordered draws a line around the popover, with the arrow on it. Without
	// an arrow, the line shows only where the shade can't set the popover apart.
	Bordered PopoverLook = iota
	// Borderless sets the popover apart by its shade, with more space around
	// what it shows. The arrow is between it and its trigger. Where the shade
	// can't show, as with 16 colors, the popover has a line around it after
	// all.
	Borderless
)

var popoverLookNames = [...]string{"bordered", "borderless"}

// String returns the look's name, such as "borderless".
func (l PopoverLook) String() string {
	if int(l) < len(popoverLookNames) {
		return popoverLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// PopoverStyles is how a [Popover] is drawn, and how it appears and goes. Make
// them from a scope with [DefaultPopoverStyles] or [PopoverStylesFor].
type PopoverStyles struct {
	// Box is the box around the content of a popover without an arrow, and
	// Framed is that of a popover with one.
	Box, Framed lipgloss.Style
	// Arrow holds the glyphs of the arrow, which is drawn on the edge of
	// Framed that faces the trigger, in the color of that edge. By default they
	// are triangles. For tees that join a line instead, use [ArrowFor].
	Arrow bloom.Arrow
	// Open is how the popover appears, and Close is how it goes. The zero
	// value of either is instant.
	Open, Close style.Transition
}

// DefaultPopoverStyles returns the styles of a [Bordered] popover over sc.
func DefaultPopoverStyles(sc style.Scope) PopoverStyles { return PopoverStylesFor(sc, Bordered) }

// PopoverStylesFor returns the styles of a popover over sc with the given look.
// It has a box on the [style.Overlay] layer, and only fades.
func PopoverStylesFor(sc style.Scope, look PopoverLook) PopoverStyles {
	st := PopoverStyles(DefaultStyles(sc.Theme()))
	st.Arrow = bloom.Arrow{Up: "▲", Down: "▼", Left: "◀", Right: "▶"}
	if look == Borderless {
		over := sc.Theme().On(style.Overlay)
		if over.Shaded() {
			// The arrow takes the color of the border it points from.
			st.Box = st.Box.BorderForeground(over.Fill().GetBackground())
		}
		st.Box = st.Box.Padding(0, 2)
		st.Framed, st.Arrow.Outside = st.Box, true
		return st
	}
	st.Box, st.Framed = st.Box.Padding(0, 1), st.Framed.Padding(0, 1)
	return st
}

// ArrowFor returns the arrow that joins a box with border b. Its glyphs are
// tees of the border's weight, such as ┴ on the top edge of a light line.
// Its stem, which crosses a gap to what the box points at, is a line of the
// same weight. If the border isn't drawn with box drawing glyphs, the arrow
// is a triangle without a stem.
func ArrowFor(b lipgloss.Border) bloom.Arrow {
	switch b.Top {
	case "─", "╌", "┄", "┈":
		return bloom.Arrow{Up: "┴", Down: "┬", Left: "┤", Right: "├", Vertical: "│", Horizontal: "─"}
	case "━", "╍", "┅", "┉":
		return bloom.Arrow{Up: "┻", Down: "┳", Left: "┫", Right: "┣", Vertical: "┃", Horizontal: "━"}
	case "═":
		return bloom.Arrow{Up: "╩", Down: "╦", Left: "╣", Right: "╠", Vertical: "║", Horizontal: "═"}
	}
	return bloom.Arrow{Up: "▲", Down: "▼", Left: "◀", Right: "▶"}
}
