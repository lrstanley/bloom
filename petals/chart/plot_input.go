// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"slices"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// near is how far from the pointer [ReachNear] finds data, in columns. A row
// counts as two.
const near = 4

// find returns the hits that the plot's aim is on, one for each series at most.
// It reuses out.
func (m *Plot) find(out []hit) []hit { return m.hitsAt(m.aimed(), out[:0]) }

// hitsAt is find for another aim. It adds them to out.
func (m *Plot) hitsAt(aim aim, out []hit) []hit {
	d := &m.drawn
	if aim.by == aimNone || aim.by == aimKeys && d.away || m.reach >= ReachNone {
		return out
	}
	var at [2]float64
	if aim.by == aimPointer {
		var ok bool
		if at, ok = d.dotAt(aim.cell); !ok {
			return out
		}
		// Later series are over earlier ones.
		for i := len(d.area.hits) - 1; i >= 0 && m.reach == ReachNear; i-- {
			if h := &d.area.hits[i]; h.boxed && d.inBox(h, at) {
				return append(out, *h)
			}
		}
	}
	best, least := d.nearest(func(h *hit) float64 { return m.distance(&aim, h, at) })
	if best == nil {
		return out
	}
	first, main := *best, d.main
	if m.reach == ReachNear {
		if aim.by == aimPointer && least > near {
			return out
		}
		return append(out, first)
	}
	// The other series have a value here too if one is in the same column.
	cell := float64([2]int{d.area.Canvas.across, d.area.Canvas.down}[main])
	for i := range d.area.hits {
		h := &d.area.hits[i]
		if !d.inSight(h) || math.Abs(h.at[main]-first.at[main]) >= cell {
			continue
		}
		j := slices.IndexFunc(out, func(o hit) bool { return o.series == h.series })
		switch {
		case j < 0:
			out = append(out, *h)
		case first.closer(h, &out[j], main):
			out[j] = *h
		}
	}
	slices.SortFunc(out, func(a, b hit) int { return a.series - b.series })
	return out
}

// closer reports whether a is closer to h than b is, along an axis. Histories have
// several values to a column, and show one, so the same column comes first for them.
func (h *hit) closer(a, b *hit, axis int) bool {
	if h.dotted && a.dotted && b.dotted {
		if da, db := math.Abs(a.at[axis]-h.at[axis]), math.Abs(b.at[axis]-h.at[axis]); da != db {
			return da < db
		}
	}
	return math.Abs(a.place(axis)-h.place(axis)) < math.Abs(b.place(axis)-h.place(axis))
}

// nearest returns the hit in sight that's the least far away, and how far that is.
// It's nil if none has a distance.
func (d *drawn) nearest(distance func(*hit) float64) (best *hit, least float64) {
	least = math.Inf(1)
	for i := range d.area.hits {
		if h := &d.area.hits[i]; d.inSight(h) {
			if dist := distance(h); dist < least {
				best, least = h, dist
			}
		}
	}
	return best, least
}

// place returns the value of h on an axis, 0 for x or 1 for y.
func (h *hit) place(axis int) float64 {
	if axis == 1 {
		return h.y
	}
	return h.x
}

// distance returns how far h is from aim, which is at in dots if
// it's the pointer. It's in columns, unless the aim is a value on the axis that
// the data go along.
func (m *Plot) distance(aim *aim, h *hit, at [2]float64) float64 {
	d := &m.drawn
	switch {
	case m.reach == ReachColumn && aim.by != aimPointer:
		return math.Abs(h.place(d.main) - aim.at.place(d.main))
	case m.reach == ReachNear && aim.by == aimKeys:
		if a := &aim.at; h.series == a.series && h.index == a.index {
			return -1 // the same datum, wherever it is now
		}
		at = aim.at.at
	}
	return d.distance(h, at, m.reach == ReachColumn)
}

