// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"cmp"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/camera"
	"bloomfx.dev/petals/internal/cells"
	"bloomfx.dev/petals/internal/fit"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// dims is how much room the parts of the chart get. Those with 0 are left out.
type dims struct {
	side int // how wide the names are, with the space after them
	w    int // the width of the bars
	head int
	body int // how many rows are in sight
	over int // how high the overview is
	foot int
}

// painter draws the parts of a chart. It's the same for all of a frame.
type painter struct {
	dims
	cells.Brush

	m       *Model
	st      *Styles
	shades  shades
	view    camera.View
	focused bool
	mixes   bool  // whether colors can be mixed
	hover   int32 // the box under the pointer, or -1
	row     int   // that the cursor is in, or -1
	ticks   []tick
	base    string

	// These are kept to not make them for each frame.
	blocks []block
	sums   []sum
}

// sum is what's in a cell with more than one span.
type sum struct {
	cover, work float64 // how much of the cell is a span, and how much of it one that works
	tone        style.Tone
	light       emphasis
}

// light returns how much a box stands out.
func (p *painter) light(i int32) emphasis {
	cur := p.m.box()
	switch b := &p.m.scene.boxes[i]; {
	case cur != nil && p.focused && b == cur:
		return picked
	case i == p.hover:
		return hovered
	case cur != nil && p.focused && b.call == cur.call, b == cur && p.mixes:
		return same
	}
	return usual
}

// band returns what's behind row i.
func (p *painter) band(i int) uv.Style {
	switch p.m.scene.look {
	case Lanes:
		if p.m.scene.rows[i].lane%2 == 1 {
			return uv.Style{Bg: p.st.Band}
		}
	case Waterfall:
		if i == p.row && p.focused {
			return uv.Style{Bg: p.st.Window} // from the name to the bar
		}
	case Flame:
	}
	return uv.Style{}
}

// names draws what's beside the bars.
type names struct{ p *painter }

// Measure implements [bloom.Measurer].
func (n names) Measure(bloom.Size) bloom.Size { return bloom.Size{W: n.p.side, H: n.p.body} }

// Draw implements [uv.Drawable].
func (n names) Draw(scr uv.Screen, in uv.Rectangle) {
	p := n.p
	m, s := p.m, p.m.scene
	muted, on, over := cells.Style(p.st.Name), cells.Style(p.st.NameOn), cells.Style(p.st.NameHover)
	for y := range p.body {
		usual := muted
		i := m.top + y
		if i >= len(s.rows) {
			return
		}
		r, st := &s.rows[i], usual
		if !r.first && y > 0 {
			continue // the name of a lane that starts out of sight is in the first row
		}
		name, in2 := s.g.lanes[r.lane], 0
		mine := p.row >= 0 && s.rows[p.row].lane == r.lane
		if s.look == Waterfall {
			e := &s.g.spans[s.boxes[r.boxes[0]].span]
			name, in2, mine = e.label, int(r.depth)*indent, i == p.row
			if b := p.st.bar(r.lane, e.Tone); e.Tone != style.Neutral {
				if st = (uv.Style{Fg: b.Color}); b.Color == nil && b.Mark != "" {
					name = b.Mark + " " + name
				}
			}
		}
		pointed := m.pointer.names && m.pointer.row == i
		switch {
		case mine && p.focused:
			fg := st.Fg
			if st = on; s.look == Waterfall && fg != usual.Fg {
				st.Fg = fg
			}
		case pointed && m.folds(i):
			st = over
		}
		if s.look == Waterfall {
			if fill := p.band(i); fill.Bg != nil {
				for x := range p.side {
					p.Put(scr, in, x, y, " ", 1, fill)
				}
				st, usual = cells.Onto(st, fill), cells.Onto(usual, fill)
			}
		}
		mark := ""
		switch {
		case r.folded:
			mark = "▸"
		case m.folds(i) && (pointed || mine || s.look == Waterfall):
			mark = "▾"
		}
		p.Text(scr, in, min(in2, p.side/2), y, 1, mark, usual)
		x := min(in2, p.side/2) + marker
		p.Text(scr, in, x, y, p.side-1-x, name, st)
	}
}

// bars draws the spans.
type spans struct{ p *painter }

// Measure implements [bloom.Measurer].
func (d spans) Measure(bloom.Size) bloom.Size { return bloom.Size{W: d.p.w, H: d.p.body} }

