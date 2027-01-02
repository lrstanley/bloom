// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"math"
	"strings"

	"bloomfx.dev/bloom"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// inlineTrend is the most cells of a trend on the row of a [StatInline], unless it has
// a width of its own.
const inlineTrend = 12

// statText is a part of a stat that's text on one row.
type statText struct {
	text  string
	style lipgloss.Style
	w     int
}

func newStatText(text string, st lipgloss.Style, method ansi.Method) statText {
	return statText{text: text, style: st, w: method.StringWidth(text)}
}

// slot returns the text in a slot of its width.
func (t *statText) slot() bloom.SlotNode {
	return bloom.Fixed(t.w, bloom.Text(t.text).Style(t.style).NoWrap())
}

// statTexts are the texts of a stat, but for its value. Each can be "".
type statTexts struct{ label, change, against, period statText }

func (s *Stat) texts(st *StatStyles, method ansi.Method) statTexts {
	t := statTexts{
		label:  newStatText(s.label, st.Label, method),
		period: newStatText(s.period, st.Period, method),
		change: s.changeText(st, method),
	}
	if t.change.w > 0 {
		t.against = newStatText(s.against, st.Against, method)
	}
	return t
}

// changed returns by how much the value changed, and whether there's a change to show.
func (s *Stat) changed() (by float64, ok bool) {
	by = s.value - s.before
	return by, s.compared && finite(by)
}

// changeText returns how much the value changed.
func (s *Stat) changeText(st *StatStyles, method ansi.Method) statText {
	by, ok := s.changed()
	if !ok {
		return statText{}
	}
	glyph, own, mark := st.Level, st.Same, ""
	if by != 0 {
		if glyph = st.Up; by < 0 {
			glyph = st.Down
		}
		if s.goal != NeitherIsBetter {
			if own = st.Better; by > 0 != (s.goal == MoreIsBetter) {
				own, mark = st.Worse, st.WorseMark
			}
		}
	}
	var text string
	switch by = math.Abs(by); {
	case s.change != nil:
		text = s.change(by)
	case s.before == 0 && by != 0: // which no percent says
		text = s.format(by)
	default:
		text = changePercent(by, math.Abs(s.before))
	}
	if glyph != "" {
		glyph += " "
	}
	return newStatText(glyph+text+mark, own, method)
}

// changePercent writes how much of before by is. Small ones have a decimal.
func changePercent(by, before float64) string {
	if by == 0 {
		return "0%"
	}
	p := by / before * 100
	switch {
	case p < 0.1:
		return "<0.1%"
	case p < 9.95:
		return numberText(p, -1, false) + "%"
	case p < compactFrom:
		return numberText(p, 0, false) + "%"
	}
	return pieNumber(p) + "%"
}

// statPlan is how a stat is drawn in the room it has.
type statPlan struct {
	look   StatLook
	w      int        // the room in the frame
	digits bloom.Size // of the value
	trend  int        // the rows of the trend, or without one, of what's in its place
	blank  int        // the rows between the digits and the rest
	height int        // the rows that all of it needs
}

// header returns how many rows the label has in the frame. The period is beside that of
// a [StatLarge].
func (s *Stat) header(st *StatStyles, look StatLook) int {
	if st.Box.GetBorderTopSize() > 0 || s.label == "" && (s.period == "" || look != StatLarge) {
		return 0
	}
	return 1
}

// plan returns how the stat is drawn in w×h cells: in look, or if there's no room for that,
// in a smaller one.
func (s *Stat) plan(st *StatStyles, look StatLook, w, h int, method ansi.Method) statPlan {
	around := st.Box.GetVerticalFrameSize() + s.header(st, look)
	p := statPlan{look: look, w: max(w-st.Box.GetHorizontalFrameSize(), 0)}
	room := max(h-around, 0) // under the label
	_, changed := s.changed()
	switch look {
	case StatLarge:
		change := 0
		if changed {
			change = 1
		}
		p.digits = s.digits.Measure(bloom.Size{W: p.w, H: max(room-change, 0)})
		if p.digits.H <= 1 {
			return s.plan(st, StatCompact, w, h, method)
		}
		rows := p.digits.H + change
		if s.trend != nil {
			p.trend = min(s.trend.height, room-rows)
		}
		if rows += p.trend; change+p.trend > 0 {
			p.blank = min(1, room-rows)
		}
		p.height = around + rows + p.blank
		return p
	case StatCompact:
		p.digits = bloom.Size{W: method.StringWidth(s.digits.Text()), H: 1}
		if room == 0 || p.w < p.digits.W { // a frame would cut the value
			break
		}
		switch {
		case s.trend != nil:
			p.trend = min(s.trend.height, room-1)
		case s.period != "" || changed && s.against != "":
			p.trend = min(1, room-1)
		}
		p.height = around + 1 + p.trend
		return p
	case StatInline:
	}
	return statPlan{look: StatInline, w: w, digits: bloom.Size{W: method.StringWidth(s.digits.Text()), H: 1}, height: 1}
}