// distance returns how far h is from a place in dots, in columns. If along is set,
// only the axis that the data go along counts.
func (d *drawn) distance(h *hit, at [2]float64, along bool) float64 {
	c, main := d.area.Canvas, d.main
	if !along {
		return math.Hypot((h.at[0]-at[0])/float64(c.across), 2*(h.at[1]-at[1])/float64(c.down))
	}
	if h.boxed && h.box[main] <= at[main] && at[main] <= h.box[main+2] {
		return 0
	}
	return math.Abs(h.at[main]-at[main]) / float64([2]int{c.across, c.down}[main])
}

// before reports whether the keys get to a before b.
func (m *Plot) before(a, b *hit) bool {
	main := m.drawn.main
	switch {
	case a.place(main) != b.place(main):
		return a.place(main) < b.place(main)
	case m.reach == ReachColumn:
		return false
	case a.series != b.series:
		return a.series < b.series
	}
	return a.index < b.index
}

// step moves the crosshair to the next data, or to the ones before if back is
// set. If far is set, it goes to the last or the first. In a plot that's zoomed in,
// it brings them into sight.
func (m *Plot) step(back, far bool) tea.Cmd {
	m.lookAhead()
	d := &m.drawn
	var from, to *hit
	if len(d.found) > 0 && !far {
		from = &d.found[0]
		if m.aim.by == aimKeys && m.reach == ReachColumn {
			// The series can have different values in one column.
			from = &m.aim.at
		}
	}
	// Without a crosshair, next goes to the first and prev to the last.
	last := back != far
	for i := range d.area.hits {
		h := &d.area.hits[i]
		if !m.reachable(h) {
			continue
		}
		if from != nil && (back && !m.before(h, from) || !back && !m.before(from, h)) {
			continue
		}
		if from != nil && slices.ContainsFunc(d.found, func(f hit) bool { return f.series == h.series && f.index == h.index }) {
			continue // the crosshair is on it already, along with those of other series
		}
		if to == nil || last && m.before(to, h) || !last && m.before(h, to) {
			to = h
		}
	}
	if to != nil {
		m.aimAt(aim{by: aimKeys, at: *to})
		how := slide
		if far {
			how = fly
		}
		return m.act(m.reveal(to), how)
	}
	return nil
}

// stepSeries brings the next named series to the front, or the one before it.
// Past either end, none is. It goes on from the one under the pointer, which then has
// no say until it moves.
func (m *Plot) stepSeries(by int) tea.Cmd {
	n := len(m.series) + 1 // with none, which comes before the first
	for i := (m.chosen() + 1 + by + n) % n; ; i = (i + by + n) % n {
		if i == 0 || m.series[i-1].name != "" {
			m.front, m.over, m.aim.quiet, m.drawn.lit = i-1, -1, true, -1
			return nil
		}
	}
}

// pick runs the plot's OnPick with hits.
func (m *Plot) pick(hits []hit) tea.Cmd {
	if m.onPick == nil || len(hits) == 0 {
		return on.Pass
	}
	return m.onPick(m.data(hits))
}

// onMouse moves the crosshair with the pointer.
func (m *Plot) onMouse(e on.Event) tea.Cmd {
	if _, ok := e.Msg.(tea.MouseMotionMsg); ok && e.Inside {
		m.aimAt(aim{by: aimPointer, cell: [2]int{e.X, e.Y}})
		if m.onHoverPart != nil {
			if cmd := m.hover(m.partAt(e.X, e.Y)); cmd != nil {
				return cmd
			}
		}
	}
	return on.Pass
}

func (m *Plot) onHover(over bool) tea.Cmd {
	if !over && m.aim.by == aimPointer {
		m.aim = aim{}
	}
	if !over && m.part.Kind != PartLegend {
		return m.hover(Part{})
	}
	return nil
}

// onName follows the pointer over the names in the legend.
func (m *Plot) onName(i int, over bool) tea.Cmd {
	switch {
	case over:
		m.over = i
		return m.hover(m.legendPart(i))
	case m.over == i:
		m.over = -1
	}
	if m.part.Kind == PartLegend && m.part.Series == i {
		return m.hover(Part{})
	}
	return nil
}

