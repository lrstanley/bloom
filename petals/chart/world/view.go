// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package world

import (
	"math"
	"time"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/camera"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
)

// view is what's in sight: the place in the middle, and how many times as large as all of
// the earth it is.
type view struct {
	Point

	zoom float64
}

// The parts of the earth that a flat map has. There's only ice further on.
const (
	flatNorth = 84
	flatSouth = -57
	// flatSqueeze makes degrees of longitude narrower, which gives what's between the tropics
	// and the north its shape.
	flatSqueeze = 0.86
)

// finest is how many cells there are to a degree at most. The map has no more detail.
const finest = 3

// lens is where the places in sight are on screen.
type lens struct {
	look  Look
	view  view
	w, h  int     // in dots
	x, y  float64 // dots to a unit, which is as wide as a cell and half as high
	scale float64 // units to a degree of latitude in the middle

	sin, cos float64 // of the latitude in the middle
}

const degree = math.Pi / 180

func newLens(look Look, v view, w, h, across, down int) lens {
	l := lens{look: look, w: w, h: h, x: float64(across), y: float64(down) / 2}
	return l.over(v)
}

// over returns the lens for another view.
func (l *lens) over(v view) lens {
	to := *l
	to.view, to.scale = v, l.whole()*v.zoom
	to.sin, to.cos = math.Sincos(v.Lat * degree)
	return to
}

// whole returns the scale at which all of the earth fits.
func (l *lens) whole() float64 {
	wide, high := float64(l.w)/l.x, float64(l.h)/l.y
	if l.look == Globe {
		return min(wide, high) / 2 * degree
	}
	return min(wide/(360*flatSqueeze), high/(flatNorth-flatSouth))
}

// radius returns that of the globe, in units.
func (l *lens) radius() float64 { return l.scale / degree }

// most returns how far it can zoom in.
func (l *lens) most() float64 { return max(finest/max(l.whole(), 1e-9), 1) }

// fit returns the view nearest to v that there is.
func (l *lens) fit(v view) view {
	if l.w == 0 || l.h == 0 { // before the first frame
		return v
	}
	v.zoom = min(max(v.zoom, 1), l.most())
	v.Lon = wrap(v.Lon)
	if l.look == Globe {
		v.Lat = min(max(v.Lat, -90), 90)
		return v
	}
	// Without room for more than there is, the edges of the map stay at those of the screen.
	half := float64(l.h) / l.y / (l.whole() * v.zoom) / 2
	if lo, hi := flatSouth+half, flatNorth-half; lo < hi {
		v.Lat = min(max(v.Lat, lo), hi)
	} else {
		v.Lat = (flatNorth + flatSouth) / 2.0
	}
	return v
}

// wrap returns a longitude within ±180.
func wrap(lon float64) float64 {
	if lon >= -180 && lon <= 180 {
		return lon
	}
	lon = math.Mod(lon+180, 360)
	if lon < 0 {
		lon += 360
	}
	return lon - 180
}

// from returns the place at a dot. On a globe, near is how much it faces the front, from 0
// at the edge to 1. It reports false where there's none.
func (l *lens) from(x, y float64) (p Point, near float64, ok bool) {
	ux, uy := (x-float64(l.w)/2)/l.x, (float64(l.h)/2-y)/l.y
	if l.look == Flat {
		lat, lon := l.view.Lat+uy/l.scale, ux/(l.scale*flatSqueeze)
		if lat > flatNorth || lat < flatSouth || lon < -180 || lon >= 180 {
			return p, 0, false
		}
		return Point{lat, wrap(l.view.Lon + lon)}, 1, true
	}
	ux, uy, z, ok := l.facing(x, y)
	if !ok {
		return p, 0, false
	}
	lat := math.Asin(min(max(uy*l.cos+z*l.sin, -1), 1))
	lon := math.Atan2(ux, z*l.cos-uy*l.sin)
	return Point{lat / degree, wrap(l.view.Lon + lon/degree)}, z, true
}

// facing returns where a dot is on a globe with a radius of 1: to the right, up, and to the
// front. It reports false for one beside the globe.
func (l *lens) facing(x, y float64) (right, up, front float64, ok bool) {
	r := l.radius()
	right, up = (x-float64(l.w)/2)/(l.x*r), (float64(l.h)/2-y)/(l.y*r)
	d := right*right + up*up
	if d > 1 {
		return right, up, 0, false
	}
	return right, up, math.Sqrt(1 - d), true
}

// turned returns where a place is on such a globe.
func (l *lens) turned(p Point) [3]float64 {
	sin, cos := math.Sincos(p.Lat * degree)
	sinLon, cosLon := math.Sincos((p.Lon - l.view.Lon) * degree)
	return [3]float64{cos * sinLon, l.cos*sin - l.sin*cos*cosLon, l.sin*sin + l.cos*cos*cosLon}
}

