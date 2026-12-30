// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package minimap

import (
	"image"
	"image/color"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// unlimited is more room than any screen has, as when a [bloom.Scroll] measures
// what's in it.
const unlimited = 1 << 15

// tallest is how many rows a map asks for at most if its room has no limit.
const tallest = 24

// edges is how many columns the bar and the glyphs of the marks take.
const edges = 2

// down returns how many rows of dots a cell has, or 0 if the text isn't drawn, since
// the map isn't meant to have it, or w cells have no room for it.
func down(st *Styles, w int) int {
	if st.MarksOnly || w <= edges {
		return 0
	}
	_, down := st.Marker.Dots()
	return down
}

// Measure implements [bloom.Measurer]. A map is as tall as its text at a line to
// a row of dots, or as tall as its room.
func (m *Map) Measure(avail bloom.Size) bloom.Size {
	st := m.styles.Get()
	w := edges
	if !st.MarksOnly {
		across, _ := st.Marker.Dots()
		w += (m.columns + columnsPerDot*across - 1) / (columnsPerDot * across)
	}
	per := max(down(&st, w), 1)
	h := (m.buf.Len() + per - 1) / per
	if avail.H <= 0 || avail.H >= unlimited {
		avail.H = tallest
	}
	if avail.W > 0 {
		w = min(w, avail.W)
	}
	return bloom.Size{W: w, H: min(h, avail.H)}
}

// Layout implements [bloom.Child].
//
// Layout keeps what it drew, to draw the next frame faster. It doesn't change the map
// otherwise. The handlers it makes do, when they run.
func (m *Map) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	node := bloom.Drawable(&painter{
		m: m, st: st, sight: m.sight(ctx.Frame(), ctx.Height()), method: ctx.WidthMethod(),
		focused: drawfocus.Visible(ctx, m.Focused(), m.focus),
	}).ID(m.id).On(
		on.Drag(func(e on.Event) tea.Cmd { return m.onDrag(e, ctx.Frame()) }),
		on.Scroll(func(_, dy int) tea.Cmd { return m.onWheel(dy*ctx.WheelStep(), ctx.Frame()) }),
		on.Hover(func(over bool) tea.Cmd { m.hovered = over; return nil }),
	)
	// With the model's focus, the Root moves the focus to this node on a click, and
	// gives it keys while it has the focus. Without, the node would get keys wherever
	// the focus is, so it has them only while it's focused.
	if m.focus != nil || m.focused {
		node = node.Keys(m.handlers(ctx.Frame)...)
	}
	if m.focus != nil {
		node = node.Focusable()
	}
	return node
}

// painter draws a map.
type painter struct {
	m       *Map
	st      *Styles
	sight   sight
	method  ansi.Method
	focused bool
}

// Measure implements [bloom.Measurer].
func (p *painter) Measure(avail bloom.Size) bloom.Size { return p.m.Measure(avail) }

// Draw implements [uv.Drawable].
func (p *painter) Draw(scr uv.Screen, area uv.Rectangle) {
	m, st := p.m, p.st
	w, h := area.Dx(), area.Dy()
	if w <= 0 || h <= 0 || m.buf.Len() == 0 {
		return
	}
	pl := newPlan(m.buf.Len(), h, down(st, w), m.linesPerDot, p.sight)
	bar := st.Bar
	switch {
	case p.focused:
		bar = st.BarFocused
	case m.hovered || m.drag.on:
		bar = st.BarHover
	}
	if pl.per > 0 {
		p.text(scr, image.Rect(area.Min.X+1, area.Min.Y, area.Max.X-1, area.Max.Y), pl)
	}
	var cell uv.Cell // one for all, because it escapes
	put := func(x, y int, glyph string, look lipgloss.Style) {
		if glyph == "" {
			return
		}
		cell = uv.Cell{Content: glyph, Width: 1, Style: cellStyle(look)}
		scr.SetCell(area.Min.X+x, area.Min.Y+y, &cell)
	}
	for y := range h {
		inSight := y >= pl.from && y < pl.to
		if inSight {
			put(0, y, bar.Thumb, bar.ThumbStyle)
		} else {
			put(0, y, bar.Track, bar.TrackStyle)
		}
		if g, _ := m.marked(pl.cell(y)); g != nil {
			glyph, look := st.mark(g)
			if w == 1 && inSight {
				look = look.Reverse(true) // it's on the bar, which would be hidden
			}
			put(w-1, y, glyph, look)
		}
	}
}

