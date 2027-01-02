// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"image"
	"math"
	"slices"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	"charm.land/lipgloss/v2"
)

// Note says what a value on an axis of a [Plot] means, such as a limit, or when something
// happened. Make one with [RuleX], [RuleY], [SpanX] or [SpanY], and give them to
// [Plot.Notes]. Its methods return the changed note, and leave the original as it is.
type Note struct {
	axis     int // 0 for x, 1 for y
	from, to float64
	span     bool
	text     string
	tone     style.Tone
}

// RuleX returns a line down the plot at a value of the x-axis, such as when there was
// a deployment.
func RuleX(at float64) Note { return Note{from: at, to: at} }

// RuleY returns a line across the plot at a value of the y-axis, such as a limit.
func RuleY(at float64) Note { return Note{axis: 1, from: at, to: at} }

// SpanX returns a part of the x-axis, which is shaded from the top of the plot to the
// bottom, such as an outage.
func SpanX(from, to float64) Note { return Note{from: min(from, to), to: max(from, to), span: true} }

// SpanY returns a part of the y-axis, which is shaded across the plot, such as the range
// that's normal.
func SpanY(from, to float64) Note {
	n := SpanX(from, to)
	n.axis = 1
	return n
}

// Label sets what's written at the note. In little room, it's cut, or left out. The box at
// the crosshair has all of it for the notes of the x-axis that are there.
func (n Note) Label(text string) Note { n.text = text; return n }

// Tone sets the note's color. The default is [style.Neutral].
func (n Note) Tone(t style.Tone) Note { n.tone = t; return n }

// NoteStyle is how the notes of a tone look.
type NoteStyle struct {
	// Line draws a rule, and Label what's written there. Band is behind a span. Only its
	// background shows. Without one, the span has a line at each end instead.
	Line, Label, Band lipgloss.Style
}

// noteStyle returns the style of n.
func (st *PlotStyles) noteStyle(n *Note) NoteStyle {
	if int(n.tone) < len(st.Notes) {
		return st.Notes[n.tone]
	}
	return NoteStyle{Line: st.Axis, Label: st.Label}
}

// noteCells returns the cells of a note, from the top left of the plot with its axes. It
// reports false if it's out of sight.
func (d *drawn) noteCells(n *Note) (image.Rectangle, bool) {
	p, c := d.plot, d.area.Canvas
	s, cells, dots := &d.area.XScale, p.Dx(), c.across
	if n.axis == 1 {
		s, cells, dots = &d.area.YScale, p.Dy(), c.down
	}
	// As the ticks are, so that a rule at one of them is right at it.
	from, to := s.At(n.from), s.At(n.to)
	if s.empty || !finite(from) || !finite(to) {
		return image.Rectangle{}, false
	}
	if n.axis == 1 {
		from, to = 1-from, 1-to
	}
	from, to = min(from, to), max(from, to)
	half := 0.5 / float64(max(cells*dots-1, 1)) // of a dot
	if to < -half || from > 1+half {
		return image.Rectangle{}, false
	}
	first, last := s.tickCell(from, cells, dots), s.tickCell(to, cells, dots)
	if n.axis == 1 {
		return image.Rect(p.Min.X, p.Min.Y+first, p.Max.X, p.Min.Y+last+1), true
	}
	return image.Rect(p.Min.X+first, p.Min.Y, p.Min.X+last+1, p.Max.Y), true
}

// drawNotes draws the notes over the grid and the bars, but behind everything else. Their
// labels go over that.
func (m *Plot) drawNotes(st *PlotStyles) {
	d := &m.drawn
	d.noted = d.noted[:0]
	// Spans are under the rules.
	for _, spans := range [...]bool{true, false} {
		for i := range m.notes {
			n := &m.notes[i]
			if n.span != spans {
				continue
			}
			at, ok := d.noteCells(n)
			if !ok {
				continue
			}
			look := st.noteStyle(n)
			back := look.Band.GetBackground()
			switch {
			case !spans:
				d.rule(at, n.axis, look)
			case style.HasColor(back):
				d.fill(at, back)
			default:
				first, last := at, at
				if n.axis == 1 {
					first.Max.Y, last.Min.Y = at.Min.Y+1, at.Max.Y-1
				} else {
					first.Max.X, last.Min.X = at.Min.X+1, at.Max.X-1
				}
				d.rule(first, n.axis, look)
				d.rule(last, n.axis, look)
			}
		}
	}
	for i := range m.notes {
		if n := &m.notes[i]; n.text != "" {
			if at, ok := d.noteCells(n); ok {
				d.noteLabel(n, at, st.noteStyle(n).Label)
			}
		}
	}
}

