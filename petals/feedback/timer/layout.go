// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timer

import (
	"fmt"
	"strings"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/feedback/gauge"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// minBar is the least width of a bar in cells.
	minBar = 4
	// minTitle is the least width of an [Inline] title, if it's any longer.
	minTitle = 6
	// underBar is the least width of a bar under small digits.
	underBar = 12
	// lapRows is how many rows are kept for laps before the digits or the ring
	// get any larger. They're kept before there are any, so that the first lap
	// doesn't move the digits.
	lapRows = 4
	// minDigits and minRing are the rows that digits and a ring get before laps
	// have any.
	minDigits, minRing = 3, 5
)

// drawing is what the parts of a [Timer] share while it's laid out.
type drawing struct {
	reading

	st      *Styles
	ctx     bloom.Context
	method  ansi.Method
	text    string         // the time
	mark    string         // what goes after it
	ink     lipgloss.Style // draws both, and the bar and the ring
	focused bool
}

// Layout implements [bloom.Child]. An [Inline] timer is one row. The other looks
// are as high as they need, up to the height they're given.
func (t *Timer) Layout(ctx bloom.Context) bloom.Child {
	t.steps = 0 // until a bar or a ring is laid out
	d := drawing{reading: t.read(), st: t.styles.Ref(ctx), ctx: ctx, method: ctx.WidthMethod(), focused: t.shownFocused(ctx)}
	level := t.level(&d)
	d.text, d.mark, d.ink = t.text(d.reading), level.Mark, level.Fill

	w, h := ctx.Width(), ctx.Height()
	frame := lipgloss.NewStyle()
	if t.boxed {
		frame = d.st.Box
		if d.focused {
			frame = d.st.BoxFocused
		}
		w -= frame.GetHorizontalFrameSize()
		h -= frame.GetVerticalFrameSize()
	}
	var body bloom.Child
	if t.look == Inline {
		body = t.inline(&d, max(w, 1))
	} else {
		body = bloom.Column(t.stacked(&d, max(w, 1), max(h, 1))...)
	}
	node := bloom.Box(frame, body)
	if t.boxed {
		node = t.edges(&d, node, ctx.Width()-frame.GetHorizontalBorderSize())
	}
	node = node.ID(t.id)
	if !t.expires() {
		if t.focus != nil || t.focused {
			node = node.Keys(t.handlers()...)
		}
		if t.focus != nil {
			node = node.Focusable()
		}
	}
	// A slot in a column keeps the timer as high as it needs, even if it's given
	// more room.
	if t.look == Inline {
		return bloom.Column(bloom.Fixed(1+frame.GetVerticalFrameSize(), node))
	}
	return bloom.Column(bloom.Auto(node))
}

// level returns how the time looks now.
func (t *Timer) level(d *drawing) gauge.Level {
	st := d.st
	l := st.Calm
	if warn, danger := t.thresholds(); !t.up && d.state != Done {
		switch {
		case d.left <= danger:
			l = st.Danger
		case d.left <= warn:
			l = st.Warn
		}
	}
	switch d.state {
	case Ready, Paused:
		l.Fill = st.Still
	case Done:
		l.Fill = t.mark(d).Style
	case Running:
	}
	return l
}

// mark returns the mark of the timer's state.
func (t *Timer) mark(d *drawing) feedback.OutcomeMark {
	switch d.state {
	case Running:
		return d.st.Running
	case Paused:
		return d.st.Paused
	case Done:
		if t.expires() {
			return d.st.Expired
		}
		return d.st.Done
	case Ready:
	}
	return d.st.Ready
}

// word returns the name of the timer's state.
func (t *Timer) word(d *drawing) string {
	if t.expires() && d.state == Done {
		return "expired"
	}
	return d.state.String()
}

// status returns the timer's state for beside the title, such as "● running", or
// only the mark if that takes more than w cells. An expiry has none until it has
// expired.
func (t *Timer) status(d *drawing, w int) string {
	if t.expires() && d.state == Running {
		return ""
	}
	m := t.mark(d)
	text := strings.TrimSpace(m.Glyph + " " + t.word(d))
	if d.method.StringWidth(text) > w && m.Glyph != "" {
		text = m.Glyph
	}
	return m.Style.Render(text)
}

