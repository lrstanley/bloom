// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gantt

import (
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/internal/cells"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/parts"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// unlimited is the room of a chart without a limit to it, as when a [bloom.Scroll]
	// measures what's in it.
	unlimited = 1 << 15

	gap        = 2  // between the names and the percentages
	percent    = 4  // the width of a percentage
	leastChart = 24 // before the percentages go, and then the names
	leastLabel = 6
	leastRows  = 3  // before what's around the rows goes
	todayRoom  = 50 // the least room for a readout that says what day it is
	readoutGap = 3
)

// dims is how much room the parts of the chart get. Those with 0 are left out.
type dims struct {
	lead         int // what's before the content of a row
	label, value int
	mark         int // how wide the marks of the tones are, with a space
	w            int // the width of the bars
	head, rule   int // how many lines are over the rows
	body         int // how many lines the rows get
	foot         int
}

// side returns how wide the names are, with what goes beside them.
func (d *dims) side() int {
	if d.label == 0 {
		return 0
	}
	n := d.label + 2 // a space, and the line
	if d.value > 0 {
		n += gap + d.value
	}
	return n
}

func (m *Model) today() int { return dayOf(datetime.DateOf(m.now())) }

// Layout implements [bloom.Child]. With little width, the percentages go first, and then the
// names, which are on the bars instead. With little height, the readout goes first, and then the
// axis.
//
// Layout remembers where the bars are, for the handlers it makes.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	if ctx.Width() <= 0 || ctx.Height() <= 0 {
		return nil
	}
	p := &m.paint
	if method := ctx.WidthMethod(); method != p.Method {
		p.Method = method
		m.measure()
	}
	p.st = m.styles.In(ctx)
	if p.look = p.st.Look; p.look != m.arranged {
		m.arrange()
	}
	p.day = m.today()
	p.focused = drawfocus.Shown(ctx, m.Focused(), m.focus)

	d, w, over := m.fit(ctx.Size())
	p.dims = d
	p.off = m.offset(d.w)
	p.hovered, p.grip = -1, body
	if m.held.phase == dragMoving {
		p.hovered, p.grip = m.held.task, m.held.part
	} else if i, at, ok := m.over(); ok {
		p.hovered, p.grip = i, at
	}
	p.prepare()
	m.rows.HideScrollbar(!over)

	lines := make([]bloom.Child, 0, 4)
	if d.head > 0 {
		lines = append(lines, bloom.Fixed(d.head, m.axis()))
	}
	if d.rule > 0 {
		lines = append(lines, bloom.Fixed(1, bloom.Drawable(ruler{p})))
	}
	lines = append(lines, bloom.Fixed(d.body, m.rows))
	if d.foot > 0 {
		lines = append(lines, bloom.Fixed(1, m.readout(w)))
	}
	var all bloom.Child = bloom.Column(lines...)
	if ctx.Width() >= unlimited {
		all = bloom.Row(bloom.Fixed(w, all))
	}
	node := bloom.Box(lipgloss.NewStyle(), all).ID(m.ID().Sub("chart"))
	if m.Focused() {
		node = node.Keys(m.handlers()...)
	}
	return node
}

// fit works out what fits in size. It returns how wide all of it is, and whether the rows have
// to scroll.
func (m *Model) fit(size bloom.Size) (d dims, w int, over bool) {
	st := &m.paint.st.Rows
	d.lead = m.paint.Method.StringWidth(st.Lead) + st.Pad
	frame := d.lead + st.Pad
	need := max(m.lines+max(len(m.rowsOf)-1, 0)*st.Gap, 1)

	// The height is first, because a scrollbar takes some of the width.
	d.head, d.rule, d.foot = 2, 1, 1
	if m.unread || len(m.tasks) == 0 {
		d.foot = 0
	}
	most := min(need, leastRows)
	for _, part := range []*int{&d.foot, &d.rule, &d.head, &d.head} {
		if d.head+d.rule+d.foot+most > size.H && *part > 0 {
			*part--
		}
	}
	d.body = max(min(need, size.H-d.head-d.rule-d.foot), 1)
	over = need > d.body

	for _, t := range m.tones {
		if mark := m.paint.st.bar(t).Mark; mark != "" {
			d.mark = max(d.mark, m.paint.Method.StringWidth(mark)+1)
		}
	}
	value := d.mark
	if m.values {
		value += percent
	}

	w = size.W
	if w >= unlimited {
		d.label, d.value = m.labels, value
		d.w = m.scale.column(m.last) - m.scale.column(m.first) + 2
		return d, frame + d.side() + d.w, over
	}
	room := w - frame
	if over {
		room--
	}
	d.label, d.value = min(m.labels, max(room/3, leastLabel)), value
	if room-d.side() < leastChart {
		d.value = 0
	}
	if room-d.side() < leastChart {
		d.label = 0
	}
	d.w = max(room-d.side(), 0)
	return d, w, over
}

