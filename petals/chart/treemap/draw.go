// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"image"
	"image/color"
	"math"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/cells"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// painter draws a frame.
type painter struct {
	m       *Model
	st      *Styles
	f       *frame
	look    Look
	size    image.Point // of the map, in cells
	cur     int         // the tile with the cursor, or -1
	over    int         // the one under the pointer, or -1
	focused bool
	method  ansi.Method

	mixes        bool
	dark, bright color.Color // Page and Glow, by which of them is which
	light        []float32

	scr  uv.Screen
	at   image.Point
	cell uv.Cell // one for all, because it escapes
}

// ink is how a tile is drawn.
type ink struct {
	ready bool
	// full is where it's filled and dry where it's not, over its level.
	full, dry uv.Style
	fill, air color.Color // of those, if they have one
	// lit are fill and air in every light, for [Cushion].
	lit    [2]shading
	filled bool // dry is a fill too
	line   uv.Style
	// from and to are the rows of its label, with [Model.Gauge].
	from, to int
}

// Measure implements [bloom.Measurer].
func (p *painter) Measure(bloom.Size) bloom.Size { return bloom.Size{W: p.size.X, H: p.size.Y} }

// Draw implements [uv.Drawable].
func (p *painter) Draw(scr uv.Screen, area uv.Rectangle) {
	p.scr, p.at = scr, area.Min
	if len(p.f.shown) < 2 {
		p.empty()
		return
	}
	d := &p.m.drawn
	d.inks = append(d.inks[:0], make([]ink, len(p.f.shown))...)
	switch p.look {
	case Lines:
		p.lines()
	case Boxes:
		p.boxes()
	case Cushion, Compact:
		p.pixels()
	case shaded:
		p.shades()
	case Filled, Soft:
		p.fills()
	}
	p.labels()
}

// put draws a cell of the map.
func (p *painter) put(x, y int, glyph string, width int, st uv.Style) {
	if x < 0 || y < 0 || x+width > p.size.X || y >= p.size.Y {
		return
	}
	p.cell = uv.Cell{Content: glyph, Width: width, Style: st}
	p.scr.SetCell(p.at.X+x, p.at.Y+y, &p.cell)
}

// paint returns the color of tile i.
func (p *painter) paint(i int) Paint {
	st, s := p.st, &p.f.shown[i]
	switch {
	case s.rest > 0:
		return st.Rest
	case s.tone != style.Neutral && int(s.tone) < len(st.Tones):
		return st.Tones[s.tone]
	case i == s.first || len(st.Branches) == 0:
		return st.Rest
	case p.m.coloring == ByValue && st.Ramp != nil:
		return st.Ramp(min(s.value/max(p.f.most, math.SmallestNonzeroFloat64), 1))
	case p.m.coloring == ByRatio && st.Ramp != nil:
		return st.Ramp(s.ratio)
	}
	n := 0
	if s.depth > 1 {
		n = s.color
	}
	return st.shade(st.Branches[p.f.shown[s.first+s.top].color%len(st.Branches)], n)
}

// ink returns how tile i is drawn.
func (p *painter) ink(i int) *ink {
	k := &p.m.drawn.inks[i]
	if k.ready {
		return k
	}
	pt := p.paint(i)
	k.ready, k.line = true, cells.Style(pt.Line)
	solid, soft := cells.Style(pt.Solid), cells.Style(pt.Soft)
	switch p.look {
	case Lines, Boxes:
		k.full = solid
		if p.mixes {
			k.full = soft
		}
	case Soft:
		k.full, k.dry = soft, k.line
	case Filled, Cushion, Compact, shaded:
		k.full, k.dry = solid, k.line
		if p.mixes {
			k.dry, k.filled = soft, true
		}
	}
	k.fill = fillOf(k.full)
	if k.filled {
		k.air = fillOf(k.dry)
	}
	if p.look == Lines || p.look == Boxes {
		k.air = fillOf(p.behind(i))
	}
	if p.m.gauge && p.m.label == nil && p.look != Cushion && p.look != Compact {
		if l, _ := p.labelOf(i); l.rows > 0 {
			k.from, k.to = l.y, l.y+l.rows
		}
	}
	if i == p.over && p.mixes {
		k.fill = p.lighter(&k.full, k.fill)
		if k.filled {
			k.air = p.lighter(&k.dry, k.air)
		}
	}
	k.lit[0] = p.shading(k.fill)
	if p.m.gauge {
		k.lit[1] = p.shading(k.air)
	}
	return k
}

// shading is a color with less and with more light on it.
type shading struct{ dim, bright blend.Steps }

