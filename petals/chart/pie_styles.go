// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
)

// PieRow is how the name of a slice looks in the legend of a [Pie].
type PieRow struct {
	// Fill is behind all of it. Only its background shows.
	Fill lipgloss.Style
	// Name draws the label, Value the value, and Share the percent.
	Name, Value, Share lipgloss.Style
}

// PieStyles is how a [Pie] looks and moves. Get one from [DefaultPieStyles] or
// [PieStylesFor].
type PieStyles struct {
	Look PieLook
	// Marker is what a circle is drawn with.
	Marker Marker

	// Slices are the pens of the slices, in order. If there are more slices, they start
	// over. Tones are the pens of slices with a [Slice.Tone], by tone. A slice whose pen
	// isn't [Solid] has a pattern.
	Slices, Tones []Pen
	// Faded has the color of the others while one is selected, if their pens have no
	// fill that's fainter than their color.
	Faded Pen

	// Thickness is how thick the ring of a [Donut] is, as a fraction of its radius.
	Thickness float64
	// Lift is how far a slice sticks out while it's pointed at or selected, and Gap how
	// far slices are from each other. Both are in columns, and can be less than one.
	Lift, Gap float64

	// CenterLabel and CenterValue draw what's in the middle of a [Donut].
	CenterLabel, CenterValue lipgloss.Style

	// Legend draws the names in the legend. LegendPointed is for the one pointed at,
	// LegendSelected for the one that's selected, and LegendFaded for the others then.
	Legend, LegendPointed, LegendSelected, LegendFaded PieRow
	// LegendGap is how many cells are between the legend and the pie, or between names
	// that share a line. LegendMore says how many names there was no room for.
	LegendGap  int
	LegendMore lipgloss.Style

	// Tip is the box with the slice that's pointed at, for a pie that has no other place
	// to show it. TipName draws its label, and TipValue its value and percent.
	Tip, TipName, TipValue lipgloss.Style

	// Empty draws the text of a pie that adds up to nothing.
	Empty lipgloss.Style

	// Grow is how a slice comes to stick out, and Glide how slices change their size
	// (see [Pie.To]). Neither runs unless it may move.
	Grow, Glide style.Transition
}

// DefaultPieStyles returns the styles of a [Donut] in [Braille], for drawing on sc.
func DefaultPieStyles(sc style.Scope) PieStyles { return PieStylesFor(sc, Donut, Braille) }

// PieStylesFor returns the styles of a pie in look, whose circle is drawn with marker, for
// drawing on sc. See [SeriesPens] for the colors of the slices. Where there are no
// colors, they have patterns, and a gap between them.
func PieStylesFor(sc style.Scope, look PieLook, marker Marker) PieStyles {
	th := sc.Theme()
	plot := PlotStylesFor(sc, marker)
	sel, tip := th.On(style.SelectedRow), sc.On(style.Overlay)
	st := PieStyles{
		Look:        look,
		Marker:      marker,
		Slices:      plot.Series,
		Tones:       plot.Tones,
		Faded:       plot.Faded,
		Thickness:   0.4,
		Lift:        1,
		CenterLabel: sc.Muted(),
		CenterValue: sc.Text().Bold(true),
		Legend:      PieRow{Name: sc.Text(), Value: sc.Muted(), Share: sc.Text().Bold(true)},
		LegendPointed: PieRow{
			Fill: sc.Row(style.Hover), Name: style.Focused(sc.Text()), Value: sc.Text(), Share: sc.Text().Bold(true),
		},
		LegendSelected: PieRow{
			Fill: sc.Row(style.Selected | style.Focus), Name: sel.Text().Bold(true), Value: sel.Text(), Share: sel.Text().Bold(true),
		},
		LegendFaded: PieRow{Name: sc.Subtle(), Value: sc.Subtle(), Share: sc.Subtle()},
		LegendGap:   2,
		LegendMore:  sc.Subtle(),
		Tip:         plot.Tip,
		TipName:     tip.Text(),
		TipValue:    plot.TipValue,
		Empty:       plot.Empty,
		Grow:        th.Motion(style.MotionChange),
		Glide:       th.Motion(style.MotionDialog),
	}
	if th.Depth() == style.DepthNone {
		st.Gap = 1
	}
	return st
}

// pen returns the pen of slice i.
func (st *PieStyles) pen(i int, s *Slice) Pen {
	return penOf(st.Slices, st.Tones, i, s.Tone, s.Tone != style.Neutral)
}