// to returns the dot at a place. On a globe, lift is how high over the ground it is, in
// radiuses. It reports false for one on the other side.
func (l *lens) to(p Point, lift float64) (x, y float64, ok bool) {
	lon := wrap(p.Lon - l.view.Lon)
	if l.look == Flat {
		x = lon * l.scale * flatSqueeze
		y = (p.Lat - l.view.Lat) * l.scale
		return float64(l.w)/2 + x*l.x, float64(l.h)/2 - y*l.y, p.Lat <= flatNorth && p.Lat >= flatSouth
	}
	at := l.turned(p)
	x, y, ok = at[0], at[1], at[2] > 0
	up := 1 + lift
	if !ok && lift > 0 && math.Hypot(x, y)*up > 1 { // over the edge
		ok = true
	}
	r := l.radius() * up
	return float64(l.w)/2 + x*r*l.x, float64(l.h)/2 - y*r*l.y, ok
}

// inside reports whether a dot is on screen, and at least so many cells from its edges.
func (l *lens) inside(x, y, cells float64) bool {
	mx, my := cells*l.x, cells*l.y*2
	return x >= mx && x < float64(l.w)-mx && y >= my && y < float64(l.h)-my
}

// travel is a move of the map.
type travel struct {
	from  view
	tr    style.Transition
	began time.Time
	out   float64 // how far it zooms out on the way
}

// lensAt returns what's in sight at now. Before the first frame, it has no size.
func (m *Model) lensAt(now time.Time) lens {
	d := &m.drawn
	across, down := max(d.across, 1), max(d.down, 1)
	l := newLens(m.look, view{zoom: 1}, d.body.Dx()*across, d.body.Dy()*down, across, down)
	if g := m.grab; g != nil && now.Before(g.due) {
		return l.over(g.shown)
	}
	return l.over(m.viewAt(&l, now))
}

func (m *Model) viewAt(l *lens, now time.Time) view {
	to, tv := l.fit(m.view), &m.travel
	if tv.began.IsZero() || !now.Before(tv.began.Add(tv.tr.Duration)) {
		return to
	}
	t, from := redraw.Progress(tv.tr, tv.began, now), l.fit(tv.from)
	v := view{
		Lat:  from.Lat + (to.Lat-from.Lat)*t,
		Lon:  from.Lon + wrap(to.Lon-from.Lon)*t,
		zoom: from.zoom * math.Pow(to.zoom/from.zoom, t) / (1 + tv.out*4*t*(1-t)),
	}
	return l.fit(v)
}

// travelTo moves the map to a view, and returns the command that draws the frames of that.
func (m *Model) travelTo(to view, tr style.Transition) tea.Cmd {
	now := m.now()
	l := m.lensAt(now)
	from := l.view
	if to = l.fit(to); to == l.fit(m.view) && m.travel.began.IsZero() {
		return nil
	}
	m.view = to
	if l.w == 0 || !tr.Enabled() || !tr.Move || from == to {
		m.travel.began = time.Time{}
		return nil
	}
	m.travel = travel{from: from, tr: tr, began: now}
	return m.frames(tr.Duration)
}

// flyTo is travelTo for somewhere that can be far away. It zooms out on the way, so that it's
// clear where that is from here.
func (m *Model) flyTo(to view) tea.Cmd {
	now := m.now()
	l := m.lensAt(now)
	far := angle(l.view.Point, to.Point) * l.scale * min(to.zoom/l.view.zoom, 1) // in units
	cmd := m.travelTo(to, m.styles.Get().Fly)
	if !m.travel.began.IsZero() && far > float64(l.w)/l.x {
		m.travel.out = min(far/(float64(l.w)/l.x), 4)
	}
	return cmd
}

// stop leaves the map where it is, such as when a button goes down.
func (m *Model) stop() {
	l := m.lensAt(m.now())
	m.view, m.travel.began = l.view, time.Time{}
}

// zoomAt zooms with what's at a dot staying there.
func (m *Model) zoomAt(times, x, y float64) tea.Cmd {
	l := m.lensAt(m.now())
	if l.w == 0 {
		return nil
	}
	// Another step before it's there goes on from where the last one goes to.
	to := l.fit(view{l.view.Point, l.fit(m.view).zoom * times})
	at, _, ok := l.from(x, y)
	for range 3 {
		if !ok {
			break
		}
		next := l.over(to)
		now, _, there := next.from(x, y)
		if !there {
			break
		}
		to.Lat += at.Lat - now.Lat
		to.Lon += wrap(at.Lon - now.Lon)
		to = l.fit(to)
	}
	return m.travelTo(to, m.styles.Get().Zoom)
}