// edges puts the title, the state and the controls on the border of node, whose
// sides are w cells long.
func (t *Timer) edges(d *drawing, node bloom.BoxNode, w int) bloom.BoxNode {
	left := w - 4 // without the spaces around the state, and a cell of the border on each side
	if t.title != "" {
		node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+d.st.Title.Render(t.title)+" ").Truncate())
		left -= d.method.StringWidth(t.title) + 3
	}
	if s := t.status(d, left); s != "" {
		node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+s+" ").NoWrap())
	}
	if c, _ := t.controlled(d, w-2); c != nil {
		pad := bloom.Fixed(1, bloom.Text(" "))
		node = node.Edge(bloom.Bottom, bloom.End, bloom.Row(pad, c, pad))
	}
	return node
}

// between goes between the controls.
const between = " · "

// controlled returns what can be done with the timer as a row of at most w cells,
// and its width, or nil if it's not to show. Where there's too little room, the keys go first, and
// then the last of the controls.
func (t *Timer) controlled(d *drawing, w int) (row bloom.Child, width int) {
	if !t.controls {
		return nil, 0
	}
	st, actions := d.st, t.actions()
	keys := make([]string, len(actions))
	bare, keyed := -d.method.StringWidth(between), 0
	for i, a := range actions {
		bare += d.method.StringWidth(between) + d.method.StringWidth(a.Label)
		if k := st.Kbd.Binding(a.Binding); d.focused && k != "" {
			keys[i] = k + " "
			keyed += d.method.StringWidth(keys[i])
		}
	}
	if bare+keyed > w {
		clear(keys)
	}
	var parts []bloom.Child
	for i, a := range actions {
		need := d.method.StringWidth(keys[i] + a.Label)
		if i > 0 {
			need += d.method.StringWidth(between)
		}
		if width+need > w {
			break
		}
		width += need
		if i > 0 {
			parts = append(parts, bloom.Text(st.Control.Render(between)).NoWrap())
		}
		label := bloom.Text(a.Label).Style(st.Control).HoverStyle(st.ControlHover).NoWrap()
		// The click is on the row, which is the same node with and without the key. The key
		// shows up between a press that focuses the timer and its release.
		control := bloom.Row(label)
		if keys[i] != "" {
			control = bloom.Row(bloom.Text(keys[i]).NoWrap(), label)
		}
		parts = append(parts, control.On(on.Click(a.run)))
	}
	if len(parts) == 0 {
		return nil, 0
	}
	return bloom.Row(parts...), width
}

// inline lays out the timer in one row: its mark, the title, the time, the bar and
// the controls. Where there's too little room, the controls go first, and then
// the bar.
func (t *Timer) inline(d *drawing, w int) bloom.Child {
	st := d.st
	parts := make([]bloom.Child, 0, 5)
	// A box has these on its border.
	if !t.boxed {
		if m := t.mark(d); !t.expires() && m.Glyph != "" {
			parts = append(parts, bloom.Text(m.Style.Render(m.Glyph)).NoWrap())
		}
		if t.title != "" {
			parts = append(parts, bloom.Auto(bloom.Text(st.Label.Render(t.title)).Truncate()).Min(min(d.method.StringWidth(t.title), minTitle)))
		}
	}
	text, mark := d.text, d.mark
	if d.state == Done {
		text, mark = t.word(d), ""
	}
	if t.barred(st) {
		// The marks of the levels take as much as the widest, for the bar to stay in
		// its place.
		marks := max(d.method.StringWidth(st.Calm.Mark), d.method.StringWidth(st.Warn.Mark), d.method.StringWidth(st.Danger.Mark))
		pad := strings.Repeat(" ", max(t.format.Width-d.method.StringWidth(text), 0))
		if d.state == Done {
			text += pad
		} else {
			text = pad + text // numbers are flush right
		}
		mark += strings.Repeat(" ", marks-d.method.StringWidth(mark))
	}
	text += mark
	parts = append(parts, bloom.Auto(bloom.Text(d.ink.Bold(true).Render(text)).NoWrap()).Min(d.method.StringWidth(text)))
	if t.barred(st) {
		bar := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return t.barOf(d, ctx.Width()) })
		slot := bloom.Fill(bar).Min(minBar)
		if t.width > 0 {
			slot = slot.Max(t.width)
		}
		parts = append(parts, slot.Collapsible(2))
	}
	if !t.boxed {
		if c, cw := t.controlled(d, w); c != nil {
			parts = append(parts, bloom.Auto(c).Min(cw).Collapsible(1))
		}
	}
	return bloom.Row(parts...).Gap(st.Gap)
}

