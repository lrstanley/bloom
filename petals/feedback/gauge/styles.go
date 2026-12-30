// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"image/color"
	"slices"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/blend"
	"charm.land/lipgloss/v2"
)

// MetersStyles is how [Meters] look and move. Make them with
// [MetersStylesFor].
type MetersStyles struct {
	// Bar is how the bars look and move: their glyphs, the colors of the fill
	// and the track, and the spring to each new value. Upright bars have the
	// same colors. Its [feedback.ProgressStyles.TintPercent] draws the value
	// of a meter with thresholds in the color of its level.
	Bar feedback.ProgressStyles
	// Column holds the glyphs of upright bars. The partial ones fill a cell
	// from the bottom, such as "▁" to "▇". Its Half and Gap have no effect.
	// ColumnWidth is how many cells wide the bars are, and ColumnGap is how
	// many are between meters.
	Column                 feedback.Bar
	ColumnWidth, ColumnGap int
	// Levels are how meters with thresholds look.
	Levels Levels
	// Label draws the labels, and Value the values. Gap is the number of cells
	// between the label, the bar and the value.
	Label, Value lipgloss.Style
	Gap          int
}

// DefaultMetersStyles returns the styles of [feedback.BlockBar] in the
// [style.Primary] tone, for drawing on sc.
//
// [feedback.BlockBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
func DefaultMetersStyles(sc style.Scope) MetersStyles { return MetersStylesFor(sc, feedback.BlockBar) }

// MetersStylesFor returns the styles of meters with bar in tones, for drawing on
// sc. More than one tone makes a gradient across the whole bar (see
// [feedback.GradientAcross]), and none is [style.Primary].
//
// Upright bars are like bar: blocks for [feedback.BlockBar], a thin line for
// [feedback.LineBar], and a stack of segments for [feedback.SegmentBar]. For
// a bar of the program's own, they fill in whole cells of its glyphs.
//
// [feedback.BlockBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
// [feedback.LineBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
// [feedback.SegmentBar]: https://pkg.go.dev/bloomfx.dev/petals/feedback#BlockBar
func MetersStylesFor(sc style.Scope, bar feedback.Bar, tones ...style.Tone) MetersStyles {
	st := MetersStyles{
		Bar:         feedback.ProgressStylesFor(sc, bar, tones...),
		Column:      feedback.Bar{Full: bar.Full, Empty: bar.Empty},
		ColumnWidth: 2,
		ColumnGap:   1,
		Levels:      levelsFor(sc),
		Label:       sc.Muted(),
		Value:       sc.Text().Bold(true),
		Gap:         1,
	}
	st.Bar.TintPercent = true
	if len(tones) > 1 {
		st.Bar.Color = feedback.GradientAcross(blend.Tones(sc, tones)...)
	}
	switch bar.Full {
	case feedback.BlockBar.Full:
		st.Column.Partial = slices.Clone(rising)
	case feedback.LineBar.Full:
		st.Column = feedback.Bar{Full: "┃", Empty: "│", Partial: []string{"╽"}}
		st.ColumnWidth, st.ColumnGap = 1, 2
	}
	return st
}

// rising are the eighths of a cell, from the bottom.
var rising = []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇"}

// Swatch is what a part of a [Split] is drawn with.
type Swatch struct {
	// Glyph fills each cell, such as "█" or "▒".
	Glyph string
	Style lipgloss.Style
}

// SplitStyles is how a [Split] looks and moves. Make them with
// [SplitStylesFor].
type SplitStyles struct {
	// Parts are what the parts are drawn with, in turn. If there are more
	// parts, they start over. Tones are for the parts with a [Part.Tone], by
	// tone. Rest is for what's left of the total.
	//
	// Where one that's "█" in a color ends, it can end within a cell. All
	// others take whole cells.
	Parts, Tones []Swatch
	Rest         Swatch
	// Label draws the names in the legend, and Value the values.
	Label, Value lipgloss.Style
	// LegendGap is the number of cells between names that share a line.
	LegendGap int
	// Frequency and Damping set the spring that moves the parts to each new
	// value, as passed to [anim.Spring]. With a Frequency of zero, they jump.
	//
	// [anim.Spring]: https://pkg.go.dev/bloomfx.dev/bloom/anim#Spring
	Frequency, Damping float64
	// Motion is how much the parts move. With anything less than [anim.Full],
	// they jump. If the program's level allows less motion, that applies.
	//
	// [anim.Full]: https://pkg.go.dev/bloomfx.dev/bloom/anim#Full
	Motion anim.MotionLevel
}

// shades tell the parts apart where there are no colors. "░" is for the rest.
var shades = []string{"█", "▒", "▓", "▚"}

