// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"image"
	"image/color"
	"math"
	"slices"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/cells"
	"bloomfx.dev/petals/internal/fit"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// painter draws the earth.
type painter struct {
	dims
	cells.Brush

	lens    lens
	m       *Model
	st      *Styles
	now     time.Time
	mixes   bool
	pointed stop
	sun     [3]float64 // where it is from the middle of the map: to the right, up and to the front
}

// buffers are what a frame needs, kept for the next one.
type buffers struct {
	painter painter

	// ids has what's at each dot: what the grid of the atlas has there, or space. near is how
	// much it faces the front, for a globe. Both are for the lens of had, and count is how many
	// dots each has.
	ids   []uint8
	near  []uint8
	had   lens
	count [256]int

	// painted is the lens that land was last drawn for.
	land, lines chart.Canvas
	painted     lens
	cells       *canvas.Canvas

	// inks has the color of each country, and shaded those with the night and the edge of a
	// globe in them.
	inks   [256]rgb
	shaded map[uint32]color.Color
	taken  []image.Rectangle
}

const space = 255 // there's nothing at a dot, not even water

// steps is how many shades there are of the night and of the edge of a globe, and how far the
// edge fades.
const (
	steps     = 12
	edgeFades = 0.6
	nightFade = 0.62
)

// rgb is a color to mix, with channels from 0 to 1.
type rgb [3]float64

func channels(c color.Color) rgb {
	if !style.HasColor(c) {
		return rgb{}
	}
	r, g, b, _ := c.RGBA()
	return rgb{float64(r) / 0xffff, float64(g) / 0xffff, float64(b) / 0xffff}
}

// to returns the color that's t of the way to b.
func (a rgb) to(b rgb, t float64) rgb {
	for i := range a {
		a[i] += (b[i] - a[i]) * t
	}
	return a
}

func (a rgb) color() color.Color {
	at := func(v float64) uint8 { return uint8(min(max(v, 0), 1)*255 + 0.5) }
	return color.RGBA{at(a[0]), at(a[1]), at(a[2]), 255}
}

func resized[T any](s []T, n int) []T { return slices.Grow(s[:0], n)[:n] }

// trace works out what's at each dot, if that isn't known from the last frame.
func (p *painter) trace() {
	b, l, a := &p.m.buf, &p.lens, earth()
	if b.had != *l {
		b.had = *l
		b.ids, b.near = resized(b.ids, l.w*l.h), resized(b.near, l.w*l.h)
		if l.look == Flat {
			p.traceFlat(a)
		} else {
			p.traceGlobe(a)
		}
		b.count = [256]int{}
		for _, id := range b.ids {
			b.count[id]++
		}
	}
	// One that's too small to have a dot has one anyway if it has a value.
	for _, i := range p.m.ranked {
		id := uint8(i + firstLand) //nolint:gosec // there are fewer than 254.
		if b.count[id] > 0 {
			continue
		}
		if x, y, ok := l.to(a.lands[i].Center, 0); ok && l.inside(x, y, 0) {
			b.ids[int(y)*l.w+int(x)] = id
			b.count[id] = 1
		}
	}
}

// most returns what most of a dot is, which is so many degrees high and wide.
func (a *atlas) most(lat, lon, high, wide float64) uint8 {
	if high < 360.0/gridCols {
		return a.at(lat, lon)
	}
	var ids [4]uint8
	land := 0
	for i := range ids {
		ids[i] = a.at(lat+high*(float64(i/2)/2-0.25), lon+wide*(float64(i%2)/2-0.25))
		if ids[i] != sea {
			land++
		}
	}
	if ids == [4]uint8{ids[0], ids[0], ids[0], ids[0]} { // as nearly everywhere
		return ids[0]
	}
	if land < 2 {
		return sea
	}
	best, most := uint8(sea), 0
	for _, id := range ids {
		n := 0
		for _, o := range ids {
			if o == id {
				n++
			}
		}
		if id != sea && n > most {
			best, most = id, n
		}
	}
	return best
}

func (p *painter) traceFlat(a *atlas) {
	b, l := &p.m.buf, &p.lens
	high, wide := 1/(l.y*l.scale), 1/(l.x*l.scale*flatSqueeze)
	for y := range l.h {
		lat := l.view.Lat + (float64(l.h)/2-float64(y)-0.5)*high
		row := b.ids[y*l.w:][:l.w]
		for x := range row {
			lon := (float64(x) + 0.5 - float64(l.w)/2) * wide
			if lat > flatNorth || lat < flatSouth || lon < -180 || lon >= 180 {
				row[x] = space
				continue
			}
			row[x] = a.most(lat, l.view.Lon+lon, high, wide)
		}
	}
}