// barred reports whether the timer has a bar.
func (t *Timer) barred(st *Styles) bool { return !t.up && st.Bar.Bar.Full != "" }

// fraction returns how full the bar or the ring is.
func (t *Timer) fraction(d *drawing) float64 {
	if t.up {
		return float64(d.elapsed%time.Minute) / float64(time.Minute)
	}
	full := t.full()
	if full <= 0 {
		return 0
	}
	return min(float64(d.left)/float64(full), 1)
}

// moves sets how many places the end of the bar or ring has. If st doesn't allow
// all motion, it only moves when the text changes.
func (t *Timer) moves(st anim.MotionLevel, steps int) {
	if max(st, anim.Motion()) != anim.Full {
		steps = 0
	}
	t.steps = steps
}

// barOf returns the bar, w cells wide.
func (t *Timer) barOf(d *drawing, w int) bloom.Child {
	st := d.st.Bar
	t.moves(st.Motion, w*(len(st.Bar.Partial)+1))
	st.Color, st.Fill = nil, d.ink
	return t.progress.Styles(st).Width(w).Set(t.fraction(d))
}

// stacked lays out the timer in rows of w cells, at most h of them: the title, the
// time in digits or a ring, the bar, the laps and the controls.
func (t *Timer) stacked(d *drawing, w, h int) []bloom.Child {
	st := d.st
	var rows []bloom.Child
	if t.title != "" && !t.boxed && h > 1 {
		rows = append(rows, bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(st.Title.Render(t.title)).Truncate()),
			bloom.Text(t.status(d, w-d.method.StringWidth(t.title)-2*st.Gap)).NoWrap(),
		).Gap(2*st.Gap)))
		h--
	}
	var controls bloom.Child
	if !t.boxed && h > 2 {
		if controls, _ = t.controlled(d, w); controls != nil {
			h--
		}
	}
	// room is for the time, and rest for the laps.
	room, least := h, minDigits
	if t.look == Ring {
		least = minRing
	}
	barred := t.look == Digits && t.barred(st) && h > 1
	if barred {
		room--
	}
	if t.up {
		keep := lapRows
		if t.maxLaps > 0 {
			keep = min(keep, t.maxLaps)
		}
		room = max(room-keep, min(room, least))
	}

	var face bloom.Child
	var size bloom.Size
	ringed := t.look == Ring
	if ringed {
		face = t.ring(d)
		size = d.ctx.Measure(w, room, face)
		// It can be too small for all of the time, even under it.
		ringed = size.W >= d.method.StringWidth(d.text+d.mark)
	}
	switch {
	case !ringed:
		face = t.digits(d)
		size = d.ctx.Measure(w, room, face)
	case t.boxed:
		face = bloom.Centered(face) // the box is as wide as it's given
	}
	rows = append(rows, bloom.Fixed(size.H, face))
	h -= size.H
	switch {
	case ringed:
		t.moves(st.Ring.Motion, 6*size.W) // about the dots of its edge
	case barred:
		bw := max(size.W, underBar)
		if t.width > 0 {
			bw = t.width
		}
		bw = min(bw, w)
		rows = append(rows, bloom.Fixed(1, bloom.Row(bloom.Fixed(bw, t.barOf(d, bw)))))
	}
	if t.up {
		rows = append(rows, t.lapRows(d, w, h)...)
	}
	if controls != nil {
		rows = append(rows, bloom.Fixed(1, controls))
	}
	return rows
}

