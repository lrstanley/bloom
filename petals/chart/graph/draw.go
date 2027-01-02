// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"image"
	"image/color"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/cells"
	"bloomfx.dev/petals/internal/wires"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// painter draws a graph. It's kept, so that a frame doesn't need memory.
type painter struct {
	dims
	cells.Brush

	m       *Model
	st      *Styles
	in      image.Rectangle // what's in sight
	over    spotted
	light   *light
	focused bool

	joints []joint
	canvas *chart.Canvas
}

// joint is a cell of the lines.
type joint struct {
	ways wires.Ways
	lit  bool
	net  int32
}

// Measure implements [bloom.Measurer].
func (p *painter) Measure(bloom.Size) bloom.Size { return bloom.Size{W: p.w, H: p.h} }

// Draw implements [uv.Drawable].
func (p *painter) Draw(scr uv.Screen, area uv.Rectangle) {
	s := p.m.scene
	if len(s.items) == 0 {
		w := min(p.Method.StringWidth(p.m.empty), p.w)
		p.Text(scr, area, (p.w-w)/2, p.h/2, p.w, p.m.empty, cells.Style(p.st.Empty))
		return
	}
	body := uv.Rectangle{Min: area.Min.Add(p.body.Min), Max: area.Min.Add(p.body.Max)}.Intersect(area)
	for i := range s.frames {
		p.drawFrame(scr, body, i)
	}
	if s.flow == Free {
		p.drawStraight(scr, body)
	} else {
		p.drawLines(scr, body)
	}
	sel, ok := s.at[p.m.sel]
	for i := range s.items {
		if !ok || i != sel {
			p.drawItem(scr, body, i, false)
		}
	}
	if ok { // on top of the others
		p.drawItem(scr, body, sel, true)
	}
	if p.legend {
		p.drawLegend(scr, area)
	}
}

// over returns the styles of in, with what o sets in place of that.
func (o *Ink) over(in Ink) Ink {
	return Ink{
		Line: o.Line.Inherit(in.Line), Fill: o.Fill.Inherit(in.Fill), Mark: o.Mark.Inherit(in.Mark),
		Title: o.Title.Inherit(in.Title), Detail: o.Detail.Inherit(in.Detail),
	}
}

// drawBorder draws the line around a box, with fill in it.
func (p *painter) drawBorder(scr uv.Screen, body uv.Rectangle, r image.Rectangle, b *lipgloss.Border, line uv.Style) {
	w, h := r.Dx(), r.Dy()
	for x := 1; x < w-1; x++ {
		p.Put(scr, body, r.Min.X+x, r.Min.Y, b.Top, 1, line)
		p.Put(scr, body, r.Min.X+x, r.Max.Y-1, b.Bottom, 1, line)
	}
	for y := 1; y < h-1; y++ {
		p.Put(scr, body, r.Min.X, r.Min.Y+y, b.Left, 1, line)
		p.Put(scr, body, r.Max.X-1, r.Min.Y+y, b.Right, 1, line)
	}
	p.Put(scr, body, r.Min.X, r.Min.Y, b.TopLeft, 1, line)
	p.Put(scr, body, r.Max.X-1, r.Min.Y, b.TopRight, 1, line)
	p.Put(scr, body, r.Min.X, r.Max.Y-1, b.BottomLeft, 1, line)
	p.Put(scr, body, r.Max.X-1, r.Max.Y-1, b.BottomRight, 1, line)
}

func (p *painter) drawItem(scr uv.Screen, body uv.Rectangle, i int, selected bool) {
	s := p.m.scene
	it := &s.items[i]
	if !it.rect.Overlaps(p.in) {
		return
	}
	r := it.rect.Sub(p.in.Min)
	in := p.st.ink(it.tone)
	if p.light.dims && !p.light.items[i] {
		in = p.st.Dim
	}
	if p.over.item == i {
		in = p.st.Hover.over(in)
	}
	if selected {
		if p.focused {
			in = p.st.Selected.over(in)
		} else {
			in = p.st.Blurred.over(in)
		}
	}
	fill, line, mark := cells.Style(in.Fill), cells.Style(in.Line), cells.Style(in.Mark)
	title, detail := cells.Style(in.Title), cells.Style(in.Detail)
	for _, st := range []*uv.Style{&line, &mark, &title, &detail} {
		if st.Attrs&uv.AttrReverse == 0 { // or it has a fill of its own
			*st = cells.Onto(*st, fill)
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p.Put(scr, body, x, y, " ", 1, fill)
		}
	}
	x, y, side := r.Min.X+1, r.Min.Y, 1
	if s.look == Boxed {
		b := &p.st.Border
		switch fold := it.group >= 0; {
		case fold && selected:
			b = &p.st.BorderFoldedOn
		case fold:
			b = &p.st.BorderFolded
		case selected:
			b = &p.st.BorderOn
		}
		p.drawBorder(scr, body, r, b, line)
		x, y, side = x+1, y+1, 2
	}
	end := r.Max.X - side
	if s.look == Boxed && it.detail != "" {
		p.Text(scr, body, x, y+1, end-x, it.detail, detail)
	}
	fold, glyph := it.before(p.st)
	marker := title
	marker.Underline = uv.UnderlineNone
	p.Text(scr, body, x, y, end-x, fold, marker)
	x += p.Method.StringWidth(fold)
	p.Text(scr, body, x, y, end-x, glyph, mark)
	x += p.Method.StringWidth(glyph)
	p.Text(scr, body, x, y, end-x, it.text, title)
	if it.more != "" {
		x += p.Method.StringWidth(it.text) + moreGap
		p.Text(scr, body, x, y, end-x, it.more, detail)
	}
}