// shading returns c in every light, or none if it can't be mixed.
func (p *painter) shading(c color.Color) (s shading) {
	if p.look == Cushion && p.mixes && blend.Mixable(c) {
		s = shading{blend.Between(p.dark, c), blend.Between(c, p.bright)}
	}
	return s
}

// lighter lights up the fill of st, whose color is c.
func (p *painter) lighter(st *uv.Style, c color.Color) color.Color {
	if !blend.Mixable(c) {
		return c
	}
	c = blend.Mix(c, p.st.Glow, 0.14)
	if st.Attrs&uv.AttrReverse != 0 {
		st.Fg = c
	} else {
		st.Bg = c
	}
	return c
}

// fillOf returns the color that st fills a cell with, or nil.
func fillOf(st uv.Style) color.Color {
	if st.Attrs&uv.AttrReverse != 0 {
		return st.Fg
	}
	return st.Bg
}

// level returns how many eighths of the cells at y tile i fills, from 0 to 8.
func (p *painter) level(i, y int) int {
	s := &p.f.shown[i]
	if !p.m.gauge || i == s.first || s.branch && !s.pick {
		return 8
	}
	r := p.f.cells(s.r)
	if p.f.lines || p.look == Boxes {
		r = r.Inset(1)
	}
	n := min(max(int(math.Round(s.ratio*float64(8*r.Dy())))-8*(r.Max.Y-1-y), 0), 8)
	if k := p.ink(i); y >= k.from && y < k.to {
		n = 8 * one(n >= 4) // a level halfway up text would be hard to read
	}
	return n
}

// eighths are the glyphs of a cell that's filled from the bottom.
var eighths = [...]string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", " "}

// inside draws what a cell in tile i is filled with, if it is.
func (p *painter) inside(i, x, y int) {
	k := p.ink(i)
	switch n := p.level(i, y); {
	case n == 8:
		p.put(x, y, " ", 1, k.full)
	case n > 0:
		st := uv.Style{Fg: k.fill, Bg: k.air, Attrs: k.full.Attrs & uv.AttrFaint}
		p.put(x, y, eighths[n], 1, st)
	case k.filled:
		p.put(x, y, " ", 1, k.dry)
	}
}

// fills draws the tiles of [Filled] and [Soft], an eighth of a cell apart.
func (p *painter) fills() {
	f := p.f
	for y := range f.h {
		for x := range f.w {
			i := f.owner(x, y)
			if i < 0 || !p.solid(i) {
				continue
			}
			if p.small(i) {
				p.put(x, y, " ", 1, cells.Style(p.st.CursorSmall))
				continue
			}
			k, n := p.ink(i), p.level(i, y)
			fill, dry := k.fill, false
			if n < 4 {
				fill, dry = k.air, !k.filled
			}
			// The glyph is where there's no fill: reverse video draws it in the color
			// of what's behind the map, whichever that is.
			gap := uv.Style{Fg: fill, Attrs: uv.AttrReverse | k.full.Attrs&uv.AttrFaint}
			switch {
			case dry || n > 0 && n < 8:
				p.inside(i, x, y)
			case x > 0 && f.owner(x-1, y) != i:
				p.put(x, y, "▏", 1, gap)
			case y+1 < f.h && f.owner(x, y+1) != i && f.owner(x, y-1) == i:
				p.put(x, y, "▁", 1, gap)
			default:
				p.inside(i, x, y)
			}
		}
	}
	p.outline()
}

// solid reports whether tile i is filled, rather than only what's in it.
func (p *painter) solid(i int) bool {
	s := &p.f.shown[i]
	return i != s.first && (!s.branch || s.pick)
}

// small reports whether tile i has the cursor, and no room for a line around it.
func (p *painter) small(i int) bool {
	r := p.f.shown[i].r
	return i == p.cur && (r.Dx() < 4 || r.Dy() < 3)
}

// outline draws a line inside the edges of the tile with the cursor.
func (p *painter) outline() {
	if p.cur < 0 || p.small(p.cur) {
		return
	}
	f, i := p.f, p.cur
	is := func(x, y int) bool { return f.owner(x, y) == i }
	// Two cells are joined if they're both at one edge.
	across := func(x, y int) bool {
		return is(x, y) && is(x+1, y) && (!is(x, y-1) || !is(x+1, y-1) || !is(x, y+1) || !is(x+1, y+1))
	}
	down := func(x, y int) bool {
		return is(x, y) && is(x, y+1) && (!is(x-1, y) || !is(x-1, y+1) || !is(x+1, y) || !is(x+1, y+1))
	}
	weight := 1
	if p.focused {
		weight = 2
	}
	r := f.shown[i].r
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			g := joint(weight*one(down(x, y-1)), weight*one(across(x, y)), weight*one(down(x, y)), weight*one(across(x-1, y)))
			if !is(x, y) || g == " " {
				continue
			}
			st := p.under(i, x, y).style
			if p.look == shaded {
				st = cells.Style(p.cursorStyle())
			}
			if p.focused {
				st.Attrs |= uv.AttrBold
			}
			p.put(x, y, g, 1, st)
		}
	}
}