// Draw implements [uv.Drawable].
func (d spans) Draw(scr uv.Screen, in uv.Rectangle) {
	p := d.p
	s := p.m.scene
	for y := range min(p.body, len(s.rows)-p.m.top) {
		i := p.m.top + y
		r := &s.rows[i]
		fill := p.band(i)
		if fill.Bg != nil {
			for x := range p.w {
				p.Put(scr, in, x, y, " ", 1, fill)
			}
		}
		p.grid(scr, in, y, fill)
		p.thread(scr, in, i, y, fill)
		if r.summary {
			p.busy(scr, in, r, block{last: len(r.boxes) - 1, to: p.w * eighths}, y, fill)
			continue
		}
		p.blocks = s.blocks(p.blocks[:0], r, p.view, p.w)
		for _, b := range p.blocks {
			if b.merged() {
				p.busy(scr, in, r, b, y, fill)
			} else {
				p.bar(scr, in, r, b, y, fill)
			}
		}
	}
}

// faded returns st with its text t of the way from the page to its color.
func (p *painter) faded(st, on uv.Style, t float64) uv.Style {
	from := p.st.Page
	if on.Bg != nil {
		from = on.Bg
	}
	if t < 1 && blend.Mixable(from, st.Fg) {
		st.Fg = blend.Mix(from, st.Fg, t)
	}
	return cells.Onto(st, on)
}

// hair returns the line that's the nearest to a place in a cell, in eighths.
func (p *painter) hair(x int) string {
	switch {
	case !p.mixes:
		return "┊" // or else it looks like a short span
	case x%eighths < 3:
		return "▏"
	case x%eighths < 6:
		return "│"
	}
	return "▕"
}

func (p *painter) grid(scr uv.Screen, in uv.Rectangle, y int, fill uv.Style) {
	st := cells.Style(p.st.Grid)
	for _, t := range p.ticks {
		if p.mixes || t.line == 1 {
			p.Put(scr, in, t.x/eighths, y, p.hair(t.x), 1, p.faded(st, fill, t.line))
		}
	}
}

// thread draws the line from the span under the cursor to the one that made it, in row i.
func (p *painter) thread(scr uv.Screen, in uv.Rectangle, i, y int, fill uv.Style) {
	b := p.m.box()
	s := p.m.scene
	if b == nil || b.up < 0 || b.row < 0 || !p.focused || s.look != Lanes {
		return
	}
	from, to := int(s.boxes[b.up].row), int(b.row)
	if from < 0 {
		return
	}
	if from > to {
		from, to = to, from
	}
	if i <= from || i >= to {
		return
	}
	if x := int((b.from - p.view.Lo) / p.view.Size * float64(p.w*eighths)); b.from >= p.view.Lo && x < p.w*eighths {
		p.Put(scr, in, x/eighths, y, "│", 1, cells.Onto(cells.Style(p.st.Thread), fill))
	}
}

// edge draws a cell of which only a part is the bar, from eighth from up to to.
func (p *painter) edge(scr uv.Screen, in uv.Rectangle, x, y, from, to int, ink, fill uv.Style) {
	wide, partial := to-from, feedback.BlockBar.Partial
	switch {
	case from > 0 && to < eighths && wide <= 2:
		p.Put(scr, in, x, y, "│", 1, ink) // in the middle
		return
	case to == eighths || from > 0 && from > eighths-to:
		// There are no glyphs for the right part of a cell, but this is what's left of the
		// other one in reverse.
		p.Put(scr, in, x, y, partial[eighths-wide-1], 1, uv.Style{Fg: ink.Fg, Bg: fill.Bg, Attrs: ink.Attrs ^ uv.AttrReverse})
		return
	}
	p.Put(scr, in, x, y, partial[wide-1], 1, ink)
}

// cell draws a cell of a bar, and returns what text on it is drawn with.
func (p *painter) cell(scr uv.Screen, in uv.Rectangle, x, y int, sh *shade, light emphasis, work float64, fill uv.Style) uv.Style {
	if sh.mixes {
		c, ink := sh.at(1, work)
		p.Put(scr, in, x, y, " ", 1, uv.Style{Bg: c})
		return uv.Style{Fg: ink, Bg: c}
	}
	ink := cells.Onto(p.plain(sh, light), fill)
	if work < 0.5 {
		p.Put(scr, in, x, y, "░", 1, ink)
		return p.onPlain(sh, light, fill)
	}
	glyph := "█"
	if light >= same && sh.bar.Color == nil {
		glyph = "▓"
	}
	p.Put(scr, in, x, y, glyph, 1, ink)
	if light >= same {
		return uv.Style{Attrs: uv.AttrReverse}
	}
	return cells.Style(sh.bar.Over)
}