// digits returns the time in large digits.
func (t *Timer) digits(d *drawing) bloom.Child {
	st := d.st.Digits
	st.Paint = newInk(d.ink)
	st.Plain = d.ink.Bold(true)
	return t.display.Styles(st).Set(d.text + d.mark)
}

// ring returns the time in a ring.
func (t *Timer) ring(d *drawing) bloom.Child {
	st := d.st.Ring
	st.Color, st.Fill, st.Value = nil, d.ink, d.ink.Bold(true)
	return t.arc.Styles(st).Width(t.width).Set(t.fraction(d)).
		Format(func(_, _ float64) string { return d.text + d.mark })
}

// lapRows returns the rows of the laps, at most h of them, from the last. The one
// that's under way is above them.
func (t *Timer) lapRows(d *drawing, w, h int) []bloom.Child {
	if t.maxLaps > 0 {
		h = min(h, t.maxLaps)
	}
	n := len(t.laps)
	if n == 0 || h <= 0 {
		return nil
	}
	st, now := d.st, t.format.floor(d.elapsed)
	shown, rest := n+1, 0
	if shown > h {
		shown = max(h-1, 1)
		rest = n + 1 - shown
	}

	const columns = 5
	type row struct {
		text [columns]string
		ink  [columns]lipgloss.Style
	}
	table := make([]row, 0, shown)
	table = append(table, row{
		text: [columns]string{fmt.Sprintf("lap %d", n+1), t.format.text(now - t.lapped())},
		ink:  [columns]lipgloss.Style{st.Lap, st.LapTime},
	})
	for i := n - 1; i >= 0 && len(table) < shown; i-- {
		l := t.laps[i]
		r := row{
			text: [columns]string{fmt.Sprintf("lap %d", i+1), t.format.text(l.Time), "", t.format.text(l.Total)},
			ink:  [columns]lipgloss.Style{st.Lap, st.LapTime, st.Lap, st.Lap, st.Best},
		}
		if i > 0 {
			r.text[2] = t.format.delta(l.Delta)
			switch {
			case l.Delta < 0:
				r.ink[2] = st.Faster
			case l.Delta > 0:
				r.ink[2] = st.Slower
			}
		}
		if l.Best {
			r.text[4] = "best"
		}
		table = append(table, r)
	}

	var widths [columns]int
	total := 0
	for c := range columns {
		for i := range table {
			widths[c] = max(widths[c], d.method.StringWidth(table[i].text[c]))
		}
		if widths[c] > 0 {
			total += widths[c] + 2*st.Gap
		}
	}
	// Where they don't all fit, the total goes first, then the delta, then "best".
	for _, c := range []int{3, 2, 4} {
		if total-2*st.Gap > w && widths[c] > 0 {
			total -= widths[c] + 2*st.Gap
			widths[c] = 0
		}
	}

	out := make([]bloom.Child, 0, h)
	var sb strings.Builder
	for i := range table {
		sb.Reset()
		for c, cw := range widths {
			if cw == 0 {
				continue
			}
			if c > 0 {
				sb.WriteString(strings.Repeat(" ", 2*st.Gap))
			}
			text := table[i].text[c]
			pad := strings.Repeat(" ", cw-d.method.StringWidth(text))
			if c > 0 && c < 4 { // numbers are flush right
				sb.WriteString(pad)
				pad = ""
			}
			if text != "" {
				sb.WriteString(table[i].ink[c].Render(text))
			}
			sb.WriteString(pad)
		}
		out = append(out, bloom.Fixed(1, bloom.Text(strings.TrimRight(sb.String(), " ")).Truncate()))
	}
	if rest > 0 && len(out) < h {
		out = append(out, bloom.Fixed(1, bloom.Text(st.Rest.Render(fmt.Sprintf("… %d earlier", rest))).Truncate()))
	}
	return out
}