// traceGlobe does what [lens.from] does for each dot, but a good deal faster, as all of them
// change with each step of a drag.
func (p *painter) traceGlobe(a *atlas) {
	b, l := &p.m.buf, &p.lens
	high := 1 / (l.y * l.scale)
	for y := range l.h {
		ids, near := b.ids[y*l.w:][:l.w], b.near[y*l.w:][:l.w]
		for x := range ids {
			ux, uy, z, ok := l.facing(float64(x)+0.5, float64(y)+0.5)
			if !ok {
				ids[x] = space
				continue
			}
			near[x] = uint8(z * 255)
			up, front := uy*l.cos+z*l.sin, z*l.cos-uy*l.sin
			flat := math.Sqrt(ux*ux + front*front) // the cosine of the latitude
			lat, lon := arctan(up, flat)/degree, arctan(ux, front)/degree
			ids[x] = a.most(lat, l.view.Lon+lon, high, 1/(l.x*l.scale*max(flat, 0.1)))
		}
	}
}

// arctan is [math.Atan2] to a thousandth of a degree, which is much finer than the map, in a
// fraction of the time.
func arctan(y, x float64) float64 {
	ax, ay := math.Abs(x), math.Abs(y)
	most := max(ax, ay)
	if most == 0 {
		return 0
	}
	t := min(ax, ay) / most
	s := t * t
	v := t * (0.99997726 + s*(-0.33262347+s*(0.19354346+s*(-0.11643287+s*(0.05265332-s*0.01172120)))))
	if ay > ax {
		v = math.Pi/2 - v
	}
	if x < 0 {
		v = math.Pi - v
	}
	return math.Copysign(v, y)
}

// landIn returns what country most of a cell is, or sea if there's none. One that has hardly
// any dots comes first, as it's nowhere else.
func (b *buffers) landIn(d *dims, x, y int) uint8 {
	w := d.body.Dx() * d.across
	if len(b.ids) < (y+1)*d.down*w {
		return sea
	}
	best, most := uint8(sea), 0
	var seen [8]uint8
	n := 0
	for j := range d.across * d.down {
		id := b.ids[(y*d.down+j/d.across)*w+x*d.across+j%d.across]
		if id == sea || id == space {
			continue
		}
		seen[n] = id
		n++
	}
	for _, id := range seen[:n] {
		much := 0
		for _, o := range seen[:n] {
			if o == id {
				much++
			}
		}
		if b.count[id] <= d.across*d.down && id >= firstLand {
			much += 8
		}
		if much > most {
			best, most = id, much
		}
	}
	return best
}

// Measure implements [bloom.Measurer].
func (p *painter) Measure(bloom.Size) bloom.Size { return bloom.Size{W: p.w, H: p.h} }

// Draw implements [uv.Drawable].
func (p *painter) Draw(scr uv.Screen, area uv.Rectangle) {
	body := uv.Rectangle{Min: area.Min.Add(p.body.Min), Max: area.Min.Add(p.body.Max)}.Intersect(area)
	if !p.m.night.IsZero() {
		p.sun = p.lens.turned(sun(p.m.night))
	}
	p.load()
	p.drawLand(scr, body)
	p.drawLines(scr, body)
	p.drawLabels(scr, body)
	if p.legend {
		p.drawLegend(scr, area)
	}
}

// drawLegend draws the caption and the colors, with the values at their ends.
func (p *painter) drawLegend(scr uv.Screen, area uv.Rectangle) {
	text := func(x int, s string, st *lipgloss.Style) {
		p.Text(scr, area, x, p.body.Max.Y, p.w-x, s, cells.Style(*st))
	}
	lo, hi := p.m.fit.Domain()
	low, high := p.m.write(lo), p.m.write(hi)
	x := 0
	if c := p.m.caption; c != "" {
		if room := p.w - p.Method.StringWidth(low) - p.Method.StringWidth(high) - legendBar - 4; room > 2 {
			c = fit.Clip(c, room, "…", p.Method)
			text(x, c, &p.st.Caption)
			x += p.Method.StringWidth(c) + 2
		}
	}
	text(x, low, &p.st.Legend)
	x += p.Method.StringWidth(low) + 1
	for i := range legendBar {
		t, glyph := float64(i)/(legendBar-1), "▄"
		if !p.mixes {
			glyph = p.shade(t)
		}
		p.Put(scr, area, x+i, p.body.Max.Y, glyph, 1, uv.Style{Fg: hued(p.rampAt(t))})
	}
	text(x+legendBar+1, high, &p.st.Legend)
}

