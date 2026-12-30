// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"image/color"
	"slices"
	"time"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/limit"
	"charm.land/lipgloss/v2"
)

// Bar holds the glyphs a [Progress] bar is drawn with: one for a cell that's
// done, one for a cell still to do, and some for a cell that's partly done.
// The partial glyphs let the end of the fill move in steps smaller than a
// cell. Use one of the package's, [BlockBar], [LineBar] or [SegmentBar], or
// make your own.
type Bar struct {
	// Full is drawn for a cell that's done, such as "█", and Empty for one
	// still to do, such as "░". Each is one cell wide.
	Full, Empty string
	// Partial holds the glyphs for a cell that's partly done, from the least
	// done to the most, such as the eighths "▏" to "▉". Each is one cell
	// wide. With seven glyphs the bar moves in eighths of a cell, with one
	// in halves, and with none in whole cells.
	Partial []string
	// Half is a glyph that fills the left half of a cell, such as "▌". It
	// lets a cell that's done show two colors: the left half in its
	// foreground, and the right half in its background. It's used where
	// colors can be mixed and the fill's color changes along the bar, as in
	// a gradient. The gradient is then twice as smooth.
	Half string
	// Gap draws the bar as segments if it's above zero. Segments are one
	// cell wide and Gap cells apart. Each is lit once its share is done, and
	// partial cells aren't drawn. If [Progress.Total] is a whole number of
	// steps, there's a segment for each step if they fit. Otherwise there
	// are as many segments as fit.
	Gap int
}

// Bars to use with [Progress.Bar].
var (
	// BlockBar is a bar of full blocks on a shaded track: ████▋░░░░. The end
	// of its fill moves in eighths of a cell.
	BlockBar = Bar{Full: "█", Empty: "░", Partial: []string{"▏", "▎", "▍", "▌", "▋", "▊", "▉"}, Half: "▌"}
	// LineBar is a thin gauge, a heavy line on a light one: ━━━━╾────. The
	// end of its fill moves in halves of a cell.
	LineBar = Bar{Full: "━", Empty: "─", Partial: []string{"╾"}}
	// SegmentBar is a row of segments, with one for each step if they fit: ■
	// ■ ■ □ □. Each is lit once its step is done.
	//
	// The width of ■ and □ is ambiguous: a terminal set to draw them two
	// cells wide, as for CJK text, misaligns what follows them. For such a
	// terminal, set Full and Empty to "▰" and "▱".
	SegmentBar = Bar{Full: "■", Empty: "□", Gap: 1}
)

// ColorFunc returns the color of a [Progress] bar's fill at one place.
// done is how much of the bar is done, and at is how far along the whole
// bar the place is. Both are from 0 to 1. A nil ColorFunc uses the color
// of [ProgressStyles.Fill].
//
// Make one with [Gradient], [GradientAcross] or [Thresholds], or write your
// own. Take its colors from the roles of a [style.Scope] rather than fixing
// them, so the bar can be read on any theme.
type ColorFunc func(done, at float64) color.Color

// Gradient colors the fill from the first of colors to the last. The whole
// gradient spans what's done, so all of it shows however much that is. Where
// colors can't be mixed, for example the terminal's 16, each place takes the
// nearest of colors.
func Gradient(colors ...color.Color) ColorFunc {
	along := blend.Along(colors)
	return func(done, at float64) color.Color {
		if done <= 0 {
			return along(0)
		}
		return along(at / done)
	}
}

// GradientAcross colors the fill from the first of colors to the last,
// across the whole bar. Each place keeps its color, and the last color shows
// only once everything is done. Use it, for example, for a gauge that runs
// from cool to hot.
func GradientAcross(colors ...color.Color) ColorFunc {
	along := blend.Along(colors)
	return func(_, at float64) color.Color { return along(at) }
}

// Thresholds colors the whole fill by how much is done. Use it for something
// that fills up, such as a disk. The fill is in the success tone at first,
// in the warning tone from warn, and in the danger tone from danger. Both
// are fractions from 0 to 1, zero leaves one out, and the tones are those of
// sc. Set [ProgressStyles.TintPercent] to color the percent too.
//
// If danger is less than warn, less is worse, such as for a battery: with 0.3
// and 0.1, the fill is in the warning tone at 30% or less.
func Thresholds(sc style.Scope, warn, danger float64) ColorFunc {
	limits := limit.Limits{Warn: warn, Danger: danger}
	colors := [...]color.Color{
		limit.Calm:       sc.ToneText(style.Success).GetForeground(),
		limit.Warned:     sc.ToneText(style.Warning).GetForeground(),
		limit.Endangered: sc.ToneText(style.Danger).GetForeground(),
	}
	return func(done, _ float64) color.Color { return colors[limits.Of(done)] }
}