// toggle hides series i or shows it again, as a click on its name does.
func (m *Plot) toggle(i int) tea.Cmd {
	m.Show(i, !m.Shown(i))
	return m.click(m.legendPart(i))
}

// onClick picks the data under the pointer. A tap has no motion before it, so
// it moves the crosshair there first.
func (m *Plot) onClick(e on.Event) tea.Cmd {
	m.aimAt(aim{by: aimPointer, cell: [2]int{e.X, e.Y}})
	if m.focus == nil {
		m.focused = true
	}
	hits := m.find(nil)
	if m.onClickPart != nil {
		if p := m.partAt(e.X, e.Y); p.Kind != NoPart {
			if m.onPick == nil || len(hits) == 0 {
				return m.click(p)
			}
			return tea.Batch(m.pick(hits), m.click(p))
		}
	}
	return m.pick(hits)
}

// handlers returns the plot's key handlers, for while it has focus.
func (m *Plot) handlers() []key.Handler {
	km := *m.keys.Get()
	if m.sideways() && km.usual() {
		// The data go down and the names in the legend across, so their keys
		// change places.
		swap := func(a, b *key.Binding) { a.Keys, b.Keys, a.Help, b.Help = b.Keys, a.Keys, b.Help, a.Help }
		swap(&km.Prev, &km.SeriesUp)
		swap(&km.Next, &km.SeriesDown)
	}
	step := func(b key.Binding, back, far bool) key.Handler {
		return key.Do(b, func() tea.Cmd { return m.step(back, far) }).When(func() bool { return m.reach < ReachNone })
	}
	hs := []key.Handler{
		step(km.Prev, true, false), step(km.Next, false, false),
		step(km.First, true, true), step(km.Last, false, true),
		key.Do(km.SeriesUp, func() tea.Cmd { return m.stepSeries(-1) }).When(m.legendary),
		key.Do(km.SeriesDown, func() tea.Cmd { return m.stepSeries(1) }).When(m.legendary),
		key.Do(km.Toggle, func() tea.Cmd { return m.toggle(m.chosen()) }).
			When(func() bool { return m.legendary() && m.chosen() >= 0 }),
		key.Do(km.Pick, func() tea.Cmd { m.lookAhead(); return m.pick(m.drawn.found) }).
			When(func() bool { return m.onPick != nil && len(m.drawn.found) > 0 }),
		key.Do(km.Clear, func() tea.Cmd { m.aim, m.front = aim{}, -1; return nil }).
			When(func() bool { return m.aim.by != aimNone || m.front >= 0 }),
	}
	if m.zoom == NoZoom {
		return hs
	}
	return append(hs,
		key.Do(km.ZoomIn, func() tea.Cmd { return m.zoomKeys(1 / zoomStep) }),
		key.Do(km.ZoomOut, func() tea.Cmd { return m.zoomKeys(zoomStep) }).
			When(func() bool { return m.partial(0) || m.partial(1) }),
		key.Do(km.Back, func() tea.Cmd { return m.panKeys(-3 * panStep) }).
			When(func() bool { return m.partial(m.drawn.main) }),
		key.Do(km.Forward, func() tea.Cmd { return m.panKeys(3 * panStep) }).
			When(func() bool { return m.partial(m.drawn.main) }),
		key.Do(km.ResetZoom, m.reset).When(func() bool { _, _, ok := m.Zoomed(); return ok }),
	)
}

// HandleKey handles the keys of the plot's [PlotKeyMap] while it has focus, as
// [key.Run] does. It reports whether it used k, so that the owner can handle
// the keys it didn't use. It's for a program that routes keys itself rather
// than with [bloom.Root.Update].
func (m *Plot) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !m.Focused() {
		return nil, false
	}
	return key.Run(k, m.handlers()...)
}
