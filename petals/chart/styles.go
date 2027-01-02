// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/camera"
	"charm.land/lipgloss/v2"
)

// PlotStyles is how a [Plot] looks. Get one from [DefaultPlotStyles] or
// [PlotStylesFor].
//
// To change the marker of every chart in a program, for example for a font
// without braille, give its theme an option:
//
//	style.WithStyles(func(_ style.Scope, st *chart.PlotStyles) { st.Marker = chart.Quadrant })
type PlotStyles struct {
	// Marker is how the marks are drawn.
	Marker Marker

	// Series are the pens of the series, in order. If there are more series,
	// they start over. Tones are the pens of series with a [Series.Tone], by
	// tone.
	Series, Tones []Pen
	// Faded is the pen of the other series while one is brought to the front
	// in the legend. Their dashes and shapes stay.
	Faded Pen

	// Axis draws the lines of the axes and their ticks, and AxisFocused while
	// the plot has focus. Label draws the labels of the ticks, and Title those
	// of the axes. Grid draws the lines across the plot.
	Axis, AxisFocused, Label, Title, Grid lipgloss.Style
	// Cross draws the line through the data under the pointer. Point is the
	// glyph on each of them, in the color of its series. Data that has a [Shape]
	// of its own keeps that, in reverse video. If Point is "", nothing marks
	// them.
	Cross lipgloss.Style
	Point string

	// Band is behind the bars under the pointer, in place of a line. Only its
	// background shows. LabelPointed draws the label of their tick.
	Band, LabelPointed lipgloss.Style
	// Value draws the values at the ends of bars (see [Plot.Values]).
	Value lipgloss.Style

	// Notes are how the notes look, by tone (see [Plot.Notes]).
	Notes []NoteStyle

	// Legend draws the names in the legend. LegendFront is for the one brought
	// to the front, and LegendHidden for those of hidden series. LegendGap is
	// how many cells are between them.
	Legend, LegendFront, LegendHidden lipgloss.Style
	LegendGap                         int

	// Tip is the box with the data under the pointer. TipTitle draws its first
	// line, TipName the names of the series, and TipValue the values.
	Tip, TipTitle, TipName, TipValue lipgloss.Style

	// Empty draws the text of a plot without data.
	Empty lipgloss.Style

	// Zoom is how the plot zooms and scrolls, and Fly how it goes to what can be far
	// away, such as back to the start. Coast is whether a drag goes on for a bit once it's
	// let go (see [Plot.Zoom]). With reduced motion, all of it happens at once.
	Zoom, Fly style.Transition
	Coast     bool
}

// DefaultPlotStyles returns the styles of a plot in [Braille], for drawing on
// sc.
func DefaultPlotStyles(sc style.Scope) PlotStyles { return PlotStylesFor(sc, Braille) }

// PlotStylesFor returns the styles of a plot whose marks are drawn with
// marker, for drawing on sc. See [SeriesPens] for the colors of the series.
func PlotStylesFor(sc style.Scope, marker Marker) PlotStyles {
	tones, notes := make([]Pen, 0, len(style.Tones())), make([]NoteStyle, 0, len(style.Tones()))
	page := blend.PageOf(sc)
	for _, t := range style.Tones() {
		pen := PenFor(sc, t)
		note := NoteStyle{Line: lipgloss.NewStyle().Foreground(pen.Color), Label: sc.ToneText(t)}
		if blend.Mixable(page, pen.Color) {
			note.Band = note.Band.Background(blend.Mix(page, pen.Color, 0.14))
		}
		tones, notes = append(tones, pen), append(notes, note)
	}
	faded := sc.Line().GetForeground()
	if !style.HasColor(faded) {
		faded = nil
	}
	tip := sc.On(style.Overlay)
	box := tip.Box(style.Idle).Padding(0, 1)
	if marker == ASCII && box.GetHorizontalBorderSize() > 0 {
		box = box.BorderStyle(lipgloss.ASCIIBorder())
	}
	zoom, fly, coast := camera.Motions(sc.Theme())
	return PlotStyles{
		Marker:       marker,
		Series:       SeriesPens(sc),
		Tones:        tones,
		Faded:        Pen{Color: faded, Fill: faded},
		Axis:         sc.LineStrong(),
		AxisFocused:  sc.ToneText(style.Primary),
		Label:        sc.Muted(),
		Title:        sc.Muted(),
		Grid:         sc.Line(),
		Cross:        sc.LineStrong(),
		Point:        marker.signs().point,
		Band:         sc.Row(style.Hover),
		LabelPointed: sc.Heading(),
		Value:        sc.Text(),
		Notes:        notes,
		Legend:       sc.Text(),
		LegendFront:  style.Focused(sc.Text()),
		LegendHidden: sc.Subtle().Strikethrough(true),
		LegendGap:    2,
		Tip:          box,
		TipTitle:     tip.Muted(),
		TipName:      tip.Text(),
		TipValue:     tip.Text().Bold(true),
		Empty:        sc.Subtle(),
		Zoom:         zoom,
		Fly:          fly,
		Coast:        coast,
	}
}

// pen returns the pen of series i.
func (st *PlotStyles) pen(i int, s *Series) Pen {
	return penOf(st.Series, st.Tones, i, s.tone, s.toned)
}

// penOf returns pen i of inTurn, or if toned is set, the one of tone in tones.
func penOf(inTurn, tones []Pen, i int, tone style.Tone, toned bool) Pen {
	var pen Pen
	if len(inTurn) > 0 {
		pen = inTurn[i%len(inTurn)]
	}
	if toned && int(tone) < len(tones) {
		// Two can have the same tone, and without colors, all of them look the same.
		// The shape of its place tells it apart, and there the dash too.
		shape, dash := pen.Shape, pen.Dash
		if pen = tones[tone]; pen.Color == nil {
			pen.Dash = dash
		}
		pen.Shape = shape
	}
	return pen
}
