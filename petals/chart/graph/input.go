// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package graph

import (
	"cmp"
	"image"
	"math"
	"slices"
	"time"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/camera"
	tea "charm.land/bubbletea/v2"
)

// spotted is what's at a cell: an item, or the name of a group in its frame.
type spotted struct{ item, frame int } // each is -1 for none

// drag is what goes along with the pointer while a button is down.
type drag struct {
	on, moved bool
	node      bool // or else it's the graph
	from      image.Point
	x, y      float64
	bodies    []body // before it
	tracks    [2]camera.Track
}

// pointed returns what's under the pointer.
func (m *Model) pointed(now time.Time) spotted {
	if !m.pointer.on {
		return spotted{-1, -1}
	}
	return m.under(m.pointer.x, m.pointer.y, now)
}

// under returns what's at a cell of the graph's node.
func (m *Model) under(x, y int, now time.Time) spotted {
	s, at := m.scene, image.Pt(x, y)
	if s == nil || !at.In(m.drawn.body) {
		return spotted{-1, -1}
	}
	at = at.Add(m.sight(now).Min)
	// Those that are drawn last are on top.
	if i, ok := s.at[m.sel]; ok && at.In(s.items[i].rect) {
		return spotted{i, -1}
	}
	for i, v := range slices.Backward(s.items) {
		if at.In(v.rect) {
			return spotted{i, -1}
		}
	}
	for i := range s.frames {
		if at.In(s.title(&s.frames[i])) {
			return spotted{-1, i}
		}
	}
	return spotted{-1, -1}
}

// title returns where the name of an open group is, in the line around it.
func (s *scene) title(f *item) image.Rectangle {
	w := min(s.method.StringWidth(s.unfolded+" "+f.text)+2, f.rect.Dx()-4)
	return image.Rect(f.rect.Min.X+2, f.rect.Min.Y, f.rect.Min.X+2+w, f.rect.Min.Y+1)
}

// tell gives msg to fn, or without one, sends it.
func tell[M any](fn func(M) tea.Cmd, msg M) tea.Cmd {
	if fn != nil {
		return fn(msg)
	}
	return func() tea.Msg { return msg }
}

// choose selects an item, and tells the program if it's another one.
func (m *Model) choose(i int) tea.Cmd {
	k := m.scene.items[i].key
	if k == m.sel {
		return nil
	}
	m.sel = k
	n, _ := m.find(k)
	return tell(m.onMove, MoveMsg{ID: m.id, Node: n})
}

// goTo selects an item for a key, and brings it into sight.
func (m *Model) goTo(i int) tea.Cmd {
	if i < 0 {
		return nil
	}
	m.keyed, m.pointer.on = true, false
	cmd := m.choose(i)
	return tea.Batch(cmd, m.reveal(m.styles.Get().Pan))
}

// around is how much of what's beside a node comes into sight with it, in cells.
const (
	aroundX = 4
	aroundY = 1
)

// reveal brings the selected node into sight.
func (m *Model) reveal(tr style.Transition) tea.Cmd {
	s := m.scene
	i, ok := s.at[m.sel]
	if !ok {
		m.revealing = false
		return nil
	}
	if m.drawn.body.Empty() {
		m.revealing = true
		return nil
	}
	m.revealing = false
	r := s.items[i].rect
	now := m.now()
	was := [2]camera.View{m.cams[0].Goal(), m.cams[1].Goal()}
	for c, ends := range [2][3]int{{r.Min.X, r.Max.X, aroundX}, {r.Min.Y, r.Max.Y, aroundY}} {
		v := was[c]
		room := max(min(float64(ends[2]), (v.Size-float64(ends[1]-ends[0]))/2), 0)
		lo, hi := float64(ends[0])-room, float64(ends[1])+room
		if v.Hi() < hi {
			v.Lo = hi - v.Size
		}
		v.Lo = math.Floor(min(v.Lo, lo))
		_ = m.cams[c].Slide(v, tr, now) // the frames are for both
	}
	if was != [2]camera.View{m.cams[0].Goal(), m.cams[1].Goal()} {
		m.placed = max(m.placed, revealed)
	}
	return m.travel(now)
}

