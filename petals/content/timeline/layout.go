// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package timeline

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/internal/shell"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// railW is how wide the rail is with the space after it. A mark of two
	// cells fits in it.
	railW = 3
	// leastText is how many cells the text of an event gets before the column
	// of times is left out. The times then go after the text.
	leastText = 20
	// leastTarget is how many cells of a target show before what goes before
	// it is cut too.
	leastTarget = 8
)

// Layout implements [bloom.Child]. In the timeline's frame, it lays out the title,
// the filter's line while it shows, the events in sight, and the scrollbar.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	// The rows are drawn with the styles of this layout, which are built once
	// for it.
	m.drawn = m.styles.In(ctx)
	st, k := m.drawn.shell(), m.keys.Get().shell()
	return m.sh.Layout(ctx, &st, &k, m.handlers(), shell.Around{})
}

// place is where the parts of a row go in the width that it has.
type place struct {
	rail int // the cells before the rail
	// both is set if events go on both sides of the rail, and narrow if there's
	// no column for the times.
	both, narrow bool
}

func (s *Styles) place(w int) place {
	switch rail := s.TimeWidth + 1; {
	case s.Alternate > 0 && w >= s.Alternate:
		return place{rail: (w - 1) / 2, both: true}
	case s.TimeWidth <= 0 || w < rail+railW+leastText:
		return place{narrow: true}
	default:
		return place{rail: rail}
	}
}

// rail draws the line between the dots. It's as tall as the space it's given, and
// asks for no height of its own, so that it's only as tall as what is beside it.
type rail struct {
	line string
	ls   lipgloss.Style
}

// Measure implements [bloom.Measurer]. It returns the width, and no height.
func (l rail) Measure(bloom.Size) bloom.Size { return bloom.Size{W: 1} }

// Layout implements [bloom.Child].
func (l rail) Layout(ctx bloom.Context) bloom.Child {
	h := ctx.Height()
	if h <= 0 {
		return nil
	}
	return bloom.Text(strings.TrimSuffix(strings.Repeat(l.line+"\n", h), "\n")).Style(l.ls).NoWrap()
}

// last reports whether r is the last of the rows shown, where the rail ends.
func (m *Model) last(r *collection.Row) bool { return r.At == m.rows.Len()-1 }

// day draws the heading of a day, with the rail beside it.
func (m *Model) day(r collection.Row) bloom.Child {
	st := &m.drawn
	t, now := m.events[m.of[r.Index]].Time.In(m.zone), m.now().In(m.zone)
	name := dayName
	if m.dayFmt != nil {
		name = m.dayFmt
	}
	line := st.Line
	if r.At == 0 {
		line = st.LineStart
	}
	mark := bloom.Text(line).Style(st.LineStyle).NoWrap()
	label := bloom.Text(name(t, now)).Style(st.Day).Truncate()
	tip := t.Format("Monday, 2 January 2006")
	pad := st.Rows.Pad + lipgloss.Width(st.Rows.Lead)
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		p := st.place(ctx.Width() - pad - st.Rows.Pad)
		if p.narrow {
			return bloom.Fixed(1, bloom.Row(bloom.Fixed(pad, nil), bloom.Fixed(railW, mark), bloom.Fill(side(bloom.Auto(label).Tooltip(tip), false))))
		}
		gap := 1
		if p.both {
			gap = 2 // as beside the events
		}
		return bloom.Fixed(1, bloom.Row(bloom.Fixed(pad, nil),
			bloom.Fixed(p.rail-gap, side(bloom.Auto(label).Tooltip(tip), p.both)), bloom.Fixed(gap, nil), bloom.Auto(mark)))
	})
}

// side returns c at its own width, at the right or the left of the space it's
// given.
func side(c bloom.Child, right bool) bloom.Child {
	if right {
		return bloom.Row(bloom.Space(), c)
	}
	return bloom.Row(c, bloom.Space())
}

// gap draws the rail between two events. It returns nil if there's no gap.
func (m *Model) gap(r collection.Row) bloom.Child {
	st := &m.drawn
	if st.Rows.Gap <= 0 || m.last(&r) {
		return nil
	}
	return bloom.Column(bloom.Fixed(st.Rows.Gap, bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Row(bloom.Fixed(st.place(ctx.Width()).rail, nil), bloom.Auto(rail{st.Line, st.LineStyle}))
	})))
}

// pen is what a row is drawn with: the styles of its text and of the rail, drawn
// onto its fill, and its dots.
type pen struct {
	Text

	line lipgloss.Style
	dot  func(style.Tone) Dot // not drawn onto the fill yet
}

func (m *Model) pen(r *collection.Row) pen {
	st := &m.drawn
	p := pen{Text: st.Text, line: st.LineStyle, dot: st.Dot}
	if r.Cursor && r.Focused {
		p.Text, p.dot = st.CursorText, st.CursorDot
	}
	if r.Cursor && r.Ink.Text.GetReverse() {
		p.Text, p.line = inked(&r.Ink), r.Ink.Muted
		own := p.dot
		p.dot = func(t style.Tone) Dot { return Dot{Glyph: own(t).Glyph, Style: p.Actor} }
	}
	p.Text, p.line = p.onto(r.Fill), style.Onto(p.line, r.Fill)
	return p
}

