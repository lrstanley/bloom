// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"image"
	"math"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/camera"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/safe"
	"github.com/charmbracelet/x/ansi"
)

const (
	// unlimited is the room of a graph without a limit to it, as when a [bloom.Scroll] measures
	// what's in it. One that's Free then takes usualWidth and usualHeight.
	unlimited   = 1 << 15
	usualWidth  = 80
	usualHeight = 20

	leastLegend = 6 // the height from which on there's room for the legend
)

// dims is where the parts of a graph are, in cells.
type dims struct {
	w, h   int
	body   image.Rectangle
	legend bool // it's in the last row
}

// placed is why a graph isn't where it starts.
type placed uint8

const (
	atStart  placed = iota
	revealed        // the selected node wasn't in sight there
	panned          // the user moved it
)

// looks is what the places of everything depend on, besides what the program sets.
type looks struct {
	look             Look
	method           ansi.Method
	folded, unfolded string
	glyphs           [len(statusNames)]string
}

func (st *Styles) looks(method ansi.Method) looks {
	k := looks{look: st.Look, method: method, folded: st.Folded, unfolded: st.Unfolded}
	for i := range k.glyphs {
		k.glyphs[i] = st.Glyphs[Status(i)] //nolint:gosec // there are only a few.
	}
	return k
}

// arranged returns where everything is, as of now.
func (m *Model) arranged() *scene {
	st := m.styles.Get()
	return m.arrangedIn(&st, m.paint.Method)
}

func (m *Model) arrangedIn(st *Styles, method ansi.Method) *scene {
	now := m.now()
	if m.flow == Free && m.scene != nil && m.scene.flow == Free {
		if !st.Settle && !m.sim.last.IsZero() { // it began before the theme was known
			m.sim.settle()
		}
		m.sim.catchUp(now)
		m.follow()
	}
	if k := st.looks(method); m.stale || m.scene == nil || m.scene.looks != k {
		was := m.scene
		m.arrange(st, k)
		m.keep(was)
	}
	return m.scene
}

// keep has what's selected stay where it is on screen, after the rest was arranged anew.
func (m *Model) keep(was *scene) {
	s := m.scene
	key := m.pin
	m.pin = ""
	if key == "" {
		key = m.sel
	}
	before := m.sel
	if _, ok := s.at[m.sel]; !ok && m.sel != "" {
		// It's in a group that was folded, or is one that was unfolded.
		m.sel = ""
		if i, known := m.index[key]; known {
			if it := s.holding(m, i); it >= 0 {
				m.sel = s.items[it].key
			}
		}
	}
	body := m.drawn.body.Size()
	if was == nil || body.X <= 0 || body.Y <= 0 {
		return
	}
	if m.placed != panned && was.looks != s.looks {
		m.placed, m.revealing = atStart, true // as if it had looked like that from the start
		return
	}
	if m.placed == atStart {
		m.revealing = m.revealing || m.sel != before && m.sel != ""
		return
	}
	now := m.now()
	from, ok := was.find(key)
	if !ok {
		in := m.sight(now)
		for i := range was.items {
			it := &was.items[i]
			if _, there := s.at[it.key]; there && it.rect.Overlaps(in) {
				from, key, ok = it.rect, it.key, true
				break
			}
		}
	}
	to, there := s.find(key)
	if !there {
		to, there = s.find(m.sel)
	}
	if !ok || !there {
		return
	}
	at := [2]float64{m.cams[0].Goal().Lo, m.cams[1].Goal().Lo}
	in := image.Rectangle{Max: body}.Add(image.Pt(int(at[0]), int(at[1])))
	by := to.Min.Sub(from.Min)
	// What the user moved out of sight stays there.
	if (by != image.Point{} || m.sel != before) && m.sel != "" && from.Overlaps(in) {
		m.revealing = true
	}
	if by == (image.Point{}) {
		return
	}
	m.limit(body, now)
	m.cams[0].Set(camera.View{Lo: at[0] + float64(by.X), Size: float64(body.X)})
	m.cams[1].Set(camera.View{Lo: at[1] + float64(by.Y), Size: float64(body.Y)})
}