// shift returns the view that's so many units to the right and down of v.
func (l *lens) shift(v view, right, down float64) view {
	s := l.whole() * v.zoom
	v.Lat -= down / s
	if l.look == Flat {
		v.Lon += right / (s * flatSqueeze)
	} else {
		v.Lon += right / (s * max(math.Cos(v.Lat*degree), 0.3))
	}
	return l.fit(v)
}

// drag returns the view after a drag from one dot to another. What's under the pointer stays
// there. Near the edge of a globe, where that would spin it around, and beside it, it turns as
// fast as it does in the middle.
func (l *lens) drag(x0, y0, x1, y1 float64) view {
	if l.look == Globe {
		const grip = 0.5 // how much the ground has to face the front
		at, near, ok := l.from(x0, y0)
		right, up, front, ok1 := l.facing(x1, y1)
		if ok && ok1 && min(near, front) > grip {
			if v, held := l.hold(at, right, up); held {
				return v
			}
		}
	}
	return l.shift(l.view, (x0-x1)/l.x, (y0-y1)/l.y)
}

// hold returns the view with a place at a point of the globe, as [lens.facing] has them. It
// reports false if there's none nearby, as around the poles.
func (l *lens) hold(p Point, right, up float64) (view, bool) {
	sin, cos := math.Sincos(p.Lat * degree)
	if math.Abs(right) >= cos {
		return view{}, false
	}
	lon := math.Asin(right / cos) // how far it is from the middle
	// Then, up is sin*cos(lat) - side*sin(lat).
	side := cos * math.Cos(lon)
	far := math.Hypot(sin, side)
	if math.Abs(up) >= far {
		return view{}, false
	}
	v := view{Point{(math.Acos(up/far) - math.Atan2(side, sin)) / degree, wrap(p.Lon - lon/degree)}, l.view.zoom}
	const most = 45
	if math.Abs(v.Lat-l.view.Lat) > most || math.Abs(wrap(v.Lon-l.view.Lon)) > most {
		return view{}, false
	}
	return l.fit(v), true
}

// angle returns how far apart two places are, in degrees.
func angle(a, b Point) float64 {
	u, v := vector(a), vector(b)
	return math.Acos(min(max(u[0]*v[0]+u[1]*v[1]+u[2]*v[2], -1), 1)) / degree
}

func vector(p Point) [3]float64 {
	sin, cos := math.Sincos(p.Lat * degree)
	sinLon, cosLon := math.Sincos(p.Lon * degree)
	return [3]float64{cos * cosLon, cos * sinLon, sin}
}

// way is the shortest one from a place to another.
type way struct {
	a, b  [3]float64
	angle float64 // in radians
}

func newWay(from, to Point) way {
	return way{vector(from), vector(to), angle(from, to) * degree}
}

// at returns the place that's t of the way, from 0 to 1.
func (w *way) at(t float64) Point {
	p, q := 1-t, t
	if s := math.Sin(w.angle); s > 1e-6 {
		p, q = math.Sin((1-t)*w.angle)/s, math.Sin(t*w.angle)/s
	}
	x, y, z := p*w.a[0]+q*w.b[0], p*w.a[1]+q*w.b[1], p*w.a[2]+q*w.b[2]
	return Point{math.Atan2(z, math.Hypot(x, y)) / degree, math.Atan2(y, x) / degree}
}

// grab is a drag of the map.
type grab struct {
	from   view
	tracks [2]camera.Track
	moved  bool
	x, y   int // how far it's dragged, in cells

	// The pointer can move many times within a frame, and all of the map is drawn anew for each
	// place. So it shows this view until the next one is due, and asked is for when.
	shown      view
	due, asked time.Time
}

// dragFrame is how long a view stays at least during a drag.
const dragFrame = time.Second / 60

// sun returns where the sun is right overhead.
func sun(t time.Time) Point {
	t = t.UTC()
	day := float64(t.YearDay()-1) + float64(t.Hour())/24 + float64(t.Minute())/1440
	// How far the earth is around the sun, and how much that moves noon, in minutes.
	g := 2 * math.Pi * (day - 0.5) / 365.25
	noon := 229.18 * (0.000075 + 0.001868*math.Cos(g) - 0.032077*math.Sin(g) - 0.014615*math.Cos(2*g) - 0.040849*math.Sin(2*g))
	lat := 0.006918 - 0.399912*math.Cos(g) + 0.070257*math.Sin(g) - 0.006758*math.Cos(2*g) + 0.000907*math.Sin(2*g)
	hour := float64(t.Hour()) + float64(t.Minute())/60 + noon/60
	return Point{lat / degree, wrap((12 - hour) * 15)}
}
