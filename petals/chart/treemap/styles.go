// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"image/color"
	"math"
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// Look is what the tiles of a [Model] are drawn with.
type Look uint8

const (
	// Lines draws a line between tiles, which they share. It's joined where lines meet,
	// and has the color of the tile it's above or beside.
	Lines Look = iota
	// Filled fills the tiles with their color, an eighth of a cell apart.
	Filled
	// Soft is Filled in the soft shades of the colors. Where those can't show, as with
	// 16 colors, it's the same as Filled.
	Soft
	// Boxes draws a border around each tile, with its name on it. Between them can be
	// a gap (see [Model.Gap]).
	Boxes
	// Cushion lights the tiles as if they were pillows, so that they stand out from each
	// other without lines, and the levels show as larger pillows under them. It has two
	// rows to a cell. With 16 colors or fewer, the light is in shades of ░▒▓█ instead.
	Cushion
	// Compact fills the tiles with their color, with nothing between them, two rows to
	// a cell, and few labels. It's for small panes. In a single row, it's a bar with
	// the parts of a whole. With 16 colors or fewer, it's drawn as Filled, since tiles
	// of one color would be hard to tell apart.
	Compact
)

// shaded is Cushion where the colors can't be lit.
const shaded = Compact + 1

var lookNames = [...]string{"lines", "filled", "soft", "boxes", "cushion", "compact"}

