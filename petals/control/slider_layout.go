// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// minTrack is the length in cells that a track filling its room keeps. The
// value and the label are dropped before the track gets shorter.
const minTrack = 4

// maxTicks is the most ticks that [Slider.TickEvery] shows. With more, which
// no track has room for, it shows none.
const maxTicks = 1000

// trackIn returns the length of a track that fills room cells. More room than
// any screen has means that there's no limit, as when a [bloom.Scroll]
// measures what's in it. The track is then 10 cells long, rather than as many
// as there are.
func trackIn(room int) int {
	if room >= 1<<15 {
		return 10
	}
	return room
}

// Layout implements [bloom.Child]. It draws the label, the track with its
// ticks, and the value, across the screen or down it. The track fills the
// room it's given, unless [Slider.Length] sets how long it is. When there
// isn't enough room, the value is dropped first, and then the label.
//
// Layout doesn't change the slider. The handlers it makes do, when they run.
func (m *Slider) Layout(ctx bloom.Context) bloom.Child {
	m.method = ctx.WidthMethod()
	st := m.styles.Ref(ctx)
	focused := drawfocus.Visible(ctx, m.Focused(), m.focus)

	label, value := st.Label, st.Value
	switch {
	case m.disabled:
		label, value = st.LabelDisabled, st.LabelDisabled
	case focused:
		label = st.LabelFocused
	}
	readout, w := "", 0
	if m.showValue {
		readout, w = value.Render(m.readout()), m.readoutWidth()
	}

	var node bloom.FlexNode
	if m.vertical {
		node = m.down(st, focused, label.Render(m.label), readout, w)
	} else {
		node = m.across(st, focused, label.Render(m.label), readout, w)
	}
	node = node.ID(m.id)
	if !m.disabled {
		node = node.On(on.Scroll(m.onWheel), on.Hover(func(over bool) tea.Cmd { m.hovered = over; return nil }))
		// With the model's focus, the Root moves the focus to this node when
		// the mouse button goes down on it, and gives it keys while it has the
		// focus. Without the model's focus, the node can't take focus, so it
		// would get keys wherever the focus is. It's given keys only while the
		// slider is focused.
		if m.focus != nil || m.focused {
			node = node.Keys(m.handlers()...)
		}
		if m.focus != nil {
			node = node.Focusable()
		}
	}
	return node
}

// across lays out a slider across the screen, with the ticks under the
// track. value is given valueW cells.
func (m *Slider) across(st *SliderStyles, focused bool, label, value string, valueW int) bloom.FlexNode {
	var parts []bloom.Child
	if m.label != "" {
		label = padTo(label, m.labelWidth, m.method)
		parts = append(parts, bloom.Auto(bloom.Text(label).NoWrap()).Min(m.method.StringWidth(label)).Collapsible(2))
	}
	track := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		n := trackIn(ctx.Width())
		line := m.track(st, focused, n)
		rows := []bloom.Child{m.sliding(bloom.Text(strings.Join(line, "")).NoWrap(), st, n, 0)}
		if ts := m.ticksIn(n); len(ts) > 0 {
			rows = append(rows, m.ticking(bloom.Text(ticksAcross(st, ts, n, m.method)).NoWrap(), ts, n))
		}
		return bloom.Column(rows...)
	})
	if m.length > 0 {
		parts = append(parts, bloom.Fixed(m.length, track))
	} else {
		parts = append(parts, bloom.Fill(track).Min(minTrack))
	}
	if value != "" {
		value = strings.Repeat(" ", max(valueW-m.method.StringWidth(value), 0)) + value
		parts = append(parts, bloom.Auto(bloom.Text(value).NoWrap()).Min(valueW).Collapsible(1))
	}
	return bloom.Row(parts...).Gap(st.Gap)
}

