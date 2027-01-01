// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package trace

import (
	"cmp"
	"math"
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/internal/camera"
	tea "charm.land/bubbletea/v2"
)

// pointer is where the pointer is over the chart.
type pointer struct {
	on, names bool // over the spans, or the names
	row, x    int
}

// part is what a drag holds on to.
type part uint8

const (
	everything part = iota
	start           // where what's in sight of the overview starts
	end
)

// drag is a drag of the chart or the overview.
type drag struct {
	on    bool
	moved bool
	part  part
	x, y  int
	from  camera.View // what was in sight
	was   camera.View // and before a press beside it brought it there, in the overview
	top   int
}

const (
	zoomStep = 1.25
	keyZoom  = 1.6
	panStep  = 0.08 // how much of what's in sight a step of the wheel moves
	keyPan   = 0.3
	rowStep  = 3
	// filled is how much of the width a span takes once it's zoomed to.
	filled = 0.86
	// mostPlaces is how many times Back can go back.
	mostPlaces = 64
)

// tell runs fn, or without one sends msg.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}

// scale returns how many eighths of a cell a nanosecond is, once the camera is at rest.
func (m *Model) scale() float64 {
	return float64(max(m.paint.w, 1)*eighths) / m.cam.Goal().Size
}

// at returns the time at a cell.
func (m *Model) at(x int) float64 {
	return m.paint.view.Lo + (float64(x)+0.5)/float64(max(m.paint.w, 1))*m.paint.view.Size
}

// box returns the box under the cursor, or nil.
func (m *Model) box() *box {
	if m.sel < 0 {
		return nil
	}
	return &m.scene.boxes[m.scene.boxOf[m.sel]]
}

// row returns the row that the cursor is in. If that's folded away, it's the one it's folded into.
// It's -1 without spans.
func (m *Model) row() int {
	b := m.box()
	for b != nil && b.row < 0 {
		if m.scene.look == Lanes {
			return slices.IndexFunc(m.scene.rows, func(r row) bool { return r.lane == b.lane })
		}
		if b.up < 0 {
			return -1
		}
		b = &m.scene.boxes[b.up]
	}
	if b == nil {
		return -1
	}
	return int(b.row)
}

// hit returns the box at a cell of a row. One that's too short to point at has the cells beside it
// too, if nothing else is there.
func (m *Model) hit(i, x int) (int32, bool) {
	s := m.scene
	if i < 0 || i >= len(s.rows) || s.rows[i].summary {
		return -1, false
	}
	r, p := &s.rows[i], &m.paint
	best, far := -1, 2
	p.blocks = s.blocks(p.blocks[:0], r, p.view, p.w)
	for j, b := range p.blocks {
		from, to := b.cells()
		if d := max(from-x, x-to+1, 0); d < far {
			best, far = j, d
		}
	}
	if best < 0 || far > 0 && p.blocks[best].to-p.blocks[best].x >= tiny {
		return -1, false
	}
	b := p.blocks[best]
	return r.boxes[s.nearest(r, b.first, b.last, m.at(x))], true
}

// pointed returns the box under the pointer.
func (m *Model) pointed() (int32, bool) {
	if !m.pointer.on || m.held.on {
		return -1, false
	}
	return m.hit(m.pointer.row, m.pointer.x)
}

// point puts the cursor on a span, and unfolds what it's in.
func (m *Model) point(i int32) {
	m.sel, m.follow = i, true
	if m.scene.boxes[m.scene.boxOf[i]].row >= 0 {
		return
	}
	if m.scene.look == Waterfall {
		for up := m.graph.spans[i].parent; up >= 0; up = m.graph.spans[up].parent {
			delete(m.closed, m.graph.spans[up].Key)
		}
	} else {
		delete(m.shut, m.graph.lanes[m.graph.spans[i].lane])
	}
	m.arrange()
}

// visit puts the cursor on a box for the user, and tells the program.
func (m *Model) visit(i int32) tea.Cmd {
	if m.focus == nil {
		m.focused = true
	}
	if m.sel >= 0 && m.scene.boxOf[m.sel] == i {
		m.follow = true
		return nil
	}
	m.point(m.scene.boxes[i].span)
	c, _ := m.Cursor()
	return tell(m.onMove, MoveMsg{ID: m.id, Call: c})
}