// plain returns the color of a bar where colors can't be mixed. One that stands out is in the
// color of text.
func (p *painter) plain(sh *shade, light emphasis) uv.Style {
	if light >= same {
		return uv.Style{Attrs: uv.AttrBold}
	}
	return uv.Style{Fg: sh.bar.Color}
}

// onPlain returns what text is drawn with that takes the place of a bar's shades.
func (p *painter) onPlain(sh *shade, light emphasis, fill uv.Style) uv.Style {
	if light >= same {
		return cells.Onto(p.plain(sh, light), fill)
	}
	return cells.Onto(cells.Style(sh.bar.OverRest), fill)
}

const (
	leastName = 3 // the least room for a name
	tookMix   = 0.7
	clearName = 8 // the room that a name has all of its color with, if it isn't shorter
)

// room returns the cells that are all of a block and in sight, from the first up to the last.
func (p *painter) room(b block) (from, to int) {
	return max(floorDiv(b.x+eighths-1, eighths), 0), min(floorDiv(b.to, eighths), p.w)
}

// label returns what's written on a bar.
func (p *painter) label(o *box, sh *shade) string {
	e := &p.m.scene.g.spans[o.span]
	name := e.label
	if o.count > 1 {
		name += " ×" + strconv.Itoa(int(o.count))
	}
	if !sh.mixes && sh.bar.Mark != "" {
		name = sh.bar.Mark + " " + name
	}
	return name
}

// writing is a text that's drawn cell by cell, from one on.
type writing struct {
	text string // what's left of it
	at   int
}

// take returns the glyph at cell x, if there is one, and how wide it is.
func (t *writing) take(x int, m ansi.Method) (glyph string, width int) {
	if t.text == "" || x < t.at {
		return "", 0
	}
	glyph, width = ansi.FirstGraphemeCluster(t.text, m)
	t.text = t.text[len(glyph):]
	return glyph, width
}

// words returns what's on a bar that has the cells from one up to another for it: its name, and if
// that leaves enough, how long it took. The name shows by as much as seen says.
func (p *painter) words(o *box, sh *shade, from, to int) (name, took writing, seen float64) {
	seen = 1
	room := to - from - 2
	if room < 1 {
		return name, took, seen
	}
	label := p.label(o, sh)
	wide := p.Method.StringWidth(label)
	if room < min(wide, leastName) {
		return name, took, seen
	}
	if wide > room {
		label = fit.Clip(label, room, "…", p.Method)
	} else if room > wide+2 {
		if t := readable(o.total); room >= wide+2+ansi.StringWidth(t) {
			took = writing{t, to - 1 - ansi.StringWidth(t)}
		}
	}
	// It fades in, until there's room for it, or for the start of it.
	const faint = 0.6
	if all := min(clearName, wide); room < all {
		seen = faint + (1-faint)*float64(room-leastName)/float64(all-leastName)
	}
	return writing{label, from + 1}, took, seen
}