// down lays out a slider down the screen: the value, the track with the
// ticks to its right, and the label. A track without ticks is in the middle,
// and can be dragged from anywhere beside it. value is given valueW cells.
func (m *Slider) down(st *SliderStyles, focused bool, label, value string, valueW int) bloom.FlexNode {
	w := max(m.method.StringWidth(label), valueW, 1)
	var parts []bloom.Child
	if value != "" {
		parts = append(parts, bloom.Auto(bloom.Text(center(value, w, m.method)).NoWrap()).Min(1).Collapsible(1))
	}
	track := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		n := trackIn(ctx.Height())
		line := m.track(st, focused, n)
		slices.Reverse(line)
		ts := m.ticksIn(n)
		if len(ts) > 0 {
			return bloom.Row(
				bloom.Auto(m.sliding(bloom.Text(strings.Join(line, "\n")).NoWrap(), st, n, 0)),
				bloom.Auto(m.ticking(bloom.Text(ticksDown(st, ts, n)).NoWrap(), ts, n)),
			)
		}
		for i := range line {
			line[i] = center(line[i], w, m.method)
		}
		return m.sliding(bloom.Text(strings.Join(line, "\n")).NoWrap(), st, n, (w-1)/2)
	})
	if m.length > 0 {
		parts = append(parts, bloom.Fixed(m.length, track))
	} else {
		parts = append(parts, bloom.Fill(track).Min(minTrack))
	}
	if m.label != "" {
		parts = append(parts, bloom.Auto(bloom.Text(center(label, w, m.method)).NoWrap()).Min(1).Collapsible(2))
	}
	return bloom.Column(parts...)
}

// readout returns the text of the slider's value or range.
func (m *Slider) readout() string {
	from, to := m.Range()
	if !m.ranged {
		return m.text(to)
	}
	return m.text(from) + "–" + m.text(to)
}

// readoutWidth returns the width kept for the readout, so that the track
// doesn't change its length as the value changes.
func (m *Slider) readoutWidth() int {
	w := max(m.method.StringWidth(m.text(m.lo)), m.method.StringWidth(m.text(m.hi)))
	if m.ranged {
		w = 2*w + 1
	}
	return max(w, m.method.StringWidth(m.readout()))
}

// sliding returns node, which holds a track n cells long, with the handler
// that drags its thumbs. While one is dragged, its value is in a bubble
// beside it. at is the column of a vertical track in node.
func (m *Slider) sliding(node bloom.TextNode, st *SliderStyles, n, at int) bloom.Child {
	id := m.id.Sub("track")
	node = node.ID(id)
	if m.disabled {
		return node.On(ignored)
	}
	node = node.On(on.Drag(m.onDrag))
	if !m.grab.on {
		return node
	}
	i := m.thumb()
	x, y, side := m.cell(m.value(i), n), 0, bloom.Top
	if m.vertical {
		x, y, side = at, n-1-x, bloom.Right
	}
	bubble := st.Bubble
	if st.Color != nil {
		bubble = blend.OnFill(bubble, st.Color(m.share(m.value(thumbTo)), m.share(m.value(i))))
	}
	return bloom.Overlay(node, bloom.Layer(bloom.Text(m.text(m.value(i))).Style(bubble).NoWrap()).
		AnchorTo(id, side).AnchorIn(image.Rect(x, y, x+1, y+1)).AnchorAlign(bloom.Center).
		Float().Inert())
}

// thumbStyle returns the style of thumb i.
func (m *Slider) thumbStyle(st *SliderStyles, i int, focused bool) lipgloss.Style {
	switch {
	case m.disabled:
		return st.ThumbDisabled
	case focused && i == m.thumb():
		return st.ThumbFocused
	case m.grab.on && i == m.thumb(), m.hovered && !m.grab.on:
		return st.ThumbHover
	}
	if st.Color != nil && !st.Smooth {
		if c := st.Color(m.drawnAt(thumbTo), m.drawnAt(i)); style.HasColor(c) {
			return st.Thumb.Foreground(c)
		}
	}
	return st.Thumb
}

// track draws a track n cells long, and returns its cells, from the smallest
// value to the largest.
func (m *Slider) track(st *SliderStyles, focused bool, n int) []string {
	fill := *st
	if m.disabled {
		fill.Fill, fill.Color = st.FillDisabled, nil
	}
	thumbs := [2]lipgloss.Style{m.thumbStyle(st, thumbFrom, focused), m.thumbStyle(st, thumbTo, focused)}
	if st.Smooth {
		return m.smooth(&fill, thumbs, n)
	}

	g := st.Across
	if m.vertical {
		g = st.Down
	}
	last := float64(max(n-1, 1))
	shown := m.drawnAt(thumbTo)
	from, to := -1, int(math.Round(shown*last))
	if m.ranged {
		from = int(math.Round(m.drawnAt(thumbFrom) * last))
	}
	// Most cells are one of these two, so render them once.
	full, rest := fill.Fill.Render(g.Fill), fill.Rest.Render(g.Track)
	cells := make([]string, n)
	for x := range cells {
		// Of two thumbs in one cell, the one that the keys move is on top.
		switch {
		case x == to || x == from:
			sty := thumbs[thumbTo]
			if x != to || (from == to && m.thumb() == thumbFrom) {
				sty = thumbs[thumbFrom]
			}
			cells[x] = sty.Render(g.Thumb)
		case x > from && x < to:
			cells[x] = full
			if fill.Color != nil {
				if c := fill.Color(shown, float64(x)/last); style.HasColor(c) {
					cells[x] = fill.Fill.Foreground(c).Render(g.Fill)
				}
			}
		default:
			cells[x] = rest
		}
	}
	return cells
}