// travel draws the frames of the cameras.
func (m *Model) travel(now time.Time) tea.Cmd {
	return m.frames(max(m.cams[0].Left(now), m.cams[1].Left(now)))
}

// pan moves the graph by so many cells, and reports whether it can.
func (m *Model) pan(right, down int) (tea.Cmd, bool) {
	now, tr := m.now(), m.styles.Get().Pan
	moved := false
	for c, by := range [2]int{right, down} {
		v := m.cams[c].Goal()
		v.Lo += float64(by)
		before := m.cams[c].Goal()
		_ = m.cams[c].Slide(v, tr, now) // the frames are for both
		moved = moved || !before.Near(m.cams[c].Goal())
	}
	if moved {
		m.placed = panned
	}
	return m.travel(now), moved
}

// reset goes back to the start.
func (m *Model) reset() tea.Cmd {
	now, tr := m.now(), m.styles.Get().Pan
	if m.scene.flow == Free {
		m.home = m.scene.bounds()
	}
	at, body := m.startAt(m.drawn.body.Size()), m.drawn.body.Size()
	_ = m.cams[0].Slide(camera.View{Lo: float64(at.X), Size: float64(body.X)}, tr, now)
	_ = m.cams[1].Slide(camera.View{Lo: float64(at.Y), Size: float64(body.Y)}, tr, now)
	return m.travel(now)
}

// joined returns which items have an edge to or from item i.
func (m *Model) joined(i int) []bool {
	s := m.scene
	out := make([]bool, len(s.items))
	for _, l := range m.links {
		a, b := s.holding(m, l.from), s.holding(m, l.to)
		if a == i && b >= 0 {
			out[b] = true
		}
		if b == i && a >= 0 {
			out[a] = true
		}
	}
	return out
}

// step goes to the nearest item to the right or down, each of which is -1, 0 or 1. One that's
// joined to the selected one counts as nearer.
func (m *Model) step(right, down int) tea.Cmd {
	s := m.arranged()
	from, ok := s.at[m.sel]
	if !ok {
		return m.goTo(m.first())
	}
	a, joined := s.items[from].rect, m.joined(from)
	best, least := -1, math.Inf(1)
	for i := range s.items {
		b := s.items[i].rect
		to := b.Min.Add(b.Max).Sub(a.Min).Sub(a.Max) // twice as far as the middles are apart
		along, across := to.X*right+2*to.Y*down, 2*to.Y*right+to.X*down
		side := max(b.Min.Y-a.Max.Y, a.Min.Y-b.Max.Y) * 2
		if down != 0 {
			side = max(b.Min.X-a.Max.X, a.Min.X-b.Max.X)
		}
		if i == from || along <= 0 || side >= 0 && along < side { // not that way
			continue
		}
		score := float64(along) + math.Abs(float64(across)) + 4*float64(max(side, 0))
		if joined[i] {
			score /= 3
		}
		if score < least {
			best, least = i, score
		}
	}
	return m.goTo(best)
}

// order returns the items in the order that the graph goes.
func (m *Model) order() []int {
	s := m.scene
	out := make([]int, len(s.items))
	for i := range out {
		out[i] = i
	}
	if s.flow == Free {
		return out
	}
	slices.SortStableFunc(out, func(i, k int) int {
		a, b := s.items[i].rect.Min, s.items[k].rect.Min
		if s.flow == Down {
			a, b = image.Pt(a.Y, a.X), image.Pt(b.Y, b.X)
		}
		return cmp.Or(a.X-b.X, a.Y-b.Y)
	})
	return out
}

// first returns where the first key goes: to the first item in sight.
func (m *Model) first() int {
	order, in := m.order(), m.sight(m.now())
	for _, i := range order {
		if m.scene.items[i].rect.In(in) {
			return i
		}
	}
	if len(order) > 0 {
		return order[0]
	}
	return -1
}