// bar draws one span.
func (p *painter) bar(scr uv.Screen, in uv.Rectangle, r *row, b block, y int, fill uv.Style) {
	s := p.m.scene
	i := r.boxes[b.first]
	o, light := &s.boxes[i], p.light(i)
	tint := light
	if light == picked && b.to-b.x < tiny {
		tint = tinyPicked
	}
	sh := p.shades.get(p.st, o.lane, o.tone, tint)
	from, to := p.room(b)
	var name, took writing
	seen := 1.0
	beside := ""
	if s.look == Waterfall && p.side > 0 {
		beside = readable(o.total)
		if w := ansi.StringWidth(beside); to-from >= w+2 {
			took, beside = writing{beside, to - 1 - w}, ""
		}
	} else {
		name, took, seen = p.words(o, sh, from, to)
	}

	perCell := p.view.Size / float64(p.w)
	first, end := b.cells()
	for x := max(first, 0); x < min(end, p.w); x++ {
		lo := max(p.view.Lo+float64(x)*perCell, o.from)
		work := s.work(o, lo, min(p.view.Lo+float64(x+1)*perCell, o.to))
		if part, upTo := max(b.x-x*eighths, 0), min(b.to-x*eighths, eighths); part > 0 || upTo < eighths {
			ink := fill
			if sh.mixes {
				ink.Fg, _ = sh.at(1, work)
			} else {
				ink = cells.Onto(p.plain(sh, light), fill)
			}
			p.edge(scr, in, x, y, part, upTo, ink, fill)
			continue
		}
		st := p.cell(scr, in, x, y, sh, light, work, fill)
		shown := seen
		glyph, width := name.take(x, p.Method)
		if glyph == "" {
			glyph, width = took.take(x, p.Method)
			shown = tookMix
		} else if light == picked {
			st.Attrs |= uv.AttrBold
		}
		if width == 0 {
			continue
		}
		if sh.mixes && shown < 1 {
			st.Fg = blend.Mix(st.Bg, st.Fg, shown)
		}
		p.Put(scr, in, x, y, glyph, width, st)
		x += width - 1
	}
	if light == picked && !sh.mixes {
		p.brackets(scr, in, first-1, end, y, fill)
		first, end = first-1, end+1
	}
	if w := ansi.StringWidth(beside); w > 0 {
		st := cells.Onto(cells.Style(p.st.Detail), fill)
		if end+1+w <= p.w {
			p.Text(scr, in, max(end+1, 0), y, w, beside, st)
		} else if first-1-w >= 0 {
			p.Text(scr, in, first-1-w, y, w, beside, st)
		}
	}
}

// brackets draws the marks around the bar with the cursor.
func (p *painter) brackets(scr uv.Screen, in uv.Rectangle, x, end, y int, fill uv.Style) {
	st := cells.Onto(cells.Style(p.st.Handle), fill)
	p.Put(scr, in, x, y, "[", 1, st)
	p.Put(scr, in, end, y, "]", 1, st)
}

// add adds a span to the cells that it's in.
func (p *painter) add(o *box, light emphasis) {
	perCell := p.view.Size / float64(p.w)
	from, to := (o.from-p.view.Lo)/perCell, (o.to-p.view.Lo)/perCell
	to = max(to, from+1.0/eighths)
	works := 1.0
	if o.size() > 0 {
		works = min(max(float64(o.self)/float64(max(o.total, 1)), 0), 1)
	}
	for x := max(int(from), 0); x < p.w && float64(x) < to; x++ {
		part := min(to, float64(x+1)) - max(from, float64(x))
		if part <= 0 {
			continue
		}
		c := &p.sums[x]
		c.cover += part
		c.work += part * works
		c.tone, c.light = max(c.tone, o.tone), max(c.light, light)
	}
}

// busy draws spans that can't be told apart, by how much of each cell they take.
func (p *painter) busy(scr uv.Screen, in uv.Rectangle, r *row, b block, y int, fill uv.Style) {
	s := p.m.scene
	clear(p.sums)
	light := usual
	first := &s.boxes[r.boxes[b.first]]
	from := b.first
	if !r.summary {
		from = max(s.after(r, p.view.Lo)-1, b.first)
	}
	for _, i := range r.boxes[b.first : b.last+1] {
		if l := p.light(i); l == picked || l == hovered {
			light = max(light, l) // all of the block is under the cursor
		}
	}
	for _, i := range r.boxes[from : b.last+1] {
		o := &s.boxes[i]
		if o.from > p.view.Hi() {
			break
		}
		if o.to < p.view.Lo && r.summary {
			continue
		}
		l := light
		if cur := p.m.box(); l == usual && cur != nil && p.focused && o.call == cur.call {
			l = same
		}
		if r.summary {
			l = min(l, same)
		}
		p.add(o, l)
	}
	start, end := b.cells()
	start, end = max(start, 0), min(end, p.w)
	for x := start; x < end; x++ {
		if c := &p.sums[x]; c.cover > 0 || !r.summary {
			p.dense(scr, in, x, y, "", c, first.lane, fill)
		}
	}
	if r.summary {
		return
	}
	if light == picked && !p.shades.get(p.st, first.lane, 0, usual).mixes {
		p.brackets(scr, in, start-1, end, y, fill)
	}
	p.tally(scr, in, r, b, start, end, y, fill)
}