// hued returns c, or nil if it's for where there are no colors.
func hued(c color.Color) color.Color {
	if !style.HasColor(c) {
		return nil
	}
	return c
}

func (p *painter) rampAt(t float64) color.Color {
	r := p.st.Ramp
	if p.m.signed {
		r = p.st.Diverging
	}
	if r == nil {
		return nil
	}
	return r(t)
}

// fill returns the color of a country, before the night and the edge.
func (p *painter) fill(i int) color.Color {
	e := &p.m.entries[i]
	switch {
	case !e.has():
		return p.st.Land
	case e.Tone != style.Neutral:
		return p.tone(e.Tone)
	}
	return p.rampAt(p.m.along(e.Value))
}

func (p *painter) tone(t style.Tone) color.Color {
	if t == style.Neutral || p.st.Tone == nil {
		return p.st.Label.GetForeground()
	}
	return p.st.Tone(t)
}

// load works out the colors of the countries.
func (p *painter) load() {
	b := &p.m.buf
	if b.shaded == nil {
		b.shaded = map[uint32]color.Color{}
	}
	clear(b.shaded)
	if !p.mixes {
		return
	}
	b.inks[sea], b.inks[other] = channels(p.st.Sea), channels(p.st.Land)
	for i := range p.m.entries {
		if b.count[i+firstLand] == 0 {
			continue
		}
		c := channels(p.fill(i))
		if p.pointed.land == i {
			c = c.to(channels(p.st.Glow), 0.5)
		}
		b.inks[i+firstLand] = c
	}
}

// dark returns how far a dot is in the night, from 0 to steps.
func (p *painter) dark(x, y int) int {
	if p.m.night.IsZero() {
		return 0
	}
	var v [3]float64
	if l := &p.lens; l.look == Globe {
		ux, uy, z, ok := l.facing(float64(x)+0.5, float64(y)+0.5)
		if !ok {
			return 0
		}
		v = [3]float64{ux, uy, z}
	} else {
		at, _, ok := l.from(float64(x)+0.5, float64(y)+0.5)
		if !ok {
			return 0
		}
		v = l.turned(at)
	}
	up := v[0]*p.sun[0] + v[1]*p.sun[1] + v[2]*p.sun[2]
	return int(blend.Smoothstep((0.06-up)/0.2) * steps)
}

// border returns how much the lines between countries show, from 0 to 3. They would take too
// much of a map from afar.
func (p *painter) border() int {
	return int(blend.Smoothstep((1.1-1/(p.lens.y*p.lens.scale))/0.5) * 3)
}

// unseen is the tint of a dot where there's nothing to see.
const unseen = math.MaxUint32

// tint returns what the color of a dot depends on: what's there, how far it's in the night and
// at a border, and how near it is to the edge of a globe.
func (p *painter) tint(i, night, edge int) uint32 {
	b := &p.m.buf
	id := b.ids[i]
	if id == space || id == sea && p.lens.look == Flat {
		return unseen
	}
	far := 0
	if p.lens.look == Globe {
		far = (255 - int(b.near[i])) * steps / 255
	}
	return uint32(id)<<16 | uint32(night)<<8 | uint32(far)<<2 | uint32(edge) //nolint:gosec // all are small
}

// ink returns the color of a tint. It's nil if there's nothing to see.
func (p *painter) ink(tint uint32) color.Color {
	if tint == unseen {
		return nil
	}
	b := &p.m.buf
	c, ok := b.shaded[tint]
	if !ok {
		id, night, far, edge := tint>>16, tint>>8&0xff, tint>>2&0x3f, tint&3
		mixed := b.inks[id].to(channels(p.st.Page), float64(edge)*0.16)
		mixed = mixed.to(channels(p.st.Night), nightFade*float64(night)/steps)
		c = mixed.to(channels(p.st.Page), edgeFades*float64(far)/steps).color()
		b.shaded[tint] = c
	}
	return c
}