// span returns when the box under the cursor is, with those in one block with it.
func (m *Model) span() (from, to float64) {
	b := m.box()
	if b.row < 0 {
		return b.from, b.to
	}
	r := &m.scene.rows[b.row]
	first, last := m.scene.run(r, slices.Index(r.boxes, m.scene.boxOf[m.sel]), m.scale())
	return m.scene.boxes[r.boxes[first]].from, m.scene.boxes[r.boxes[last]].to
}

// reveal brings the box under the cursor into sight, if none of it is.
func (m *Model) reveal() tea.Cmd {
	b := m.box()
	if b == nil {
		return nil
	}
	v := m.cam.Goal()
	if in := min(b.to, v.Hi()) - max(b.from, v.Lo); in >= min(b.size(), v.Size/10) {
		return nil
	}
	to := camera.View{Lo: (b.from+b.to)/2 - v.Size/2, Size: v.Size}
	if b.size() > v.Size {
		to.Lo = b.from - v.Size/10
	}
	return m.fly(to)
}

// fly goes to what could be far away.
func (m *Model) fly(to camera.View) tea.Cmd {
	return m.cam.Fly(to, m.styles.Get().Fly, m.now())
}

// slide goes along the axis by so many times what's in sight.
func (m *Model) slide(by float64) tea.Cmd {
	v := m.cam.Goal()
	v.Lo += by * v.Size
	return m.cam.Slide(v, m.styles.Get().Zoom, m.now())
}

// jump is fly, and back goes back to where it was.
func (m *Model) jump(to camera.View) tea.Cmd {
	was := m.cam.Goal()
	cmd := m.fly(to)
	if !m.cam.Goal().Near(was) {
		if m.places = append(m.places, was); len(m.places) > mostPlaces {
			m.places = m.places[1:]
		}
	}
	return cmd
}

// around returns the view in which what's between from and to fills most of the width.
func around(from, to float64) camera.View {
	size := (to - from) / filled
	return camera.View{Lo: (from+to)/2 - size/2, Size: size}
}

// open zooms to the span under the cursor, or if it's as large as it can be, opens it.
func (m *Model) open() tea.Cmd {
	if m.sel < 0 {
		return nil
	}
	was := m.cam.Goal()
	cmd := m.jump(around(m.span()))
	if m.cam.Goal().Near(was) {
		c, _ := m.Cursor()
		return tell(m.onActivate, ActivateMsg{ID: m.id, Call: c})
	}
	return cmd
}

func (m *Model) back() tea.Cmd {
	n := len(m.places)
	if n == 0 {
		return nil
	}
	to := m.places[n-1]
	m.places = m.places[:n-1]
	return m.fly(to)
}

// zoomKey zooms around the cursor, or the middle if that's out of sight.
func (m *Model) zoomKey(times float64) tea.Cmd {
	v := m.cam.Goal()
	at := v.Lo + v.Size/2
	if b := m.box(); b != nil && v.Has(b.from, b.to) {
		at = (max(b.from, v.Lo) + min(b.to, v.Hi())) / 2
	}
	return m.cam.ZoomGoal(times, at, m.styles.Get().Zoom, m.now())
}

// step goes to the next block in the row, or with by below 0, the one before.
func (m *Model) step(by int) tea.Cmd {
	b := m.box()
	if b == nil || b.row < 0 {
		return nil
	}
	s := m.scene
	r := &s.rows[b.row]
	first, last := s.run(r, slices.Index(r.boxes, s.boxOf[m.sel]), m.scale())
	next := last + 1
	if by < 0 {
		if next = first - 1; next >= 0 {
			next, _ = s.run(r, next, m.scale())
		}
	}
	if next < 0 || next >= len(r.boxes) {
		return nil
	}
	return tea.Batch(m.visit(r.boxes[next]), m.reveal())
}

// climb goes to the nearest span in the next row below that has one in sight, or with by below 0,
// above. If none has, it goes to one that's out of sight.
func (m *Model) climb(by int) tea.Cmd {
	s, b, at := m.scene, m.box(), m.row()
	if b == nil || at < 0 {
		return nil
	}
	v := m.cam.Goal()
	aim := min(max((max(b.from, v.Lo)+min(b.to, v.Hi()))/2, v.Lo), v.Hi())
	away := int32(-1)
	for i := at + by; i >= 0 && i < len(s.rows); i += by {
		r := &s.rows[i]
		if r.summary {
			continue
		}
		next := r.boxes[s.nearest(r, 0, len(r.boxes)-1, aim)]
		if o := &s.boxes[next]; v.Has(o.from, o.to) || s.look == Waterfall {
			return tea.Batch(m.visit(next), m.reveal())
		}
		if away < 0 {
			away = next
		}
	}
	if away < 0 {
		return nil
	}
	return tea.Batch(m.visit(away), m.reveal())
}