// skip goes on by so many in the order of the graph.
func (m *Model) skip(by int) tea.Cmd {
	s := m.arranged()
	order := m.order()
	at, ok := s.at[m.sel]
	if !ok {
		return m.goTo(m.first())
	}
	i := slices.Index(order, at) + by
	return m.goTo(order[min(max(i, 0), len(order)-1)])
}

// open activates an item, or unfolds it if it's a group.
func (m *Model) open(i int) tea.Cmd {
	it := &m.scene.items[i]
	if it.group >= 0 {
		return m.fold(it.group, false)
	}
	return tell(m.onActivate, ActivateMsg{ID: m.id, Node: m.nodes[it.node]})
}

// fold folds or unfolds a group for the user.
func (m *Model) fold(g int, folded bool) tea.Cmd {
	k, was := m.groups[g].Key, m.sel
	m.pin = k
	if it, ok := m.scene.at[m.sel]; ok && folded && m.scene.items[it].in == g {
		m.pin = m.sel
	}
	m.SetFolded(k, folded)
	m.arranged()
	m.revealing = m.revealing || m.sel != was // even from out of sight
	return tea.Batch(tell(m.onFold, FoldMsg{ID: m.id, Group: k, Folded: folded}), m.Settle())
}

// foldable returns the group that the key folds or unfolds, or -1.
func (m *Model) foldable() int {
	s := m.scene
	if s == nil {
		return -1
	}
	i, ok := s.at[m.sel]
	if !ok {
		return -1
	}
	return max(s.items[i].group, s.items[i].in)
}

func (m *Model) onHover(over bool) tea.Cmd {
	m.pointer.on = m.pointer.on && over
	return nil
}

// onMouse follows the pointer.
func (m *Model) onMouse(e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); ok && e.Inside {
		m.pointAt(e)
	}
	return on.Pass
}

func (m *Model) pointAt(e on.Event) { m.pointer.on, m.pointer.x, m.pointer.y = true, e.X, e.Y }

// onClick opens what's under the pointer.
func (m *Model) onClick(e on.Event) tea.Cmd {
	if m.focus == nil {
		m.focused = true
	}
	m.pointAt(e)
	m.keyed = false
	switch at := m.under(e.X, e.Y, m.now()); {
	case at.item >= 0:
		cmd := m.choose(at.item)
		return tea.Batch(cmd, m.open(at.item))
	case at.frame >= 0:
		return m.fold(m.scene.frames[at.frame].group, true)
	}
	m.sel = ""
	return nil
}

// How many cells a step of the wheel moves the graph.
const (
	wheelX = 6
	wheelY = 3
)

func (m *Model) onWheel(e on.Event, dx, dy int) tea.Cmd {
	m.pointAt(e)
	cmd, moved := m.pan(dx*wheelX, dy*wheelY)
	if !moved {
		return on.Pass // such as to what scrolls around it
	}
	return cmd
}