// rule draws a line in cells where there's no mark.
func (d *drawn) rule(at image.Rectangle, axis int, look NoteStyle) {
	line, glyph, c := newPainter(d.cells, look.Line), d.signs.noteDown, d.area.Canvas
	if axis == 1 {
		glyph = d.signs.noteAcross
	}
	own := line.cell.Style
	for y := at.Min.Y; y < at.Max.Y; y++ {
		for x := at.Min.X; x < at.Max.X; x++ {
			i := (y-d.plot.Min.Y)*c.cols + x - d.plot.Min.X
			if !c.vacant(i) {
				continue
			}
			line.cell.Style = own
			if back := c.bars.behind(i); back != nil {
				line.cell.Style.Bg = back
			} else if was := d.cells.CellAt(x, y); was != nil {
				line.cell.Style.Bg = was.Style.Bg
			}
			line.put(x, y, glyph)
		}
	}
}

// vacant reports whether there's nothing but a bar or a tint in cell i.
func (c *Canvas) vacant(i int) bool {
	return c.top[i] == 0 && c.points[i].ink == 0 && (len(c.stems) == 0 || c.stems[i].ink == 0)
}

// leastNote is how short a label can be cut.
const leastNote = 6

// noteLabel writes the label of a note, where it's in the way of the least.
func (d *drawn) noteLabel(n *Note, at image.Rectangle, look lipgloss.Style) {
	p := d.plot
	text := fit.Clip(n.text, p.Dx(), d.signs.ellipsis, d.area.method)
	w := d.area.method.StringWidth(text)
	best, least := image.Rectangle{}, math.MaxInt
	try := func(x, y, cost int) {
		cells := image.Rect(x, y, x+w, y+1)
		if !cells.In(p) || slices.ContainsFunc(d.noted, func(r image.Rectangle) bool {
			return r.Overlaps(image.Rect(x-1, y, x+w+1, y+1))
		}) {
			return
		}
		for i := x; i < x+w; i++ {
			if c := d.area.Canvas; !c.vacant((y-p.Min.Y)*c.cols + i - p.Min.X) {
				cost += 2
			}
		}
		if cost < least {
			best, least = cells, cost
		}
	}
	rows := min(3, p.Dy())
	places := func() {
		switch {
		case n.axis == 1 && n.span:
			for y := at.Min.Y; y < min(at.Min.Y+rows, at.Max.Y); y++ {
				try(p.Max.X-w-1, y, y-at.Min.Y)
				try(p.Min.X+1, y, y-at.Min.Y+1)
			}
		case n.axis == 1: // on the line
			try(p.Max.X-w-1, at.Min.Y, 0)
			try(p.Min.X+1, at.Min.Y, 1)
		case n.span:
			for y := p.Min.Y; y < p.Min.Y+rows; y++ {
				try(at.Min.X+max((at.Dx()-w)/2, 0), y, y-p.Min.Y)
				try(at.Max.X-w, y, y-p.Min.Y+1)
			}
		default: // beside the line
			for y := p.Min.Y; y < p.Min.Y+rows; y++ {
				try(at.Max.X+1, y, y-p.Min.Y)
				try(at.Min.X-1-w, y, y-p.Min.Y+1)
			}
		}
	}
	places()
	if least == math.MaxInt && n.axis == 0 && w > leastNote {
		// As much of it as there's room for on the right, or on the left. Without room for the
		// least, none of the longer ones have to be tried.
		whole := text
		cut := func(left int) bool {
			text, least = fit.Clip(whole, left, d.signs.ellipsis, d.area.method), math.MaxInt
			w = d.area.method.StringWidth(text)
			places()
			return least < math.MaxInt
		}
		if left := w - 1; cut(leastNote) {
			for !cut(left) {
				left--
			}
		}
	}
	if least == math.MaxInt {
		return
	}
	d.noted = append(d.noted, best)
	d.over(best.Min.X, best.Min.Y, text, look)
}

// notesAt returns the notes of the x-axis at the crosshair that have a label.
func (m *Plot) notesAt() []*Note {
	d := &m.drawn
	if len(m.notes) == 0 || len(d.found) == 0 || d.main == 1 {
		return nil
	}
	x := d.cellOf(&d.found[0]).X
	var out []*Note
	for i := range m.notes {
		n := &m.notes[i]
		at, ok := d.noteCells(n)
		if !ok || n.axis == 1 || n.text == "" {
			continue
		}
		near := 1 // the data can be beside it
		if n.span {
			near = 0
		}
		on := at.Min.X-near <= x && x < at.Max.X+near
		if m.aim.by == aimPointer && !n.span {
			on = on || at.Min.X-1 <= m.aim.cell[0] && m.aim.cell[0] <= at.Max.X
		}
		if on {
			out = append(out, n)
		}
	}
	return out
}