// slowest goes to the next of the calls that worked the longest themselves, all of them together,
// and brings them into sight.
func (m *Model) slowest(by int) tea.Cmd {
	g, s := m.graph, m.scene
	if m.sel < 0 {
		return nil
	}
	m.ranked = min(m.ranked, len(g.slow)-1)
	if g.slow[m.ranked] == m.box().call {
		m.ranked = min(max(m.ranked+by, 0), len(g.slow)-1)
	} else {
		m.ranked = 0
	}
	c := &g.calls[g.slow[m.ranked]]
	longest := slices.MaxFunc(c.spans, func(a, b int32) int { return int(g.spans[a].self - g.spans[b].self) })
	cmd := m.visit(s.boxOf[longest])
	from, to := math.Inf(1), math.Inf(-1)
	for _, i := range c.spans {
		b := &m.scene.boxes[m.scene.boxOf[i]]
		from, to = min(from, b.from), max(to, b.to)
	}
	return tea.Batch(cmd, m.jump(around(from, to)))
}

// again goes to the next time that the same call is made, or the one before.
func (m *Model) again(by int) tea.Cmd {
	// By box, because one with several spans always has the cursor on the longest of them.
	at, next := m.scene.boxOf[m.sel], int32(-1)
	for _, i := range m.graph.calls[m.box().call].spans {
		if b := m.scene.boxOf[i]; cmp.Compare(b, at) == by && (next < 0 || cmp.Compare(next, b) == by) {
			next = b
		}
	}
	if next < 0 {
		return nil
	}
	return tea.Batch(m.visit(next), m.reveal())
}

// fold folds row i, or unfolds it.
func (m *Model) fold(i int) tea.Cmd {
	s := m.scene
	if i < 0 || i >= len(s.rows) || !m.folds(i) {
		return nil
	}
	i = m.head(i)
	m.top = min(m.top, i) // what's left of a lane that starts out of sight is there
	r := &s.rows[i]
	if s.look == Lanes {
		name := m.graph.lanes[r.lane]
		if m.shut[name] = !m.shut[name]; !m.shut[name] {
			delete(m.shut, name)
		}
	} else {
		k := m.graph.spans[s.boxes[r.boxes[0]].span].Key
		if m.closed[k] = !m.closed[k]; !m.closed[k] {
			delete(m.closed, k)
		}
	}
	m.arrange()
	return nil
}

// foldKey folds what the cursor is in. In [Waterfall], that's the span, or if it made none, the
// one that made it.
func (m *Model) foldKey() tea.Cmd {
	at := m.row()
	if at < 0 {
		return nil
	}
	if b := m.box(); m.scene.look == Waterfall && !m.scene.rows[at].kids && b.up >= 0 {
		cmd := m.visit(b.up)
		return tea.Batch(cmd, m.fold(m.row()))
	}
	return m.fold(at)
}

func (m *Model) foldable() bool {
	at := m.row()
	return at >= 0 && (m.folds(at) || m.scene.look == Waterfall && m.box().up >= 0)
}

// head returns the first row of the lane that row i is in.
func (m *Model) head(i int) int {
	for i > 0 && !m.scene.rows[i].first {
		i--
	}
	return i
}

// folds reports whether there's something to fold in row i, or in the lane that it's in.
func (m *Model) folds(i int) bool { return m.scene.rows[m.head(i)].kids }

func (m *Model) onMouse(names bool) func(on.Event) tea.Cmd {
	return func(e on.Event) tea.Cmd {
		if _, ok := e.Msg.(tea.MouseMotionMsg); ok && e.Inside {
			m.pointer = pointer{on: !names, names: names, row: m.top + e.Y, x: e.X}
		}
		return on.Pass
	}
}

func (m *Model) onHover(over bool) tea.Cmd {
	if !over {
		m.pointer = pointer{}
	}
	return nil
}