// The glyphs that fill a cell by eighths, across and down.
var (
	eighthsAcross = [...]string{"", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}
	eighthsDown   = [...]string{"", "▁", "▂", "▃", "▄", "▅", "▆", "▇"}
)

// The parts of a smooth track.
const (
	partRest = iota
	partFill
	partFrom
	partTo
)

// smooth draws a track n cells long as [SliderStyles.Smooth] says. A cell
// shows two colors at most: one from its start up to an eighth of it, and
// one from there on.
func (m *Slider) smooth(st *SliderStyles, thumbs [2]lipgloss.Style, n int) []string {
	const units = 8
	eighths := eighthsAcross
	if m.vertical {
		eighths = eighthsDown
	}
	travel := float64(max(n-1, 0) * units)
	shown := m.drawnAt(thumbTo)
	to := int(math.Round(shown * travel))
	from := -units // before the track, so that a single thumb's fill starts with it
	if m.ranged {
		from = int(math.Round(m.drawnAt(thumbFrom) * travel))
	}
	// The part that's at u eighths of a cell along the track.
	partAt := func(u int) int {
		onTo, onFrom := u >= to && u < to+units, u >= from && u < from+units
		switch {
		case onTo && (!onFrom || m.thumb() == thumbTo):
			return partTo
		case onFrom:
			return partFrom
		case u >= from && u < to:
			return partFill
		}
		return partRest
	}
	colorOf := func(part int, at float64) color.Color {
		switch part {
		case partFill:
			if st.Color != nil {
				return st.Color(shown, at/float64(n))
			}
			return st.Fill.GetForeground()
		case partFrom:
			return thumbs[thumbFrom].GetForeground()
		case partTo:
			return thumbs[thumbTo].GetForeground()
		}
		return st.Rest.GetForeground()
	}

	// Most cells are one of these two, so render them once.
	rest := lipgloss.NewStyle().Background(st.Rest.GetForeground()).Render(" ")
	full := lipgloss.NewStyle().Foreground(st.Fill.GetForeground()).Render("█")
	cells := make([]string, n)
	for x := range cells {
		start, end := partAt(x*units), partAt(x*units+units-1)
		cut := units
		for u := 1; u < units; u++ {
			if partAt(x*units+u) != start {
				cut = u
				break
			}
		}
		at := float64(x)
		switch {
		case cut == units && start == partRest:
			cells[x] = rest
			continue
		case cut == units && start == partFill && st.Color == nil:
			cells[x] = full
			continue
		case cut == units && start == partFill:
			cut = units / 2 // a gradient has two colors in each cell
		}
		a, b := colorOf(start, at+0.25), colorOf(end, at+0.75)
		if cut == units || blend.Same(a, b) {
			cells[x] = lipgloss.NewStyle().Foreground(a).Render("█")
			continue
		}
		cells[x] = lipgloss.NewStyle().Foreground(a).Background(b).Render(eighths[cut])
	}
	return cells
}

// tick is a tick beside a track: its value, the cell it's at counted from
// the smallest value, and its label.
type tick struct {
	v     float64
	cell  int
	label string
}

// ticksIn returns the slider's ticks on a track n cells long, from the
// smallest value to the largest.
func (m *Slider) ticksIn(n int) []tick {
	if n <= 0 {
		return nil
	}
	vs := m.ticks
	if m.tickBy > 0 && (m.hi-m.lo)/m.tickBy <= maxTicks {
		for i := range int((m.hi-m.lo)/m.tickBy+1e-6) + 1 {
			vs = append(vs, min(m.lo+float64(i)*m.tickBy, m.hi)) // a sum can end up just past the largest
		}
	}
	ts := make([]tick, 0, len(vs))
	for _, v := range vs {
		if v >= m.lo && v <= m.hi {
			ts = append(ts, tick{v: v, cell: m.cell(v, n), label: m.text(v)})
		}
	}
	slices.SortFunc(ts, func(a, b tick) int { return cmp.Compare(a.v, b.v) })
	return ts
}