// drawFrame draws the line around an open group.
func (p *painter) drawFrame(scr uv.Screen, body uv.Rectangle, i int) {
	f := &p.m.scene.frames[i]
	if !f.rect.Overlaps(p.in) {
		return
	}
	r := f.rect.Sub(p.in.Min)
	rounded := lipgloss.RoundedBorder()
	p.drawBorder(scr, body, r, &rounded, cells.Style(p.st.Frame))
	title := p.st.FrameTitle
	if p.over.frame == i {
		title = p.st.FrameHover
	}
	at := p.m.scene.title(f).Sub(p.in.Min)
	p.Put(scr, body, at.Min.X, at.Min.Y, " ", 1, uv.Style{})
	p.Put(scr, body, at.Max.X-1, at.Min.Y, " ", 1, uv.Style{})
	p.Text(scr, body, at.Min.X+1, at.Min.Y, at.Dx()-2, p.st.Unfolded+" "+f.text, cells.Style(title))
}

// drawLines draws the edges between layers.
func (p *painter) drawLines(scr uv.Screen, body uv.Rectangle) {
	w, h := p.in.Dx(), p.in.Dy()
	if n := w * h; cap(p.joints) < n {
		p.joints = make([]joint, n)
	} else {
		p.joints = p.joints[:n]
		clear(p.joints)
	}
	s := p.m.scene
	for _, lit := range []bool{false, true} {
		for i := range s.lines {
			if ln := &s.lines[i]; p.light.has(ln) == lit {
				for k := range ln.legs {
					p.trace(&ln.legs[k], lit)
				}
			}
		}
	}
	plain, on := cells.Style(p.edge()), cells.Style(p.st.EdgeOn)
	for i := range p.joints {
		j := &p.joints[i]
		if j.ways == 0 {
			continue
		}
		glyph, st := j.ways.Glyph(), plain
		if j.lit {
			if st = on; p.st.Heavy {
				glyph = j.ways.Heavy()
			}
		}
		p.Put(scr, body, i%w, i/w, glyph, 1, st)
	}
	for _, lit := range []bool{false, true} {
		for i := range s.lines {
			ln := &s.lines[i]
			if ln.arrow == "" || p.light.has(ln) != lit || !ln.tip.In(p.in) {
				continue
			}
			st := plain
			if lit {
				st = on
			}
			at := ln.tip.Sub(p.in.Min)
			p.Put(scr, body, at.X, at.Y, ln.arrow, 1, st)
		}
	}
}

// edge returns the style of edges that aren't lit.
func (p *painter) edge() lipgloss.Style {
	if p.light.dims {
		return p.st.EdgeDim
	}
	return p.st.Edge
}

// trace adds a leg to the joints.
func (p *painter) trace(g *leg, lit bool) {
	x0, y0, x1, y1 := g.from.along, g.from.across, g.to.along, g.to.across
	before, after, between := wires.Left, wires.Right, wires.Across
	if x0 == x1 && y0 != y1 {
		before, after, between = wires.Up, wires.Down, wires.Along
	} else if x0 == x1 {
		if p.m.scene.flow == Down { // one cell, on its way down
			between = wires.Along
		}
		p.join(x0, y0, between, g.net, lit)
		return
	}
	if x1 < x0 || y1 < y0 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	dx, dy := min(x1-x0, 1), min(y1-y0, 1)
	if y0 == y1 && (y0 < p.in.Min.Y || y0 >= p.in.Max.Y) || x0 == x1 && (x0 < p.in.Min.X || x0 >= p.in.Max.X) {
		return
	}
	n := max(x1-x0, y1-y0)
	first := max(0, (p.in.Min.X-x0)*dx, (p.in.Min.Y-y0)*dy)
	last := min(n, (p.in.Max.X-1-x0)*dx+n*dy, (p.in.Max.Y-1-y0)*dy+n*dx)
	for i := first; i <= last; i++ {
		ways := between
		switch i {
		case 0:
			ways = after
		case n:
			ways = before
		}
		p.join(x0+i*dx, y0+i*dy, ways, g.net, lit)
	}
}

