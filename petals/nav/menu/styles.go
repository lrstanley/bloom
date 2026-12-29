// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"strconv"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/overlay"
	"charm.land/lipgloss/v2"
)

// Look is how the highlighted item is marked. The looks are those of a
// collection's cursor.
type Look = collection.Look

const (
	// Bar shades the highlighted item softly, with a bar at its left edge.
	Bar = collection.Bar
	// Inverted fills the highlighted item solidly in the primary tone.
	Inverted = collection.Inverted
	// Arrow points at the highlighted item, without shading it.
	Arrow = collection.Arrow
)

// Frame is how a menu is set apart from what's under it.
type Frame uint8

const (
	// Borderless sets the menu apart by its shade, and a submenu by a thin
	// line where it meets the menu it opened from. Where the shade can't show,
	// as with 16 colors or over something of the same shade, the menu is
	// [Bordered] after all.
	Borderless Frame = iota
	// Bordered draws a line around the menu.
	Bordered
)

var frameNames = [...]string{"borderless", "bordered"}

// String returns the frame's name, such as "borderless".
func (f Frame) String() string {
	if int(f) < len(frameNames) {
		return frameNames[f]
	}
	return "frame(" + strconv.Itoa(int(f)) + ")"
}

// Density is how much space a menu has around its items.
type Density uint8

const (
	// Normal leaves a cell on each side of the items.
	Normal Density = iota
	// Compact leaves no space around the items, for a narrow menu.
	Compact
	// Spacious also leaves space between the items and the edges of the menu.
	// Separators are dashed, and the menu's title is on a fill of its own, with
	// a line after it.
	Spacious
)

var densityNames = [...]string{"normal", "compact", "spacious"}

// String returns the density's name, such as "spacious".
func (d Density) String() string {
	if int(d) < len(densityNames) {
		return densityNames[d]
	}
	return "density(" + strconv.Itoa(int(d)) + ")"
}

// Styles is how a menu looks. Submenus look the same. Make them from a scope
// with [DefaultStyles] or [StylesFor].
type Styles struct {
	// Box is the box around the items. The scrollbar of a menu too tall for
	// the screen goes on its right border, or without one, in a column beside
	// the items. MaxWidth is the most cells a menu is wide, with its box.
	// Zero sets no limit.
	Box      lipgloss.Style
	MaxWidth int

	// Rows is how the items look. A label is drawn in the Text styles, or in
	// Danger or Disabled. The letters typed to find it are in Match. The
	// highlighted item is drawn as the row under a collection's cursor, and
	// an item whose submenu has the highlight as that row without the focus.
	// Rows also has the look of headings and separators, the scrollbar, and
	// Pad, the space on each side of an item.
	Rows collection.Styles
	// Title draws the title of a menu, which is a [Heading] before its other
	// items. Its bottom margin is the space between the two.
	Title lipgloss.Style
	// Gap is the least space between a label and the shortcut after it.
	Gap int

	// CheckOn and CheckOff go before a [Check] item, and RadioOn and RadioOff
	// before a [Radio] item. They are drawn in Mark, and Icon draws an item's
	// icon. A menu has room for each only if an item needs it.
	CheckOn, CheckOff, RadioOn, RadioOff string
	Mark, Icon                           lipgloss.Style

	// Mnemonic is drawn onto the letter that picks an item, with
	// [Model.Mnemonics].
	Mnemonic lipgloss.Style

	// Marks draws the items' shortcuts, and the mark of an item's
	// [feedback.Status] before its label. Why draws the reason that an item
	// can't be picked, after its label.
	Marks feedback.Styles
	Why   lipgloss.Style

	// Submenu goes at the right edge of an item with a submenu, drawn in
	// SubmenuStyle.
	Submenu      string
	SubmenuStyle lipgloss.Style

	// SubGap is the space between a menu and its submenu. With none, and if Box
	// has no border at its sides, the submenu has the border of Seam on the
	// edge that meets the menu: the left one, or the right one if it opened to
	// the left. A Seam without a border leaves the two running together.
	SubGap int
	Seam   lipgloss.Style

	// Typed draws the letters typed to find an item, on the top border of
	// Box.
	Typed lipgloss.Style

	// Float holds how the menu opens and closes. The menu's box is Box, so
	// leave Float's Box unset.
	Float overlay.Styles
}

// DefaultStyles returns the styles of a [Borderless] menu over sc in the
// [Bar] look.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Bar, Borderless, Normal) }

// StylesFor returns the styles of a menu over sc, drawn on the
// [style.Overlay] layer of its theme. look is how the highlighted item is
// marked, frame is how the menu is set apart, and density is how much space it
// has around the items.
func StylesFor(sc style.Scope, look Look, frame Frame, density Density) Styles {
	t := sc.Theme()
	over := sc.Layer()
	sc = t.On(style.Overlay)

	rows := collection.StylesFor(sc, look, collection.Compact)
	box := sc.Fill()
	if frame == Bordered || !sc.Shaded() || over == style.Overlay {
		box = sc.Frame(style.Neutral, style.Idle)
		// The thumb goes on the box's line, and takes the line's color.
		rows.Scrollbar.ThumbStyle = rows.Scrollbar.ThumbStyle.UnsetForeground()
	}

	float := overlay.DefaultStyles(t)
	float.Box, float.Framed = lipgloss.NewStyle(), lipgloss.NewStyle()

	marks := feedback.DefaultStyles(sc)
	quiet := func(k key.Kbd) key.Kbd { k.Key = k.Key.Bold(false); return k }
	marks.Kbd.Key = sc.Muted()
	marks.Kbd, marks.KbdDim = quiet(marks.Kbd), quiet(marks.KbdDim)

	s := Styles{
		Box:          box,
		MaxWidth:     60,
		Rows:         rows,
		Gap:          3,
		CheckOn:      "✓",
		RadioOn:      "●",
		RadioOff:     "○",
		Mark:         sc.ToneText(style.Primary),
		Icon:         sc.Muted(),
		Mnemonic:     lipgloss.NewStyle().Underline(true),
		Marks:        marks,
		Why:          sc.Subtle().Italic(true),
		Submenu:      "▸",
		SubmenuStyle: sc.Muted(),
		Seam: sc.Fill().Border(lipgloss.Border{Left: "▏", Right: "▕"}, false).
			BorderForeground(sc.Line().GetForeground()).BorderBackground(sc.Fill().GetBackground()),
		Typed: sc.ToneText(style.Primary).Bold(true),
		Float: float,
	}
	if density == Compact {
		s.Rows.Pad, s.Gap = 0, 1
	}
	s.Title = rows.Heading.Padding(0, s.Rows.Pad, 0, lipgloss.Width(rows.Lead)+s.Rows.Pad)
	if density == Spacious {
		s.Box = s.Box.Padding(1, 2)
		s.Rows.SeparatorChar = "╌"
		s.Title = sc.Tone(style.Neutral, style.Soft, style.Idle).Padding(0, 1).MarginBottom(1)
	}
	return s
}
