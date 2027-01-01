// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// SplitLook is how the divider of a [Split] is drawn.
type SplitLook uint8

const (
	// SplitLine is a thin line with a heavier grip in its middle.
	SplitLine SplitLook = iota
	// SplitThick is a heavy line, without a grip.
	SplitThick
	// SplitDots is a thin line with dots in its middle.
	SplitDots
)

// dotsName is the name of the looks with dots, here and of other petals.
const dotsName = "dots"

var splitLookNames = [...]string{"line", "thick", dotsName}

// String returns the look's name, such as "line".
func (l SplitLook) String() string {
	if int(l) < len(splitLookNames) {
		return splitLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// SplitLooks returns every look, from [SplitLine] to [SplitDots].
func SplitLooks() []SplitLook { return []SplitLook{SplitLine, SplitThick, SplitDots} }

// SplitGlyphs is what the divider of a [Split] is made of. Each is one cell wide.
type SplitGlyphs struct {
	// Line is a cell of the line, and Held one while the divider is held or has focus.
	Line, Held string
	// Grip is a cell of the grip.
	Grip string
	// First goes in place of the grip while the first pane is collapsed, and Second
	// while the second one is. Each points to where the pane opens.
	First, Second string
}

// SplitDivider is how the divider of a [Split] looks in one state. Grip also draws the
// mark of a collapsed pane.
type SplitDivider struct{ Line, Grip lipgloss.Style }

// SplitStyles is how a [Split] looks. Make them with [SplitStylesFor], from a [SplitLook]
// and a tone.
type SplitStyles struct {
	// Beside is what the divider is made of between panes that are side by side, and
	// Stacked between ones that are [Split.Stacked].
	Beside, Stacked SplitGlyphs
	// GripLen is how many cells long the grip is, or 0 for none. A divider that doesn't
	// have a cell of line on either side of it has no grip.
	GripLen int
	// Idle is the divider at rest, Hover is while it's under the pointer, and Active
	// while it's held or has focus.
	Idle, Hover, Active SplitDivider
	// Glide is how the divider moves for a key and for the program. If it may not move,
	// the divider goes there at once, as it does with the zero value.
	Glide style.Transition
}

// DefaultSplitStyles returns the styles of [SplitLine] in the [style.Primary] tone, for
// drawing on sc.
func DefaultSplitStyles(sc style.Scope) SplitStyles {
	return SplitStylesFor(sc, SplitLine, style.Primary)
}

// SplitStylesFor returns the styles of look, with the divider in tone t while it's held or
// has focus, for drawing on sc. A thin line is then heavy, so that it isn't shown by color
// alone. A line that's always heavy is drawn in reverse video where there are no colors.
func SplitStylesFor(sc style.Scope, look SplitLook, t style.Tone) SplitStyles {
	active := sc.ToneText(t)
	s := SplitStyles{
		Beside:  SplitGlyphs{Line: "│", Held: "┃", Grip: "┃", First: "▸", Second: "◂"},
		Stacked: SplitGlyphs{Line: "─", Held: "━", Grip: "━", First: "▾", Second: "▴"},
		GripLen: 3,
		Idle:    SplitDivider{Line: sc.Line(), Grip: sc.Subtle()},
		Hover:   SplitDivider{Line: sc.LineStrong(), Grip: sc.Text()},
		Active:  SplitDivider{Line: active, Grip: active},
		Glide:   sc.Theme().Motion(style.MotionChange),
	}
	switch look {
	case SplitThick:
		s.Beside.Line, s.Stacked.Line, s.GripLen = s.Beside.Held, s.Stacked.Held, 0
		if sc.Theme().Depth() == style.DepthNone {
			s.Active.Line = active.Reverse(true)
		}
	case SplitDots:
		s.Beside.Grip, s.Stacked.Grip, s.GripLen = "⋮", "⋯", 1
	case SplitLine:
	}
	return s
}
