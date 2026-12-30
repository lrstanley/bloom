// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package treemap

import (
	"image"
	"strconv"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/cells"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

const ellipsis = "…"

// least is how many columns a name that's cut takes, so that it's still of use.
const least = 4

// text is what's on a tile. The name of the rest has a short form too.
type text struct {
	name, short, value    string
	nameW, shortW, valueW int
}

// textOf returns what's on tile i of s.
func (m *Model) textOf(s *scene, i int, method ansi.Method) *text {
	if s.texts == nil {
		s.texts = make([]text, len(s.tiles))
	}
	t := &s.texts[i]
	if t.name != "" || t.value != "" {
		return t
	}
	switch o := &s.tiles[i]; {
	case o.rest > 0:
		t.name, t.short = strconv.Itoa(o.rest)+" more", "+"+strconv.Itoa(o.rest)
	default:
		t.name = canvas.Sanitize(o.of.Text)
		if t.name == "" {
			t.name = canvas.Sanitize(o.key)
		}
		if i == 0 && len(s.skips) > 0 {
			t.name += " › " + strconv.Itoa(s.left) + " more"
		}
	}
	t.value = m.format(s.tiles[i].value)
	t.nameW, t.shortW, t.valueW = method.StringWidth(t.name), method.StringWidth(t.short), method.StringWidth(t.value)
	return t
}

// label is how what's on a tile fits: in one row or two, with or without the value.
type label struct {
	at          image.Rectangle // the room for it, in cells
	y           int             // the first row
	rows        int             // or 0 if nothing is shown
	name        string
	nameW       int // the room for the name, which is cut to it
	value       bool
	cut, center bool
}

// labelOf returns how what's on tile i fits.
func (p *painter) labelOf(i int) (label, *text) {
	l, t := p.fit(i)
	if l.y = l.at.Min.Y; l.center {
		l.y += (l.at.Dy() - l.rows) / 2
	}
	return l, t
}

func (p *painter) fit(i int) (l label, t *text) {
	s := &p.f.shown[i]
	t = p.m.textOf(s.of, s.index, p.method)
	l.at, l.center = p.room(i)
	l.name, l.nameW = t.name, t.nameW
	if p.look == Boxes {
		// The name is in the border, and the value inside.
		w := s.r.Dx() - 4
		if s.short(t, w) {
			l.name, l.nameW = t.short, t.shortW
		}
		if l.nameW > w {
			l.nameW, l.cut = w, true
			if w < least {
				l.nameW = 0
			}
		}
		if l.value = l.at.Dy() > 0 && t.valueW <= l.at.Dx(); l.value {
			l.rows = 1
		}
		l.cut = l.cut || !l.value
		return l, t
	}
	w, h := l.at.Dx(), l.at.Dy()
	if w <= 0 || h <= 0 {
		l.cut = true
		return l, t
	}
	if s.short(t, w) {
		l.name, l.nameW = t.short, t.shortW
	}
	const gap = 1
	switch {
	case p.look == Compact:
		l.rows, l.value = 1, h == 1 && l.nameW+gap+t.valueW <= w
		if l.nameW > w {
			l.rows = 0
		}
		l.cut = !l.value
	case h >= 2 && l.nameW <= w && t.valueW <= w:
		l.rows, l.value = 2, true
	case l.nameW+gap+t.valueW <= w:
		l.rows, l.value = 1, true
	case l.nameW <= w:
		l.rows, l.cut = 1, true
	case w >= least:
		l.rows, l.nameW, l.cut = 1, w, true
		if h >= 2 && t.valueW <= w {
			l.rows, l.value = 2, true
		}
	default:
		l.cut = true
	}
	return l, t
}

// short reports whether a tile with room for w shows the short form of its name.
func (s *shown) short(t *text, w int) bool { return t.short != "" && t.nameW > w && t.shortW <= w }

// room returns the cells of tile i that its label can take, and whether it goes in the
// middle of them.
func (p *painter) room(i int) (image.Rectangle, bool) {
	s := &p.f.shown[i]
	if s.pieces != nil {
		return p.f.widest(i), true
	}
	r := p.f.cells(s.r)
	switch p.look {
	case Lines, Boxes:
		return r.Inset(1), true
	case Cushion, Compact, shaded:
		if r.Dx() > 4 {
			r.Min.X, r.Max.X = r.Min.X+1, r.Max.X-1
		}
		if r.Dy() > 3 {
			r.Min.Y, r.Max.Y = r.Min.Y+1, r.Max.Y-1
		}
		return r, true
	case Filled, Soft:
	}
	// Leave the edges of a fill to the line of the cursor, if it has room for one.
	r.Min.X++
	if r.Dx() > 3 {
		r.Max.X--
	}
	switch r.Dy() {
	case 0, 1:
	case 2:
		r.Max.Y-- // the last has the line below it
	default:
		r.Min.Y, r.Max.Y = r.Min.Y+1, r.Max.Y-1
	}
	return r, false
}

// widest returns the room for a label in a tile of any shape: the widest part of one row
// of it, or of two if they're nearly as wide.
func (f *frame) widest(i int) image.Rectangle {
	r := f.cells(f.shown[i].r)
	var best, before image.Rectangle
	worth := func(r image.Rectangle) int { return r.Dx() * (2 + r.Dy()) }
	for y := r.Min.Y; y <= r.Max.Y; y++ {
		var row image.Rectangle
		for x := r.Min.X; x <= r.Max.X; x++ {
			if from := x; f.has(x, y, i) {
				for f.has(x+1, y, i) {
					x++
				}
				if x+1-from > row.Dx() {
					row = image.Rect(from, y, x+1, y+1)
				}
			}
		}
		if worth(row) > worth(best) {
			best = row
		}
		both := image.Rectangle{
			Min: image.Pt(max(row.Min.X, before.Min.X), y-1), Max: image.Pt(min(row.Max.X, before.Max.X), y+1),
		}
		if row.Dx() > 0 && before.Dx() > 0 && both.Dx() > 0 && worth(both) > worth(best) {
			best = both
		}
		before = row
	}
	if best.Dx() > 4 && !f.lines {
		best.Min.X, best.Max.X = best.Min.X+1, best.Max.X-1
	}
	return best
}

// labels draws the names and the values.
func (p *painter) labels() {
	for i := range p.f.shown {
		s := &p.f.shown[i]
		switch {
		case i == s.first:
			if s.head {
				p.title(i)
			}
		case s.branch && !s.pick:
			if s.head {
				p.header(i)
			}
		default:
			p.labelTile(i)
		}
	}
}

// labelTile draws what's on tile i, which has no others in it.
func (p *painter) labelTile(i int) {
	s := &p.f.shown[i]
	l, t := p.labelOf(i)
	if p.look == Boxes && l.nameW > 0 {
		p.boxName(i, l.name, l.nameW)
	}
	if p.m.label != nil {
		if r, center := p.room(i); r.Dx() > 0 && r.Dy() > 0 {
			if c := p.customOf(s, r.Size()); c.text != "" {
				p.custom(i, c, r, center)
				return
			}
		}
	}
	if l.rows == 0 {
		return
	}
	r := l.at
	start := func(w int) int {
		if l.center {
			return r.Min.X + (r.Dx()-w)/2
		}
		return r.Min.X
	}
	y := l.y
	switch {
	case p.look == Boxes:
		p.write(i, start(t.valueW), y, t.value, t.valueW, false)
	case l.rows == 2:
		p.write(i, start(l.nameW), y, l.name, l.nameW, true)
		p.write(i, start(t.valueW), y+1, t.value, t.valueW, false)
	case l.value:
		x := start(l.nameW + 1 + t.valueW)
		p.write(i, x, y, l.name+" ", l.nameW+1, true)
		p.write(i, x+l.nameW+1, y, t.value, t.valueW, false)
	default:
		p.write(i, start(l.nameW), y, l.name, l.nameW, true)
	}
}

// boxName draws the name of tile i in the border of its box.
func (p *painter) boxName(i int, name string, w int) {
	s := &p.f.shown[i]
	st := cells.Style(p.st.Name)
	if s.branch {
		st = p.ink(i).line
		st.Attrs |= uv.AttrBold
	}
	if i == p.cur {
		st = cells.Style(p.cursorStyle())
	}
	x := s.r.Min.X + 1
	on := func(x int) bool { return p.f.owner(x, s.r.Min.Y) == i }
	if !on(x) || !on(x+w+1) {
		return
	}
	p.put(x, s.r.Min.Y, " ", 1, uv.Style{})
	p.line(x+1, s.r.Min.Y, name, w, st)
	p.put(x+w+1, s.r.Min.Y, " ", 1, uv.Style{})
}

// title draws the name and the value of the item zoomed into, at the top.
func (p *painter) title(i int) {
	s := &p.f.shown[i]
	if p.f.owner(s.r.Min.X, s.r.Min.Y) != i {
		return // that of the other scene is over it
	}
	t := p.m.textOf(s.of, s.index, p.method)
	r := p.f.cells(s.r)
	y, x, end := r.Min.Y, r.Min.X, r.Max.X
	pad := p.f.lines
	if pad {
		x, end = x+2, end-2
	} else {
		x++
	}
	back := ""
	if len(s.of.view) > 0 || len(s.of.skips) > 0 {
		back = p.st.Back
	}
	backW := p.method.StringWidth(back)
	w := end - x - backW
	if pad {
		w -= 2
	}
	if w < 3 {
		return
	}
	name := min(t.nameW, w)
	if pad {
		p.put(x, y, " ", 1, uv.Style{})
		x++
	}
	title := cells.Style(p.st.Title)
	if i == p.over && backW > 0 {
		title.Underline = uv.UnderlineSingle
	}
	p.line(x, y, back, backW, cells.Style(p.st.Value))
	x += backW
	p.line(x, y, t.name, name, title)
	x += name
	if gap := 2; name+gap+t.valueW <= w {
		p.put(x, y, " ", 1, uv.Style{})
		p.put(x+1, y, " ", 1, uv.Style{})
		p.line(x+gap, y, t.value, t.valueW, cells.Style(p.st.Value))
		x += gap + t.valueW
	}
	if pad {
		p.put(x, y, " ", 1, uv.Style{})
	}
}

// header draws the name of tile i, which has others in it, at its top.
func (p *painter) header(i int) {
	s := &p.f.shown[i]
	t := p.m.textOf(s.of, s.index, p.method)
	if p.look == Boxes {
		if w := min(t.nameW, s.r.Dx()-4); w > 0 {
			p.boxName(i, t.name, w)
		}
		return
	}
	r := p.f.cells(s.r)
	x, end := r.Min.X, r.Max.X
	if p.f.lines {
		x, end = x+1, end-1
	} else {
		x++
	}
	w := end - x
	if p.f.lines {
		w -= 2
	}
	if w < min(least, t.nameW) || p.f.owner(x, r.Min.Y) != i || p.f.owner(end-1-one(p.f.lines), r.Min.Y) != i {
		return // something is over it, on its way
	}
	st := p.ink(i).line
	st.Attrs |= uv.AttrBold
	if i == p.over {
		st.Underline = uv.UnderlineSingle
	}
	name := min(t.nameW, w)
	if p.f.lines {
		p.put(x, r.Min.Y, " ", 1, uv.Style{})
		x++
	}
	p.line(x, r.Min.Y, t.name, name, st)
	x += name
	if name+1+t.valueW <= w {
		p.put(x, r.Min.Y, " ", 1, uv.Style{})
		p.line(x+1, r.Min.Y, t.value, t.valueW, cells.Style(p.st.Value))
		x += 1 + t.valueW
	}
	if p.f.lines {
		p.put(x, r.Min.Y, " ", 1, uv.Style{})
	}
}

// line draws s in w columns, cut to them.
func (p *painter) line(x, y int, s string, w int, st uv.Style) {
	p.each(s, w, func(at int, glyph string, width int) { p.put(x+at, y, glyph, width, st) })
}

// each calls fn for what's in s, cut to w columns.
func (p *painter) each(s string, w int, fn func(at int, glyph string, width int)) {
	fits := p.method.StringWidth(s) <= w
	for at := 0; s != "" && at < w; {
		glyph, width := ansi.FirstGraphemeCluster(s, p.method)
		s = s[len(glyph):]
		if !fits && at+width >= w {
			fn(at, ellipsis, 1)
			return
		}
		if width > 0 {
			fn(at, glyph, width)
		}
		at += width
	}
}

// write draws s on tile i in w columns. Where the tile isn't, for example because
// another is over it on its way, neither is the text.
func (p *painter) write(i, x, y int, s string, w int, name bool) {
	p.each(s, w, func(at int, glyph string, width int) {
		if !p.f.has(x+at, y, i) || width > 1 && !p.f.has(x+at+width-1, y, i) {
			return
		}
		p.put(x+at, y, glyph, width, p.written(i, x+at, y, name))
	})
}

// written returns the style of text in a cell of tile i.
func (p *painter) written(i, x, y int, name bool) uv.Style {
	u := p.under(i, x, y)
	st := u.style
	if !u.filled {
		own := cells.Style(p.st.Value)
		if name {
			own = cells.Style(p.st.Name)
		}
		if u.style.Attrs&uv.AttrReverse == 0 {
			own.Bg = u.style.Bg
			st = own
		}
	}
	st.Attrs &^= uv.AttrBold
	if name {
		st.Attrs |= uv.AttrBold
		if i == p.over && (!p.mixes || p.look == Lines || p.look == Boxes) {
			st.Underline = uv.UnderlineSingle
		}
	}
	return st
}

// ground is what a cell has behind its text.
type ground struct {
	style  uv.Style
	filled bool // style has the color of the text too
}

// under returns what's behind the text in a cell of tile i.
func (p *painter) under(i, x, y int) ground {
	k := p.ink(i)
	switch p.look {
	case Cushion, Compact:
		if !blend.Mixable(k.fill, k.full.Fg) {
			return ground{k.full, true}
		}
		// The text has one color, so the light on what's behind it can't be like it.
		least, most := 0.0, 1.0
		if blend.Same(blend.Readable(p.dark, k.full.Fg, k.fill), k.fill) {
			least, most = 0.7, brightest
		}
		// A cell with text has one color, so it's that of its upper half.
		c, fg := p.pixel(p.f.owner(x, 2*y), x, 2*y, least, most), k.full.Fg
		if c == nil {
			return ground{k.full, true}
		}
		if i == p.cur || p.m.gauge {
			fg = blend.Readable(c, p.st.Page, p.st.Glow)
		}
		return ground{uv.Style{Bg: c, Fg: fg}, true}
	case shaded:
		return ground{k.line, true}
	case Lines, Boxes:
		if p.m.gauge && p.level(i, y) >= 4 {
			return ground{k.full, true}
		}
		return ground{p.behind(i), false}
	case Filled, Soft:
	}
	switch {
	case p.small(i):
		return ground{cells.Style(p.st.CursorSmall), true}
	case p.level(i, y) >= 4:
		return ground{k.full, true}
	}
	return ground{k.dry, true}
}

// custom is what [Model.Label] returned for a tile, and what that looks like in size.
type custom struct {
	tile Tile
	text string
	size image.Point     // of all of it
	buf  uv.ScreenBuffer // what there's room for, if there's anything to see
}

// customOf asks the program for what's on s, which has room for size.
func (p *painter) customOf(s *shown, size image.Point) *custom {
	if s.of.custom == nil {
		s.of.custom = make([]custom, len(s.of.tiles))
	}
	c := &s.of.custom[s.index]
	if c.tile.Value == 0 {
		c.tile = s.of.tile(s.index)
	}
	own := p.m.label(c.tile, size.X, size.Y)
	if own == "" || own == c.text && c.buf.Width() == min(c.size.X, size.X) && c.buf.Height() == min(c.size.Y, size.Y) {
		c.text = own
		return c
	}
	text := uv.NewStyledString(own)
	c.text, c.size = own, image.Pt(0, text.Height())
	for _, l := range text.Lines(p.method) {
		c.size.X = max(c.size.X, len(l))
	}
	c.buf = uv.NewScreenBuffer(min(c.size.X, size.X), min(c.size.Y, size.Y))
	c.buf.Method = p.method
	text.Draw(c.buf, c.buf.Bounds())
	return c
}

// custom draws what the program has on tile i in r, which has its own colors for all but
// what's behind it.
func (p *painter) custom(i int, own *custom, r image.Rectangle, center bool) {
	w, h := own.buf.Width(), own.buf.Height()
	at := r.Min
	if center {
		at = at.Add(image.Pt((r.Dx()-w)/2, (r.Dy()-h)/2))
	}
	for y := range h {
		for x := range w {
			c := own.buf.CellAt(x, y)
			if c == nil || c.Width == 0 || c.Content == " " && c.Style.Bg == nil && c.Style.Attrs == 0 || !p.f.has(at.X+x, at.Y+y, i) {
				continue
			}
			st := p.written(i, at.X+x, at.Y+y, c.Style.Attrs&uv.AttrBold != 0)
			if fg := c.Style.Fg; fg != nil {
				if st.Attrs&uv.AttrReverse != 0 {
					st.Bg = fg
				} else {
					st.Fg = fg
				}
			}
			if c.Style.Bg != nil {
				st = c.Style
			}
			st.Attrs |= c.Style.Attrs
			p.put(at.X+x, at.Y+y, c.Content, c.Width, st)
		}
	}
}

// empty draws a map with no tiles, since there's nothing to show or no room for it.
func (p *painter) empty() {
	s, st := p.m.empty, cells.Style(p.st.Empty)
	if all := p.m.sums[p.m.at.at].value; all > 0 {
		s, st = canvas.Sanitize(p.m.at.it.Text)+" "+p.m.format(all), cells.Style(p.st.Name)
	}
	w := min(p.method.StringWidth(s), p.size.X)
	p.line((p.size.X-w)/2, (p.size.Y-1)/2, s, w, st)
}