func one(b bool) int {
	if b {
		return 1
	}
	return 0
}

// joints are the glyphs where lines meet, by whether there's one up, right, down and
// left of it, each in that order from 0 for none to 2 for a heavy one.
var joints = [...]rune{
	' ', '╴', '╸', '╷', '┐', '┑', '╻', '┒', '┓', '╶', '─', '╾', '┌', '┬', '┭', '┎', '┰', '┱', '╺', '╼', '━', '┍', '┮', '┯', '┏', '┲', '┳',
	'╵', '┘', '┙', '│', '┤', '┥', '╽', '┧', '┪', '└', '┴', '┵', '├', '┼', '┽', '┟', '╁', '╅', '┕', '┶', '┷', '┝', '┾', '┿', '┢', '╆', '╈',
	'╹', '┚', '┛', '╿', '┦', '┩', '┃', '┨', '┫', '┖', '┸', '┹', '┞', '╀', '╃', '┠', '╂', '╉', '┗', '┺', '┻', '┡', '╄', '╇', '┣', '╊', '╋',
}

// jointGlyphs are joints as strings, so that none is made to draw one.
var jointGlyphs = func() (out [len(joints)]string) {
	for i, r := range joints {
		out[i] = string(r)
	}
	return out
}()

func joint(up, right, down, left int) string { return jointGlyphs[up*27+right*9+down*3+left] }

// round returns glyph with its corner rounded, if it's one that can be.
func round(glyph string) string {
	switch glyph {
	case "┌":
		return "╭"
	case "┐":
		return "╮"
	case "└":
		return "╰"
	case "┘":
		return "╯"
	}
	return glyph
}

// cursorStyle draws the lines around the cursor.
func (p *painter) cursorStyle() lipgloss.Style {
	if p.focused {
		return p.st.Cursor
	}
	return p.st.CursorBlurred
}

// heavy is the border of the box with the cursor.
var heavy = lipgloss.ThickBorder()

// lines draws the lines that the tiles of [Lines] share, and what's inside them.
func (p *painter) lines() {
	f := p.f
	const outside = -2
	own := func(x, y int) int {
		if x < 0 || y < 0 || x >= f.w || y >= f.h {
			return outside
		}
		return int(f.own[y*f.w+x])
	}
	deep := false
	for i := range f.shown {
		deep = deep || f.shown[i].depth > 1
	}
	top := func(i int) int {
		if i < 0 {
			return i
		}
		return f.shown[i].first + f.shown[i].top
	}
	weight := func(a, b int) int {
		switch {
		case a == b:
			return 0
		case p.cur >= 0 && (a == p.cur || b == p.cur):
			return 1 + one(p.focused || deep)
		case deep && a != outside && b != outside && top(a) != top(b):
			return 2
		}
		return 1
	}
	frame, cursor := cells.Style(p.st.Frame), cells.Style(p.cursorStyle())
	for y := range p.size.Y {
		for x := range p.size.X {
			nw, ne, sw, se := own(x-1, y-1), own(x, y-1), own(x-1, y), own(x, y)
			if nw == ne && ne == sw && sw == se {
				p.interior(se, x, y)
				continue
			}
			g := joint(weight(nw, ne), weight(ne, se), weight(sw, se), weight(nw, sw))
			if p.st.Round {
				g = round(g)
			}
			st := frame
			switch at := p.cur; {
			case at >= 0 && (nw == at || ne == at || sw == at || se == at):
				st = cursor
			case nw == outside || ne == outside || sw == outside || se <= outside:
			case se >= 0 && se != f.shown[se].first:
				st = p.ink(se).line
			}
			p.put(x, y, g, 1, st)
		}
	}
}

// interior draws a cell with no line in it, of a look with nothing in its tiles.
func (p *painter) interior(i, x, y int) {
	if i < 0 || !p.solid(i) {
		return
	}
	switch behind := p.behind(i); {
	case p.m.gauge && p.level(i, y) > 0:
		p.inside(i, x, y)
	case behind.Bg != nil || behind.Attrs != 0:
		p.put(x, y, " ", 1, behind)
	}
}

// behind returns what's behind the text of tile i with [Lines] and [Boxes]. It has no
// background and isn't reversed if there's nothing.
func (p *painter) behind(i int) uv.Style {
	var st uv.Style
	switch {
	case i == p.cur && p.focused:
		st = cells.Style(p.st.CursorFill)
	case i == p.over:
		st = cells.Style(p.st.Hover)
	}
	if st.Bg == nil && st.Attrs&uv.AttrReverse == 0 {
		return uv.Style{}
	}
	return st
}