// SplitStylesFor returns the styles of a split bar for drawing on sc. The parts
// have the colors of a chart's series (see [chart.SeriesPens]). Once those run out,
// or without colors, they're told apart by their shades.
//
// [chart.SeriesPens]: https://pkg.go.dev/bloomfx.dev/petals/chart#SeriesPens
func SplitStylesFor(sc style.Scope) SplitStyles {
	bar := feedback.DefaultProgressStyles(sc)
	st := SplitStyles{
		Rest:      Swatch{Glyph: bar.Bar.Empty, Style: bar.Track},
		Label:     sc.Muted(),
		Value:     sc.Text().Bold(true),
		LegendGap: 2,
		Frequency: bar.Frequency,
		Damping:   bar.Damping,
		Motion:    bar.Motion,
	}
	if bar.TrackFill {
		st.Rest = Swatch{Glyph: " ", Style: lipgloss.NewStyle().Background(bar.Track.GetForeground())}
	}
	if sc.Theme().Depth() == style.DepthNone {
		for _, g := range shades {
			st.Parts = append(st.Parts, Swatch{Glyph: g})
		}
		return st
	}
	for _, p := range chart.SeriesPens(sc) {
		// Once the colors run out, they come again in another shade, as lines have
		// other dashes.
		glyph := shades[int(p.Dash)%len(shades)]
		st.Parts = append(st.Parts, Swatch{Glyph: glyph, Style: lipgloss.NewStyle().Foreground(p.Color)})
	}
	for _, t := range style.Tones() {
		st.Tones = append(st.Tones, Swatch{Glyph: "█", Style: sc.ToneText(t)})
	}
	return st
}

// swatch returns what part i is drawn with.
func (s *SplitStyles) swatch(i int, t style.Tone) Swatch {
	if t != style.Neutral && int(t) < len(s.Tones) {
		return s.Tones[t]
	}
	if len(s.Parts) == 0 {
		return Swatch{Glyph: "█"}
	}
	return s.Parts[i%len(s.Parts)]
}

// solid returns the color that fills all of the swatch's cells, or nil if it's
// a pattern.
func (s Swatch) solid() color.Color {
	var c color.Color
	switch s.Glyph {
	case "█":
		c = s.Style.GetForeground()
	case " ":
		c = s.Style.GetBackground()
	}
	if !style.HasColor(c) {
		return nil
	}
	return c
}

// ArcStyles is how an [Arc] looks and moves. Make them with [ArcStylesFor].
type ArcStyles struct {
	// Marker is what the arc is drawn with, such as [chart.Braille].
	//
	// [chart.Braille]: https://pkg.go.dev/bloomfx.dev/petals/chart#Braille
	Marker chart.Marker
	// Thickness is how thick the arc is, as a fraction of its radius.
	Thickness float64
	// Fill has the color of the filled part, and Track that of the rest.
	Fill, Track lipgloss.Style
	// Color colors the fill in place of Fill's color, if it's set, such as
	// [feedback.GradientAcross].
	Color feedback.ColorFunc
	// ThinTrack draws only the outer edge of the track, so that it can be told
	// from the fill where there are no colors.
	ThinTrack bool
	// Levels are how an arc with thresholds looks. TintValue draws the value in
	// the color of its level.
	Levels    Levels
	TintValue bool
	// Value draws the value, and Label the label.
	Value, Label lipgloss.Style
	// Frequency and Damping set the spring that moves the fill to each new
	// value, as passed to [anim.Spring]. With a Frequency of zero, it jumps.
	//
	// [anim.Spring]: https://pkg.go.dev/bloomfx.dev/bloom/anim#Spring
	Frequency, Damping float64
	// Motion is how much the fill moves. With anything less than [anim.Full],
	// it jumps. If the program's level allows less motion, that applies.
	//
	// [anim.Full]: https://pkg.go.dev/bloomfx.dev/bloom/anim#Full
	Motion anim.MotionLevel
}

// ArcStylesFor returns the styles of an arc in tones, for drawing on sc. More
// than one tone makes a gradient along the whole arc, and none is
// [style.Primary].
func ArcStylesFor(sc style.Scope, tones ...style.Tone) ArcStyles {
	meters := MetersStylesFor(sc, feedback.BlockBar, tones...)
	bar := meters.Bar
	return ArcStyles{
		Marker:    chart.Braille,
		Thickness: 0.25,
		Fill:      bar.Fill,
		Track:     bar.Track,
		Color:     bar.Color,
		ThinTrack: sc.Theme().Depth() == style.DepthNone,
		Levels:    meters.Levels,
		TintValue: true,
		Value:     meters.Value,
		Label:     meters.Label,
		Frequency: bar.Frequency,
		Damping:   bar.Damping,
		Motion:    bar.Motion,
	}
}