// trendLeast returns the width that the trend needs in a frame.
func (s *Stat) trendLeast() int { return max(s.trend.width, minSpark) }

// least returns the width that a stat in look needs to show its value, its change and its
// label.
func (s *Stat) least(st *StatStyles, look StatLook, method ansi.Method) int {
	t, gap := s.texts(st, method), max(st.Gap, 0)
	p := s.plan(st, look, unlimited, unlimited, method)
	beside := func(texts ...*statText) int {
		w := 0
		for _, o := range texts {
			if o.w > 0 {
				w += gap + o.w
			}
		}
		return w
	}
	frame := st.Box.GetHorizontalFrameSize()
	switch p.look {
	case StatLarge:
		row := max(beside(&t.change, &t.against)-gap, 0)
		return max(frame+max(p.digits.W, row), s.headerWidth(st, &t.label, &t.period))
	case StatInline:
		return p.digits.W + beside(&t.label, &t.change)
	case StatCompact:
	}
	row := p.digits.W + beside(&t.change)
	if s.trend != nil {
		row = max(row, s.trendLeast()+beside(&t.period))
	}
	return max(frame+row, s.headerWidth(st, &t.label))
}

// titlePad returns the space on either side of text on the border, which sets it apart
// from the line. A border that doesn't show needs none.
func (st *StatStyles) titlePad() string {
	if st.Box.GetBorderTopSize() > 0 && strings.TrimSpace(st.Box.GetBorderStyle().Top) != "" {
		return " "
	}
	return ""
}

// headerWidth returns the width of a stat with texts beside each other on its border, or
// on the row of its label.
func (s *Stat) headerWidth(st *StatStyles, texts ...*statText) int {
	w, n := 0, 0
	for _, t := range texts {
		if t.w > 0 {
			w += t.w + 2*len(st.titlePad())
			n++
		}
	}
	if w += max(n-1, 0); st.Box.GetBorderTopSize() > 0 {
		return w + 4 // the corners, and a cell of the line beside each
	}
	return w + st.Box.GetHorizontalFrameSize()
}

// Layout implements [bloom.Child].
func (s *Stat) Layout(ctx bloom.Context) bloom.Child { return s.tile(ctx, s.look) }

// statTile is a stat in another look than its own, for a [StatGrid] with little room.
type statTile struct {
	s    *Stat
	look StatLook
}

// Layout implements [bloom.Child].
func (t statTile) Layout(ctx bloom.Context) bloom.Child { return t.s.tile(ctx, t.look) }

// tile lays out the stat in look, or a smaller one.
func (s *Stat) tile(ctx bloom.Context, look StatLook) bloom.Child {
	st := s.styles.Ref(ctx)
	method := ctx.WidthMethod()
	p, t := s.plan(st, look, ctx.Width(), ctx.Height(), method), s.texts(st, method)
	if p.look == StatInline {
		return s.inline(ctx, st, &p, &t)
	}

	var hidden []string // what there's no room for
	hide := func(o *statText) {
		if o.w > 0 {
			hidden = append(hidden, o.text)
		}
	}
	rows := make([]bloom.Child, 0, 7)
	aside := &statText{} // the period, if it's beside the label
	if p.look == StatLarge {
		if s.headerWidth(st, &t.label, &t.period) <= ctx.Width() {
			aside = &t.period
		} else {
			hide(&t.period)
		}
	}
	label := bloom.Text(t.label.text).Style(t.label.style).Truncate()
	if s.header(st, p.look) > 0 {
		rows = append(rows, bloom.Fixed(1, bloom.Row(bloom.Fill(label), aside.slot())))
	}
	if p.look == StatLarge {
		rows = append(rows, s.large(st, &p, &t, hide)...)
	} else {
		rows = append(rows, s.compact(st, &p, &t, hide)...)
	}

	if st.Box.GetBorderTopSize() > 0 {
		// What's on a border takes no room, so this makes the box as wide as that where it's
		// as wide as what's in it.
		need := s.headerWidth(st, &t.label, aside) - st.Box.GetHorizontalFrameSize()
		rows = append(rows, bloom.Fixed(0, bloom.Text(strings.Repeat(" ", max(need, 0))).NoWrap()))
	}
	box := bloom.Box(st.Box, bloom.Column(rows...)).Theme(ctx.Theme().On(st.Layer))
	if st.Box.GetBorderTopSize() > 0 {
		pad := st.titlePad()
		if t.label.w > 0 {
			box = box.Edge(bloom.Top, bloom.Start, bloom.Row(
				bloom.Fixed(len(pad), bloom.Text(pad)), bloom.Auto(label), bloom.Fixed(len(pad), bloom.Text(pad)),
			))
		}
		if aside.w > 0 {
			box = box.Edge(bloom.Top, bloom.End, bloom.Text(pad+aside.style.Render(aside.text)+pad).NoWrap())
		}
	}
	if len(hidden) > 0 {
		box = box.Tooltip(strings.Join(hidden, " · "))
	}
	return box
}