func (p *painter) drawLand(scr uv.Screen, body uv.Rectangle) {
	b, l := &p.m.buf, &p.lens
	if !p.mixes {
		p.drawShades(scr, body)
		return
	}
	if g := p.m.grab; g != nil && g.waits(p.now) && b.painted == *l {
		b.land.Draw(scr, body)
		return
	}
	b.painted = *l
	b.land.Reset(p.body.Dx(), p.body.Dy(), p.st.Marker)
	border := p.border()
	last, lastInk := uint32(unseen), color.Color(nil)
	ink := func(tint uint32) color.Color {
		if tint != last {
			last, lastInk = tint, p.ink(tint)
		}
		return lastInk
	}
	var tints [8]uint32
	for cy := range p.body.Dy() {
		for cx := range p.body.Dx() {
			x0, y0 := cx*p.across, cy*p.down
			night := p.dark(x0+p.across/2, y0+p.down/2)
			cell := tints[:p.across*p.down]
			even := len(cell) > 1
			for j := range cell {
				x, y := x0+j%p.across, y0+j/p.across
				i, edge := y*l.w+x, 0
				if id := b.ids[i]; border > 0 && id >= other && id != space {
					if x+1 < l.w && apart(id, b.ids[i+1]) || y+1 < l.h && apart(id, b.ids[i+l.w]) {
						edge = border
					}
				}
				cell[j] = p.tint(i, night, edge)
				even = even && cell[j] == cell[0]
			}
			if even { // as most are, which is much faster
				if c := ink(cell[0]); c != nil {
					b.land.Rect(float64(x0), float64(y0), float64(x0+p.across-1), float64(y0+p.down-1), c)
				}
				continue
			}
			for j, tint := range cell {
				if c := ink(tint); c != nil {
					b.land.Dot(float64(x0+j%p.across), float64(y0+j/p.across), c)
				}
			}
		}
	}
	b.land.Draw(scr, body)
}

// apart reports whether there's a border between two dots.
func apart(a, b uint8) bool { return a != b && b != sea && b != space }

// The glyphs for how high a value is, where colors can't say it.
var (
	shades      = [...]string{"░", "▒", "▓", "█"}
	shadesTyped = [...]string{":", "+", "%", "#"}
)

// shade returns the glyph for a value along the colors.
func (p *painter) shade(t float64) string {
	if p.m.signed && style.HasColor(p.rampAt(0)) { // the color says which side it's on
		t = math.Abs(2*t - 1)
	}
	i := min(int(t*float64(len(shades))), len(shades)-1)
	if p.st.Marker == chart.ASCII {
		return shadesTyped[i]
	}
	return shades[i]
}

// drawShades draws the countries a cell at a time, where colors can't be mixed. Those with a
// value are shaded by it, and the others are in dots.
func (p *painter) drawShades(scr uv.Screen, body uv.Rectangle) {
	plain, hatch := "·", "╳"
	if p.st.Marker == chart.ASCII {
		plain, hatch = ".", "X"
	}
	for cy := range p.body.Dy() {
		for cx := range p.body.Dx() {
			id := p.m.buf.landIn(&p.dims, cx, cy)
			if id == sea {
				continue
			}
			glyph, st := plain, uv.Style{Fg: hued(p.st.Land)}
			if i := int(id) - firstLand; i >= 0 {
				e := &p.m.entries[i]
				if st.Fg = hued(p.fill(i)); e.has() {
					glyph = p.shade(1)
					if e.Tone == style.Neutral {
						glyph = p.shade(p.m.along(e.Value))
					}
				}
				if p.pointed.land == i {
					if glyph = hatch; !e.has() {
						st.Fg = hued(p.st.Glow)
					}
				}
			}
			if p.dark(cx*p.across+p.across/2, cy*p.down+p.down/2) > steps/2 {
				st.Attrs |= uv.AttrFaint
			}
			p.Put(scr, body, cx, cy, glyph, 1, st)
		}
	}
}