// content draws the row of an event, or the one that loads more.
func (m *Model) content(r collection.Row) bloom.Child {
	st, i, p := &m.drawn, m.of[r.Index], m.pen(&r)
	if i == moreRow {
		return m.moreRow(&p)
	}
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w := ctx.Width()
		at := st.place(w)
		e := &m.events[i]

		dot := p.dot(e.Tone)
		if e.Mark != "" {
			dot.Glyph = e.Mark
		}
		cells := []bloom.Child{bloom.Fixed(1, bloom.Text(dot.Glyph).Style(style.Onto(dot.Style, r.Fill)).NoWrap())}
		if !m.last(&r) {
			cells = append(cells, bloom.Fill(rail{st.Line, p.line}))
		}
		line := bloom.Fixed(railW, bloom.Column(cells...))

		textW := w - at.rail - railW
		left := at.both && (i%2 == 0) == m.left
		if at.both {
			textW = at.rail - 2 // the same on either side
		}
		m.bodyW = max(textW-2, 1)
		clock := m.time(e, &p)
		// The cells of each row take up all of w. A row that asks for less is
		// measured at less, where a body on the left would wrap sooner.
		switch {
		case at.narrow:
			return bloom.Row(line, bloom.Fixed(textW, m.event(&r, i, &p, textW, false, true)))
		case left:
			return bloom.Row(bloom.Fixed(textW, m.event(&r, i, &p, textW, true, false)),
				bloom.Fixed(at.rail-textW, nil), line, bloom.Fixed(w-at.rail-railW, side(clock, false)))
		case at.both:
			return bloom.Row(bloom.Fixed(textW, side(clock, true)),
				bloom.Fixed(at.rail-textW, nil), line, bloom.Fixed(w-at.rail-railW, m.event(&r, i, &p, textW, false, false)))
		}
		return bloom.Row(bloom.Fixed(st.TimeWidth, side(clock, false)), bloom.Fixed(1, nil), line,
			bloom.Fixed(textW, m.event(&r, i, &p, textW, false, false)))
	})
}

// clock returns the text of the time of e.
func (m *Model) clock(e *Event) string {
	if e.Time.IsZero() {
		return ""
	}
	t, now := e.Time.In(m.zone), m.now().In(m.zone)
	var text string
	switch {
	case m.exact:
		text = t.Format("15:04")
	case m.timeFmt != nil:
		text = m.timeFmt(t, now)
	default:
		text = Ago(t, now)
	}
	if w := m.drawn.TimeWidth; w > 0 {
		return ansi.Truncate(text, w, "…")
	}
	return text
}

// time draws the time of e, with all of it in its tooltip.
func (m *Model) time(e *Event, p *pen) bloom.Child {
	text := bloom.Text(m.clock(e)).Style(p.Time).NoWrap()
	if e.Time.IsZero() {
		return text
	}
	return text.Tooltip(e.Time.In(m.zone).Format("Monday, 2 January 2006 15:04:05 MST"))
}

// event draws the text of event i in w cells: its sentence, and its details. On the
// left of the rail, all of it is aligned to the right, toward the rail. With timed
// set, the time goes at the end of the first line.
func (m *Model) event(r *collection.Row, i int, p *pen, w int, left, timed bool) bloom.Child {
	st, e := &m.drawn, &m.events[i]
	open, folds := m.Expanded(r.Key), m.foldable(i)
	arrow := " "
	if folds {
		arrow = st.Rows.Collapsed
		if open {
			arrow = st.Rows.Expanded
		}
	}
	// The arrow goes before the body, or after the sentence if there's no body
	// to see until it's used.
	mark, after := bloom.Fixed(2, side(bloom.Text(arrow).Style(p.Arrow).NoWrap(), left)), 0
	if !st.Preview {
		mark = bloom.Fixed(2, nil)
		if folds {
			after = 2
		}
	}
	if timed {
		w -= ansi.StringWidth(m.clock(e)) + 1
	}
	head := m.sentence(r, e, p, w-after)
	if after > 0 {
		head = append(head, bloom.Fixed(after, bloom.Text(" "+arrow).Style(p.Arrow).NoWrap()))
	}
	if left {
		head = append([]bloom.Child{bloom.Space()}, head...)
	} else {
		head = append(head, bloom.Space())
	}
	if timed {
		head = append(head, m.time(e, p))
	}
	lines := []bloom.Child{bloom.Fixed(1, bloom.Row(head...))}

	// indented puts c under the sentence, beside the arrow or the space for it.
	indented := func(first, c bloom.Child) bloom.Child {
		if left {
			return bloom.Auto(bloom.Row(bloom.Fill(c), first))
		}
		return bloom.Auto(bloom.Row(first, bloom.Fill(c)))
	}
	bs := p.Body
	if left {
		bs = bs.Align(lipgloss.Right)
	}
	switch first, _ := firstLine(e.Body); {
	case open && folds:
		var parts []bloom.Child
		if first != "" {
			parts = append(parts, bloom.Auto(bloom.Text(strings.Trim(e.Body, "\r\n")).Style(bs)))
		}
		if e.Child != nil {
			parts = append(parts, bloom.Auto(e.Child))
		}
		// A click here doesn't fold what's being read.
		k := r.Key
		body := bloom.Column(parts...).On(on.Click(func() tea.Cmd { return m.clicked(k, nil) }))
		lines = append(lines, indented(mark, body))
	case first != "" && st.Preview:
		lines = append(lines, indented(mark, bloom.Text(first).Style(bs).Truncate()))
	case folds && st.Preview:
		// There's only a Child, so the arrow says what it does.
		lines = append(lines, indented(mark, bloom.Text("details").Style(bs)))
	}
	return bloom.Column(lines...)
}