// onClick puts the cursor on the span under the pointer. A lane that's folded unfolds.
func (m *Model) onClick(e on.Event) tea.Cmd {
	if m.focus == nil {
		m.focused = true
	}
	at := m.top + e.Y
	if at < len(m.scene.rows) && m.scene.rows[at].summary {
		return m.fold(at)
	}
	if i, ok := m.hit(at, e.X); ok {
		return m.visit(i)
	}
	return nil
}

// onName folds a lane, or with [Waterfall], a span if the click is on its mark. One on its name
// puts the cursor on it.
func (m *Model) onName(e on.Event) tea.Cmd {
	at := m.top + e.Y
	if at >= len(m.scene.rows) {
		return nil
	}
	r := &m.scene.rows[at]
	if m.scene.look == Waterfall && e.X != min(int(r.depth)*indent, m.paint.side/2) {
		return tea.Batch(m.visit(r.boxes[0]), m.reveal())
	}
	return m.fold(at)
}

// onRows scrolls through the rows.
func (m *Model) onRows(_ on.Event, _, dy int) tea.Cmd {
	to := min(max(m.top+dy*rowStep, 0), max(len(m.scene.rows)-m.paint.body, 0))
	if to == m.top {
		return on.Pass
	}
	m.top, m.follow = to, false
	return nil
}

// onWheel zooms around the pointer, in the chart or the overview. In the overview, what's out of
// sight counts as the end of what's in sight that it's nearest to. Sideways, or with shift, it goes
// through time.
func (m *Model) onWheel(overview bool) func(e on.Event, dx, dy int) tea.Cmd {
	return func(e on.Event, dx, dy int) tea.Cmd { return m.wheel(e, dx, dy, overview) }
}

func (m *Model) wheel(e on.Event, dx, dy int, overview bool) tea.Cmd {
	was := m.cam.Goal()
	if e.Msg.Mouse().Mod.Contains(tea.ModShift) && dx == 0 {
		dx, dy = dy, 0
	}
	var cmd tea.Cmd
	if dx != 0 {
		cmd = m.slide(float64(dx) * panStep)
	} else {
		// What's under the pointer now, rather than in the last frame, so that it stays there
		// through many turns of the wheel.
		now := m.now()
		v := m.cam.At(now)
		if overview {
			v = m.cam.Whole()
		}
		at := v.Lo + (float64(e.X)+0.5)/float64(max(m.paint.w, 1))*v.Size
		cmd = m.cam.Zoom(math.Pow(zoomStep, float64(dy)), at, m.styles.Get().Zoom, now)
	}
	if m.cam.Goal().Near(was) && was.Near(m.cam.Whole()) {
		return on.Pass // there's nothing more to see, so what's around the chart can scroll
	}
	return cmd
}

// onDrag moves the chart along with the pointer. Once it's let go, it coasts. A drag that's canceled
// puts it back.
func (m *Model) onDrag(e on.Event) tea.Cmd {
	now, h := m.now(), &m.held
	if _, pressed := e.Msg.(tea.MouseClickMsg); pressed {
		m.cam.Hold(now)
		m.track.Reset()
		m.track.Add(e.X, now)
		*h = drag{on: true, x: e.X, y: e.Y, from: m.cam.Goal(), top: m.top}
		return nil
	}
	was := *h
	if e.Done {
		*h = drag{}
	}
	if e.Canceled && was.moved {
		m.cam.Set(was.from)
		m.top = was.top
	}
	if e.Canceled || !was.on {
		return nil
	}
	if e.Done {
		if !was.moved || !m.styles.Get().Coast {
			return nil
		}
		perCell := was.from.Size / float64(max(m.paint.w, 1))
		return m.cam.Coast(-m.track.Speed(now)*perCell, perCell/eighths, now)
	}
	if e.X == h.x && e.Y == h.y && !h.moved {
		return nil
	}
	h.moved = true
	m.track.Add(e.X, now)
	v := h.from
	v.Lo -= float64(e.X-h.x) / float64(max(m.paint.w, 1)) * v.Size
	m.cam.Set(v)
	if e.Y != h.y {
		m.top, m.follow = h.top-(e.Y-h.y), false
	}
	m.top = max(min(m.top, len(m.scene.rows)-m.paint.body), 0)
	return nil
}