// offset returns the first cell in sight, of those counted by [Scale.column], with w of them.
func (m *Model) offset(w int) int {
	off := m.paint.off
	if !m.placed {
		// Until the user scrolls, the start of the tasks shows, or today if they don't fit.
		first, last := m.scale.column(m.first), m.scale.column(m.last)
		off = first - 1
		if today := m.scale.column(m.today()); m.first == m.last {
			off = today - w/2
		} else if last-off > w && today > first && today < last {
			off = max(min(today-w/3, last+1-w), off)
		}
	}
	if m.centered {
		off = m.scale.column(m.center) - w/2
	}
	if m.follow && m.sel >= 0 && m.tasks[m.sel].planned {
		const margin = 2
		from, to := m.scale.bar(&m.tasks[m.sel])
		switch {
		case m.Dragging():
		case from < off:
			off = from - margin
		case to > off+w:
			off = min(to+margin-w, from-margin)
		}
	}
	return m.within(off, w)
}

// within returns the cell nearest to off to scroll to. The tasks and today can go to the middle.
func (m *Model) within(off, w int) int {
	first, last := m.today(), m.today()+1
	if m.first < m.last {
		first, last = min(first, m.first), max(last, m.last)
	}
	return max(min(off, m.scale.column(last)-w/2), m.scale.column(first)-w/2)
}

// axis lays out the title, the scales and the labels of the time.
func (m *Model) axis() bloom.Child {
	p := &m.paint
	d := &p.dims
	bars := bloom.Drawable(axis{p}).ID(m.ID().Sub("axis")).
		On(on.Drag(m.onDrag(-1)), on.ScrollAt(m.onWheel(true)))
	side := make([]bloom.Child, 0, 2)
	if d.head > 1 {
		side = append(side, bloom.Fixed(1, bloom.Text(m.title).Style(p.st.Title).Truncate()))
	}
	side = append(side, bloom.Fixed(1, m.scales(d.side()-2)))
	return bloom.Row(
		bloom.Fixed(d.lead, nil),
		bloom.Fixed(max(d.side()-1, 0), bloom.Column(side...)),
		bloom.Fixed(min(d.side(), 1), nil),
		bloom.Fixed(d.w, bars),
	)
}

// scales lays out the names of the scales in w cells, or if they don't fit, only that of the one
// in use.
func (m *Model) scales(w int) bloom.Child {
	st, all := &m.paint.st, Scales()
	need := len(all) - 1
	for _, s := range all {
		need += len(s.String())
	}
	if need > w {
		all = []Scale{m.scale}
	}
	out := make([]bloom.Child, 0, len(all))
	for _, s := range all {
		look := st.Scale
		switch {
		case s == m.scale:
			look = st.ScaleOn
		case m.hoverScale == int(s)+1:
			look = st.ScaleHover
		}
		to := s
		if need > w {
			to = (s + 1) % Scale(len(Scales())) //nolint:gosec // there are few
		}
		out = append(out, bloom.Auto(bloom.Text(s.String()).Style(look).NoWrap().On(
			on.Click(func() tea.Cmd { return m.rescale(to, m.anchor()) }),
			on.Hover(func(over bool) tea.Cmd {
				switch {
				case over:
					m.hoverScale = int(s) + 1
				case m.hoverScale == int(s)+1:
					m.hoverScale = 0
				}
				return nil
			}),
		)))
	}
	return bloom.Row(out...).Gap(1)
}

// barsID returns the ID of the bars of a row. It goes with the key, so that a drag stays with its
// task when there are new ones, or if another task has the same key, with the place of the row.
func (m *Model) barsID(r int) bloom.ID {
	of := &m.rowsOf[r]
	if !of.group && m.index[of.key] != of.tasks[0] {
		return m.ID().Sub("row").Sub(r)
	}
	return m.ID().Sub("bars").Sub(of.key)
}

// row lays out a row, inside its lead and its padding.
func (m *Model) row(r collection.Row) bloom.Child {
	p, d, of := &m.paint, &m.paint.dims, &m.rowsOf[r.Index]
	bars := bloom.Drawable(strip{p: p, row: r.Index, fill: cells.Style(r.Fill)}).ID(m.barsID(r.Index)).On(
		on.Drag(m.onDrag(r.Index)), on.ClickAt(m.onClick(r.Index)), on.ScrollAt(m.onWheel(false)),
		on.Mouse(m.onMouse(r.Index)), on.Hover(m.onHover(r.Index)),
	)
	if i := p.hovered; i >= 0 && !m.Dragging() && m.tasks[i].row == r.Index && p.cut(&m.tasks[i]) {
		bars = bars.Tooltip(m.tasks[i].label)
	}
	if d.label == 0 {
		return bars
	}
	var b strings.Builder
	b.WriteString(strings.Repeat("\n", p.look.half()))
	b.WriteString(r.Ink.Text.Render(fill(fit.Clip(of.label, d.label, "…", p.Method), d.label, p.Method)))
	if d.value > 0 {
		b.WriteString(r.Ink.Muted.Render(strings.Repeat(" ", gap) + m.value(of)))
	}
	label := bloom.Text(b.String()).NoWrap()
	if p.Method.StringWidth(of.label) > d.label {
		label = label.Tooltip(of.label)
	}
	return bloom.Row(bloom.Fixed(d.side()-1, label), bloom.Fixed(1, bloom.Drawable(wall{p, cells.Style(r.Fill)})), bloom.Fixed(d.w, bars))
}

