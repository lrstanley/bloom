// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	"bloomfx.dev/petals/control"
)

// Arrows are the labels of the buttons between the lists. While they're in
// a column, give them the same width, so that the buttons line up.
type Arrows struct {
	// Add and Remove move the marked items, and AddAll and RemoveAll every
	// item shown.
	Add, AddAll, Remove, RemoveAll string
}

// of returns the label of the button of a.
func (ar *Arrows) of(a action) string {
	return [actions]string{ar.Add, ar.AddAll, ar.Remove, ar.RemoveAll}[a]
}

// Styles is how a transfer list looks. Make one from a scope with
// [DefaultStyles] or [StylesFor].
type Styles struct {
	// List is how the lists look. Their Count is the style of the counts, such
	// as "2/5".
	List list.Styles
	// Button is how the buttons that move the marked items look, and ButtonAll
	// those that move every item.
	Button, ButtonAll control.ButtonStyles

	// Beside are the labels of the buttons while the lists are side by side,
	// and Stacked while they're one above the other.
	Beside, Stacked Arrows
	// Gap is the space between the lists and the buttons while they're side by
	// side, in cells.
	Gap int
}

// DefaultStyles returns the default styles for drawing on sc, which are the
// [list.Bar] look and [list.Compact] density.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, list.Bar, list.Compact) }

// StylesFor returns the styles for drawing on sc, with the lists in the given
// look and density, each in a box.
func StylesFor(sc style.Scope, look list.Look, density list.Density) Styles {
	ls := list.StylesFor(sc, look, density)
	ls.Count = sc.Muted()
	ls.Frame, ls.FrameFocused = sc.Frame(style.Neutral, style.Idle), sc.Frame(style.Neutral, style.Focus)
	// The scrollbar is on the box's border, and takes its color.
	ls.Rows.Scrollbar.ThumbStyle = ls.Rows.Scrollbar.ThumbStyle.UnsetForeground()
	return Styles{
		List: ls,
		// The buttons for all are quieter, because they can nearly always be
		// pressed, and the others stand out once items are marked.
		Button:    control.ButtonStylesFor(sc, style.Primary, style.Solid),
		ButtonAll: control.ButtonStylesFor(sc, style.Primary, style.Soft),
		Beside:    Arrows{Add: "> ", AddAll: ">>", Remove: "< ", RemoveAll: "<<"},
		Stacked:   Arrows{Add: "↓", AddAll: "↓↓", Remove: "↑", RemoveAll: "↑↑"},
		Gap:       1,
	}
}