// find returns the cells of the item, or of the frame, with a key.
func (s *scene) find(key string) (image.Rectangle, bool) {
	if i, ok := s.at[key]; ok {
		return s.items[i].rect, true
	}
	for i := range s.frames {
		if s.frames[i].key == key {
			return s.frames[i].rect, true
		}
	}
	return image.Rectangle{}, false
}

// limit sets how far the graph can be moved, when it's seen through so many cells.
func (m *Model) limit(body image.Point, now time.Time) {
	whole := image.Rectangle{Max: m.scene.size}
	if m.scene.flow == Free {
		// As nodes move, the sides do too, so there has to be some room for that.
		whole = m.scene.bounds()
		whole.Min = whole.Min.Sub(body.Div(2))
		whole.Max = whole.Max.Add(body).Sub(body.Div(2))
	}
	m.cams[0].limit(whole.Min.X, whole.Max.X, body.X, m.scene.flow == Free && m.placed != atStart, now)
	m.cams[1].limit(whole.Min.Y, whole.Max.Y, body.Y, m.scene.flow == Free && m.placed != atStart, now)
}

// axis is what's in sight of one side of the graph.
type axis struct{ camera.Camera }

// limit sets where the axis starts and ends, and how much of it is in sight. If that's more than
// there is, it's in the middle. With stays, what's in sight now can stay there.
func (a *axis) limit(lo, hi, size int, stays bool, now time.Time) {
	was, moving := a.At(now), a.Moving(now)
	if extra := size - (hi - lo); extra > 0 {
		lo -= extra / 2
		hi = lo + size
	}
	whole := camera.View{Lo: float64(lo), Size: float64(hi - lo)}
	if stays && was.Size > 0 {
		whole.Lo = min(whole.Lo, was.Lo)
		whole.Size = max(float64(hi), was.Lo+float64(size)) - whole.Lo
	}
	a.Limit(whole, float64(size))
	if int(was.Size) != size || !moving {
		a.Set(camera.View{Lo: was.Lo, Size: float64(size)})
	}
}

// startAt returns what's in sight until the graph is moved: the start of it, or with [Free], the
// middle.
func (m *Model) startAt(body image.Point) (at image.Point) {
	s := m.scene
	if s.flow == Free {
		return m.home.Min.Add(m.home.Max).Sub(body).Div(2)
	}
	if len(s.items) == 0 {
		return at
	}
	first := s.items[0].rect
	for i := range s.items {
		if r := s.items[i].rect; s.flow == Down && r.Min.Y < first.Min.Y || s.flow == Right && r.Min.X < first.Min.X {
			first = r
		}
	}
	mid := first.Min.Add(first.Max).Sub(body).Div(2)
	if s.flow == Down {
		return image.Pt(mid.X, 0)
	}
	return image.Pt(0, mid.Y)
}

// lookAt points the cameras.
func (m *Model) lookAt(now time.Time) {
	body := m.drawn.body.Size()
	if body.X <= 0 || body.Y <= 0 {
		return
	}
	m.limit(body, now)
	if m.placed == atStart {
		at := m.startAt(body)
		m.cams[0].Set(camera.View{Lo: float64(at.X), Size: float64(body.X)})
		m.cams[1].Set(camera.View{Lo: float64(at.Y), Size: float64(body.Y)})
	}
	if m.revealing {
		_ = m.reveal(style.Transition{}) // which has no frames
	}
}

// sight returns the cells of the graph that are in sight.
func (m *Model) sight(now time.Time) image.Rectangle {
	at := image.Pt(int(math.Round(m.cams[0].At(now).Lo)), int(math.Round(m.cams[1].At(now).Lo)))
	return image.Rectangle{Min: at, Max: at.Add(m.drawn.body.Size())}
}