// value returns what's beside the name of a row: the mark of its tone, and how much is done.
func (m *Model) value(of *row) string {
	d := &m.paint.dims
	mark, done := "", ""
	if len(of.tasks) == 1 {
		e := &m.tasks[of.tasks[0]]
		mark = m.paint.st.bar(e.Tone).Mark
		if e.Progress > 0 && !e.Milestone {
			done = parts.Percent(e.Progress, 1)
		}
	}
	return fill(mark, d.mark, m.paint.Method) + strings.Repeat(" ", max(d.value-d.mark-len(done), 0)) + done
}

// fill returns s with spaces after it, to take w cells.
func fill(s string, w int, method ansi.Method) string {
	return s + strings.Repeat(" ", max(w-method.StringWidth(s), 0))
}

// heading lays out the row with the name of a group.
func (m *Model) heading(r collection.Row) bloom.Child {
	p, d, of := &m.paint, &m.paint.dims, &m.rowsOf[r.Index]
	bars := bloom.Drawable(strip{p: p, row: r.Index}).ID(m.barsID(r.Index)).
		On(on.Drag(m.onDrag(r.Index)), on.ScrollAt(m.onWheel(false)))
	name := bloom.Text(of.label + " ").Style(p.st.Rows.Heading).Truncate()
	if d.label == 0 {
		return bloom.Row(bloom.Fixed(d.lead, nil), bloom.Fixed(d.w, bloom.Overlay(bars, bloom.Layer(name).Inert().Anchor(bloom.Start, bloom.Start))))
	}
	return bloom.Row(
		bloom.Fixed(d.lead, nil), bloom.Fixed(d.side()-1, name),
		bloom.Fixed(1, bloom.Drawable(wall{p: p})), bloom.Fixed(d.w, bars),
	)
}

// readout lays out what's under the chart, in w cells: what day it is, and the task under the
// cursor.
func (m *Model) readout(w int) bloom.Child {
	p := &m.paint
	out := []bloom.Child{bloom.Fixed(p.dims.lead, nil)}
	if left := p.dims.lead + p.dims.side(); w-left >= todayRoom {
		out[0] = bloom.Fixed(left, nil) // under the bars
	}
	if w >= todayRoom {
		today := p.st.Today.Render("┆ today ") + p.st.Detail.Render(dateOf(p.day).Format("Jan 2"))
		out = append(out, bloom.Auto(bloom.Text(today).NoWrap().On(
			on.Click(func() tea.Cmd { m.show(m.today()); return nil }),
		)), bloom.Fixed(readoutGap, nil))
	}
	if m.sel >= 0 {
		e := &m.tasks[m.sel]
		out = append(out, bloom.Fill(bloom.Text(
			p.st.Name.Render(e.label)+p.st.Detail.Render("  "+m.detail(e)),
		).Truncate()))
	}
	return bloom.Row(out...)
}

// named is how many of the tasks that one waits for the readout has the names of.
const named = 3

// detail returns what the readout says about a task, after its name.
func (m *Model) detail(e *entry) string {
	var out []string
	switch {
	case !e.planned:
		out = append(out, "not planned")
	case e.to-e.from == 1:
		out = append(out, m.date(e.from))
	default:
		out = append(out, m.date(e.from)+" → "+m.date(e.to-1))
	}
	if e.planned && !e.Milestone {
		out = append(out, strconv.Itoa(e.to-e.from)+"d")
	}
	switch slip := e.slip(); {
	case slip > 0:
		out = append(out, strconv.Itoa(slip)+"d late")
	case slip < 0:
		out = append(out, strconv.Itoa(-slip)+"d early")
	}
	if e.Progress > 0 && !e.Milestone {
		out = append(out, parts.Percent(e.Progress, 1))
	}
	var after []string
	more := 0
	for _, k := range e.After {
		switch i, ok := m.index[k]; {
		case !ok:
		case len(after) < named:
			after = append(after, m.tasks[i].label)
		default:
			more++
		}
	}
	if more > 0 {
		after = append(after, strconv.Itoa(more)+" more")
	}
	if len(after) > 0 {
		out = append(out, "after "+strings.Join(after, ", "))
	}
	return strings.Join(out, " · ")
}

// date writes a day, with its year if it's not this one.
func (m *Model) date(day int) string {
	d := dateOf(day)
	if d.Year != dateOf(m.paint.day).Year {
		return d.Format("Jan 2, 2006")
	}
	return d.Format("Jan 2")
}
