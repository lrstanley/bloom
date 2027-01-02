// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"image"
	"image/color"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// minArc is the least width of an arc in cells.
const minArc = 6

// naturalArc is the width of an arc that has no limit on its size either way.
const naturalArc = 16

// dial is where the parts of an arc go. Lengths across are in cells, and since
// a cell is about twice as high as wide, those down are in half cells.
type dial struct {
	cols, rows int     // cells of the arc
	r, inner   float64 // the radii of its two edges
	cy         float64 // the middle of its circle, from the top
	valueRow   int     // the row that has the value
	labelRow   int     // the row that has the label, or -1 if it's with the value
	height     int     // rows with the text under the arc
}

// fit returns the largest dial that fits in w×h cells, and false if none does.
func (a *Arc) fit(st *ArcStyles, value string, w, h int, method ansi.Method) (d dial, ok bool) {
	valueW, labelW := method.StringWidth(value), method.StringWidth(a.label)
	// How far the arc goes on under the middle of its circle, in radii.
	below := max(-math.Cos(a.sweep/2*math.Pi/180), 0)
	for cols := w; cols >= minArc; cols-- {
		d = dial{cols: cols, r: float64(cols) / 2, labelRow: -1}
		d.cy = d.r
		d.rows = int(math.Ceil(d.r*(1+below)/2 - 0.05))
		if d.rows > h {
			continue
		}
		if a.sweep == 180 {
			d.cy = float64(2 * d.rows) // so that the ends are flush with the bottom
			d.r = min(d.r, d.cy)
		}
		d.inner = d.r * (1 - min(max(st.Thickness, 0.05), 1))
		// inside reports whether text fits between the sides in a row.
		inside := func(row, w int) bool {
			top, bottom := float64(2*row)-d.cy, float64(2*row+2)-d.cy
			far := max(math.Abs(top), math.Abs(bottom))
			return row < d.rows && far < d.inner && float64(w) <= 2*math.Sqrt(d.inner*d.inner-far*far)
		}
		d.valueRow = min(int(d.cy/2), d.rows-1)
		if a.label != "" && inside(d.valueRow, valueW) && inside(d.valueRow+1, labelW) {
			d.labelRow = d.valueRow + 1
			d.height = d.rows
			return d, true
		}
		switch {
		case !inside(d.valueRow, valueW):
			d.valueRow = d.rows
			d.height = d.rows + 1
		case a.label != "":
			d.labelRow = d.rows
			d.height = d.rows + 1
		default:
			d.height = d.rows
		}
		if d.height <= h {
			return d, true
		}
	}
	return dial{}, false
}

// Layout implements [bloom.Child]. The arc keeps a canvas to draw on.
func (a *Arc) Layout(ctx bloom.Context) bloom.Child {
	st, method := a.styles.Ref(ctx), ctx.WidthMethod()
	f := a.fraction()
	value, valueSt, fill, colorAt := a.format(a.value, a.max), st.Value, st.Fill.GetForeground(), st.Color
	if l := st.Levels.at(a.limits, f); l != nil {
		value += l.Mark
		fill, colorAt = l.Fill.GetForeground(), nil
		if st.TintValue && style.HasColor(fill) {
			valueSt = valueSt.Foreground(fill)
		}
	}
	if colorAt == nil {
		colorAt = func(_, _ float64) color.Color { return fill }
	}

	w, h := ctx.Width(), ctx.Height()
	if h > maxRoom {
		w = within(w, naturalArc)
	}
	if a.width > 0 {
		w = min(w, a.width)
	}
	d, ok := a.fit(st, value, min(w, 4*h+3), h, method)
	both := valueSt.Render(value)
	if a.label != "" {
		both += " " + st.Label.Render(a.label)
	}
	if !ok {
		return bloom.Text(both).Truncate()
	}
	a.draw(st, &d, colorAt)
	cells := canvas.New(d.cols, d.height, method)
	a.canvas.Draw(cells, cells.Bounds())
	cut := false
	write := func(row int, s string) {
		sw := method.StringWidth(s)
		cut = cut || sw > d.cols
		sw = min(sw, d.cols)
		x := (d.cols - sw) / 2
		uv.NewStyledString(fit.Clip(s, d.cols, "…", method)).Draw(cells, image.Rect(x, row, x+sw, row+1))
	}
	switch {
	case d.labelRow >= 0:
		write(d.valueRow, valueSt.Render(value))
		write(d.labelRow, st.Label.Render(a.label))
	default:
		write(d.valueRow, both)
	}
	text := bloom.Text(cells.Render()).NoWrap()
	if cut {
		return text.Tooltip(value + " " + a.label)
	}
	return text
}

// draw draws the arc on the canvas.
func (a *Arc) draw(st *ArcStyles, d *dial, colorAt func(done, at float64) color.Color) {
	c := &a.canvas
	c.Reset(d.cols, d.rows, st.Marker)
	across, down := st.Marker.Dots()
	w, h := c.Size()
	dotW, dotH := 1/float64(across), 2/float64(down)
	shown, track := a.glide.at(0), st.Track.GetForeground()
	edge := d.r - max(dotW, dotH)
	half := a.sweep / 2
	// The track comes first, so that a cell with both has the color of the fill.
	for _, filled := range []bool{false, true} {
		for y := range h {
			for x := range w {
				px, py := (float64(x)+0.5)*dotW-float64(d.cols)/2, d.cy-(float64(y)+0.5)*dotH
				r := math.Hypot(px, py)
				if r > d.r || r < d.inner {
					continue
				}
				// The angle from straight up, clockwise.
				angle := math.Atan2(px, py) * 180 / math.Pi
				at := (angle + half) / (2 * half)
				switch {
				case at < 0 || at > 1 || (at <= shown && shown > 0) != filled:
				case filled:
					c.Dot(float64(x), float64(y), colorAt(shown, at))
				case !st.ThinTrack || r >= edge:
					c.Dot(float64(x), float64(y), track)
				}
			}
		}
	}
}