// boxes draws the tiles of [Boxes].
func (p *painter) boxes() {
	b := &p.st.Border
	for i := range p.f.shown {
		s := &p.f.shown[i]
		r := s.r
		if r.Dx() < 2 || r.Dy() < 2 || i == s.first {
			continue
		}
		st := p.ink(i).line
		border := b
		if i == p.cur {
			st = cells.Style(p.cursorStyle())
			if p.focused {
				border = &heavy
			}
		}
		edge := func(x, y int, glyph string) {
			if p.f.owner(x, y) == i {
				p.put(x, y, glyph, 1, st)
			}
		}
		for x := r.Min.X + 1; x < r.Max.X-1; x++ {
			edge(x, r.Min.Y, border.Top)
			edge(x, r.Max.Y-1, border.Bottom)
		}
		for y := r.Min.Y + 1; y < r.Max.Y-1; y++ {
			edge(r.Min.X, y, border.Left)
			edge(r.Max.X-1, y, border.Right)
			for x := r.Min.X + 1; x < r.Max.X-1; x++ {
				if p.f.owner(x, y) == i {
					p.interior(i, x, y)
				}
			}
		}
		edge(r.Min.X, r.Min.Y, border.TopLeft)
		edge(r.Max.X-1, r.Min.Y, border.TopRight)
		edge(r.Min.X, r.Max.Y-1, border.BottomLeft)
		edge(r.Max.X-1, r.Max.Y-1, border.BottomRight)
	}
}

// flat is how much light falls on a place that doesn't rise.
var flat = float32(sun[2])

// pixel returns the color of half a cell of tile i, or nil for none. The light on it is
// kept between least and most, where 1 is that on a flat one.
func (p *painter) pixel(i, x, y int, least, most float64) color.Color {
	if i < 0 || !p.solid(i) {
		return nil
	}
	k := p.ink(i)
	c, lit := k.fill, &k.lit[0]
	if s := &p.f.shown[i]; p.m.gauge && float64(s.r.Max.Y-y) > math.Round(s.ratio*float64(s.r.Dy())) {
		c, lit = k.air, &k.lit[1]
	}
	if i == p.cur && (p.f.owner(x-1, y) != i || p.f.owner(x+1, y) != i || p.f.owner(x, y-1) != i || p.f.owner(x, y+1) != i) {
		if !p.mixes {
			return nil
		}
		if p.focused {
			return p.st.Glow
		}
		return blend.Mix(c, p.st.Glow, 0.6)
	}
	if p.light == nil || lit.dim == nil {
		return c
	}
	l := min(max(float64(p.light[y*p.f.w+x]/flat), least), most)
	if l < 1 {
		return lit.dim.At(0.3 + 0.7*l)
	}
	return lit.bright.At(3 * (l - 1))
}

// brightest is more light than falls on any place.
const brightest = 2

// pixels draws the tiles of [Cushion] and [Compact], two rows to a cell.
func (p *painter) pixels() {
	f := p.f
	if p.look == Cushion {
		p.light = f.shine()
	}
	for y := range p.size.Y {
		for x := range f.w {
			a, b := p.pixel(f.owner(x, 2*y), x, 2*y, 0, brightest), p.pixel(f.owner(x, 2*y+1), x, 2*y+1, 0, brightest)
			switch {
			case a == nil && b == nil:
			case a == nil:
				p.put(x, y, "▄", 1, uv.Style{Fg: b})
			case b == nil:
				p.put(x, y, "▀", 1, uv.Style{Fg: a})
			case blend.Same(a, b):
				p.put(x, y, " ", 1, uv.Style{Bg: a})
			default:
				p.put(x, y, "▀", 1, uv.Style{Fg: a, Bg: b})
			}
		}
	}
}

// shades draws the tiles of [Cushion] in the glyphs for four shades.
func (p *painter) shades() {
	f := p.f
	p.light = f.shine()
	for y := range f.h {
		for x := range f.w {
			i := f.owner(x, y)
			if i < 0 || !p.solid(i) || p.level(i, y) < 4 {
				continue
			}
			if p.small(i) {
				p.put(x, y, " ", 1, cells.Style(p.st.CursorSmall))
				continue
			}
			g := "░"
			switch l := p.light[y*f.w+x] / flat; {
			case l > 1.06:
				g = "█"
			case l > 0.92:
				g = "▓"
			case l > 0.72:
				g = "▒"
			}
			p.put(x, y, g, 1, p.ink(i).line)
		}
	}
	p.outline()
}