// join adds to a cell of the lines. Where one goes over another, they aren't joined.
func (p *painter) join(x, y int, ways wires.Ways, net int, lit bool) {
	if !image.Pt(x, y).In(p.in) {
		return
	}
	j := &p.joints[(y-p.in.Min.Y)*p.in.Dx()+x-p.in.Min.X]
	straight := func(w wires.Ways) bool { return w == wires.Across || w == wires.Along }
	n := int32(net) //nolint:gosec // there are never that many.
	switch {
	case j.ways == 0 || j.ways == ways:
	case lit && !j.lit: // all of a lit line can be followed, and the others end at it
		*j = joint{}
	case j.net == n:
	case straight(j.ways) && straight(ways):
		if ways == wires.Along {
			*j = joint{ways: ways, lit: lit, net: n}
		}
		return
	}
	j.ways |= ways
	j.lit = j.lit || lit
	j.net = n
}

// drawStraight draws the edges of a graph that's [Free], from the middle of one node to that of
// another.
func (p *painter) drawStraight(scr uv.Screen, body uv.Rectangle) {
	if p.canvas == nil {
		p.canvas = chart.NewCanvas(p.in.Dx(), p.in.Dy(), chart.Braille)
	}
	p.canvas.Reset(p.in.Dx(), p.in.Dy(), chart.Braille)
	across, down := chart.Braille.Dots()
	s := p.m.scene
	mid := func(i int) (x, y float64) {
		r := s.items[i].rect.Sub(p.in.Min)
		return float64((r.Min.X+r.Max.X)*across) / 2, float64((r.Min.Y+r.Max.Y)*down) / 2
	}
	for _, lit := range []bool{false, true} {
		pen := chart.Pen{Color: ink(p.edge()), Dash: chart.Dotted}
		if lit {
			if pen.Color = ink(p.st.EdgeOn); p.st.Heavy {
				pen.Dash = chart.Solid
			}
		}
		for i := range s.lines {
			if ln := &s.lines[i]; p.light.has(ln) == lit {
				x0, y0 := mid(ln.a)
				x1, y1 := mid(ln.b)
				p.canvas.Line(x0, y0, x1, y1, pen)
			}
		}
	}
	p.canvas.Draw(scr, body)
	on := cells.Style(p.st.EdgeOn)
	for i := range s.lines {
		if ln := &s.lines[i]; p.light.has(ln) {
			if at, arrow, ok := tipOf(s.items[ln.a].rect, s.items[ln.b].rect); ok {
				at = at.Sub(p.in.Min)
				p.Put(scr, body, at.X, at.Y, arrow, 1, on)
			}
		}
	}
}

// ink returns the color of a style, or nil for none.
func ink(st lipgloss.Style) color.Color { return cells.Style(st).Fg }

// tipOf returns where a straight line between the middles of two boxes gets to the second, and
// the arrow for that. It reports false if there's no room for one.
func tipOf(a, b image.Rectangle) (at image.Point, arrow string, ok bool) {
	x0, y0 := float64(a.Min.X+a.Max.X)/2, float64(a.Min.Y+a.Max.Y)/2
	x1, y1 := float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2
	dx, dy := x1-x0, y1-y0
	// How far before the middle of b it gets into the cells around it.
	tx, ty := math.Inf(1), math.Inf(1)
	if dx != 0 {
		tx = (float64(b.Dx())/2 + 0.5) / math.Abs(dx)
	}
	if dy != 0 {
		ty = (float64(b.Dy())/2 + 0.5) / math.Abs(dy)
	}
	t := min(tx, ty)
	if t >= 1 {
		return at, "", false
	}
	at = image.Pt(int(math.Floor(x1-dx*t)), int(math.Floor(y1-dy*t)))
	switch {
	case at.In(a) || at.In(b):
		return at, "", false
	case tx <= ty && dx > 0:
		arrow = "▸"
	case tx <= ty:
		arrow = "◂"
	case dy > 0:
		arrow = "▾"
	default:
		arrow = "▴"
	}
	return at, arrow, true
}

// drawLegend says what the glyphs mean.
func (p *painter) drawLegend(scr uv.Screen, area uv.Rectangle) {
	var has [len(statusNames)]bool
	folds := false
	for i := range p.m.scene.items {
		it := &p.m.scene.items[i]
		if int(it.status) < len(has) {
			has[it.status] = true
		}
		folds = folds || it.group >= 0
	}
	text := cells.Style(p.st.Legend)
	x := 0
	entry := func(glyph, name string, mark uv.Style) {
		w := p.Method.StringWidth(glyph)
		if glyph == "" || x+w+1+len(name) > p.w {
			return
		}
		p.Text(scr, area, x, p.body.Max.Y, w, glyph, mark)
		p.Text(scr, area, x+w+1, p.body.Max.Y, len(name), name, text)
		x += w + 1 + len(name) + 3
	}
	for _, s := range Statuses() {
		if has[s] {
			mark := cells.Style(p.st.ink(s.Tone()).Mark)
			mark.Bg = nil
			entry(p.st.Glyphs[s], s.String(), mark)
		}
	}
	if folds {
		entry(p.st.Folded, "folded", text)
	}
}