// leastGrip is the least width of what's in sight of the overview whose ends can be dragged.
const leastGrip = 4

// onOverview moves what's in sight, or one of its ends. A press beside it brings it there first.
func (m *Model) onOverview(e on.Event) tea.Cmd {
	h, w, whole := &m.held, float64(max(m.paint.w, 1)), m.cam.Whole()
	if _, pressed := e.Msg.(tea.MouseClickMsg); pressed {
		m.cam.Hold(m.now())
		*h = drag{on: true, x: e.X, y: e.Y, from: m.cam.Goal(), was: m.cam.Goal()}
		switch from, to := m.paint.window(); {
		case e.X < from || e.X >= to:
			h.from.Lo = whole.Lo + (float64(e.X)+0.5)/w*whole.Size - h.from.Size/2
			cmd := m.cam.Slide(h.from, m.styles.Get().Zoom, m.now())
			h.from = m.cam.Goal()
			return cmd
		case to-from < leastGrip:
		case e.X == from:
			h.part = start
		case e.X == to-1:
			h.part = end
		}
		return nil
	}
	if e.Done || !h.on {
		if e.Canceled && h.moved {
			m.cam.Set(h.was)
		}
		*h = drag{}
		return nil
	}
	if e.X == h.x && !h.moved {
		return nil
	}
	h.moved = true
	by, v := float64(e.X-h.x)/w*whole.Size, h.from
	switch h.part {
	case everything:
		v.Lo += by
	case start:
		by = min(by, v.Size-whole.Size/w)
		v.Lo, v.Size = v.Lo+by, v.Size-by
	case end:
		v.Size = max(v.Size+by, whole.Size/w)
	}
	m.cam.Set(v)
	return nil
}

// handlers returns the chart's key handlers, for while it has focus.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	has := func() bool { return m.sel >= 0 }
	do := func(b key.Binding, fn func() tea.Cmd) key.Handler {
		return key.Do(b, func() tea.Cmd { m.pointer = pointer{}; return fn() }).When(has)
	}
	by := func(b key.Binding, fn func(int) tea.Cmd, n int) key.Handler {
		return do(b, func() tea.Cmd { return fn(n) })
	}
	zoomed := func() bool { return has() && !m.cam.Goal().Near(m.cam.Whole()) }
	repeats := func() bool { return has() && len(m.graph.calls[m.box().call].spans) > 1 }
	return append([]key.Handler{
		by(km.Left, m.step, -1), by(km.Right, m.step, 1), by(km.Up, m.climb, -1), by(km.Down, m.climb, 1),
		do(km.Caller, func() tea.Cmd { return tea.Batch(m.visit(m.box().up), m.reveal()) }).
			When(func() bool { return has() && m.box().up >= 0 }),
		by(km.NextSlowest, m.slowest, 1), by(km.PrevSlowest, m.slowest, -1),
		by(km.NextSame, m.again, 1).When(repeats), by(km.PrevSame, m.again, -1).When(repeats),
		do(km.Open, m.open),
		do(km.Back, m.back).When(func() bool { return len(m.places) > 0 }),
		do(km.ZoomIn, func() tea.Cmd { return m.zoomKey(1 / keyZoom) }),
		do(km.ZoomOut, func() tea.Cmd { return m.zoomKey(keyZoom) }).When(zoomed),
		do(km.Whole, func() tea.Cmd { return m.jump(m.cam.Whole()) }).When(zoomed),
		do(km.PanLeft, func() tea.Cmd { return m.slide(-keyPan) }).When(zoomed),
		do(km.PanRight, func() tea.Cmd { return m.slide(keyPan) }).When(zoomed),
		do(km.Start, func() tea.Cmd { return m.edge(false) }).When(zoomed),
		do(km.End, func() tea.Cmd { return m.edge(true) }).When(zoomed),
		do(km.Fold, m.foldKey).When(m.foldable),
		key.Show(bloom.DefaultDragKeyMap().Cancel).When(func() bool { return m.held.moved }), // the root handles it
	}, m.more...)
}

// edge goes to where the trace starts, or to where it ends.
func (m *Model) edge(last bool) tea.Cmd {
	v := m.cam.Goal()
	if v.Lo = m.cam.Whole().Lo; last {
		v.Lo = m.cam.Whole().Hi() - v.Size
	}
	return m.fly(v)
}