// dense draws a cell with a glyph of text on it, or without one, just how busy it is.
func (p *painter) dense(scr uv.Screen, in uv.Rectangle, x, y int, glyph string, c *sum, lane int32, fill uv.Style) {
	sh := p.shades.get(p.st, lane, c.tone, c.light)
	cover, work := min(c.cover, 1), c.work/max(c.cover, 1e-9)
	if c.tone != style.Neutral {
		cover, work = 1, 1 // it's the one to see, however short it is
	}
	if sh.mixes {
		bg, ink := sh.at(cover, work)
		p.Put(scr, in, x, y, cmp.Or(glyph, " "), max(p.Method.StringWidth(glyph), 1), uv.Style{Fg: ink, Bg: bg})
		return
	}
	if glyph != "" {
		p.Put(scr, in, x, y, glyph, max(p.Method.StringWidth(glyph), 1), p.onPlain(sh, c.light, fill))
		return
	}
	switch {
	case cover < 0.4:
		glyph = "░"
	case cover < 0.7:
		glyph = "▒"
	case cover < 0.95 || c.light >= same && sh.bar.Color == nil:
		glyph = "▓"
	default:
		glyph = "█"
	}
	p.Put(scr, in, x, y, glyph, 1, cells.Onto(p.plain(sh, c.light), fill))
}

// most returns the call that most of the spans of a block are, and how many of them.
func (s *scene) most(r *row, b block) (of *box, n int) {
	for _, i := range r.boxes[b.first : b.last+1] {
		switch o := &s.boxes[i]; {
		case n == 0:
			of, n = o, 1
		case o.call == of.call:
			n++
		default:
			n--
		}
	}
	n = 0
	for _, i := range r.boxes[b.first : b.last+1] {
		if s.boxes[i].call == of.call {
			n++
		}
	}
	return of, n
}

// tally writes what a block of several spans is: the call that most of them are and how often
// it's made, or else only how many there are.
func (p *painter) tally(scr uv.Screen, in uv.Rectangle, r *row, b block, from, to, y int, fill uv.Style) {
	w := to - from - 2
	if w < 2 {
		return // not even ×2 fits
	}
	first, same := p.m.scene.most(r, b)
	all := b.last - b.first + 1
	text := strconv.Itoa(all) + " calls"
	if same > all/2 {
		text = "×" + strconv.Itoa(same)
		if all > same {
			text += " +" + strconv.Itoa(all-same)
		}
		name := p.m.scene.g.spans[first.span].label
		if left := w - ansi.StringWidth(text) - 1; left >= leastName+1 {
			if p.Method.StringWidth(name) > left {
				name = fit.Clip(name, left, "…", p.Method)
			}
			text = name + " " + text
		}
	}
	wide := p.Method.StringWidth(text)
	if wide > w {
		return
	}
	// The cells below it are all the same, so that it's easy to read.
	var c sum
	for x := from + 1; x <= from+wide; x++ {
		o := &p.sums[x]
		c.cover += min(o.cover, 1)
		c.work += o.work / max(o.cover, 1)
		c.tone, c.light = max(c.tone, o.tone), max(c.light, o.light)
	}
	c.cover /= float64(wide)
	c.work /= float64(wide)
	for x := from + 1; text != ""; {
		glyph, width := ansi.FirstGraphemeCluster(text, p.Method)
		text = text[len(glyph):]
		if width == 0 {
			continue
		}
		p.dense(scr, in, x, y, glyph, &c, first.lane, fill)
		x += width
	}
}

// axis draws the labels of the time.
type axis struct{ p *painter }

// Measure implements [bloom.Measurer].
func (a axis) Measure(bloom.Size) bloom.Size { return bloom.Size{W: a.p.w, H: a.p.head} }

// Draw implements [uv.Drawable].
func (a axis) Draw(scr uv.Screen, in uv.Rectangle) {
	p := a.p
	line, text := cells.Style(p.st.Grid), cells.Style(p.st.Tick)
	for _, t := range p.ticks {
		x := t.x / eighths
		if t.name <= 0 || x+1+ansi.StringWidth(t.label) > p.w {
			continue
		}
		p.Put(scr, in, x, 0, p.hair(t.x), 1, p.faded(line, uv.Style{}, t.line))
		p.Text(scr, in, x+1, 0, p.w-x-1, t.label, p.faded(text, uv.Style{}, t.name))
	}
}
