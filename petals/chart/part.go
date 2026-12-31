// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image"
	"math"
	"strconv"

	tea "charm.land/bubbletea/v2"
)

// PartKind is a kind of [Part].
type PartKind uint8

// Kinds of parts.
const (
	// NoPart is none of the others, such as the room between the lines.
	NoPart PartKind = iota
	// PartAxisX and PartAxisY are the axes, with their labels. X or Y of the part
	// is the value there.
	PartAxisX
	PartAxisY
	// PartSeries is what a series draws, such as its line, a bar or a [History], but
	// not the area under a line. The part is its nearest datum in sight, or has an Index of -1
	// if there's none, as when it's zoomed in between two values of a line.
	PartSeries
	// PartLegend is the name of a series in the legend. The part has only the
	// Series and the Name.
	PartLegend
)

var partNames = [...]string{none, "x-axis", "y-axis", "series", "legend"}

// String returns the kind's name, such as "x-axis".
func (k PartKind) String() string {
	if int(k) < len(partNames) {
		return partNames[k]
	}
	return "part(" + strconv.Itoa(int(k)) + ")"
}

// Part is a part of a [Plot] that can be pointed at, for [Plot.OnHover] and
// [Plot.OnClick]. What its [Datum] has depends on the kind.
type Part struct {
	Datum

	Kind PartKind
}

// axisAt returns the axis at a cell, 0 for x and 1 for y, or -1 for none.
func (m *Plot) axisAt(x, y int) int {
	p := m.drawn.plot
	switch {
	case y >= p.Max.Y && x >= p.Min.X && m.drawn.axes.Has(AxisX):
		return 0
	case x < p.Min.X && y >= p.Min.Y && y < p.Max.Y && m.drawn.axes.Has(AxisY):
		return 1
	}
	return -1
}

// partAt returns the part at a cell of the plot with its axes.
func (m *Plot) partAt(x, y int) Part {
	switch m.axisAt(x, y) {
	case 0:
		return Part{Kind: PartAxisX, X: m.valueAt(0, x, y)}
	case 1:
		return Part{Kind: PartAxisY, Y: m.valueAt(1, x, y)}
	}
	d := &m.drawn
	at, ok := d.dotAt([2]int{x, y})
	if !ok {
		return Part{}
	}
	cell := image.Pt(x, y).Sub(d.plot.Min)
	series := d.area.Canvas.ownerAt(cell.X, cell.Y)
	if series < 0 || series >= len(m.series) {
		return Part{}
	}
	best, _ := d.nearest(func(h *hit) float64 {
		switch {
		case h.series != series:
			return math.Inf(1)
		case h.boxed && d.inBox(h, at):
			return 0
		}
		return d.distance(h, at, false)
	})
	if best == nil {
		return Part{Kind: PartSeries, Series: series, Name: m.series[series].name, Index: -1}
	}
	return Part{Kind: PartSeries, Datum: m.data([]hit{*best})[0]}
}

// legendPart returns the part of a name in the legend.
func (m *Plot) legendPart(i int) Part {
	return Part{Kind: PartLegend, Series: i, Name: m.series[i].name}
}

// hover says what's under the pointer now.
func (m *Plot) hover(p Part) tea.Cmd {
	if p == m.part {
		return nil
	}
	m.part = p
	if m.onHoverPart == nil {
		return nil
	}
	return m.onHoverPart(p)
}

// click runs the plot's OnClick with p, if it's a part.
func (m *Plot) click(p Part) tea.Cmd {
	if m.onClickPart == nil || p.Kind == NoPart {
		return nil
	}
	return m.onClickPart(p)
}