// ticking returns node, which holds ticks ts of a track n cells long, with
// the handler that sets the slider to the tick nearest to a click.
func (m *Slider) ticking(node bloom.TextNode, ts []tick, n int) bloom.Child {
	if m.disabled {
		return node
	}
	return node.ID(m.id.Sub("ticks")).On(on.ClickAt(func(e on.Event) tea.Cmd {
		x := e.X
		if m.vertical {
			x = e.H - 1 - e.Y
		}
		t := slices.MinFunc(ts, func(a, b tick) int { return cmp.Compare(abs(a.cell-x), abs(b.cell-x)) })
		i := m.nearest(t.cell, n)
		if i < 0 {
			i = m.thumb()
		}
		m.clicked()
		return m.jump(i, t.v)
	}))
}

func abs(n int) int { return max(n, -n) }

// ticksAcross draws ts under a track n cells long: a row of marks, and a row
// with the labels that fit.
func ticksAcross(st *SliderStyles, ts []tick, n int, method ansi.Method) string {
	marks := []rune(strings.Repeat(" ", n))
	mark := []rune(st.Across.Tick)
	for _, t := range ts {
		if len(mark) > 0 {
			marks[t.cell] = mark[0]
		}
	}

	labels := placeLabels(ts, n, method)
	var sb strings.Builder
	x := 0
	for _, l := range labels {
		sb.WriteString(strings.Repeat(" ", l.x-x) + l.s)
		x = l.end
	}

	var rows []string
	if len(mark) > 0 {
		rows = append(rows, st.Tick.Render(string(marks)))
	}
	if len(labels) > 0 {
		rows = append(rows, st.TickLabel.Render(sb.String()))
	}
	return strings.Join(rows, "\n")
}

// tickLabel is a label placed under a track, from cell x up to end.
type tickLabel struct {
	x, end int
	s      string
}

// placeLabels places the labels of ts under a track n cells long, from left
// to right, with a space between them. If there isn't room for all of them,
// it shows every second one, or every third, and so on, whichever is the most
// that fits and still shows the last. If no such spacing fits, for example
// because the ticks aren't evenly spaced, it shows the first, the last, and
// each between them that has room.
func placeLabels(ts []tick, n int, method ansi.Method) []tickLabel {
	var labels []tickLabel
	put := func(t tick) bool {
		w := method.StringWidth(t.label)
		if w == 0 {
			return true
		}
		x := min(max(t.cell-(w-1)/2, 0), n-w) // inside the track at its ends
		if x < 0 || slices.ContainsFunc(labels, func(o tickLabel) bool { return x <= o.end && o.x <= x+w }) {
			return false
		}
		labels = append(labels, tickLabel{x, x + w, t.label})
		return true
	}

	last := len(ts) - 1
	for every := 1; every <= last/2 || every == 1; every++ {
		if last%every != 0 {
			continue
		}
		labels = labels[:0]
		fits := true
		for i := 0; i <= last && fits; i += every {
			fits = put(ts[i])
		}
		if fits {
			return labels
		}
	}

	labels = labels[:0]
	put(ts[0])
	if last > 0 {
		put(ts[last])
		for _, t := range ts[1:last] {
			put(t)
		}
	}
	slices.SortFunc(labels, func(a, b tickLabel) int { return cmp.Compare(a.x, b.x) })
	return labels
}

// ticksDown draws ts to the right of a track n cells long, each with its
// label.
func ticksDown(st *SliderStyles, ts []tick, n int) string {
	rows := make([]string, n)
	mark := st.Tick.Render(st.Down.Tick) + " "
	for _, t := range slices.Backward(ts) {
		// The largest and the smallest always show, and others only where
		// there's no tick yet.
		if y := n - 1 - t.cell; rows[y] == "" || t.v == ts[0].v {
			rows[y] = mark + st.TickLabel.Render(t.label)
		}
	}
	return strings.Join(rows, "\n")
}