// onDrag moves the graph with the pointer, or with [Free], the node that it's on.
func (m *Model) onDrag(e on.Event) tea.Cmd {
	now := m.now()
	h := &m.held
	by := e.Screen.Sub(e.Start)
	if !h.on {
		if e.Done {
			return on.Pass
		}
		*h = drag{on: true}
		m.cams[0].Hold(now)
		m.cams[1].Hold(now)
		h.from = m.sight(now).Min
		if at := m.under(e.X-by.X, e.Y-by.Y, now); at.item >= 0 && m.scene.flow == Free {
			b := &m.sim.bodies[at.item]
			h.node, h.x, h.y, h.bodies = true, b.x, b.y, slices.Clone(m.sim.bodies)
			m.sim.held, m.sim.hx, m.sim.hy = at.item, b.x, b.y
		}
	}
	if h.node && (m.sim.held < 0 || m.scene.flow != Free) {
		// The nodes were placed anew, so there's nothing to drag until the button comes up.
		if e.Done {
			*h = drag{}
		}
		return nil
	}
	h.moved = h.moved || by != image.Point{}
	m.moved = m.moved || h.moved && h.node
	if e.Done {
		defer func() { *h = drag{} }()
	}
	switch {
	case e.Canceled:
		if h.node && h.moved {
			m.sim.held, m.sim.bodies, m.sim.heat = -1, h.bodies, 0
			m.follow()
			return nil
		}
		m.hold(h.from)
		return nil
	case !h.moved:
		return on.Pass // it's a click
	}
	m.pointer.on, m.placed = false, panned
	if h.node {
		// It stays under the pointer, as the graph doesn't move.
		left := m.carry(h.x+float64(by.X), h.y+2*float64(by.Y), now)
		if e.Done {
			left = m.drop(now)
		}
		m.follow()
		return m.frames(left)
	}
	m.hold(h.from.Sub(by))
	if !e.Done {
		h.tracks[0].Add(by.X, now)
		h.tracks[1].Add(by.Y, now)
		return nil
	}
	if !m.styles.Get().Coast {
		return nil
	}
	for c := range m.cams {
		_ = m.cams[c].Coast(-h.tracks[c].Speed(now), 1, now) // the frames are for both
	}
	return m.travel(now)
}

// hold shows the graph from a cell on.
func (m *Model) hold(at image.Point) {
	body := m.drawn.body.Size()
	m.cams[0].Set(camera.View{Lo: float64(at.X), Size: float64(body.X)})
	m.cams[1].Set(camera.View{Lo: float64(at.Y), Size: float64(body.Y)})
}

// handlers returns the graph's key handlers, for while it has focus.
func (m *Model) handlers() []key.Handler {
	km := m.keys.Get()
	some := func() bool { return len(m.nodes) > 0 }
	chosen := func() bool { return m.sel != "" }
	step := func(b key.Binding, right, down int) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.step(right, down) }).When(some)
	}
	skip := func(b key.Binding, by int) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.skip(by) }).When(some)
	}
	end := func(b key.Binding, last bool) key.Handler {
		return key.Do(b, func() tea.Cmd {
			m.arranged()
			order := m.order()
			if last {
				return m.goTo(order[len(order)-1])
			}
			return m.goTo(order[0])
		}).When(some)
	}
	pan := func(b key.Binding, right, down int) key.Handler {
		return key.Do(b, func() tea.Cmd {
			body := m.drawn.body.Size().Div(4)
			cmd, _ := m.pan(right*max(body.X, 1), down*max(body.Y, 1))
			return cmd
		}).When(some)
	}
	return []key.Handler{
		step(km.Left, -1, 0), step(km.Right, 1, 0), step(km.Up, 0, -1), step(km.Down, 0, 1),
		end(km.First, false), end(km.Last, true), skip(km.Next, 1), skip(km.Prev, -1),
		key.Do(km.Open, func() tea.Cmd {
			i, ok := m.arranged().at[m.sel]
			if !ok {
				return nil
			}
			return m.open(i)
		}).When(chosen),
		key.Do(km.Fold, func() tea.Cmd {
			m.arranged()
			g := m.foldable()
			if g < 0 {
				return nil
			}
			return m.fold(g, !m.scene.shut[g])
		}).When(func() bool { return m.foldable() >= 0 }),
		key.Do(km.Reach, func() tea.Cmd { m.reach = (m.reach + 1) % Reach(len(reachNames)); return nil }).When(chosen),
		pan(km.PanLeft, -1, 0), pan(km.PanRight, 1, 0), pan(km.PanUp, 0, -1), pan(km.PanDown, 0, 1),
		key.Do(km.Reset, m.reset).When(func() bool { return m.placed != atStart }),
		key.Do(km.Clear, func() tea.Cmd { m.sel = ""; return nil }).When(chosen),
	}
}

// HandleKey handles the keys of the graph's [KeyMap] while it has focus, as [key.Run] does. It
// reports whether it used k, so that the owner can handle the keys it didn't use. It's for a
// program that routes keys itself rather than with [bloomfx.dev/bloom.Root.Update].
func (m *Model) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}
