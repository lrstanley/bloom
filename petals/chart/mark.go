// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Mark is the data of a series, and how it's drawn. A [Plot] does the rest:
// the scales, the axes, the legend, and finding what's under the pointer.
//
// This one draws a line through values at 0, 1, 2 and so on, as a [Line] does:
//
//	type line []float64
//
//	func (l line) Extent(x, y *chart.Extent) {
//		x.Add(0, float64(len(l)-1))
//		y.Add(l...)
//	}
//
//	func (l line) Draw(a *chart.Area) {
//		for i, v := range l {
//			x, y := a.X(float64(i)), a.Y(v)
//			if i > 0 {
//				a.Canvas.Line(a.X(float64(i-1)), a.Y(l[i-1]), x, y, a.Pen)
//			}
//			a.Hit(i, float64(i), v)
//		}
//	}
type Mark interface {
	// Extent adds the values that the mark covers to x and y, so that the
	// scales fit them.
	Extent(x, y *Extent)
	// Draw draws the mark. It's called for every frame, and must not keep a.
	Draw(a *Area)
}

// Keyed is a [Mark] that says what its series looks like in the legend, and in
// the box at the crosshair. Without it, that's a piece of a line. A mark of
// points returns their shape:
//
//	func (p points) Key(pen chart.Pen) string { return pen.Shape.Glyph() }
type Keyed interface {
	Mark
	// Key returns a few cells of text without styles. The plot gives it the color
	// of pen.
	Key(pen Pen) string
}

// Detailed is a [Mark] whose data have more values than the one of a [Datum], such as the
// highest and the lowest price of a day. The box at the crosshair shows them.
type Detailed interface {
	Mark
	// Details returns the values of a datum, by the index that it has in [Area.Hit].
	Details(index int) []Detail
}

// Detail is a value of a [Detailed] mark, on the axis of the values.
type Detail struct {
	Name  string
	Value float64
}

// Series is a mark with a name for the legend. Make one with [NewSeries]. Its
// methods return the changed series, and leave the original as it is.
type Series struct {
	name   string
	mark   Mark
	tone   style.Tone
	toned  bool
	hidden bool
}

// key returns the piece of the series that a legend shows, in the color of pen and as
// marker draws it.
func (s Series) key(pen Pen, marker Marker) string {
	text := pen.Dash.Key()
	if k, ok := s.mark.(Keyed); ok {
		text = k.Key(pen)
	}
	return lipgloss.NewStyle().Foreground(pen.Color).Render(marker.keyOf(text))
}

// NewSeries returns a series that draws m. A series without a name isn't in
// the legend.
func NewSeries(name string, m Mark) Series { return Series{name: name, mark: m} }

// Tone draws the series in tone t. Use it if the color says something, such as
// [style.Danger] for errors, or [style.Neutral] for last week. Otherwise the
// series takes the next of the plot's colors (see [SeriesPens]).
func (s Series) Tone(t style.Tone) Series { s.tone, s.toned = t, true; return s }

// Hidden sets whether the series starts out hidden. It's still in the legend,
// where the user can show it.
func (s Series) Hidden(hidden bool) Series { s.hidden = hidden; return s }

// Datum is a piece of data in a plot, such as the one under the pointer.
type Datum struct {
	// Series is the index of its series in the plot, and Name the series' name.
	Series int
	Name   string
	// Index says which of the mark's data it is, as the mark gave it to
	// [Area.Hit].
	Index int
	// X and Y are its values.
	X, Y float64
}

// Area is where a [Mark] draws. It turns values into places on the canvas.
type Area struct {
	// Canvas is what to draw on. All series of a plot share it, and later ones
	// go over earlier ones.
	Canvas *Canvas
	// Pen is the pen of the series.
	Pen Pen
	// XScale and YScale are the scales of the axes, fitted to the data. A mark
	// with a lot of data can use the [Scale.Domain] of XScale to skip what's
	// outside.
	XScale, YScale Scale

	full   section // of the x-axis, with what's out of sight
	w, h   int     // in dots
	series int
	zero   int  // the cell of the line at zero, on the axis of the values, or -1
	faded  bool // another series is at the front
	bars   *barGroup
	styles *PlotStyles
	method ansi.Method // how the terminal measures text, as of the last layout
	scope  style.Scope // that the styles are for
	hits   []hit
	labels []label
}

// hit is where a datum can be pointed at. Its place is in dots.
type hit struct {
	series, index int
	x, y          float64 // its values
	at            [2]float64
	box           [4]float64 // left, top, right and bottom
	boxed         bool       // or else box is only the place
	dotted        bool       // it has a point at its value, even if it's boxed
	down          bool       // y is below zero because it goes down, and isn't really
	// band is the cells across that belong to the place of a bar, from the first
	// to the one after the last. Only the hits of bars have one.
	band [2]int
}

func (h *hit) banded() bool { return h.band[1] > h.band[0] }

// label is a text in the plot. Its place is in dots.
type label struct {
	x, y  float64
	align bloom.Align
	text  string
	style lipgloss.Style
}

// X returns the column of value v, in dots. It's a fraction, and can be off the
// canvas, which leaves out what's there. It's NaN if v has no place on the
// scale.
func (a *Area) X(v float64) float64 { return a.XScale.at(v) * float64(a.w-1) }

// Y returns the row of value v, in dots from the top, as [Area.X] does.
func (a *Area) Y(v float64) float64 { return (1 - a.YScale.at(v)) * float64(a.h-1) }

// Base returns the row that bars and areas stand on. It's that of zero, or the
// nearest one if zero is out of sight.
func (a *Area) Base() float64 {
	y := a.Y(0)
	if math.IsNaN(y) {
		return float64(a.h - 1)
	}
	return min(max(y, 0), float64(a.h-1))
}

// Hit makes the datum at x, y something that can be pointed at and picked.
// index says which one it is of the mark's data.
func (a *Area) Hit(index int, x, y float64) {
	px, py := a.X(x), a.Y(y)
	a.hits = append(a.hits, hit{
		series: a.series, index: index, x: x, y: y,
		at: [2]float64{px, py}, box: [4]float64{px, py, px, py},
	})
}

// HitRect is [Area.Hit] for a datum that takes up space, such as a bar, which
// can be pointed at anywhere from x0, y0 to x1, y1. Those are in dots, as for
// [Canvas.Rect].
func (a *Area) HitRect(index int, x, y, x0, y0, x1, y1 float64) {
	a.Hit(index, x, y)
	h := &a.hits[len(a.hits)-1]
	h.boxed = true
	h.box = [4]float64{min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)}
	// Its value may have no place, such as zero on a log scale.
	if !finite(h.at[0]) {
		h.at[0] = (x0 + x1) / 2
	}
	if !finite(h.at[1]) {
		h.at[1] = (y0 + y1) / 2
	}
}

// Label writes text over the plot at x, y, in dots, such as the value of a bar.
// With [bloom.Start] the text starts there, with [bloom.Center] it's centered
// on it, and with [bloom.End] it ends there. Text that would be cut off at
// a side is moved in from it.
func (a *Area) Label(x, y float64, align bloom.Align, text string, st lipgloss.Style) {
	a.labels = append(a.labels, label{x: x, y: y, align: align, text: text, style: st})
}