// ProgressStyles is how a [Progress] bar looks and moves. Get one from
// [DefaultProgressStyles] or [ProgressStylesFor].
type ProgressStyles struct {
	// Bar holds the glyphs the bar is drawn with.
	Bar Bar
	// Fill draws the part that's done, and Track the part still to do.
	Fill, Track lipgloss.Style
	// Color colors the fill in place of Fill's color, if it's set. For
	// example, set it to a [Gradient] or [Thresholds].
	Color ColorFunc
	// TrackFill draws the track as blanks with Track's color as their
	// background, in place of [Bar.Empty]. The partial cell at the end of
	// the fill then runs into the track, rather than showing a sliver of
	// what's under the bar. It has no effect if Track has no color.
	TrackFill bool
	// Blend is whether colors can be mixed. They can in true color and 256
	// colors, unless one of them is among the terminal's 16 colors. Without
	// Blend, [Bar.Half] isn't used, the sweep shown while the total isn't
	// known changes in steps, and the middle of the glint is drawn in
	// Shine's color.
	Blend bool

	// Inside draws the percent in the middle of the bar rather than after
	// it, or the count if the bar shows no percent. InsideFill draws the
	// characters that are over the fill, on the fill's color. InsideTrack
	// draws those over the track.
	Inside                  bool
	InsideFill, InsideTrack lipgloss.Style

	// Percent draws the percent and the count. Detail draws the rate and the
	// times. TintPercent draws the percent and the count in the color at the
	// end of the fill. For example, with [Thresholds], the percent of a disk
	// that's 95% full is in the danger tone.
	Percent, Detail lipgloss.Style
	TintPercent     bool
	// Gap is the number of cells between the bar and its first readout, and
	// between readouts.
	Gap int

	// Frequency and Damping set the spring that moves the fill to each new
	// value, as passed to [anim.Spring]. With a Frequency of zero, the fill
	// jumps there.
	Frequency, Damping float64
	// Sweep is how long a band of light takes to sweep across the bar while
	// its total isn't known. SweepWidth is the width of the band as a
	// fraction of the bar, from 0 to 1.
	Sweep      time.Duration
	SweepWidth float64
	// Glint is the time between passes of a band of light over the fill, to
	// show that work is still going on. It passes from the left until
	// everything is done. Zero turns it off. GlintWidth is the width of the
	// band in cells.
	//
	// Shine is the color the band moves the fill toward. Where colors can't
	// be mixed, the middle of the band is drawn in Shine's color.
	Glint      time.Duration
	GlintWidth int
	Shine      lipgloss.Style

	// Motion is how much the bar moves. With [anim.Full], the fill springs
	// to each value, and the bar sweeps and glints. With [anim.Reduced] and
	// [anim.Off], the fill jumps to each value, there's no glint, and the
	// sweep stands still in the middle of the bar. With [anim.Reduced], the
	// sweep also fades in and out, if colors can be mixed.
	//
	// If the program's level, set with [anim.SetMotion], allows less motion,
	// that level applies instead.
	Motion anim.MotionLevel
}

// DefaultProgressStyles returns the styles of a [BlockBar] in the
// [style.Primary] tone, for drawing on sc.
func DefaultProgressStyles(sc style.Scope) ProgressStyles {
	return ProgressStylesFor(sc, BlockBar, style.Primary)
}

// ProgressStylesFor returns the styles of bar in tones, for drawing on sc.
// With one tone, the fill is that color. With more, such as [style.Primary]
// and [style.Secondary], it's colored with a [Gradient] of them. With none,
// it's [style.Primary].
//
// The track is in the line color. Where colors can be mixed, the track of a
// [BlockBar] is drawn as a fill (see [ProgressStyles.TrackFill]). Where they
// can't, for example with 16 colors, each cell of a gradient takes the
// nearest of the tones' colors. Without any color, the glyphs still tell the
// fill from the track, for example "█" from "░".
//
// The percent and the count are bold, and the rate and the times are muted.
// Inside the bar, the percent is drawn in the text color for the first
// tone's solid fill. The fill springs to each value if the theme's
// [style.Theme.MotionLevel] allows it. It doesn't glint: see
// [Progress.Glint].
func ProgressStylesFor(sc style.Scope, bar Bar, tones ...style.Tone) ProgressStyles {
	if len(tones) == 0 {
		tones = []style.Tone{style.Primary}
	}
	t := sc.Theme()
	s := ProgressStyles{
		Bar:         bar,
		Fill:        sc.ToneText(tones[0]),
		Track:       sc.Line(),
		InsideFill:  sc.Tone(tones[0], style.Solid, style.Idle).Bold(true),
		InsideTrack: sc.Text().Bold(true),
		Percent:     sc.Text().Bold(true),
		Detail:      sc.Muted(),
		Gap:         1,
		Frequency:   18,
		Damping:     1,
		Sweep:       1600 * time.Millisecond,
		SweepWidth:  0.3,
		GlintWidth:  8,
		Shine:       sc.Text(),
		Motion:      t.MotionLevel(),
	}
	// The track's and the shine's colors are mixed with the tones' too, so
	// all of them have to be mixable.
	colors := blend.Tones(sc, tones)
	if len(tones) > 1 {
		s.Color = Gradient(colors...)
	}
	colors = append(slices.Clip(colors), s.Track.GetForeground(), s.Shine.GetForeground())
	s.Blend = t.Depth() <= style.Depth256 && blend.Mixable(colors...)
	s.TrackFill = s.Blend && bar.Full == BlockBar.Full && bar.Gap <= 0
	return s
}

// fillAt returns the color of the fill at a place along the bar, when done
// of the bar is done. It comes from Color, or from Fill if Color is nil.
func (s *ProgressStyles) fillAt(done, at float64) color.Color {
	if s.Color == nil {
		return s.Fill.GetForeground()
	}
	return s.Color(done, at)
}

// trackColor returns the color the track is filled with, or nil if the track
// isn't drawn as a fill.
func (s *ProgressStyles) trackColor() color.Color {
	if c := s.Track.GetForeground(); s.TrackFill && style.HasColor(c) {
		return c
	}
	return nil
}