// text draws the lines, and fills what's behind those in sight.
func (p *painter) text(scr uv.Screen, area image.Rectangle, pl plan) {
	m, st, c := p.m, p.st, p.m.drawn.canvas
	c.Reset(area.Dx(), area.Dy(), st.Marker)
	across, rows := c.Size()
	_, down := st.Marker.Dots()
	s := &m.drawn.shape
	perDot := pl.per / down
	s.make(shapeOf{
		buf: m.buf, rev: m.buf.Rev(), first: pl.off * pl.per, per: perDot,
		// A column of the text is never wider than a dot.
		across: min(across, m.columns), down: rows, columns: m.columns, method: p.method,
	})

	// A cell of braille has one color, which is the last one drawn in it. So the marks
	// are drawn after the rest.
	base := func(y int) lipgloss.Style {
		if y >= pl.from && y < pl.to {
			return st.InSight
		}
		return st.Text
	}
	draw := func(y int, col color.Color) {
		dots := s.dots[y*s.of.across : (y+1)*s.of.across]
		for x := 0; x < len(dots); x++ {
			if from := x; dots[x] {
				for x+1 < len(dots) && dots[x+1] {
					x++
				}
				c.Rect(float64(from), float64(y), float64(x), float64(y), col)
			}
		}
	}
	for y := range rows {
		draw(y, base(y/down).GetForeground())
	}
	for y := range rows {
		from := s.of.first + y*perDot
		if g, _ := m.marked(from, from+perDot); g != nil {
			// The marks in a cell are all drawn as the one whose glyph it has.
			g, _ = m.marked(pl.cell(y / down))
			_, look := st.mark(g)
			draw(y, look.GetForeground())
		}
	}
	// Dots without a background keep the one under them, so the fill goes first.
	var cell uv.Cell
	if fill := cellStyle(st.InSight).Bg; fill != nil {
		for y := pl.from; y < pl.to; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				cell = uv.Cell{Content: " ", Width: 1, Style: uv.Style{Bg: fill}}
				scr.SetCell(x, area.Min.Y+y, &cell)
			}
		}
	}
	c.Draw(scr, area)

	// The canvas has colors only.
	for y := range area.Dy() {
		look := base(y)
		if g, _ := m.marked(pl.cell(y)); g != nil {
			_, look = st.mark(g)
		}
		attrs := cellStyle(look).Attrs
		if attrs == 0 {
			continue
		}
		for x := area.Min.X; x < area.Max.X; x++ {
			if c := scr.CellAt(x, area.Min.Y+y); c != nil && c.Content != "" && c.Content != " " {
				cell = *c
				cell.Style.Attrs |= attrs
				scr.SetCell(x, area.Min.Y+y, &cell)
			}
		}
	}
}

// cellStyle returns the colors and the attributes of st for a cell.
func cellStyle(st lipgloss.Style) uv.Style {
	var out uv.Style
	if c := st.GetForeground(); style.HasColor(c) {
		out.Fg = c
	}
	if c := st.GetBackground(); style.HasColor(c) {
		out.Bg = c
	}
	if st.GetBold() {
		out.Attrs |= uv.AttrBold
	}
	if st.GetFaint() {
		out.Attrs |= uv.AttrFaint
	}
	if st.GetItalic() {
		out.Attrs |= uv.AttrItalic
	}
	if st.GetReverse() {
		out.Attrs |= uv.AttrReverse
	}
	return out
}