// String returns the look's name, such as "lines".
func (l Look) String() string {
	if int(l) < len(lookNames) {
		return lookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// Looks returns every look, for example for a picker.
func Looks() []Look { return []Look{Lines, Filled, Soft, Boxes, Cushion, Compact} }

// Paint is the color of a tile.
type Paint struct {
	// Solid fills the tile, with its text. Soft does so more quietly, for [Soft] and
	// for the part of a tile over its level (see [Model.Gauge]).
	Solid, Soft lipgloss.Style
	// Line draws the lines around the tile, and the name of a branch.
	Line lipgloss.Style
}

// PaintFor returns the paint of tone, for drawing on sc.
func PaintFor(sc style.Scope, tone style.Tone) Paint {
	p := Paint{
		Solid: sc.Tone(tone, style.Solid, style.Idle), Soft: sc.Tone(tone, style.Soft, style.Idle), Line: sc.ToneText(tone),
	}
	if tone == style.Neutral && !style.HasColor(blend.FillOf(p.Solid)) {
		p.Solid = lipgloss.NewStyle().Faint(true).Reverse(true)
	}
	return p
}

// softMix is how far a soft fill is from the background to its color.
const softMix = 0.3

// RampPaint returns the paints along ramp, for drawing on sc.
func RampPaint(sc style.Scope, ramp chart.Ramp) func(t float64) Paint {
	page, text := blend.PageOf(sc), sc.Text().GetForeground()
	return func(t float64) Paint {
		// Each color is mixed with others, so there can't be one for every tile.
		const steps = 64
		c := ramp(math.Round(t*steps) / steps)
		if !style.HasColor(c) {
			return PaintFor(sc, style.Primary)
		}
		line := lipgloss.NewStyle().Foreground(c)
		if !blend.Mixable(c, page, text) {
			return Paint{Solid: line.Reverse(true).Bold(true), Soft: line, Line: line}
		}
		// The ends of a ramp, or its middle, may be close to the background.
		soft := blend.Mix(page, c, softMix)
		return Paint{
			Solid: lipgloss.NewStyle().Background(c).Foreground(blend.Readable(c, page, text)).Bold(true),
			Soft:  lipgloss.NewStyle().Background(soft).Foreground(blend.Legible(soft, c, text)).Bold(true),
			Line:  lipgloss.NewStyle().Foreground(blend.Legible(page, c, text)),
		}
	}
}

// Styles is how a [Model] looks. Get one from [DefaultStyles] or [StylesFor].
type Styles struct {
	// Look is what the tiles are drawn with.
	Look Look
	// Round rounds the corners of the lines of [Lines]. Border is the border of
	// [Boxes].
	Round  bool
	Border lipgloss.Border

	// Branches are the colors of the tiles in order, with [ByBranch]. If there are more
	// tiles, they start over, in another shade. Tones are the colors of items with
	// a tone, by tone. Ramp returns those for [ByValue] and [ByRatio], for a number from
	// 0 to 1.
	Branches, Tones []Paint
	Ramp            func(t float64) Paint
	// Rest is the color of the tile for the items too small to be drawn.
	Rest Paint

	// Page is the color behind the map, and Glow that of its text. Shades are mixed with
	// Page, and light with Glow. If either isn't known, there are none.
	Page, Glow color.Color

	// Frame draws the line around the whole map.
	Frame lipgloss.Style
	// Cursor draws the lines around the tile with the cursor, and CursorBlurred while
	// the map doesn't have focus. CursorFill is behind it with [Lines] and [Boxes], and
	// CursorSmall fills it, with its text, if it has no room for a line. Hover is behind
	// the tile under the pointer with Lines and Boxes. Those that are filled get
	// lighter, toward Glow.
	Cursor, CursorBlurred, CursorFill, CursorSmall, Hover lipgloss.Style
	// Title draws the name of the item zoomed into, Name those of tiles that aren't
	// filled, and Value the values of both. Back goes before the title while there is
	// something to go back up to.
	Title, Name, Value lipgloss.Style
	Back               string

	// Tip is the box with all of a label that was cut. TipName draws the name, TipPath
	// where the item is, and TipValue its value.
	Tip, TipName, TipPath, TipValue lipgloss.Style
	// Empty draws the text of a map without anything on it.
	Empty lipgloss.Style

	// Zoom is how the map moves into a tile and back up, and Glide how tiles change
	// their size (see [Model.Refresh]). Neither runs unless it may move.
	Zoom, Glide style.Transition
}

// DefaultStyles returns the styles of a map with [Lines], for drawing on sc.
func DefaultStyles(sc style.Scope) Styles { return StylesFor(sc, Lines) }

// StylesFor returns the styles of a map in look, for drawing on sc. Its ramp is
// [chart.Sequential]. For another, see [RampPaint].
func StylesFor(sc style.Scope, look Look) Styles {
	if look == Soft && !sc.SoftShaded(style.Primary, style.Idle) {
		look = Filled
	}
	th := sc.Theme()
	border := th.Border()
	tip := sc.On(style.Overlay)
	st := Styles{
		Look:          look,
		Round:         border.TopLeft == lipgloss.RoundedBorder().TopLeft,
		Border:        border,
		Ramp:          RampPaint(sc, chart.Sequential(sc, style.Primary)),
		Rest:          PaintFor(sc, style.Neutral),
		Page:          blend.PageOf(sc),
		Glow:          sc.Text().GetForeground(),
		Frame:         sc.Line(),
		Cursor:        sc.ToneText(style.Primary).Bold(true),
		CursorBlurred: sc.LineStrong(),
		CursorFill:    sc.Row(style.Selected | style.Focus),
		Hover:         sc.Row(style.Hover),
		CursorSmall:   lipgloss.NewStyle().Bold(true),
		Title:         sc.Heading(),
		Name:          sc.Heading(),
		Value:         sc.Muted(),
		Back:          "‹ ",
		Tip:           tip.Box(style.Idle).Padding(0, 1),
		TipName:       tip.Heading(),
		TipPath:       tip.Muted(),
		TipValue:      tip.Text(),
		Empty:         sc.Subtle(),
		Zoom:          th.Motion(style.MotionDialog),
		Glide:         th.Motion(style.MotionDialog),
	}
	if blend.Mixable(st.Page, st.Glow) {
		st.CursorSmall = st.CursorSmall.Background(st.Glow).Foreground(st.Page)
	} else {
		st.CursorSmall = st.CursorSmall.Reverse(true)
	}
	for _, t := range chart.SeriesTones(sc) {
		st.Branches = append(st.Branches, PaintFor(sc, t))
	}
	if len(st.Branches) == 0 {
		st.Branches = []Paint{PaintFor(sc, style.Primary)}
	}
	for _, t := range style.Tones() {
		st.Tones = append(st.Tones, PaintFor(sc, t))
	}
	return st
}

// mixes reports whether the colors of st can be mixed.
func (st *Styles) mixes() bool {
	return len(st.Branches) > 0 && blend.Mixable(st.Page, st.Glow, blend.FillOf(st.Branches[0].Solid))
}

// look returns the look that the colors can show.
func (st *Styles) look() Look {
	switch {
	case st.Look == Cushion && !st.mixes():
		return shaded
	case st.Look == Compact && !st.mixes():
		return Filled
	}
	return st.Look
}

// shades is how many shades a color has, for tiles next to each other in one branch.
const shades = 3

// shade returns p in shade n: its own color, a darker one or a lighter one.
func (st *Styles) shade(p Paint, n int) Paint {
	if n %= shades; n == 0 {
		return p
	}
	to, most := st.Page, 0.18
	if n == 2 {
		to = st.Glow
	}
	mix := func(in lipgloss.Style) lipgloss.Style {
		c := blend.FillOf(in)
		if !blend.Mixable(c, to) {
			return in
		}
		return blend.OnFill(in, blend.Mix(c, to, most))
	}
	p.Solid = mix(p.Solid)
	if most = 0.3; n == 2 {
		most = 0.07
	}
	p.Soft = mix(p.Soft)
	return p
}