// under returns the color of what most of a cell is, or nil, as for land that's only dots.
func (p *painter) under(cx, cy int) color.Color {
	if !p.mixes || p.st.Marker == chart.Braille || cx < 0 || cy < 0 || cx >= p.body.Dx() || cy >= p.body.Dy() {
		return nil
	}
	b, l := &p.m.buf, &p.lens
	n, at := 0, 0
	for j := range p.across * p.down {
		i := (cy*p.down+j/p.across)*l.w + cx*p.across + j%p.across
		if b.ids[i] != space && (b.ids[i] != sea || l.look == Globe) {
			n++
			if at = i; b.ids[i] != sea && n*2 > p.across*p.down {
				break
			}
		}
	}
	if n*2 < p.across*p.down {
		return nil
	}
	return p.ink(p.tint(at, p.dark(cx*p.across+p.across/2, cy*p.down+p.down/2), 0))
}

// drawLines draws the arcs, the pings and the marks of the places, over what's there.
func (p *painter) drawLines(scr uv.Screen, body uv.Rectangle) {
	m, b := p.m, &p.m.buf
	outline := !p.mixes && p.lens.look == Globe
	if len(m.arcs)+len(m.pings)+len(m.sent)+len(m.places) == 0 && !outline {
		return
	}
	c := &b.lines
	c.Reset(p.body.Dx(), p.body.Dy(), p.st.LineMarker)
	if outline {
		p.ring(float64(p.lens.w)/2, float64(p.lens.h)/2, p.lens.radius(), p.st.Land)
	}
	for i := range m.arcs {
		p.arc(&m.arcs[i], 0, 1, 0.3)
	}
	for i := range m.sent {
		if s := &m.sent[i]; !s.over(p.now) {
			const tail = 0.3
			at := p.now.Sub(s.began).Seconds() / s.takes.Seconds() * (1 + tail)
			p.arc(&s.Arc, at-tail, at, 0)
		}
	}
	for i := range m.pings {
		p.ping(&m.pings[i])
	}
	p.marks(c)
	// They're drawn on their own first, as they go over the color of what's there.
	if b.cells == nil {
		b.cells = canvas.New(p.body.Dx(), p.body.Dy(), p.Method)
	}
	b.cells.Resize(p.body.Dx(), p.body.Dy())
	b.cells.Clear()
	c.Draw(b.cells, b.cells.Bounds())
	for y := range p.body.Dy() {
		for x := range p.body.Dx() {
			if at := b.cells.CellAt(x, y); at != nil && at.Content != "" && at.Content != " " {
				st := at.Style
				if st.Bg == nil {
					if st.Bg = p.under(x, y); st.Bg != nil && blend.Mixable(st.Fg) {
						st.Fg = blend.Legible(st.Bg, st.Fg, blend.Readable(st.Bg, color.Black, color.White))
					}
				}
				p.Put(scr, body, x, y, at.Content, 1, st)
			}
		}
	}
}

// ping draws the circle around a place where something happens.
func (p *painter) ping(g *ping) {
	x, y, ok := p.lens.to(g.at, 0)
	if !ok || p.now.Before(g.began) || g.over(p.now) {
		return
	}
	t := p.now.Sub(g.began).Seconds() / g.takes.Seconds()
	if g.still {
		t = 0.4
	}
	const size = 7
	p.ring(x, y, size*(1-(1-t)*(1-t)), p.faded(p.tone(g.tone), 1-t*t))
}

// marks draws the marks of the places that are in sight.
func (p *painter) marks(c *chart.Canvas) {
	w, h := c.Size()
	for i := range p.m.places {
		pl := &p.m.places[i]
		if x, y, ok := p.lens.to(pl.Point, 0); ok && p.lens.inside(x, y, 0) {
			pen := chart.Pen{Color: p.tone(pl.Tone), Shape: pl.Shape}
			if p.pointed.place == i && style.HasColor(p.st.Glow) {
				pen.Color = p.st.Glow
			}
			c.Point(x/float64(p.lens.w)*float64(w)-0.5, y/float64(p.lens.h)*float64(h)-0.5, pen)
		}
	}
}

// faded returns c with so much of it left, as far as colors can be mixed.
func (p *painter) faded(c color.Color, left float64) color.Color {
	if !p.mixes || !blend.Mixable(c) {
		return c
	}
	return blend.Mix(p.st.Page, c, left)
}

// line draws a line between two dots of the lens.
func (p *painter) line(x0, y0, x1, y1 float64, c color.Color) {
	to := &p.m.buf.lines
	w, h := to.Size()
	kx, ky := float64(w)/float64(p.lens.w), float64(h)/float64(p.lens.h)
	to.Line(x0*kx-0.5, y0*ky-0.5, x1*kx-0.5, y1*ky-0.5, chart.Pen{Color: c})
}