// dims works out what fits in avail.
func (m *Model) dims(avail bloom.Size) dims {
	d := dims{w: avail.W, h: avail.H}
	if d.w >= unlimited || d.h >= unlimited {
		size := image.Pt(usualWidth, usualHeight)
		if m.flow != Free {
			if size = m.arranged().size; m.legend {
				size.Y++
			}
		}
		if d.w >= unlimited {
			d.w = size.X
		}
		if d.h >= unlimited {
			d.h = size.Y
		}
	}
	bottom := d.h
	if d.legend = m.legend && d.h >= leastLegend && len(m.nodes) > 0; d.legend {
		bottom--
	}
	d.body = image.Rect(0, 0, d.w, bottom)
	return d
}

// Measure implements [bloom.Measurer]. A graph with layers is as large as that takes. One that's
// [Free] takes all the room that there is.
func (m *Model) Measure(avail bloom.Size) bloom.Size {
	d := m.dims(avail)
	if m.flow != Free {
		s := m.arranged()
		size := s.size
		if len(s.items) == 0 {
			size = image.Pt(m.paint.Method.StringWidth(m.empty), 1)
		}
		if m.legend && len(s.items) > 0 {
			size.Y++
		}
		d.w, d.h = min(d.w, size.X), min(d.h, size.Y)
	}
	return bloom.Size{W: d.w, H: d.h}
}

// Layout implements [bloom.Child]. What doesn't fit can be brought into sight. If there's little
// room, the legend goes.
//
// Layout remembers what's where, for the handlers it makes. The handlers change the graph when
// they run.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	if ctx.Width() <= 0 || ctx.Height() <= 0 {
		return nil
	}
	st, now := m.styles.Ref(ctx), m.now()
	p := &m.paint
	p.Method = ctx.WidthMethod()
	m.arrangedIn(st, p.Method)
	m.drawn = m.dims(ctx.Size())
	m.lookAt(now)
	p.dims, p.m, p.st, p.in = m.drawn, m, st, m.sight(now)
	p.focused = drawfocus.Shown(ctx, m.Focused(), m.focus)
	p.light = m.lit()
	p.over = m.pointed(now)

	node := bloom.Drawable(p).ID(m.id).On(
		on.Hover(m.onHover), on.Mouse(m.onMouse), on.ClickAt(m.onClick), on.ScrollAt(m.onWheel), on.Drag(m.onDrag),
	)
	// With the model's focus, the Root moves the focus to this node on a click, and
	// gives it keys while it has the focus. Without, the node would get keys wherever
	// the focus is, so it has them only while it's focused.
	if m.focus != nil || m.focused {
		node = node.Keys(m.handlers()...)
	}
	if m.focus != nil {
		node = node.Focusable()
	}
	placed := bloom.Column(bloom.Fixed(p.h, bloom.Row(bloom.Fixed(p.w, node))))
	at := p.over.item
	if at < 0 && p.focused && m.keyed {
		if i, ok := m.scene.at[m.sel]; ok {
			at = i
		}
	}
	if at < 0 || m.held.moved {
		return placed
	}
	it := &m.scene.items[at]
	beside := it.rect.Sub(p.in.Min).Intersect(p.body)
	if beside.Empty() {
		return placed
	}
	tip := m.tipFor(it, st)
	if tip == nil {
		return placed
	}
	return bloom.Overlay(placed, bloom.Layer(bloom.Box(st.Tip, tip)).
		AnchorTo(m.id, bloom.Top).AnchorIn(beside).AnchorAlign(bloom.Center).Float().Inert())
}

// tipFor returns what the box beside an item shows, or nil for none.
func (m *Model) tipFor(it *item, st *Styles) bloom.Child {
	n, _ := m.find(it.key)
	if m.tip != nil {
		return m.tip(n)
	}
	detail := safe.Line(n.Detail)
	if !it.cut && (detail == "" || st.Look == Boxed) {
		return nil
	}
	rows := []bloom.Child{bloom.Text(st.TipTitle.Render(safe.Line(n.Text)))}
	if detail != "" {
		rows = append(rows, bloom.Text(st.TipText.Render(detail)))
	}
	return bloom.Column(rows...)
}