// sentence returns the parts of an event's sentence in at most w cells: who did
// what, the target, and the note. If they don't fit, the note is cut first, then
// the target, and then the rest. The whole sentence is then in the tooltip.
func (m *Model) sentence(r *collection.Row, e *Event, p *pen, w int) []bloom.Child {
	texts := [...]string{e.Actor, e.Action, e.Target, e.Note}
	inks := [...]lipgloss.Style{p.Actor, p.Action, p.Target, p.Note}
	var parts [len(texts)]string // with a space before each but the first
	var widths [len(texts)]int
	at, total := 0, 0
	for i, s := range texts {
		if s == "" {
			continue
		}
		if at > 0 {
			parts[i] = p.Action.Render(" ")
			at++
		}
		parts[i] += highlight(s, r.Matches, at, inks[i], p.Match)
		at += len(s)
		widths[i] = ansi.StringWidth(parts[i])
		total += widths[i]
	}
	head, target, note := widths[0]+widths[1], widths[2], widths[3]
	cut := total > w
	if cut {
		note = min(note, max(w-head-target, 0))
		if note < 4 {
			note = 0 // it would be little more than "…"
		}
		target = min(target, max(w-head-note, min(target, leastTarget)))
		head = min(head, max(w-target-note, 0))
	}

	// The parts have their styles already. One on the node too would go over
	// them, such as a faint one over a bold name.
	fixed := func(n int, text bloom.TextNode) bloom.Child {
		text = text.Truncate().NoTooltip()
		if cut {
			text = text.Tooltip(e.text())
		}
		return bloom.Fixed(n, text)
	}
	out := make([]bloom.Child, 0, 4)
	if head > 0 {
		out = append(out, fixed(head, bloom.Text(parts[0]+parts[1])))
	}
	if target > 0 {
		link := bloom.Text(parts[2])
		if len(r.Matches) == 0 {
			// Only a text without styles of its own can change under the
			// pointer. The space before it isn't part of the link.
			if head > 0 {
				out = append(out, bloom.Fixed(1, nil))
				target--
			}
			link = bloom.Text(e.Target).Style(p.Target).HoverStyle(p.TargetHover)
		}
		k := r.Key
		out = append(out, fixed(target, link.On(on.Click(func() tea.Cmd { return m.clicked(k, m.activate) }))))
	}
	if note > 0 {
		out = append(out, fixed(note, bloom.Text(parts[3])))
	}
	return out
}

// highlight draws s, which starts at byte at of an event's text, in base, with the
// letters of the text at pos in matched.
func highlight(s string, pos []int, at int, base, matched lipgloss.Style) string {
	var own []int
	for _, i := range pos {
		if i >= at && i < at+len(s) {
			own = append(own, i-at)
		}
	}
	return collection.Highlight(s, own, base, matched)
}

// moreRow draws the row that loads more events. The rail leads into its mark.
func (m *Model) moreRow(p *pen) bloom.Child {
	st := &m.drawn
	var mark bloom.Child = bloom.Text(st.MoreMark).Style(p.More).NoWrap()
	text, retry := bloom.Text(m.more).Style(p.More), ""
	switch {
	case m.Loading():
		mark, text = m.spin, bloom.Text("loading…").Style(p.Action)
	case m.failed != nil:
		mark = bloom.Text(st.FailedMark).Style(p.Failed).NoWrap()
		text = bloom.Text(m.failed.Error()).Style(p.Failed)
		retry = " · try again"
	}
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Fixed(1, bloom.Row(bloom.Fixed(st.place(ctx.Width()).rail, nil),
			bloom.Fixed(railW, side(mark, false)), bloom.Auto(text.Truncate()),
			bloom.Fixed(ansi.StringWidth(retry), bloom.Text(retry).Style(p.Failed).NoWrap()), bloom.Space()))
	})
}