// large returns the rows of a [StatLarge] under its label. The change and the trend are at
// the bottom.
func (s *Stat) large(st *StatStyles, p *statPlan, t *statTexts, hide func(*statText)) []bloom.Child {
	rows := []bloom.Child{bloom.Fixed(p.digits.H, s.digits), bloom.Fill(nil).Min(p.blank)}
	if t.change.w > 0 {
		change := bloom.Text(t.change.text).Style(t.change.style).Truncate()
		parts := []bloom.Child{bloom.Fixed(min(t.change.w, p.w), change)}
		if t.against.w > 0 && t.change.w+st.Gap+t.against.w <= p.w {
			parts = append(parts, t.against.slot())
		} else {
			hide(&t.against)
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(parts...).Gap(st.Gap)))
	}
	if p.trend > 0 {
		rows = append(rows, bloom.Fixed(p.trend, s.trend))
	}
	return rows
}

// compact returns the rows of a [StatCompact] under its label.
func (s *Stat) compact(st *StatStyles, p *statPlan, t *statTexts, hide func(*statText)) []bloom.Child {
	parts, left := []bloom.Child{bloom.Fixed(p.digits.W, s.digits)}, p.w-p.digits.W
	add := func(o *statText) {
		if o.w == 0 {
			return
		}
		if left -= st.Gap + o.w; left < 0 {
			hide(o)
			return
		}
		parts = append(parts, o.slot())
	}
	add(&t.change)
	if s.trend != nil || p.trend == 0 {
		add(&t.against)
	}
	rows := []bloom.Child{bloom.Fixed(1, bloom.Row(parts...).Gap(st.Gap))}
	switch {
	case p.trend == 0:
		hide(&t.period)
	case s.trend == nil:
		both := t.against.style.Render(t.against.text)
		if t.period.w > 0 {
			if t.against.w > 0 {
				both += t.period.style.Render(" · ")
			}
			both += t.period.style.Render(t.period.text)
		}
		rows = append(rows, bloom.Fixed(1, bloom.Text(both).Truncate()))
	default:
		under := []bloom.Child{bloom.Fill(s.trend)}
		if t.period.w > 0 && s.trendLeast()+st.Gap+t.period.w <= p.w {
			under = append(under, t.period.slot().Align(bloom.End))
		} else {
			hide(&t.period)
		}
		rows = append(rows, bloom.Fixed(p.trend, bloom.Row(under...).Gap(st.Gap)))
	}
	return rows
}

// inline returns the stat on one row. In little room, the parts that matter less are left
// out first.
func (s *Stat) inline(ctx bloom.Context, st *StatStyles, p *statPlan, t *statTexts) bloom.Child {
	trend := 0
	if s.trend != nil {
		own := s.trend.styles.Ref(ctx)
		trend = s.trend.labeled(own, ctx.WidthMethod())
		if s.trend.width == 0 { // its labels keep their room
			trend -= max(s.trend.natural(own)-inlineTrend, 0)
		}
	}
	const label, change, against, spark, period = 0, 1, 2, 3, 4
	widths := [...]int{label: t.label.w, change: t.change.w, against: t.against.w, spark: trend, period: t.period.w}
	left, shown := p.w-p.digits.W, [len(widths)]bool{}
	for _, i := range [...]int{change, label, spark, period, against} {
		if i == period && trend > 0 && !shown[spark] {
			continue // it's that of the trend
		}
		if need := st.Gap + widths[i]; widths[i] > 0 && need <= left {
			shown[i] = true
			left -= need
		}
	}
	parts := make([]bloom.Child, 0, 1+len(widths))
	var hidden []string
	for i, o := range [...]*statText{label: &t.label, change: &t.change, against: &t.against, spark: nil, period: &t.period} {
		switch {
		case o == nil && shown[i]:
			parts = append(parts, bloom.Fixed(trend, s.trend))
		case o != nil && shown[i]:
			parts = append(parts, o.slot())
		case o != nil && o.w > 0:
			hidden = append(hidden, o.text)
		}
		if i == label {
			parts = append(parts, bloom.Fixed(min(p.digits.W, p.w), s.digits))
		}
	}
	row := bloom.Row(parts...).Gap(st.Gap)
	if len(hidden) > 0 {
		row = row.Tooltip(strings.Join(hidden, " · "))
	}
	return bloom.Column(bloom.Fixed(1, row))
}