// ring draws a circle around a dot, with a radius in units.
func (p *painter) ring(x, y, r float64, c color.Color) {
	n := max(int(r*3), 12)
	at := func(i int) (float64, float64) {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		return x + cos*r*p.lens.x, y + sin*r*p.lens.y
	}
	px, py := at(0)
	for i := 1; i <= n; i++ {
		nx, ny := at(i)
		p.line(px, py, nx, ny, c)
		px, py = nx, ny
	}
}

// arc draws the part of an arc from one place along it to another. Its color gets stronger from
// faint on.
func (p *painter) arc(a *Arc, from, to, faint float64) {
	from, to = max(from, 0), min(to, 1)
	w, l := newWay(a.From, a.To), &p.lens
	if to <= from || w.angle == 0 {
		return
	}
	c := p.tone(a.Tone)
	n := min(max(int(w.angle/degree*l.scale/2), 12), 200)
	round := 360 * l.scale * flatSqueeze * l.x // how many dots there are around the earth
	px, py, was := 0.0, 0.0, false
	for i := range n + 1 {
		t := from + (to-from)*float64(i)/float64(n)
		lift := 0.0
		if l.look == Globe {
			lift = 0.4 * w.angle / math.Pi * math.Sin(math.Pi*t)
		}
		x, y, ok := l.to(w.at(t), lift)
		if ok && was && (l.look == Globe || math.Abs(x-px) < round/2) {
			p.line(px, py, x, y, p.faded(c, faint+(1-faint)*float64(i)/float64(n)))
		}
		px, py, was = x, y, ok
	}
}

// drawLabels draws the names of the places that there's room for. One that's pointed at comes
// first, and then they're in turn.
func (p *painter) drawLabels(scr uv.Screen, body uv.Rectangle) {
	m, b := p.m, &p.m.buf
	if m.unlabeled || len(m.places) == 0 {
		return
	}
	b.taken = b.taken[:0]
	cell := func(i int) (at image.Point, ok bool) {
		x, y, ok := p.lens.to(m.places[i].Point, 0)
		return image.Pt(int(math.Floor(x/p.lens.x)), int(math.Floor(y/p.lens.y/2))), ok && p.lens.inside(x, y, 0)
	}
	for i := range m.places {
		if at, ok := cell(i); ok {
			b.taken = append(b.taken, image.Rect(at.X, at.Y, at.X+1, at.Y+1))
		}
	}
	draw := func(i int) {
		text := m.places[i].Text
		at, ok := cell(i)
		w := p.Method.StringWidth(text)
		if !ok || w == 0 {
			return
		}
		for _, x := range [...]int{at.X + 2, at.X - 1 - w} {
			r := image.Rect(x-1, at.Y, x+w+1, at.Y+1)
			if x < 0 || x+w > p.body.Dx() || slices.ContainsFunc(b.taken, func(o image.Rectangle) bool {
				return o.Overlaps(image.Rect(x, at.Y, x+w, at.Y+1))
			}) {
				continue
			}
			b.taken = append(b.taken, r)
			p.drawLabel(scr, body, x, at.Y, text, p.pointed.place == i)
			return
		}
	}
	if p.pointed.place >= 0 {
		draw(p.pointed.place)
	}
	for i := range m.places {
		if i != p.pointed.place {
			draw(i)
		}
	}
}

// drawLabel draws a name over the map, a cell at a time.
func (p *painter) drawLabel(scr uv.Screen, body uv.Rectangle, x, y int, text string, pointed bool) {
	st := cells.Style(p.st.Label)
	if pointed {
		st = cells.Style(p.st.LabelPointed)
	}
	for text != "" {
		glyph, w := ansi.FirstGraphemeCluster(text, p.Method)
		if text = text[len(glyph):]; w == 0 {
			continue
		}
		on := st
		if bg := p.under(x, y); bg != nil {
			on.Bg = bg
			fg := on.Fg
			if !blend.Mixable(fg) {
				fg = p.st.Glow
			}
			if on.Fg = fg; blend.Legible(bg, fg, color.Black) != fg {
				on.Fg = blend.Readable(bg, color.Black, color.White)
			}
		}
		p.Put(scr, body, x, y, glyph, w, on)
		x += w
	}
}
